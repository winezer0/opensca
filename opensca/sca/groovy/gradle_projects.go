package groovy

import (
	"path"
	"strings"
)

const (
	gradleInclude              = "include"
	gradleProjectDir           = "projectDir"
	gradleFile                 = "file"
	gradleProjectMappingIssue  = "unresolved or unsupported project mapping: "
	gradleProjectCycleIssue    = "cyclic or excessively deep project dependency: "
	gradleProjectVariantsIssue = "project dependency uses a static runtime declaration union; variants and publication metadata are not evaluated"
)

type gradleProjectLayout struct {
	root        string
	directories map[string]string
	issues      []string
}

func (in gradleInputs) projectLayout(filename string) gradleProjectLayout {
	dirs := in.ancestors(filename)
	root := dirs[len(dirs)-1]
	layout := gradleProjectLayout{root: root, directories: map[string]string{":": root}}
	for _, name := range []string{gradleSettings, gradleKotlinSettings} {
		source, exists := in[path.Join(root, name)]
		if !exists {
			continue
		}
		layout.read(path.Join(root, name), source)
	}
	return layout
}

func (l *gradleProjectLayout) read(filename, source string) {
	tokens, err := lexGradle(source, filename)
	if err != nil {
		l.issues = append(l.issues, staticGradleIssue(filename, 1, gradleSyntaxIssue))
	}
	// Includes are collected first; literal directory remapping may precede them.
	for i := 0; i < len(tokens); {
		end := gradleStatementEnd(tokens, i)
		statement := compactGradle(tokens[i:end])
		if len(statement) > 0 && statement[0].quote == 0 && statement[0].text == gradleInclude {
			if !l.include(statement[1:]) {
				l.issues = append(l.issues, staticGradleIssue(filename, statement[0].line, gradleProjectMappingIssue+gradleInclude))
			}
		}
		i = end + 1
	}
	for i := 0; i < len(tokens); {
		end := gradleStatementEnd(tokens, i)
		statement := compactGradle(tokens[i:end])
		if len(statement) > 0 && statement[0].quote == 0 && statement[0].text == gradleProject {
			if !l.remap(statement) {
				// Remove a recognizable target rather than silently using its default path.
				if len(statement) > 2 && statement[2].quote != 0 {
					delete(l.directories, statement[2].text)
				}
				l.issues = append(l.issues, staticGradleIssue(filename, statement[0].line, gradleProjectMappingIssue+gradleProjectDir))
			}
		}
		i = end + 1
	}
}

func (l *gradleProjectLayout) include(tokens []gradleToken) bool {
	if len(tokens) > 1 && tokens[0].text == "(" && gradleClose(tokens, 0) == len(tokens)-1 {
		tokens = tokens[1 : len(tokens)-1]
	}
	if len(tokens) == 0 || len(tokens)%2 == 0 {
		return false
	}
	var names []string
	for i, t := range tokens {
		if i%2 == 1 {
			if t.text != "," {
				return false
			}
			continue
		}
		name := t.text
		if t.quote == 0 || strings.Contains(name, "$") {
			return false
		}
		if !strings.HasPrefix(name, ":") {
			name = ":" + name
		}
		if !validGradleProject(name) {
			return false
		}
		names = append(names, name)
	}
	for _, name := range names {
		parts := strings.Split(strings.TrimPrefix(name, ":"), ":")
		for i := range parts {
			project := ":" + strings.Join(parts[:i+1], ":")
			if _, exists := l.directories[project]; !exists {
				l.directories[project] = path.Join(l.root, path.Join(parts[:i+1]...))
			}
		}
	}
	return true
}

func (l *gradleProjectLayout) remap(tokens []gradleToken) bool {
	if len(tokens) != 11 || tokens[1].text != "(" || tokens[2].quote == 0 || tokens[3].text != ")" || tokens[4].text != "." || tokens[5].text != gradleProjectDir || tokens[6].text != "=" || tokens[7].text != gradleFile || tokens[8].text != "(" || tokens[9].quote == 0 || tokens[10].text != ")" {
		return false
	}
	name, relative := tokens[2].text, tokens[9].text
	if _, exists := l.directories[name]; !exists {
		return false
	}
	if strings.ContainsAny(relative, "$\\:\x00") || path.IsAbs(relative) {
		return false
	}
	directory := path.Clean(path.Join(l.root, relative))
	inside := l.root == "." && directory != ".." && !strings.HasPrefix(directory, "../") || directory == l.root || strings.HasPrefix(directory, l.root+"/")
	if !inside {
		return false
	}
	l.directories[name] = directory
	return true
}

func (in gradleInputs) projectScript(directory string) (string, bool) {
	groovy, kotlin := path.Join(directory, gradleBuild), path.Join(directory, gradleKotlinBuild)
	_, g := in[groovy]
	_, k := in[kotlin]
	if g && k {
		return "", false
	}
	if k {
		return kotlin, true
	}
	if g {
		return groovy, true
	}
	return "", true // Included empty source projects are valid.
}
