package groovy

import (
	"fmt"
	"strings"
)

type gradleDeclaration struct {
	group, name, version, classifier, packaging string
	configuration                               string
	line                                        int
	development                                 bool
	project, platform, versionSource            string
}

type gradleStatic struct {
	path           string
	variables      gradleVariables
	catalog        map[string]gradleDeclaration
	bundles        map[string][]gradleDeclaration
	configurations gradleConfigurationGraph
	declarations   []gradleDeclaration
	issues         []string
}

var gradleConfigurations = map[string]bool{
	"api": false, "implementation": false, "compile": false, gradleCompileOnly: false,
	"runtime": false, "runtimeOnly": false, gradleAnnotationProcessor: false,
	"testImplementation": true, "testCompile": true, "testCompileOnly": true,
	"testRuntime": true, "testRuntimeOnly": true, "testAnnotationProcessor": true,
	"androidTestImplementation": true, "testFixturesApi": true, "testFixturesImplementation": true,
}

const (
	gradleCompileOnly         = "compileOnly"
	gradleAnnotationProcessor = "annotationProcessor"
)

func (s *gradleStatic) issue(line int, reason string) {
	s.issues = append(s.issues, fmt.Sprintf(gradleIssue, s.path, line, reason))
}

func (s *gradleStatic) parse(source string) {
	tokens, err := lexGradle(source, s.path)
	if err != nil {
		s.issue(1, gradleSyntaxIssue)
	}
	s.prepareConfigurations(tokens)
	s.scan(tokens, false)
}

func (s *gradleStatic) scan(tokens []gradleToken, ext bool) {
	for i := 0; i < len(tokens); {
		if tokens[i].text == "\n" {
			i++
			continue
		}
		end := gradleStatementEnd(tokens, i)
		s.statement(tokens[i:end], ext)
		if end == i {
			s.issue(tokens[i].line, gradleSyntaxIssue)
		}
		i = end + 1
	}
}

func (s *gradleStatic) statement(tokens []gradleToken, ext bool) {
	if len(tokens) == 0 {
		return
	}
	if tokens[0].text == gradleConfigurationContainer || strings.HasPrefix(tokens[0].text, gradleConfigurationContainer+".") {
		return
	}
	if len(tokens) > 3 && (tokens[0].text == gradleVal || tokens[0].text == gradleVar || tokens[0].text == gradleDef) && strings.HasPrefix(tokens[3].text, gradleConfigurationContainer+".") {
		return
	}
	if tokens[0].quote == 0 && s.variables.assignment(tokens) {
		return
	}
	name := tokens[0].text
	start := 1
	for start < len(tokens) && tokens[start].text == "\n" {
		start++
	}
	if start < len(tokens) && tokens[0].quote == 0 && tokens[start].text == "{" {
		end := gradleClose(tokens, start)
		if end < 0 || end != len(tokens)-1 {
			s.issue(tokens[0].line, gradleSyntaxIssue)
			return
		}
		s.block(name, tokens[start+1:end], tokens[0].line, ext)
		return
	}
	if name == gradleApply || name == gradleApply+".from" {
		s.issue(tokens[0].line, gradleExternalIssue)
	}
	if containsGradleDependencyBlock(tokens) {
		s.issue(tokens[0].line, gradleContextIssue)
	}
}

func (s *gradleStatic) block(name string, tokens []gradleToken, line int, ext bool) {
	switch {
	case name == gradleDependencies && !ext:
		s.dependencies(tokens)
	case name == gradleExt && !ext:
		s.scan(tokens, true)
	case name == gradlePlugins:
		s.issue(line, gradlePluginIssue)
	default:
		if containsGradleDependencyBlock(tokens) {
			s.issue(line, gradleContextIssue)
		}
	}
}

func containsGradleDependencyBlock(tokens []gradleToken) bool {
	for _, t := range tokens {
		if t.quote == 0 && t.text == gradleDependencies {
			return true
		}
	}
	return false
}

func (s *gradleStatic) dependencies(tokens []gradleToken) {
	for i := 0; i < len(tokens); {
		if tokens[i].text == "\n" {
			i++
			continue
		}
		end := gradleStatementEnd(tokens, i)
		s.dependency(compactGradle(tokens[i:end]))
		i = end + 1
	}
}

