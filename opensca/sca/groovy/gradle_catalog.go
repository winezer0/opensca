package groovy

import (
	"path"
	"strings"

	"github.com/BurntSushi/toml"
)

type gradleInputs map[string]string

// ancestors stops at the closest supplied settings file. Supplemental inputs
// come only from the scan snapshot, never the server's home or filesystem.
func (in gradleInputs) ancestors(filename string) []string {
	var dirs []string
	for dir := path.Dir(filename); ; dir = path.Dir(dir) {
		dirs = append(dirs, dir)
		_, groovy := in[path.Join(dir, gradleSettings)]
		_, kotlin := in[path.Join(dir, gradleKotlinSettings)]
		if groovy || kotlin || dir == "." || dir == "/" {
			break
		}
	}
	return dirs
}

func (in gradleInputs) configure(s *gradleStatic) {
	dirs := in.ancestors(s.path)
	for i := len(dirs) - 1; i >= 0; i-- {
		name := path.Join(dirs[i], gradleProperties)
		if data, ok := in[name]; ok {
			s.properties(name, data)
		}
	}
	root := dirs[len(dirs)-1]
	if _, groovy := in[path.Join(root, gradleSettings)]; !groovy {
		if _, kotlin := in[path.Join(root, gradleKotlinSettings)]; !kotlin {
			root = in.standaloneRoot(dirs)
		}
	}
	if in.customCatalog(root) {
		return
	}
	name := path.Join(root, "gradle", gradleCatalog)
	if data, ok := in[name]; ok {
		var valid bool
		s.catalog, valid = readGradleCatalog(data)
		if !valid {
			s.issue(1, gradleCatalogIssue+name)
		}
	}
}

func (in gradleInputs) standaloneRoot(dirs []string) string {
	for i := len(dirs) - 1; i >= 0; i-- {
		_, groovy := in[path.Join(dirs[i], gradleBuild)]
		_, kotlin := in[path.Join(dirs[i], gradleKotlinBuild)]
		if groovy || kotlin {
			return dirs[i]
		}
	}
	return dirs[0]
}

func (in gradleInputs) customCatalog(root string) bool {
	for _, file := range []string{gradleSettings, gradleKotlinSettings} {
		tokens, err := lexGradle(in[path.Join(root, file)])
		if err != nil {
			return true
		}
		for _, t := range tokens {
			if t.quote != 0 {
				continue
			}
			for _, name := range strings.Split(t.text, ".") {
				if name == gradleCatalogContainer || name == gradleCatalogExtension {
					return true
				}
			}
		}
	}
	return false
}

func (s *gradleStatic) properties(filename, source string) {
	for i, line := range strings.Split(source, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "!") {
			continue
		}
		index := strings.IndexAny(line, "=:")
		if index < 0 || strings.ContainsAny(line, "\\") {
			s.issues = append(s.issues, staticGradleIssue(filename, i+1, gradleSyntaxIssue))
			continue
		}
		key, value := strings.TrimSpace(line[:index]), strings.TrimSpace(line[index+1:])
		if strings.HasPrefix(key, gradleSystemPropertyPrefix) {
			continue
		}
		s.variables[key] = []gradleToken{{text: value, quote: '\''}}
	}
}

func readGradleCatalog(source string) (map[string]gradleDeclaration, bool) {
	var catalog struct {
		Versions  map[string]any `toml:"versions"`
		Libraries map[string]any `toml:"libraries"`
	}
	if _, err := toml.Decode(source, &catalog); err != nil {
		return nil, false
	}
	out := map[string]gradleDeclaration{}
	seen := map[string]bool{}
	for alias, value := range catalog.Libraries {
		key := strings.NewReplacer("-", ".", "_", ".").Replace(alias)
		if seen[key] {
			delete(out, key)
			continue
		}
		seen[key] = true
		d, ok := gradleCatalogLibrary(value, catalog.Versions)
		if ok {
			out[key] = d
		}
	}
	return out, true
}

func gradleCatalogLibrary(value any, versions map[string]any) (gradleDeclaration, bool) {
	if text, ok := value.(string); ok {
		if len(strings.Split(text, ":")) != 3 || strings.Contains(text, "@") {
			return gradleDeclaration{}, false
		}
		d, reason := parseGradleCoordinate(text)
		return d, reason == ""
	}
	table, ok := value.(map[string]any)
	if !ok {
		return gradleDeclaration{}, false
	}
	for key := range table {
		if key != gradleModule && key != gradleGroup && key != gradleName && key != gradleVersion {
			return gradleDeclaration{}, false
		}
	}
	text := func(key string) string { value, _ := table[key].(string); return value }
	d := gradleDeclaration{group: text(gradleGroup), name: text(gradleName)}
	if module := text(gradleModule); module != "" {
		parts := strings.Split(module, ":")
		if len(parts) != 2 || d.group != "" || d.name != "" {
			return d, false
		}
		d.group, d.name = parts[0], parts[1]
	}
	d.version, _ = table[gradleVersion].(string)
	if ref, ok := table[gradleVersion].(map[string]any); ok {
		name, _ := ref[gradleVersionRef].(string)
		if len(ref) != 1 || name == "" {
			return d, false
		}
		d.version, _ = versions[name].(string)
	}
	d, reason := validateGradleDeclaration(d)
	return d, reason == ""
}
