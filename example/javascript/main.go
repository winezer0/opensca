package main

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/logs"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/opensca/v3/opensca/sca/javascript"
	"github.com/winezer0/opensca/v3/opensca/settings"
)

const invalidNpmMetadataError = "invalid npm metadata for %s"

func configureOrigin(ctx context.Context) context.Context {

	// register npm repository origin
	return javascript.RegisterNpmOrigin(ctx, func(ctx context.Context, name, version string) *javascript.PackageJson {
		var pkgjson *javascript.PackageJson
		common.DownloadUrlFromRepos(ctx, common.Client(ctx), name, func(_ common.RepoConfig, r io.Reader) error {
			pkgjson = javascript.ReadNpmJson(r, version)
			if pkgjson == nil {
				return fmt.Errorf(invalidNpmMetadataError, name)
			}
			return nil
		},
			common.RepoConfig{Url: "https://r.cnpmjs.org/"},
		)
		return pkgjson
	})
}

func main() {
	ctx, closeResources, err := settings.Assemble(context.Background(), settings.Config{Optional: common.ExecutionOptions{Dynamic: common.DynamicOff}})
	if err != nil {
		logs.Error(err)
		return
	}
	defer closeResources()
	ctx = configureOrigin(ctx)

	projectDir := "../../test/javascript/5"

	sca := javascript.Sca{}

	var files []*model.File
	filepath.WalkDir(projectDir, func(path string, d fs.DirEntry, err error) error {
		if !sca.Filter(path) {
			return nil
		}
		file := model.NewFile(path, strings.TrimPrefix(path, projectDir))
		files = append(files, file)
		return nil
	})

	sca.Sca(ctx, nil, files, func(file *model.File, root ...*model.DepGraph) {
		for _, dep := range root {
			dep.Build(false, sca.Language())
			logs.Infof("file %s:\n%s", file.Relpath(), dep.Tree(false, false))
		}
	})
}
