package groovy

import (
	"regexp"
	"strings"
)

type gradleVariables map[string][]gradleToken

var gradleInterpolation = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_.]*)\}|\$([A-Za-z_][A-Za-z0-9_.]*)`)

const gradleExpressionLimit = 64
const gradleValueLimit = 1 << 20

// Only literal expressions and references are evaluated; no host properties,
// environment, function calls or build scripts execute here.
func (v gradleVariables) value(tokens []gradleToken) (string, bool) {
	return v.evaluate(compactGradle(tokens), map[string]bool{})
}

func (v gradleVariables) evaluate(tokens []gradleToken, active map[string]bool) (string, bool) {
	if len(tokens) != 1 {
		return "", false
	}
	t := tokens[0]
	if len(t.text) > gradleValueLimit {
		return "", false
	}
	if t.quote == 0 {
		return v.reference(t.text, active)
	}
	if t.quote == '\'' {
		return t.text, !strings.ContainsRune(t.text, 0)
	}
	valid := true
	size := len(t.text)
	result := gradleInterpolation.ReplaceAllStringFunc(t.text, func(s string) string {
		key := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(s, "$"), "{"), "}")
		value, ok := v.reference(key, active)
		if !ok || size+len(value)-len(s) > gradleValueLimit {
			valid = false
			return s
		}
		size += len(value) - len(s)
		return value
	})
	return result, valid && len(result) <= gradleValueLimit && !strings.ContainsAny(result, "$\x00")
}

func (v gradleVariables) reference(key string, active map[string]bool) (string, bool) {
	key = strings.TrimPrefix(key, gradleProject+".")
	key = strings.TrimPrefix(key, gradleExt+".")
	if strings.Contains(key, ".") {
		return "", false
	}
	if active[key] || len(active) >= gradleExpressionLimit {
		return "", false
	}
	expression, ok := v[key]
	if !ok {
		return "", false
	}
	active[key] = true
	defer delete(active, key)
	return v.evaluate(expression, active)
}

func (v gradleVariables) assignment(tokens []gradleToken) bool {
	tokens = compactGradle(tokens)
	if len(tokens) > 0 && (tokens[0].text == gradleVal || tokens[0].text == gradleVar || tokens[0].text == gradleDef) {
		tokens = tokens[1:]
		if len(tokens) > 0 {
			v[tokens[0].text] = nil
		}
	}
	if len(tokens) < 3 || tokens[0].quote != 0 || tokens[1].text != "=" {
		return false
	}
	key := strings.TrimPrefix(tokens[0].text, gradleExt+".")
	value, known := v.value(tokens[2:])
	if !known {
		v[key] = nil
		return true
	}
	// Gradle literal assignments capture the current value, not a future lookup.
	v[key] = []gradleToken{{text: value, quote: '\''}}
	return true
}
