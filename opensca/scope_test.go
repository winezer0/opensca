package opensca

import (
	"errors"
	"reflect"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/model"
)

func TestForScopeProjectsDiagnosticsAndPreservesEvidence(t *testing.T) {
	shared := &model.DepGraph{Name: "shared", Issues: []string{"shared"}}
	prod := &model.DepGraph{Name: "same", Issues: []string{"production"}, Children: []*model.DepGraph{shared}}
	dev := &model.DepGraph{Name: "same", Develop: true, Issues: []string{"dev-only", "task collision"}, Children: []*model.DepGraph{shared}}
	shared.Children = []*model.DepGraph{prod}
	root := &model.DepGraph{Project: true, Issues: []string{"project"}, Children: []*model.DepGraph{dev, prod}}
	failure := errors.New("execution failed")
	r := TaskResult{Deps: []*model.DepGraph{root}, TaskDiagnostics: []string{"task collision"}, Diagnostics: []string{"dev-only", "task collision", "production", "shared", "project"}, Error: failure}
	for _, test := range []struct {
		name        string
		exclude     bool
		diagnostics []string
		children    int
	}{
		{"all", false, []string{"dev-only", "production", "project", "shared", "task collision"}, 2},
		{"production", true, []string{"production", "project", "shared", "task collision"}, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := r.ForScope(DependencyScope{ExcludeDev: test.exclude})
			if !reflect.DeepEqual(got.Diagnostics, test.diagnostics) || !errors.Is(got.Error, failure) {
				t.Fatalf("result=%+v", got)
			}
			if len(got.Deps[0].Children) != test.children || len(root.Children) != 2 {
				t.Fatal("incorrect projection or original mutated")
			}
			got.Deps[0].Issues[0] = "changed"
			if root.Issues[0] != "project" {
				t.Fatal("issues alias original")
			}
		})
	}
}
