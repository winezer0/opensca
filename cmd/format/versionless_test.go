package format

import (
	"testing"

	"github.com/winezer0/opensca/v3/cmd/detail"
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
