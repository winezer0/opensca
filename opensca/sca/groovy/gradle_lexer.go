package groovy

import (
	"fmt"
	"strconv"
	"strings"
)

// Gradle positions are one-based source lines. No column/range is exported.
type gradleToken struct {
	text  string
	line  int
	quote byte
}

const (
	gradlePlugins              = "plugins"
	gradleExt                  = "ext"
	gradleApply                = "apply"
	gradleGroup                = "group"
	gradleName                 = "name"
	gradleModule               = "module"
	gradleVersion              = "version"
	gradleClassifier           = "classifier"
	gradleVersionRef           = "ref"
	gradleLibraries            = "libs"
	gradleCatalogContainer     = "versionCatalogs"
	gradleCatalogExtension     = "defaultLibrariesExtensionName"
	gradleBuild                = "build.gradle"
	gradleKotlinBuild          = "build.gradle.kts"
	gradleVal                  = "val"
	gradleVar                  = "var"
	gradleDef                  = "def"
	gradleProject              = "project"
	gradleSystemPropertyPrefix = "systemProp."
	gradleLatestPrefix         = "latest."
	gradleDependencies         = "dependencies"
	gradleProperties           = "gradle.properties"
	gradleCatalog              = "libs.versions.toml"
	gradleSettings             = "settings.gradle"
	gradleKotlinSettings       = "settings.gradle.kts"
	gradleIssue                = "Gradle static %s:%d: %s"
	gradleSyntaxIssue          = "unsupported or malformed syntax"
	gradleExpressionIssue      = "unresolved or unsupported dependency expression"
	gradleContextIssue         = "unsupported dependency context"
	gradleConfigIssue          = "unsupported dependency configuration: "
	gradleCatalogIssue         = "unresolved or unsupported version catalog alias: "
	gradleMetadataIssue        = "Maven metadata expansion is approximate; Gradle variants and conflict resolution are not evaluated"
	gradleReadIssue            = "cannot read static input"
	gradleVersionIssue         = "missing, dynamic or unsupported dependency version"
	gradleModifierIssue        = "dependency modifiers are not evaluated"
	gradlePluginIssue          = "plugin dependencies are not evaluated"
	gradleExternalIssue        = "applied scripts are not evaluated"
)

func lexGradle(source, filename string) ([]gradleToken, error) {
	var tokens []gradleToken
	line := 1
	for i := 0; i < len(source); {
		c := source[i]
		if c == '\n' || c == ';' {
			tokens = append(tokens, gradleToken{text: "\n", line: line})
			if c == '\n' {
				line++
			}
			i++
			continue
		}
		if c <= ' ' {
			i++
			continue
		}
		if strings.HasPrefix(source[i:], "//") {
			for i < len(source) && source[i] != '\n' {
				i++
			}
			continue
		}
		if strings.HasPrefix(source[i:], "/*") {
			end := gradleCommentEnd(source, i)
			if end < 0 {
				return tokens, fmt.Errorf(gradleSyntaxIssue)
			}
			line += strings.Count(source[i:end], "\n")
			i = end
			continue
		}
		if c == '\'' || c == '"' {
			token, next, err := gradleString(source, i, line, strings.HasSuffix(filename, ".kts"))
			if err != nil {
				return tokens, err
			}
			tokens = append(tokens, token)
			line += strings.Count(source[i:next], "\n")
			i = next
			continue
		}
		start := i
		if isGradleName(c) {
			for i < len(source) && (isGradleName(source[i]) || source[i] == '.') {
				i++
			}
		} else {
			i++
		}
		tokens = append(tokens, gradleToken{text: source[start:i], line: line})
	}
	return tokens, nil
}

func isGradleName(c byte) bool {
	return c == '_' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9'
}

func gradleCommentEnd(source string, start int) int {
	depth := 1
	for i := start + 2; i+1 < len(source); i++ {
		switch source[i : i+2] {
		case "/*":
			depth++
			i++
		case "*/":
			depth--
			i++
			if depth == 0 {
				return i + 1
			}
		}
	}
	return -1
}

