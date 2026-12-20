package java

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/winezer0/opensca/v3/opensca/logs"
	"github.com/winezer0/opensca/v3/opensca/model"
)

const missingMavenMetadata = "missing Maven metadata: %s"
const missingMavenPOM = "not found pom %s"
const unresolvedMavenModel = "unresolved Maven model: %s (%s)"

// pomResolver owns source selection for a scan. Each resolved POM receives the
// repository path of its consumer, independent of which source supplied its XML.
// Repository credentials remain task-owned and are never copied into a POM.
type pomResolver struct {
	ctx         context.Context
	filesByGAV  map[string]*model.File
	filesByPath map[string]*model.File
}

func (r pomResolver) resolve(dep PomDependency, repositories ...[]Repository) *Pom {
	if strings.ContainsAny(dep.Version, "[](),") {
		// A matching relative parent precedes repository range selection.
		if p := relativeParent(r.ctx, dep); p != nil {
			return r.withRepositories(p, repositories...)
		}
		catalog := mavenVersionCatalog{ctx: r.ctx, entries: map[string]mavenCatalogResult{}}
		request := mavenRequirement{declaration: dep.Version, dependency: dep, repositories: mergeMavenRepositoryPath(repositories...)}
		version, err := selectMavenVersion([]string{dep.Version}, []mavenRequirement{request}, &catalog)
		if err != nil {
			model.AddDiagnostic(r.ctx, fmt.Sprintf(unresolvedMavenModel, dep.GAV(), err))
			return nil
		}
		dep.Version = version
	}
	p := r.load(dep, repositories...)
	if p == nil {
		logs.From(r.ctx).Warnf(missingMavenPOM, dep.Index3())
		model.AddDiagnostic(r.ctx, fmt.Sprintf(missingMavenMetadata, dep.GAV()))
		return nil
	}
	return r.withRepositories(p, repositories...)
}

func (r pomResolver) withRepositories(p *Pom, repositories ...[]Repository) *Pom {
	// Keep path context out of raw cache files and custom-origin objects. The
	// project-side repository path precedes repositories declared further down it.
	resolved := *p
	groups := append(append([][]Repository(nil), repositories...), p.Repositories)
	resolved.Repositories = mergeMavenRepositoryPath(groups...)
	return &resolved
}

func (r pomResolver) load(dep PomDependency, repositories ...[]Repository) *Pom {
	f, ok := r.filesByGAV[dep.GAV()]
	if !ok && dep.RelativePath != "" && dep.Define != nil && dep.Define.File.Relpath() != "" {
		path := filepath.Join(filepath.Dir(dep.Define.File.Relpath()), dep.RelativePath)
		f = r.filesByPath[path]
	}
	var p *Pom
	if f != nil {
		f.OpenReader(func(reader io.Reader) {
			p = ReadPomAt(r.ctx, reader, f.Abspath())
			if p != nil {
				p.File = f
			}
		})
	}
	if p != nil && matchesParent(p, dep) {
		return p
	}
	if p = relativeParent(r.ctx, dep); p != nil {
		return p
	}
	path := mergeMavenRepositoryPath(repositories...)
	repos := repositoryConfigs(dep.Version, path)
	ctx := context.WithValue(r.ctx, mavenRepositoryPathKey{}, path)
	return mavenOrigin(ctx, dep.GroupId, dep.ArtifactId, dep.Version, repos...)
}
