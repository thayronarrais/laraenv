package sitedoctor

import (
	"errors"
	"strings"
)

// WordPressDebugLog inspects literal top-level constants, never PHP execution.
// Ambiguous control flow or dynamic values require an explicit folder choice.
func WordPressDebugLog(data []byte) (string, error) {
	unknown := errors.New("wordpress_logging_unknown")
	if len(data) > configFileLimit {
		return "", unknown
	}
	tokens, ok := phpConfigTokens(string(data))
	if !ok {
		return "", unknown
	}
	values := map[string]phpConfigToken{}
	braces, parentheses := 0, 0
	for i, token := range tokens {
		if token.literal {
			continue
		}
		switch strings.ToLower(token.text) {
		case "include", "include_once", "require", "require_once":
			if len(values) != 2 {
				return "", unknown
			}
		}
		switch token.text {
		case "{":
			braces++
		case "}":
			braces--
		case "(":
			parentheses++
		case ")":
			parentheses--
		}
		if braces < 0 || parentheses < 0 {
			return "", unknown
		}
		if !strings.EqualFold(token.text, "define") || i+2 >= len(tokens) || tokens[i+1].text != "(" || !tokens[i+2].literal {
			continue
		}
		key := tokens[i+2].text
		if key == "WP_CONTENT_DIR" {
			return "", unknown
		}
		if key != "WP_DEBUG" && key != "WP_DEBUG_LOG" {
			continue
		}
		opening := i == 3 && tokens[0].text == "<" && tokens[1].text == "?" && strings.EqualFold(tokens[2].text, "php")
		statement := i > 0 && tokens[i-1].text == ";"
		if braces != 0 || parentheses != 0 || (!opening && !statement) {
			return "", unknown
		}
		if _, duplicate := values[key]; duplicate {
			return "", unknown
		}
		if i+6 >= len(tokens) || tokens[i+3].text != "," || tokens[i+5].text != ")" || tokens[i+6].text != ";" {
			return "", unknown
		}
		v := tokens[i+4]
		if v.dynamic || (!v.literal && v.text != "0" && v.text != "1" && !strings.EqualFold(v.text, "true") && !strings.EqualFold(v.text, "false")) {
			return "", unknown
		}
		values[key] = v
	}
	debug, hasDebug := values["WP_DEBUG"]
	log, hasLog := values["WP_DEBUG_LOG"]
	truth := func(v phpConfigToken) bool {
		return v.text != "" && v.text != "0" && (v.literal || !strings.EqualFold(v.text, "false"))
	}
	if !hasDebug || !hasLog || !truth(debug) || !truth(log) {
		return "", errors.New("wordpress_logging_disabled")
	}
	if strings.EqualFold(log.text, "true") || log.text == "1" {
		return "wp-content/debug.log", nil
	}
	if log.literal {
		return log.text, nil
	}
	return "", unknown
}
