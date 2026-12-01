package projectenv

import (
	"regexp"
	"strings"
)

var keyPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Only assignment names become metadata. In particular, text inside a
// multiline quoted value must never look like an additional key.
func envKeys(content string) map[string]bool {
	keys := map[string]bool{}
	var quote byte
	for line := range strings.SplitSeq(strings.TrimPrefix(content, "\ufeff"), "\n") {
		if quote != 0 {
			quote = unclosedQuote(line, quote)
			continue
		}
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "export ") || strings.HasPrefix(line, "export\t") {
			line = strings.TrimSpace(line[len("export"):])
		}
		key, value, found := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !found || !keyPattern.MatchString(key) {
			continue
		}
		keys[key] = true
		value = strings.TrimSpace(value)
		if len(value) > 0 && (value[0] == '"' || value[0] == '\'') {
			quote = unclosedQuote(value[1:], value[0])
		}
	}
	return keys
}

func unclosedQuote(line string, quote byte) byte {
	for i := 0; i < len(line); i++ {
		if line[i] == '\\' {
			i++
		} else if line[i] == quote {
			return 0
		}
	}
	return quote
}
