package inventory

import (
	"testing"

	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/scago/inventory"
)

func TestConsumedProjectIsNotASourceRoot(t *testing.T) {
	common := &model.DepGraph{Name: "common", PackageURL: "pkg:maven/fixture/common@1", Project: true}
	server := &model.DepGraph{Name: "server", PackageURL: "pkg:maven/fixture/server@1", Project: true}
	consumed := &model.DepGraph{Name: "common", PackageURL: common.PackageURL, Project: true, ProjectDependency: true}
	server.AppendChild(consumed)
	document, err := FromGraphs([]*model.DepGraph{common, server}, inventory.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if len(document.ProjectComponents) != 2 {
		t.Fatalf("consumed artifact became a source root: %+v", document.ProjectComponents)
	}
	for _, node := range document.Nodes {
		if node.OriginalRef == "1/0" && node.Project {
			t.Fatal("consumed occurrence retained the source-project role")
		}
	}
}

func TestFrameworkDirectnessIsIndependentOfGraphOrder(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		indirect := &model.DepGraph{Name: "json", Version: "1", PackageURL: "pkg:nuget/json@1", Context: map[string]string{"target_framework": "net6.0"}}
		direct := &model.DepGraph{Name: "json", Version: "1", PackageURL: indirect.PackageURL, Direct: true, Context: map[string]string{"target_framework": "net8.0"}}
		roots := []*model.DepGraph{indirect, direct}
		if reverse {
			roots = []*model.DepGraph{direct, indirect}
		}
		document, err := FromGraphs(roots, inventory.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		for _, component := range document.Components {
			if component.Direct != (component.Context["target_framework"] == "net8.0") {
				t.Fatalf("reverse=%v mixed framework classification: %+v", reverse, component)
			}
		}
	}
}
