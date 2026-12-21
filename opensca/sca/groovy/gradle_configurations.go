package groovy

import (
	"sort"
	"strings"
)

const (
	gradleConfigurationContainer    = "configurations"
	gradleExtendsFrom               = "extendsFrom"
	gradleCreate                    = "create"
	gradleNamed                     = "named"
	gradleCreating                  = "creating"
	gradleBy                        = "by"
	gradleAdd                       = "add"
	gradleConfigClassificationIssue = "custom configuration has no known runtime/test consumer: "
	gradleConfigCycleIssue          = "cyclic configuration inheritance: "
	gradleConfigureEach             = "configureEach"
	gradleAll                       = "all"
)

// Edges point from a consumer to its parents. This model deliberately does not
// infer plugin-created configuration hierarchies from their names.
type gradleConfigurationGraph struct {
	parents    map[string][]string
	aliases    map[string]string
	incomplete bool
}

func (s *gradleStatic) prepareConfigurations(tokens []gradleToken) {
	s.configurations = gradleConfigurationGraph{parents: map[string][]string{}, aliases: map[string]string{}}
	for name := range gradleConfigurations {
		s.configurations.parents[name] = nil
	}
	for i := 0; i < len(tokens); {
		end := gradleStatementEnd(tokens, i)
		s.configurationStatement(tokens[i:end], "")
		i = end + 1
	}
	var cycles []string
	for name, parents := range s.configurations.parents {
		for _, parent := range parents {
			if s.configurations.inherits(parent, name) {
				cycles = append(cycles, name)
				break
			}
		}
	}
	sort.Strings(cycles)
	for _, name := range cycles {
		s.issue(1, gradleConfigCycleIssue+name)
		s.configurations.incomplete = true
	}
}

func (s *gradleStatic) configurationStatement(tokens []gradleToken, owner string) bool {
	tokens = gradleCompactHeader(tokens)
	if len(tokens) == 0 {
		return false
	}
	first := tokens[0].text
	if first == gradleConfigurationContainer && len(tokens) > 2 && tokens[1].text == "{" {
		end := gradleClose(tokens, 1)
		if end == len(tokens)-1 {
			s.configurationBody(tokens[2:end], "")
			return true
		}
	}
	// Kotlin delegated and explicit creation retain the literal configuration name.
	if (first == gradleVal || first == gradleVar || first == gradleDef) && len(tokens) > 3 {
		name := tokens[1].text
		if tokens[2].text == gradleBy && tokens[3].text == gradleConfigurationContainer+"."+gradleCreating && len(tokens) == 4 {
			s.configurations.parents[name] = nil
			s.configurations.aliases[name] = name
			return true
		}
		if tokens[2].text == "=" && strings.HasPrefix(tokens[3].text, gradleConfigurationContainer+".") {
			if target, ok := s.configurationCall(tokens[3:]); ok {
				s.configurations.aliases[name] = target
				return true
			}
		}
	}
	if strings.HasPrefix(first, gradleConfigurationContainer+".") {
		rest := append([]gradleToken(nil), tokens...)
		rest[0].text = strings.TrimPrefix(first, gradleConfigurationContainer+".")
		return s.configurationStatement(rest, gradleConfigurationContainer)
	}
	if owner == "" {
		return false
	}
	if _, ok := s.configurationCall(tokens); ok {
		return true
	}
	if owner == gradleConfigurationContainer && len(tokens) == 1 && tokens[0].quote == 0 {
		s.ensureConfiguration(first)
		return true
	}
	if len(tokens) > 2 && tokens[1].text == "{" && gradleClose(tokens, 1) == len(tokens)-1 {
		if first == gradleAll || first == gradleConfigureEach {
			s.unsupportedConfiguration(tokens[0])
			return true
		}
		s.ensureConfiguration(first)
		s.configurationBody(tokens[2:len(tokens)-1], first)
		return true
	}
	child := owner
	if strings.HasSuffix(first, "."+gradleExtendsFrom) {
		child = strings.TrimSuffix(first, "."+gradleExtendsFrom)
	} else if first != gradleExtendsFrom {
		s.unsupportedConfiguration(tokens[0])
		return true
	}
	if child == gradleConfigurationContainer || !s.configurationParents(child, tokens[1:]) {
		s.unsupportedConfiguration(tokens[0])
	}
	return true
}