func (s *gradleStatic) dependency(tokens []gradleToken) {
	if len(tokens) == 0 {
		return
	}
	first := tokens[0]
	_, supported := s.configurations.parents[first.text]
	_, shadowed := s.variables[first.text]
	if first.text == gradleAdd && first.quote == 0 {
		s.addDependency(tokens)
		return
	}
	if !supported || shadowed && first.quote == 0 {
		s.issue(first.line, gradleConfigIssue+first.text)
		return
	}
	args := tokens[1:]
	if len(args) > 0 && args[0].text == "(" {
		end := gradleClose(args, 0)
		if end < 0 {
			s.issue(first.line, gradleSyntaxIssue)
			return
		}
		if end != len(args)-1 {
			s.issue(first.line, gradleModifierIssue)
		}
		args = args[1:end]
	} else if index := gradleModifierStart(args); index >= 0 {
		s.issue(first.line, gradleModifierIssue)
		args = args[:index]
	}
	declarations, reason := s.coordinates(args)
	if reason != "" {
		s.issue(first.line, reason)
		return
	}
	development := s.classifyConfiguration(first.text, first.line)
	for _, d := range declarations {
		d.configuration, d.line, d.development = first.text, first.line, development
		s.declarations = append(s.declarations, d)
	}
}

func gradleModifierStart(tokens []gradleToken) int {
	for i, t := range tokens {
		if t.quote == 0 && t.text == "{" {
			return i
		}
	}
	return -1
}

func (s *gradleStatic) coordinate(tokens []gradleToken) (gradleDeclaration, string) {
	tokens = compactGradle(tokens)
	if len(tokens) == 1 && tokens[0].quote == 0 && strings.HasPrefix(tokens[0].text, gradleLibraries+".") {
		if _, shadowed := s.variables[gradleLibraries]; shadowed {
			return gradleDeclaration{}, gradleExpressionIssue
		}
		alias := strings.TrimPrefix(tokens[0].text, gradleLibraries+".")
		d, ok := s.catalog[alias]
		if !ok {
			return d, gradleCatalogIssue + alias
		}
		return validateGradleDeclaration(d)
	}
	if len(tokens) == 1 {
		coordinate, ok := s.variables.value(tokens)
		if !ok {
			return gradleDeclaration{}, gradleExpressionIssue
		}
		return parseGradleCoordinate(coordinate)
	}
	if len(tokens) >= 2 && tokens[0].text == "[" && tokens[len(tokens)-1].text == "]" {
		tokens = tokens[1 : len(tokens)-1]
	}
	values, ok := s.namedCoordinates(tokens)
	if !ok {
		return gradleDeclaration{}, gradleExpressionIssue
	}
	d := gradleDeclaration{group: values[gradleGroup], name: values[gradleName], version: values[gradleVersion], classifier: values[gradleClassifier], packaging: values[gradleExt]}
	if d.name == "" {
		d.name = values[gradleModule]
	}
	return validateGradleDeclaration(d)
}

func (s *gradleStatic) namedCoordinates(tokens []gradleToken) (map[string]string, bool) {
	values := map[string]string{}
	for len(tokens) > 0 {
		if len(tokens) < 3 || tokens[0].quote != 0 || (tokens[1].text != ":" && tokens[1].text != "=") {
			return nil, false
		}
		key := tokens[0].text
		if key != gradleGroup && key != gradleName && key != gradleModule && key != gradleVersion && key != gradleClassifier && key != gradleExt {
			return nil, false
		}
		end := 2
		for end < len(tokens) && (tokens[end].text != "," || tokens[end].quote != 0) {
			end++
		}
		value, ok := s.variables.value(tokens[2:end])
		if _, duplicate := values[key]; !ok || duplicate {
			return nil, false
		}
		values[key] = value
		if end == len(tokens) {
			break
		}
		tokens = tokens[end+1:]
	}
	if values[gradleName] != "" && values[gradleModule] != "" {
		return nil, false
	}
	return values, true
}

func parseGradleCoordinate(value string) (gradleDeclaration, string) {
	coordinate, packaging, _ := strings.Cut(value, "@")
	parts := strings.Split(coordinate, ":")
	if len(parts) < 2 || len(parts) > 4 {
		return gradleDeclaration{}, gradleExpressionIssue
	}
	d := gradleDeclaration{group: parts[0], name: parts[1], packaging: packaging}
	if len(parts) > 2 {
		d.version = parts[2]
	}
	if len(parts) > 3 {
		d.classifier = parts[3]
	}
	return validateGradleDeclaration(d)
}

func validateGradleDeclaration(d gradleDeclaration) (gradleDeclaration, string) {
	if strings.IndexFunc(d.group+d.name+d.version+d.classifier+d.packaging, func(r rune) bool { return r <= ' ' || r == 127 }) >= 0 {
		return d, gradleExpressionIssue
	}
	if d.group == "" || d.name == "" || strings.ContainsAny(d.group+d.name+d.classifier+d.packaging, " \t\r\n:$@/\\\x00") {
		return d, gradleExpressionIssue
	}
	if strings.ContainsAny(d.version, " \t\r\n$+*[](),:@/\\\x00") || strings.HasPrefix(d.version, gradleLatestPrefix) {
		return d, gradleVersionIssue
	}
	return d, ""
}
