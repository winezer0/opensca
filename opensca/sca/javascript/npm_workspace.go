package javascript

import (
	"encoding/json"
	"path"
	"strings"
)

// npmProjectRoot rejects overrides in workspace manifests. Independent nested
// projects are still roots; installed package manifests are never emitted here.
func npmProjectRoot(dir string, manifests map[string]*PackageJson) bool {
	for ancestor, js := range manifests {
		if ancestor == dir || len(js.Workspaces) == 0 {
			continue
		}
		prefix := ancestor + "/"
		if ancestor == "." {
			prefix = ""
		}
		if !strings.HasPrefix(dir, prefix) {
			continue
		}
		var patterns []string
		if err := json.Unmarshal(js.Workspaces, &patterns); err != nil {
			var obj struct {
				Packages []string `json:"packages"`
			}
			if err := json.Unmarshal(js.Workspaces, &obj); err != nil {
				continue
			}
			patterns = obj.Packages
		}
		for _, pattern := range patterns {
			if matched, err := path.Match(pattern, strings.TrimPrefix(dir, prefix)); err == nil && matched {
				return false
			}
		}
	}
	return true
}
