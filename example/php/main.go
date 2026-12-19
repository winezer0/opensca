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
	"github.com/winezer0/opensca/v3/opensca/sca/php"
	"github.com/winezer0/opensca/v3/opensca/settings"
)

const invalidComposerMetadataError = "invalid Composer metadata for %s"

func configureOrigin(ctx context.Context) context.Context {

	// register composer repository origin
	return php.RegisterComposerOrigin(ctx, func(ctx context.Context, name, version string) *php.ComposerPackage {
		var composer *php.ComposerPackage
		common.DownloadUrlFromRepos(ctx, common.Client(ctx), fmt.Sprintf("%s.json", name), func(_ common.RepoConfig, r io.Reader) error {
			composer = php.ReadComposerRepoJson(r, name, version)
			if composer == nil {
				return fmt.Errorf(invalidComposerMetadataError, name)
			}
			return nil
		},
			common.RepoConfig{Url: "http://repo.packagist.org/p2"},
		)
		return composer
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

	projectDir := "../../test/php/2"

	sca := php.Sca{}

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