func gradleString(source string, start, line int, kotlin bool) (gradleToken, int, error) {
	quote := source[start]
	width := 1
	if strings.HasPrefix(source[start:], strings.Repeat(string(quote), 3)) {
		width = 3
		if kotlin {
			delimiter := strings.Repeat(string(quote), 3)
			end := strings.Index(source[start+3:], delimiter)
			if end < 0 {
				return gradleToken{}, start, fmt.Errorf(gradleSyntaxIssue)
			}
			// Kotlin raw strings are scanned as one literal. Dollar-based
			// expressions still pass through the bounded evaluator before use.
			return gradleToken{text: source[start+3 : start+3+end], quote: quote, line: line}, start + end + 6, nil
		}
	}
	closing := strings.Repeat(string(quote), width)
	var value strings.Builder
	for i := start + width; i < len(source); i++ {
		if strings.HasPrefix(source[i:], closing) {
			return gradleToken{text: value.String(), quote: quote, line: line}, i + width, nil
		}
		if source[i] == '\\' && i+1 < len(source) {
			escaped, next, err := gradleEscape(source, i+1)
			if err != nil {
				return gradleToken{}, start, err
			}
			value.WriteString(escaped)
			i = next - 1
		} else {
			value.WriteByte(source[i])
		}
	}
	return gradleToken{}, start, fmt.Errorf(gradleSyntaxIssue)
}

func gradleEscape(source string, index int) (string, int, error) {
	next := index + 1
	switch source[index] {
	case '\\', '\'', '"':
		return source[index:next], next, nil
	case 'n':
		return "\n", next, nil
	case 'r':
		return "\r", next, nil
	case 't':
		return "\t", next, nil
	case 'b':
		return "\b", next, nil
	case 'f':
		return "\f", next, nil
	case 'u':
		if index+4 >= len(source) {
			return "", index, fmt.Errorf(gradleSyntaxIssue)
		}
		decoded, err := strconv.ParseUint(source[index+1:index+5], 16, 16)
		if err != nil {
			return "", index, fmt.Errorf(gradleSyntaxIssue)
		}
		if decoded == '$' || decoded >= 0xd800 && decoded <= 0xdfff {
			return "\x00", index + 5, nil
		}
		return string(rune(decoded)), index + 5, nil
	default:
		// Escaped dollars and unsupported escapes stay opaque; finish the string
		// without turning them into interpolation or hiding later declarations.
		return "\x00", next, nil
	}
}

func gradleClose(tokens []gradleToken, start int) int {
	if start >= len(tokens) {
		return -1
	}
	pairs := map[string]string{"(": ")", "{": "}", "[": "]"}
	end, ok := pairs[tokens[start].text]
	if !ok || tokens[start].quote != 0 {
		return -1
	}
	stack := []string{end}
	for i := start + 1; i < len(tokens); i++ {
		if tokens[i].quote != 0 {
			continue
		}
		t := tokens[i].text
		if t == stack[len(stack)-1] {
			stack = stack[:len(stack)-1]
			if len(stack) == 0 {
				return i
			}
			continue
		}
		if t == ")" || t == "}" || t == "]" {
			return -1
		}
		if close, ok := pairs[t]; ok {
			stack = append(stack, close)
			if len(stack) > gradleExpressionLimit {
				return -1
			}
		}
	}
	return -1
}

func compactGradle(tokens []gradleToken) []gradleToken {
	var out []gradleToken
	for _, t := range tokens {
		if t.text != "\n" || t.quote != 0 {
			out = append(out, t)
		}
	}
	return out
}

func gradleStatementEnd(tokens []gradleToken, start int) int {
	for i := start; i < len(tokens); i++ {
		if tokens[i].quote != 0 {
			continue
		}
		if tokens[i].text == "\n" {
			next := i + 1
			for next < len(tokens) && tokens[next].text == "\n" {
				next++
			}
			if i > start && tokens[i-1].text == "," || next < len(tokens) && tokens[next].text == "{" {
				continue
			}
			return i
		}
		if tokens[i].text == "}" {
			return i
		}
		if tokens[i].text == "(" || tokens[i].text == "[" || tokens[i].text == "{" {
			end := gradleClose(tokens, i)
			if end < 0 {
				return len(tokens)
			}
			i = end
		}
	}
	return len(tokens)
}
