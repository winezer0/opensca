package javascript

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
)

func readPackageLock(reader io.Reader) (*PackageLock, []string, error) {
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, nil, err
	}
	var lock PackageLock
	if err := json.Unmarshal(data, &lock); err != nil {
		return nil, nil, fmt.Errorf("invalid JSON: %w", err)
	}
	if lock.LockfileVersion < 1 || lock.LockfileVersion > 3 {
		return nil, nil, fmt.Errorf("unsupported lockfileVersion %d (supported: 1, 2, 3)", lock.LockfileVersion)
	}
	if lock.LockfileVersion == 1 {
		var top map[string]json.RawMessage
		_ = json.Unmarshal(data, &top)
		if strings.TrimSpace(string(top["dependencies"])) == "null" {
			return nil, nil, fmt.Errorf("dependencies must be an object, not null")
		}
		if lock.Dependencies == nil && lock.Name == "" && lock.Version == "" {
			return nil, nil, fmt.Errorf("missing dependencies or project metadata")
		}
		var validate func(map[string]*PackageLockDep) error
		validate = func(deps map[string]*PackageLockDep) error {
			for name, dep := range deps {
				if dep == nil || dep.Version == "" {
					return fmt.Errorf("invalid dependency %q: missing package or version", name)
				}
				if err := validate(dep.Dependencies); err != nil {
					return err
				}
			}
			return nil
		}
		if err := validate(lock.Dependencies); err != nil {
			return nil, nil, err
		}
		return &lock, nil, nil
	}
	if lock.Packages[""] == nil {
		return nil, nil, fmt.Errorf("missing packages[\"\"] root entry")
	}
	unresolvedPeers := map[string]struct{}{}
	for packagePath, pkg := range lock.Packages {
		if pkg == nil {
			return nil, nil, fmt.Errorf("null package entry %q", packagePath)
		}
		if pkg.Link {
			target := lock.Packages[pkg.Resolved]
			if pkg.Resolved == "" || target == nil || target.Link {
				return nil, nil, fmt.Errorf("invalid link %q -> %q", packagePath, pkg.Resolved)
			}
			continue
		}
		if strings.Contains("/"+packagePath+"/", "/node_modules/") && pkg.Version == "" {
			return nil, nil, fmt.Errorf("missing version for %q", packagePath)
		}
		for _, deps := range []map[string]string{pkg.Dependencies, pkg.DevDependencies} {
			for name := range deps {
				if _, optional := pkg.OptionalDependencies[name]; optional {
					continue
				}
				if _, found := findFromNodeModules(name, packagePath, lock.Packages); found == nil {
					return nil, nil, fmt.Errorf("unresolved dependency %q in %q", name, packagePath)
				}
			}
		}
		for name := range pkg.PeerDependencies {
			if _, optional := pkg.OptionalDependencies[name]; optional || pkg.PeerDependenciesMeta[name].Optional {
				continue
			}
			if _, found := findFromNodeModules(name, packagePath, lock.Packages); found == nil {
				unresolvedPeers[fmt.Sprintf("unresolved peer dependency %q in %q", name, packagePath)] = struct{}{}
			}
		}
	}
	warnings := make([]string, 0, len(unresolvedPeers))
	for warning := range unresolvedPeers {
		warnings = append(warnings, warning)
	}
	sort.Strings(warnings)
	return &lock, warnings, nil
}
