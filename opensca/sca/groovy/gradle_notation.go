package groovy

import "strings"

const (
	gradlePlatform         = "platform"
	gradleEnforcedPlatform = "enforcedPlatform"
	gradleBundles          = "bundles"
	gradlePath             = "path"
)

func (s *gradleStatic) addDependency(tokens []gradleToken) {
	args := tokens[1:]
	if len(args) < 5 || args[0].text != "(" || gradleClose(args, 0) != len(args)-1 || args[1].quote == 0 || args[2].text != "," {
		s.issue(tokens[0].line, gradleExpressionIssue)
		return
	}
	first := gradleToken{text: args[1].text, line: tokens[0].line, quote: '\''}
	s.dependency(append([]gradleToken{first}, args[3:len(args)-1]...))
}

func (s *gradleStatic) coordinates(tokens []gradleToken) ([]gradleDeclaration, string) {
	if len(tokens) == 1 && tokens[0].quote == 0 && strings.HasPrefix(tokens[0].text, gradleLibraries+"."+gradleBundles+".") {
		alias := strings.TrimPrefix(tokens[0].text, gradleLibraries+"."+gradleBundles+".")
		if _, shadowed := s.variables[gradleLibraries]; shadowed {
			return nil, gradleExpressionIssue
		}
		values, ok := s.bundles[alias]
		if !ok {
			return nil, gradleCatalogIssue + tokens[0].text
		}
		return append([]gradleDeclaration(nil), values...), ""
	}
	if len(tokens) > 3 && tokens[0].quote == 0 && tokens[1].text == "(" && gradleClose(tokens, 1) == len(tokens)-1 {
		name := tokens[0].text
		args := tokens[2 : len(tokens)-1]
		if name == gradleProject {
			return s.projectCoordinate(args)
		}
		if name == gradlePlatform || name == gradleEnforcedPlatform {
			d, reason := s.coordinate(args)
			if reason != "" {
				return nil, reason
			}
			if d.version == "" {
				return nil, gradleVersionIssue
			}
			d.platform = name
			return []gradleDeclaration{d}, ""
		}
	}
	d, reason := s.coordinate(tokens)
	if reason != "" {
		return nil, reason
	}
	return []gradleDeclaration{d}, ""
}

func (s *gradleStatic) projectCoordinate(args []gradleToken) ([]gradleDeclaration, string) {
	if len(args) == 3 && args[0].text == gradlePath && (args[1].text == "=" || args[1].text == ":") {
		args = args[2:]
	}
	value, ok := s.variables.value(args)
	if !ok || !validGradleProject(value) {
		return nil, gradleExpressionIssue
	}
	return []gradleDeclaration{{project: value}}, ""
}

func validGradleProject(value string) bool {
	if value == ":" {
		return true
	}
	if !strings.HasPrefix(value, ":") {
		return false
	}
	for _, part := range strings.Split(value[1:], ":") {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, "/\\$\x00 \t\r\n") {
			return false
		}
	}
	return true
}
