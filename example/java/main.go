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
	"github.com/winezer0/opensca/v3/opensca/sca/java"
	"github.com/winezer0/opensca/v3/opensca/settings"
)

const invalidMavenPOMError = "invalid Maven POM for %s:%s:%s"

func configureOrigin(ctx context.Context) context.Context {

	// register maven component repository origin
	return java.RegisterMavenOrigin(ctx, func(ctx context.Context, groupId, artifactId, version string) *java.Pom {
		var pom *java.Pom
		ok := java.DownloadPomFromRepo(ctx, java.PomDependency{GroupId: groupId, ArtifactId: artifactId, Version: version}, func(r io.Reader) error {
			pom = java.ReadPom(ctx, r)
			if pom == nil {
				return fmt.Errorf(invalidMavenPOMError, groupId, artifactId, version)
			}
			return nil
		})
		if !ok || ctx.Err() != nil {
			return nil
		}
		return pom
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

	projectDir := "../../test/java/9"

	// find pom files
	var poms []*java.Pom
	filepath.WalkDir(projectDir, func(path string, d fs.DirEntry, err error) error {
		if !strings.HasSuffix(path, "pom.xml") {
			return nil
		}
		pomfile := model.NewFile(path, strings.TrimPrefix(path, projectDir))
		pomfile.OpenReader(func(reader io.Reader) {
			pom := java.ReadPom(ctx, reader)
			pom.File = pomfile
			poms = append(poms, pom)
		})
		return nil
	})

	// pure static parse pom
	java.ParsePoms(ctx, poms, nil, func(pom *java.Pom, root *model.DepGraph) {

		logs.Infof("file %s dep track:", pom.File.Relpath())
		root.ForEachNode(func(p, n *model.DepGraph) bool {
			logs.Info(n.Expand.(*java.Pom).PomDependency.ImportPathStack())
			return true
		})

		root.Build(false, model.Lan_Java)
		logs.Infof("file %s dep tree:\n%s", pom.File.Relpath(), root.Tree(false, false))

	})
}
