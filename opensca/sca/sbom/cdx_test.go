package sbom

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/model"
)

func TestCycloneDXImportRetainsVersionlessQualifiedEdges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bom.cdx.json")
	data := `{"bomFormat":"CycloneDX","specVersion":"1.4","version":1,"components":[{"type":"library","name":"native","purl":"pkg:maven/g/native?classifier=linux&type=test-jar","bom-ref":"linux"},{"type":"library","name":"native","purl":"pkg:maven/g/native?classifier=osx&type=test-jar","bom-ref":"osx"}],"dependencies":[{"ref":"linux","dependsOn":["osx"]}]}`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	root := ParseCdxJson(model.NewFile(path, path))
	if root == nil || len(root.Children) != 1 {
		t.Fatalf("missing root: %+v", root)
	}
	linux := root.Children[0]
	if linux.PackageURL != "pkg:maven/g/native?classifier=linux&type=test-jar" || linux.PackageType != "test-jar" || linux.Classifier != "linux" || linux.Version != "" || len(linux.Children) != 1 {
		t.Fatalf("linux identity or edge lost: %+v", linux)
	}
	if osx := linux.Children[0]; osx.PackageURL != "pkg:maven/g/native?classifier=osx&type=test-jar" || osx.Version != "" {
		t.Fatalf("osx identity lost: %+v", osx)
	}
}

func TestCycloneDXImportPreservesCyclesAndUnknown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bom.cdx.json")
	data := `{"bomFormat":"CycloneDX","specVersion":"1.4","version":1,"components":[{"type":"library","name":"a","version":"1","purl":"pkg:maven/g/a@1","bom-ref":"a"},{"type":"library","name":"b","version":"1","bom-ref":"b"}],"dependencies":[{"ref":"a","dependsOn":["b"]},{"ref":"b","dependsOn":["a"]}]}`
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
	r := ParseCdxJson(model.NewFile(path, path))
	if r == nil {
		t.Fatal("missing cyclic graph")
	}
	count := 0
	r.ForEachNode(func(_, n *model.DepGraph) bool {
		if n.Name != "" {
			count++
		}
		if n.Name == "b" && (n.Language != model.Lan_None || n.PackageURL != "") {
			t.Fatal("guessed unknown ecosystem")
		}
		return true
	})
	if count != 2 {
		t.Fatal("lost components", count)
	}
	if err := os.WriteFile(path, []byte(`{"bomFormat":"Other","components":[{"name":"x"}]}`), 0644); err != nil {
		t.Fatal(err)
	}
	if ParseCdxJson(model.NewFile(path, path)) != nil {
		t.Fatal("accepted unrelated document")
	}
}
