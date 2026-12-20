package java

import (
	"context"
	"path/filepath"
	"strings"
)

// selectedReactorPoms keeps independent projects and modules reachable from an
// active declaration. Inactive profile modules cannot become standalone roots.
func selectedReactorPoms(ctx context.Context, poms []*Pom) []*Pom {
	byPath := map[string]*Pom{}
	properties := newReactorProperties(ctx, poms)
	declared := map[*Pom]bool{}
	active := map[*Pom][]*Pom{}
	for _, pom := range poms {
		if path := pom.File.Abspath(); path != "" {
			byPath[filepath.Clean(path)] = pom
		}
	}
	for _, pom := range poms {
		if pom.File.Abspath() == "" {
			continue
		}
		for _, module := range pom.Modules {
			if child := reactorModule(byPath, pom, properties.module(pom, nil, module)); child != nil {
				declared[child] = true
				active[pom] = append(active[pom], child)
			}
		}
		for _, profile := range pom.Profiles {
			for _, module := range profile.Modules {
				if child := reactorModule(byPath, pom, properties.module(pom, &profile, module)); child != nil {
					declared[child] = true
				}
			}
		}
	}
	seen := map[*Pom]bool{}
	var visit func(*Pom)
	visit = func(pom *Pom) {
		if seen[pom] {
			return
		}
		seen[pom] = true
		for _, child := range active[pom] {
			visit(child)
		}
	}
	for _, pom := range poms {
		if !declared[pom] {
			visit(pom)
		}
	}
	// A cyclic, rootless reactor provides no reliable exclusion evidence.
	if len(seen) == 0 {
		return poms
	}
	var selected []*Pom
	for _, pom := range poms {
		if seen[pom] {
			selected = append(selected, pom)
		}
	}
	return selected
}

func reactorModule(byPath map[string]*Pom, owner *Pom, module string) *Pom {
	if module == "" || strings.Contains(module, "${") {
		return nil
	}
	path := filepath.Clean(module)
	if !filepath.IsAbs(path) {
		path = filepath.Join(filepath.Dir(owner.File.Abspath()), path)
	}
	if child := byPath[path]; child != nil {
		return child
	}
	return byPath[filepath.Join(path, "pom.xml")]
}
