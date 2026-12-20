package format

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"testing"

	"github.com/winezer0/opensca/v3/cmd/detail"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/opensca/v3/opensca/sca/sbom"
)

func TestVersionlessVariantsRetainIdentityAndEdges(t *testing.T) {
	root := component("root")
	root.Project = true
	for _, classifier := range []string{"linux", "osx"} {
		root.Children = append(root.Children, &detail.DepDetailGraph{Dep: detail.Dep{
			Vendor: "g", Name: "native", Language: "Java", PackageType: "test-jar", Classifier: classifier,
		}})
	}
	bom := CycloneDXBOM(root)
	if len(*bom.Components) != 2 {
		t.Fatalf("variant count = %d", len(*bom.Components))
	}
	want := map[string]bool{
		"pkg:maven/g/native?classifier=linux&type=test-jar": true,
		"pkg:maven/g/native?classifier=osx&type=test-jar":   true,
	}
	for _, c := range *bom.Components {
		if !want[c.PackageURL] || c.BOMRef != c.PackageURL || c.Version != "" {
			t.Fatalf("variant identity lost: %+v", c)
		}
		delete(want, c.PackageURL)
	}
	for _, edge := range *bom.Dependencies {
		if edge.Ref == ComponentRef(root) {
			if edge.Dependencies == nil || len(*edge.Dependencies) != 2 {
				t.Fatalf("variant edges lost: %+v", edge)
			}
			return
		}
	}
	t.Fatal("root dependency edges missing")
}

func TestSPDXQualifiedVersionlessRoundTrip(t *testing.T) {
	root := component("root")
	root.Project = true
	for _, classifier := range []string{"linux", "osx"} {
		root.Children = append(root.Children, &detail.DepDetailGraph{Dep: detail.Dep{Vendor: "g", Name: "native", Language: "Java", PackageType: "test-jar", Classifier: classifier, DeclaredVersion: "[2]", VersionSource: model.VersionSourceUnresolved}})
	}
	// Explicit and derived representations of one identity must share a package.
	root.Children = append(root.Children, &detail.DepDetailGraph{Dep: detail.Dep{PackageURL: root.Children[0].Purl(), Name: "native", Language: "Java"}})
	doc := spdxDoc(Report{DepDetailGraph: root})
	if len(doc.Packages) != 3 || len(doc.Relationships) != 2 {
		t.Fatalf("identity deduplication failed: packages=%d edges=%d", len(doc.Packages), len(doc.Relationships))
	}
	jsonData, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	xmlData, err := xml.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var text bytes.Buffer
	if err := doc.WriteSpdx(&text); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name  string
		data  []byte
		parse func(*model.File) *model.DepGraph
	}{
		{"json", jsonData, sbom.ParseSpdxJson}, {"xml", xmlData, sbom.ParseSpdxXml}, {"text", text.Bytes(), sbom.ParseSpdx},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "bom")
			if err := os.WriteFile(path, test.data, 0600); err != nil {
				t.Fatal(err)
			}
			graph := test.parse(model.NewFile(path, path))
			if graph == nil {
				t.Fatal("SPDX import failed")
			}
			variants, edges := map[string]bool{}, 0
			graph.ForEachNode(func(_ *model.DepGraph, node *model.DepGraph) bool {
				if node.Classifier != "" {
					if node.DeclaredVersion != "[2]" || node.VersionSource != model.VersionSourceUnresolved {
						t.Fatalf("version evidence lost: %+v", node)
					}
					if node.Version != "" || node.PackageType != "test-jar" || node.PackageURL != "pkg:maven/g/native?classifier="+node.Classifier+"&type=test-jar" {
						t.Fatalf("qualified identity lost: %+v", node)
					}
					variants[node.Classifier] = true
				}
				if node.PackageURL == root.Purl() {
					edges = len(node.Children)
				}
				return true
			})
			if !variants["linux"] || !variants["osx"] || edges != 2 {
				t.Fatalf("variants=%v root edges=%d", variants, edges)
			}
		})
	}
}
