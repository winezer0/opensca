package java

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/model"
)

func TestReactorSeparatesSourceAndConsumedProjectRoles(t *testing.T) {
	cfg := javaConfig(t)
	cfg.Java.LocalRepository = t.TempDir()
	ctx := javaContext(t, cfg)
	dir := t.TempDir()
	const commonXML = `<project><groupId>fixture</groupId><artifactId>common</artifactId><version>1</version></project>`
	const serverXML = `<project><groupId>fixture</groupId><artifactId>server</artifactId><version>1</version><dependencies><dependency><groupId>fixture</groupId><artifactId>common</artifactId><version>1</version></dependency></dependencies></project>`
	commonPath, serverPath := filepath.Join(dir, "common", "pom.xml"), filepath.Join(dir, "server", "pom.xml")
	writePom(t, commonPath, commonXML)
	writePom(t, serverPath, serverXML)
	poms := []*Pom{ReadPomAt(ctx, strings.NewReader(commonXML), commonPath), ReadPomAt(ctx, strings.NewReader(serverXML), serverPath)}
	graphs := make(chan *model.DepGraph, len(poms))
	ParsePoms(ctx, poms, nil, func(_ *Pom, root *model.DepGraph) { graphs <- root })
	close(graphs)
	count := 0
	for root := range graphs {
		count++
		if !root.Project || root.ProjectDependency {
			t.Fatalf("source module lost its role: %+v", root)
		}
		if root.Name == "server" && (len(root.Children) != 1 || !root.Children[0].Project || !root.Children[0].ProjectDependency) {
			t.Fatalf("consumed module lost membership or occurrence role: %+v", root.Children)
		}
	}
	if count != 2 {
		t.Fatalf("source roots=%d, want 2", count)
	}
}
