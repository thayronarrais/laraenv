package applicationcontext

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
)

// LogJSONValue preserves JSON scalar types and number spelling across the
// JavaScript bridge (large integer IDs must not be rounded by JSON.parse).
type LogJSONValue struct {
	Kind     string         `json:"kind"`
	Name     string         `json:"name,omitempty"`
	Text     string         `json:"text,omitempty"`
	Children []LogJSONValue `json:"children,omitempty"`
}

const logRecordLimit = 16 << 10
const logJSONDepth = 16

// readLogJSON reads a single object/array, permitting the literal newlines in
// quoted exception strings produced by Monolog's allowInlineLineBreaks option.
// Everything else is validated by encoding/json. The end offset refers to the
// original input, so a suffix or a separate stack trace can be retained.
func readLogJSON(input string) (any, int, bool) {
	if len(input) == 0 || (input[0] != '{' && input[0] != '[') {
		return nil, 0, false
	}
	var normalized strings.Builder
	depth, quoted, escaped := 0, false, false
	for i := 0; i < len(input); i++ {
		c := input[i]
		if quoted {
			if c == '\n' || c == '\r' {
				// A backslash followed by a literal newline is malformed, not a
				// Monolog newline substitution; do not repair ambiguous escapes.
				if escaped {
					return nil, 0, false
				}
				if c == '\n' {
					normalized.WriteString(`\n`)
				} else {
					normalized.WriteString(`\r`)
				}
				continue
			}
			normalized.WriteByte(c)
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				quoted = false
			}
			continue
		}
		normalized.WriteByte(c)
		switch c {
		case '"':
			quoted = true
		case '{', '[':
			depth++
			if depth > logJSONDepth {
				return nil, 0, false
			}
		case '}', ']':
			depth--
			if depth == 0 {
				decoder := json.NewDecoder(strings.NewReader(normalized.String()))
				decoder.UseNumber()
				var value any
				if decoder.Decode(&value) != nil {
					return nil, 0, false
				}
				return value, i + 1, true
			}
		}
	}
	return nil, 0, false
}

func looksLikeLogJSON(input string) bool {
	if len(input) < 2 {
		return false
	}
	next := strings.TrimLeft(input[1:], " \t\r\n")
	if next == "" {
		return true
	} // incomplete candidate: preserve the whole record
	if input[0] == '{' {
		return next[0] == '"' || next[0] == '}'
	}
	return strings.ContainsRune(`]{}["-0123456789tfn`, rune(next[0]))
}

// splitLogContext recognizes a trailing context and optional extra container,
// as in Monolog's default "%message% %context% %extra%" layout. JSON embedded
// in prose is left alone. A malformed JSON-looking candidate is never skipped
// to salvage an inner object as a misleading context.
func splitLogContext(body string) (message string, contextValue, extra any, stack string, ok bool) {
	for i := 0; i < len(body); i++ {
		if (body[i] != '{' && body[i] != '[') || (i > 0 && !strings.ContainsRune(" \t\r\n", rune(body[i-1]))) || !looksLikeLogJSON(body[i:]) {
			continue
		}
		value, end, valid := readLogJSON(body[i:])
		if !valid {
			return body, nil, nil, "", false
		}
		end += i
		rest := body[end:]
		trimmed := strings.TrimSpace(rest)
		var extraValue any
		if trimmed != "" && (trimmed[0] == '{' || trimmed[0] == '[') && looksLikeLogJSON(trimmed) {
			var extraEnd int
			extraValue, extraEnd, valid = readLogJSON(trimmed)
			if !valid {
				return body, nil, nil, "", false
			}
			rest = trimmed[extraEnd:]
		}
		if strings.TrimSpace(rest) == "" || strings.HasPrefix(strings.TrimLeft(rest, " \t\r"), "\n") {
			return strings.TrimRight(body[:i], " \t\r\n"), value, extraValue, strings.TrimSpace(rest), true
		}
		i = end - 1
	}
	return body, nil, nil, "", false
}

func secretLogKey(key string) bool {
	key = strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(key))
	for _, suffix := range []string{"password", "passwd", "token", "secret", "authorization", "apikey", "cookie", "cookies"} {
		if strings.HasSuffix(key, suffix) {
			return true
		}
	}
	return false
}

func redactLogJSON(value any) any {
	switch v := value.(type) {
	case map[string]any:
		for key, child := range v {
			if secretLogKey(key) {
				v[key] = "[redacted]"
			} else {
				v[key] = redactLogJSON(child)
			}
		}
	case []any:
		for i, child := range v {
			v[i] = redactLogJSON(child)
		}
	case string:
		return Redact(v)
	}
	return value
}

func logJSONTree(value any, name string) *LogJSONValue {
	node := &LogJSONValue{Name: name}
	switch v := value.(type) {
	case map[string]any:
		node.Kind = "object"
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			node.Children = append(node.Children, *logJSONTree(v[key], key))
		}
	case []any:
		node.Kind = "array"
		for i, child := range v {
			node.Children = append(node.Children, *logJSONTree(child, strconv.Itoa(i)))
		}
	case string:
		node.Kind, node.Text = "string", v
	case json.Number:
		node.Kind, node.Text = "number", string(v)
	case bool:
		node.Kind, node.Text = "boolean", strconv.FormatBool(v)
	case nil:
		node.Kind, node.Text = "null", "null"
	}
	return node
}

func parseLogBody(body string, incomplete bool) (message, stack string, contextTree, extraTree *LogJSONValue, safeBody string) {
	first, rest, _ := strings.Cut(body, "\n")
	message, stack, safeBody = boundedText(Redact(first), 8192), boundedText(Redact(rest), 8192), Redact(body)
	if incomplete {
		return
	}
	prefix, ctx, extra, tail, ok := splitLogContext(body)
	if !ok {
		return
	}
	ctx = redactLogJSON(ctx)
	contextTree = logJSONTree(ctx, "")
	message, stack = Redact(prefix), Redact(tail)
	encoded, _ := json.Marshal(ctx)
	safeBody = message + " " + string(encoded)
	if extra != nil {
		extra = redactLogJSON(extra)
		extraTree = logJSONTree(extra, "")
		encoded, _ = json.Marshal(extra)
		safeBody += " " + string(encoded)
	}
	if tail != "" {
		safeBody += "\n" + stack
	}
	// Preserve the existing stack field for consumers and the stack-trace panel
	// when Monolog places the trace inside its exception context string.
	if object, isObject := ctx.(map[string]any); isObject {
		if exception, isString := object["exception"].(string); isString {
			if start := strings.Index(exception, "[stacktrace]"); start >= 0 {
				stack = strings.TrimSpace(exception[start:] + "\n" + stack)
			}
		}
	}
	return
}
