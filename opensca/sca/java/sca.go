package java

import (
	"context"
	"github.com/winezer0/scago/versionaudit/mavenversion"
	"io"
	"strings"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/opensca/v3/opensca/sca/filter"
)

type Sca struct {
	NotUseMvn    bool
	NotUseStatic bool
}

func (sca Sca) Language() model.Language {
	return model.Lan_Java
}

func (sca Sca) Filter(relpath string) bool {
	return filter.JavaPom(relpath)
}

func (sca Sca) Sca(ctx context.Context, parent *model.File, files []*model.File, call model.ResCallback) {
	cfg := ConfigFrom(ctx)
	if mavenversion.ScenarioFrom(ctx) == nil && (cfg.JDK != "" || cfg.JDKPolicy != "") {
		sca.targetScenarios(ctx, parent, files, call)
		return
	}
	sca.scan(ctx, parent, files, call)
}

func (sca Sca) scan(ctx context.Context, parent *model.File, files []*model.File, call model.ResCallback) {
	if state := settingsState(ctx); state != nil {
		for _, diagnostic := range state.diagnostics {
			model.AddDiagnostic(ctx, diagnostic)
		}
	}

	// jar包中的pom仅读取pom自身信息 不获取子依赖
	if strings.Contains(parent.Relpath(), ".jar") {
		for _, file := range files {
			if !filter.JavaPom(file.Relpath()) {
				continue
			}
			file.OpenReader(func(reader io.Reader) {
				p := ReadPom(ctx, reader)
				if p == nil {
					model.AddDiagnostic(ctx, "invalid archived POM: "+file.Relpath())
					return
				}
				p.Update(&p.PomDependency)
				if !p.Check() {
					return
				}
				call(file, &model.DepGraph{
					Vendor:   p.GroupId,
					Name:     p.ArtifactId,
					Version:  p.Version,
					Language: model.Lan_Java,
					Path:     file.Relpath(),
				})
			})
		}
		return
	}

	// 记录pom文件
	poms := []*Pom{}
	for _, file := range files {
		if filter.JavaPom(file.Relpath()) {
			file.OpenReader(func(reader io.Reader) {
				pom := ReadPomAt(ctx, reader, file.Abspath())
				if pom == nil {
					model.AddDiagnostic(ctx, "invalid POM: "+file.Relpath())
					return
				}
				pom.File = file
				poms = append(poms, pom)
			})
		}
	}

	poms = selectedReactorPoms(ctx, poms)

	// 记录不需要静态解析的pom
	var exclusionPom []*Pom

	// 优先尝试调用mvn
	if !sca.NotUseMvn {
		for _, pom := range poms {
			dep := MvnTree(ctx, pom)
			if dep != nil {
				call(pom.File, dep)
				exclusionPom = append(exclusionPom, pom)
			}
		}
	}

	// 静态解析
	if !sca.NotUseStatic {
		ParsePoms(ctx, poms, exclusionPom, func(pom *Pom, root *model.DepGraph) {
			call(pom.File, root)
		})
	}
}

var defaultMavenRepo = []common.RepoConfig{
	{ID: mavenCentralID, Url: "https://maven.aliyun.com/repository/public"},
	{ID: mavenCentralID, Url: "https://repo.maven.apache.org/maven2"},
}

func mavenRepositories(ctx context.Context) []common.RepoConfig {
	if repos := common.Execution(ctx).Repo.Maven; len(repos) > 0 {
		return repos
	}
	return DefaultRepositories()
}

// DefaultRepositories returns a copy of the built-in metadata repository order.
func DefaultRepositories() []common.RepoConfig {
	return append([]common.RepoConfig(nil), defaultMavenRepo...)
}
