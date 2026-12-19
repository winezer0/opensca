package format

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/winezer0/opensca/v3/cmd/detail"
	"github.com/winezer0/opensca/v3/opensca/model"
)

func TestCycloneDXNativeModuleForest(t *testing.T) {
	first, second, lib := component("first"), component("second"), component("lib")
	first.Project, second.Project = true, true
	first.Children = []*detail.DepDetailGraph{second, lib}
	second.Children = []*detail.DepDetailGraph{lib}
	lib.DirectKnown, lib.Direct = true, true
	lib.DeclaredVersion, lib.VersionSource = "[1,2)", "resolved"
	root := &detail.DepDetailGraph{Children: []*detail.DepDetailGraph{first, second}}
	bom := CycloneDXBOM(root)
	if bom.Metadata != nil && bom.Metadata.Component != nil {
		t.Fatal("anonymous container exported as a project")
	}
	if len(*bom.Components) != 3 {
		t.Fatalf("components=%d, want two modules and one shared library", len(*bom.Components))
	}
	projects, edges := 0, 0
	for _, c := range *bom.Components {
		if c.PackageURL == "" {
			t.Fatalf("identity lost: %+v", c)
		}
		for _, p := range *c.Properties {
			if p.Name == model.CycloneDXProjectProperty && p.Value == "true" {
				projects++
			}
		}
	}
	for _, d := range *bom.Dependencies {
		edges += len(*d.Dependencies)
	}
	if projects != 2 || edges != 3 {
		t.Fatalf("projects=%d edges=%d", projects, edges)
	}
	data, err := json.Marshal(bom)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "tanspec:") || strings.Contains(string(data), "scanned-project") {
		t.Fatalf("platform protocol or invented project leaked: %s", data)
	}
}

func TestCycloneDXNamedLibraryRootIsNotProject(t *testing.T) {
	bom := CycloneDXBOM(component("standalone-library"))
	if bom.Metadata != nil || len(*bom.Components) != 1 {
		t.Fatal("library root must stay in the inventory without a fabricated project")
	}
}

func TestCycloneDXModuleRoleSurvivesEarlierLibraryOccurrence(t *testing.T) {
	root, dependency, module := component("root"), component("module"), component("module")
	root.Project, module.Project = true, true
	root.Children = []*detail.DepDetailGraph{dependency, module}
	bom := CycloneDXBOM(root)
	if len(*bom.Components) != 1 {
		t.Fatal("coordinate duplicated")
	}
	component := (*bom.Components)[0]
	for _, property := range *component.Properties {
		if property.Name == model.CycloneDXProjectProperty && property.Value == "true" && string(component.Type) == "application" {
			return
		}
	}
	t.Fatal("later module fact lost during deduplication")
}