func (s *gradleStatic) unsupportedConfiguration(token gradleToken) {
	s.configurations.incomplete = true
	s.issue(token.line, gradleConfigIssue+token.text)
}

func (s *gradleStatic) configurationBody(tokens []gradleToken, owner string) {
	if owner == "" {
		owner = gradleConfigurationContainer
	}
	for i := 0; i < len(tokens); {
		if tokens[i].text == "\n" {
			i++
			continue
		}
		end := gradleStatementEnd(tokens, i)
		s.configurationStatement(tokens[i:end], owner)
		i = end + 1
	}
}

// Preserve statement separators inside closures while allowing multiline calls.
func gradleCompactHeader(tokens []gradleToken) []gradleToken {
	for i, t := range tokens {
		if t.quote == 0 && t.text == "{" {
			return append(compactGradle(tokens[:i]), tokens[i:]...)
		}
	}
	return compactGradle(tokens)
}

func (s *gradleStatic) configurationCall(tokens []gradleToken) (string, bool) {
	if len(tokens) < 4 {
		return "", false
	}
	name := strings.TrimPrefix(tokens[0].text, gradleConfigurationContainer+".")
	if name != gradleCreate && name != gradleNamed {
		return "", false
	}
	if tokens[1].text != "(" || tokens[2].quote == 0 || tokens[3].text != ")" {
		return "", false
	}
	target := tokens[2].text
	s.ensureConfiguration(target)
	if len(tokens) == 4 {
		return target, true
	}
	if len(tokens) > 5 && tokens[4].text == "{" && gradleClose(tokens, 4) == len(tokens)-1 {
		s.configurationBody(tokens[5:len(tokens)-1], target)
		return target, true
	}
	return "", false
}

func (s *gradleStatic) ensureConfiguration(name string) {
	if _, ok := s.configurations.parents[name]; !ok {
		s.configurations.parents[name] = nil
	}
}

func (s *gradleStatic) configurationParents(child string, tokens []gradleToken) bool {
	if len(tokens) > 1 && tokens[0].text == "(" && gradleClose(tokens, 0) == len(tokens)-1 {
		tokens = tokens[1 : len(tokens)-1]
	}
	var parents []string
	for i, t := range tokens {
		if i%2 == 1 {
			if t.text != "," {
				return false
			}
			continue
		}
		if t.quote != 0 || strings.ContainsAny(t.text, "(){}") {
			return false
		}
		name := strings.TrimPrefix(t.text, gradleConfigurationContainer+".")
		if alias, ok := s.configurations.aliases[name]; ok {
			name = alias
		}
		parents = append(parents, name)
	}
	if len(parents) == 0 || len(tokens)%2 == 0 {
		return false
	}
	s.ensureConfiguration(child)
	for _, p := range parents {
		s.ensureConfiguration(p)
	}
	s.configurations.parents[child] = append(s.configurations.parents[child], parents...)
	return true
}

func (g gradleConfigurationGraph) inherits(child, parent string) bool {
	seen := map[string]bool{}
	queue := []string{child}
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		if name == parent {
			return true
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		queue = append(queue, g.parents[name]...)
	}
	return false
}

func (s *gradleStatic) classifyConfiguration(name string, line int) bool {
	if development, known := gradleConfigurations[name]; known {
		return development
	}
	found, development := false, true
	for consumer, dev := range gradleConfigurations {
		if s.configurations.inherits(consumer, name) {
			found = true
			development = development && dev
		}
	}
	if !found {
		s.issue(line, gradleConfigClassificationIssue+name)
		return false
	}
	return development
}
