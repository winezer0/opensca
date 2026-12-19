package java

import (
	"context"
	"fmt"
	"io"
	"path/filepath"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/logs"
	"github.com/winezer0/opensca/v3/opensca/model"
)

const missingMavenMetadata = "missing Maven metadata: %s"
const missingMavenPOM = "not found pom %s"

// pomResolver owns source selection for a scan. Each resolved POM receives the
// repository path of its consumer, independent of which source supplied its XML.
// Repository credentials remain task-owned and are never copied into a POM.
type pomResolver struct {
	ctx         context.Context
	filesByGAV  map[string]*model.File
	filesByPath map[string]*model.File
}

func (r pomResolver) resolve(dep PomDependency, repositories ...[]string) *Pom {
	p := r.load(dep, repositories...)
	if p == nil {
		logs.Warnf(missingMavenPOM, dep.Index3())
		model.AddDiagnostic(r.ctx, fmt.Sprintf(missingMavenMetadata, dep.GAV()))
		return nil
	}
	// Keep path context out of raw cache files and custom-origin objects. The
	// project-side repository path precedes repositories declared further down it.
	resolved := *p
	groups := append(append([][]string(nil), repositories...), p.Repositories)
	resolved.Repositories = mergeMavenRepositoryPath(groups...)
	return &resolved
}

func (r pomResolver) load(dep PomDependency, repositories ...[]string) *Pom {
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
	var repos []common.RepoConfig
	for _, address := range mergeMavenRepositoryPath(repositories...) {
		repos = append(repos, common.RepoConfig{Url: address})
	}
	return mavenOrigin(r.ctx, dep.GroupId, dep.ArtifactId, dep.Version, repos...)
}

func mergeMavenRepositoryPath(groups ...[]string) []string {
	var repositories []string
	seen := make(map[string]bool)
	for _, group := range groups {
		for _, address := range group {
			if address != "" && !seen[address] {
				seen[address] = true
				repositories = append(repositories, address)
			}
		}
	}
	return repositories
}
