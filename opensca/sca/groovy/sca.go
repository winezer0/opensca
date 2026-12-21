package groovy

import (
	"context"
	"path/filepath"

	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/opensca/v3/opensca/sca/filter"
)

type Sca struct{}

func (sca Sca) Language() model.Language {
	return model.Lan_Java
}

func (sca Sca) Filter(relpath string) bool {
	name := filepath.Base(relpath)
	return filter.GroovyGradle(relpath) || filter.GroovyFile(relpath) || name == gradleProperties || name == gradleCatalog
}

func (sca Sca) Sca(ctx context.Context, parent *model.File, files []*model.File, call model.ResCallback) {

	var roots []*model.DepGraph
	for _, f := range files {
		if !filter.GroovyGradle(f.Relpath()) {
			continue
		}
		roots = GradleTree(ctx, parent)
		if len(roots) == 0 {
			roots = ParseGradle(ctx, files)
		}
		break
	}
	if len(roots) > 0 {
		call(parent, roots...)
	}

	for _, f := range files {
		if filter.GroovyFile(f.Relpath()) {
			call(f, ParseGroovy(f))
		}
	}
}
