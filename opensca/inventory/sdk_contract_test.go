package inventory

import (
	"testing"

	"github.com/winezer0/opensca/v4/opensca/model"
	"github.com/winezer0/scago/inventory"
)

func TestIndependentRootsKeepSharedDAGAndConditions(t *testing.T) {
	root := &model.DepGraph{Name: "app", Project: true, Path: "pom.xml", SourcePath: "pom.xml"}
	root.UnpropagatedDeclarations = []inventory.Declaration{{SubjectPURL: "pkg:maven/g/optional@1", Version: "1", Disposition: inventory.DeclarationNotPropagated, Reason: inventory.ReasonExternalOptional}}
	a := &model.DepGraph{Name: "a", Version: "1", PackageURL: "pkg:maven/g/a@1", Direct: true, DirectKnown: true}
	b := &model.DepGraph{Name: "b", Version: "1", PackageURL: "pkg:maven/g/b@1", Direct: true, DirectKnown: true}
	leaf := &model.DepGraph{Name: "leaf", Version: "2", PackageURL: "pkg:maven/g/leaf@2", DirectKnown: true,
		Path: "metadata/leaf.pom", Context: map[string]string{"target_framework": "net8.0"}}
	root.AppendChild(a)
	root.AppendChild(b)
	a.AppendChild(leaf)
	b.AppendChild(leaf)
	leaf.AppendChild(a)
	a.Declarations = []model.DependencyDeclaration{{Target: leaf, Version: "[1,3)", Conditions: []string{"os.name == Linux"}}}
	document, err := FromGraphs([]*model.DepGraph{root, root}, inventory.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if len(document.Graphs) != 2 || len(document.Nodes) != 8 || len(document.Relations) != 10 {
		t.Fatalf("independent DAGs collapsed: graphs=%d nodes=%d relations=%d", len(document.Graphs), len(document.Nodes), len(document.Relations))
	}
	leafNodes, conditional := 0, 0
	for _, node := range document.Nodes {
		if node.Context["target_framework"] == "net8.0" {
			leafNodes++
			if node.Context[inventory.ContextModule] != "pom.xml" || node.Directness != inventory.DirectnessTransitive || node.Evidence[len(node.Evidence)-1].Location.Path != "metadata/leaf.pom" {
				t.Fatalf("source location confused with graph boundary: %+v", node)
			}
		}
	}
	for _, component := range document.Components {
		for _, declaration := range component.Declarations {
			if len(declaration.Conditions) > 0 {
				conditional++
			}
		}
	}
	if leafNodes != 2 || conditional != 2 {
		t.Fatalf("lost context/conditions: leaves=%d conditions=%d", leafNodes, conditional)
	}
	if len(document.Declarations) != 2 || document.Declarations[0].NodeID == "" || document.Declarations[0].NodeID == document.Declarations[1].NodeID {
		t.Fatal("standalone observations collapsed across independent roots")
	}
	bound := inventory.WithOrigin(document, inventory.Origin{Kind: inventory.OriginAnalyzer, AnalyzerID: "opensca", RunID: "sdk-run"})
	data, err := inventory.Marshal(bound)
	if err != nil {
		t.Fatal(err)
	}
	read, err := inventory.Unmarshal(data)
	if err != nil || len(read.Graphs) != 2 || len(read.Relations) != 10 {
		t.Fatalf("graph readback: %+v %v", read, err)
	}
	if _, err := FromGraphs([]*model.DepGraph{root, root}, inventory.Limits{Nodes: 7}); err == nil {
		t.Fatal("occurrence limit counted shared pointers only once across roots")
	}
}

func TestExplicitTransitiveAndUnknownFlatNodesStayDistinct(t *testing.T) {
	for _, known := range []bool{false, true} {
		t.Run(map[bool]string{false: "unknown", true: "transitive"}[known], func(t *testing.T) {
			node := &model.DepGraph{Name: "library", PackageURL: "pkg:maven/g/library@1", Version: "1", DirectKnown: known}
			doc, err := FromGraphs([]*model.DepGraph{node}, inventory.Limits{})
			if err != nil {
				t.Fatal(err)
			}
			want := inventory.DirectnessUnknown
			if known {
				want = inventory.DirectnessTransitive
			}
			if doc.Nodes[0].Directness != want {
				t.Fatalf("directness=%s", doc.Nodes[0].Directness)
			}
			result, err := inventory.NewResult(doc, inventory.Execution{})
			if err != nil {
				t.Fatal(err)
			}
			view, err := result.ForScope(inventory.Scope{DirectOnly: true})
			if err != nil || (len(view.Document.Components) == 1) == known {
				t.Fatalf("unknown classification discarded or transitive included: %+v %v", view, err)
			}
		})
	}
}
