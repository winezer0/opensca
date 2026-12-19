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
)

const invalidMavenPOMError = "invalid Maven POM for %s:%s:%s"

func init() {

	// register default maven repository
	java.RegisterMavenRepo(
		common.RepoConfig{Url: "https://maven.aliyun.com/repository/public"},
		common.RepoConfig{Url: "https://repo1.maven.org/maven2"},
		// custom maven repostiory like nexus
		common.RepoConfig{Url: "", Username: "", Password: ""},
	)

	// register maven component repository origin
	java.RegisterMavenOrigin(func(groupId, artifactId, version string) *java.Pom {
		var pom *java.Pom
		java.DownloadPomFromRepo(context.Background(), java.PomDependency{GroupId: groupId, ArtifactId: artifactId, Version: version}, func(r io.Reader) error {
			pom = java.ReadPom(r)
			if pom == nil {
				return fmt.Errorf(invalidMavenPOMError, groupId, artifactId, version)
			}
			return nil
		})
		return pom
	})
}

func main() {

	projectDir := "../../test/java/9"

	// find pom files
	var poms []*java.Pom
	filepath.WalkDir(projectDir, func(path string, d fs.DirEntry, err error) error {
		if !strings.HasSuffix(path, "pom.xml") {
			return nil
		}
		pomfile := model.NewFile(path, strings.TrimPrefix(path, projectDir))
		pomfile.OpenReader(func(reader io.Reader) {
			pom := java.ReadPom(reader)
			pom.File = pomfile
			poms = append(poms, pom)
		})
		return nil
	})

	// pure static parse pom
	java.ParsePoms(context.TODO(), poms, nil, func(pom *java.Pom, root *model.DepGraph) {

		logs.Infof("file %s dep track:", pom.File.Relpath())
		root.ForEachNode(func(p, n *model.DepGraph) bool {
			logs.Info(n.Expand.(*java.Pom).PomDependency.ImportPathStack())
			return true
		})

		root.Build(false, model.Lan_Java)
		logs.Infof("file %s dep tree:\n%s", pom.File.Relpath(), root.Tree(false, false))

	})
}
