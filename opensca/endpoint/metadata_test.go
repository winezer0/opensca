package endpoint

import (
	"context"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/scago/inventory"
)

func TestGraphCopiesPreserveOccurrenceMetadata(t *testing.T) {
	for name, copyGraph := range map[string]func(*model.DepGraph) *model.DepGraph{
		"facts": Facts,
		"scope": func(root *model.DepGraph) *model.DepGraph { return Project(root, false) },
		"audit": func(root *model.DepGraph) *model.DepGraph { return Expand(context.Background(), root, nil)[0] },
	} {
		t.Run(name, func(t *testing.T) {
			root := &model.DepGraph{Name: "server", Version: "1", Project: true, SourcePath: "server/pom.xml", Context: map[string]string{"framework": "net8.0"}, Decisions: []inventory.Decision{{Kind: inventory.DecisionMediation, Original: "1", Effective: "2"}}}
			child := &model.DepGraph{Name: "common", Version: "1", Project: true, ProjectDependency: true, SourcePath: "common/pom.xml"}
			root.AppendChild(child)
			root.Declarations = []model.DependencyDeclaration{{Target: child, Version: "[1,2)", Exclusions: []string{"fixture:excluded"}}}
			got := copyGraph(root)
			if got.SourcePath != root.SourcePath || got.Context["framework"] != "net8.0" || len(got.Decisions) != 1 || !got.Children[0].ProjectDependency || got.Children[0].SourcePath != child.SourcePath {
				t.Fatalf("graph transformation lost occurrence metadata: %+v / %+v", got, got.Children)
			}
			if len(got.Declarations) != 1 || got.Declarations[0].Target != got.Children[0] || got.Declarations[0].Target == child {
				t.Fatalf("native declarations were lost or still reference the parser graph: %+v", got.Declarations)
			}
			got.Context["framework"] = "changed"
			got.Declarations[0].Exclusions[0] = "changed"
			if root.Context["framework"] != "net8.0" || root.Declarations[0].Exclusions[0] != "fixture:excluded" {
				t.Fatal("graph transformation mutated parser-owned metadata")
			}
		})
	}
}
