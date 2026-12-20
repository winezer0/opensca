package java

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/winezer0/opensca/v3/opensca/model"
)

const unresolvedModulePath = "unresolved Maven module path; independently discovered POMs retained: "

// Reactor properties are computed lazily only for interpolated module paths.
// Parent properties are inherited; aggregator properties and BOM properties are
// not inheritance. Raw source models remain available for graph construction.
type reactorProperties struct {
	ctx      context.Context
	resolver pomResolver
	models   map[string]*Pom
}

func newReactorProperties(ctx context.Context, poms []*Pom) *reactorProperties {
	r := &reactorProperties{ctx: ctx, models: map[string]*Pom{}}
	r.resolver = pomResolver{ctx: ctx, filesByGAV: map[string]*model.File{}, filesByPath: map[string]*model.File{}}
	for _, p := range poms {
		r.resolver.filesByGAV[p.GAV()] = p.File
		r.resolver.filesByPath[p.File.Relpath()] = p.File
	}
	return r
}

func (r *reactorProperties) module(owner, profile *Pom, declaration string) string {
	if !strings.Contains(declaration, "${") {
		return strings.TrimSpace(declaration)
	}
	p := cloneMavenModel(r.effective(owner, map[string]bool{}))
	if profile != nil && !owner.activeProfileIDs[profile.ID] {
		for k, v := range profile.Properties {
			p.Properties[k] = v
		}
	}
	for k, v := range ConfigFrom(r.ctx).Properties {
		p.Properties[k] = &Property{Key: k, Value: v}
	}
	base := filepath.Dir(owner.File.Abspath())
	for _, key := range []string{"basedir", "project.basedir", "pom.basedir"} {
		p.Properties[key] = &Property{Key: key, Value: base}
	}
	path, _ := p.update(strings.TrimSpace(declaration))
	if path == "" || strings.Contains(path, "${") {
		issue := unresolvedModulePath + declaration
		model.AddDiagnostic(r.ctx, issue)
		return ""
	}
	return path
}

func (r *reactorProperties) effective(source *Pom, visiting map[string]bool) *Pom {
	key := source.File.Abspath() + ";" + source.GAV()
	if p := r.models[key]; p != nil {
		return p
	}
	p := cloneMavenModel(source)
	if visiting[key] {
		return p
	}
	visiting[key] = true
	defer delete(visiting, key)
	parent := p.Parent
	p.Update(&parent)
	if parent.ArtifactId != "" {
		if ancestor := r.resolver.resolve(parent, p.Repositories, p.Mirrors); ancestor != nil {
			ancestor = r.effective(ancestor, visiting)
			for k, v := range ancestor.Properties {
				if p.Properties[k] == nil {
					p.Properties[k] = v
				}
			}
		}
	}
	r.models[key] = p
	return p
}
