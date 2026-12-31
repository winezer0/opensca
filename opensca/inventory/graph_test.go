package inventory

import (
	"fmt"
	"github.com/winezer0/opensca/v4/opensca/model"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/sbom"
	"testing"
)

func TestGraphOwnershipIsIndependentOfSourceLocation(t *testing.T) {
	shared := &model.DepGraph{Name: "shared", PackageURL: "pkg:npm/shared@1", Version: "1", Path: "lock/shared@1", SourcePath: "pnpm-lock.yaml/shared@1"}
	var roots []*model.DepGraph
	for _, path := range []string{"first/package.json", "second/package.json"} {
		root := &model.DepGraph{Name: path, Project: true, Path: path}
		root.AppendChild(shared)
		roots = append(roots, root)
	}
	document, err := FromGraphs(roots, inventory.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if len(document.Graphs) != 2 || len(document.Nodes) != 4 || len(document.Relations) != 2 || len(document.Components) != 1 || len(document.Components[0].Declarations) != 2 {
		t.Fatalf("independent root occurrences collapsed: %+v", document)
	}
	for _, evidence := range document.Components[0].Evidence {
		if evidence.Location == nil || evidence.Location.Path != shared.SourcePath {
			t.Fatal("source location was replaced by graph ownership")
		}
	}
	data, err := inventory.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := inventory.Unmarshal(data); err != nil {
		t.Fatal(err)
	}
}

func TestNativeManagementEvidenceStaysBoundToModule(t *testing.T) {
	var roots []*model.DepGraph
	for i, version := range []string{"2", "3"} {
		module := fmt.Sprintf("module-%d/pom.xml", i)
		root := &model.DepGraph{Name: module, Project: true, SourcePath: module, Path: module}
		child := &model.DepGraph{Name: "library", PackageURL: "pkg:maven/fixture/library@" + version, Version: version, Path: module}
		root.AppendChild(child)
		root.Declarations = []model.DependencyDeclaration{{Target: child, Version: "1", Evidence: []inventory.Reference{{Kind: inventory.EvidenceManifest, Location: &inventory.Location{Path: module, LineBase: -1, ColumnBase: -1}}}, DecisionEvidence: []inventory.Reference{{Kind: inventory.EvidenceManifest, Location: &inventory.Location{Path: "manager-" + module, LineBase: -1, ColumnBase: -1}}}}}
		roots = append(roots, root)
	}
	doc, err := FromGraphs(roots, inventory.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	resolutions := inventory.DeclarationResolutions(doc)
	if len(doc.Components) != 2 || len(resolutions) != 2 {
		t.Fatalf("module decisions collapsed: %+v", doc)
	}
	for _, c := range doc.Components {
		for _, declaration := range c.Declarations {
			resolution := resolutions[declaration.ID]
			if resolution.Conflict || resolution.Version != c.Version {
				t.Fatalf("cross-module decision: %+v", resolution)
			}
		}
	}
	if err := inventory.ValidateReferences(doc); err != nil {
		t.Fatal(err)
	}
}

func TestIndependentModulePathsAndLimits(t *testing.T) {
	first := &model.DepGraph{PackageURL: "pkg:maven/fixture/first@1", Name: "first", Project: true, Path: "first/pom.xml"}
	second := &model.DepGraph{PackageURL: "pkg:maven/fixture/second@1", Name: "second", Project: true, Path: "second/pom.xml"}
	left := &model.DepGraph{PackageURL: "pkg:maven/fixture/library@1?classifier=tests", Name: "library", Version: "1", DeclaredVersion: "[1,2)", Develop: true, Direct: true, Path: "first/pom.xml"}
	right := *left
	right.Path = "second/pom.xml"
	first.AppendChild(left)
	second.AppendChild(&right)
	doc, err := FromGraphs([]*model.DepGraph{first, second}, inventory.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Components) != 1 || len(doc.ProjectComponents) != 2 || len(doc.Nodes) != 4 || len(doc.Relations) != 2 {
		t.Fatalf("graph counts: components=%d roots=%d nodes=%d relations=%d", len(doc.Components), len(doc.ProjectComponents), len(doc.Nodes), len(doc.Relations))
	}
	if len(doc.Components[0].Declarations) != 2 || !inventory.DevelopmentOnly(doc.Components[0]) {
		t.Fatalf("declarations=%+v", doc.Components[0].Declarations)
	}
	if err := inventory.ValidateReferences(doc); err != nil {
		t.Fatal(err)
	}
	data, err := inventory.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = inventory.Unmarshal(data); err != nil {
		t.Fatal(err)
	}
	standard, err := sbom.MarshalCycloneDX(doc)
	if err != nil {
		t.Fatal(err)
	}
	imported, err := sbom.Parse(standard, "", "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(imported.Document.Relations) != 2 || len(imported.Document.Nodes) != 4 {
		t.Fatal("standard graph collapsed module paths")
	}
	if _, err := FromGraphs([]*model.DepGraph{first, second}, inventory.Limits{Nodes: 3}); err == nil {
		t.Fatal("node budget ignored")
	}
}

func TestNativeDeclarationsKeepOtherOccurrencesAndFrameworkContexts(t *testing.T) {
	optional := true
	first := &model.DepGraph{Name: "first", Project: true, SourcePath: "first/pom.xml"}
	second := &model.DepGraph{Name: "second", Project: true, SourcePath: "second/pom.xml"}
	left := &model.DepGraph{Name: "library", PackageURL: "pkg:maven/a/library@2", Version: "2"}
	right := &model.DepGraph{Name: "library", PackageURL: left.PackageURL, Version: "2", DeclaredVersion: "[1,3)"}
	first.AppendChild(left)
	second.AppendChild(right)
	first.Declarations = []model.DependencyDeclaration{{Target: left, Version: "1", Scope: "compile", Optional: &optional, Exclusions: []string{"a:excluded"}}}
	doc, err := FromGraphs([]*model.DepGraph{first, second}, inventory.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Components) != 1 || len(doc.Components[0].Declarations) != 2 || len(doc.Decisions) != 1 {
		t.Fatalf("lost independent syntax: %+v", doc)
	}
	if len(inventory.DeclarationResolutions(doc)) != 1 {
		t.Fatal("mediation lost declaration/occurrence references")
	}
	found := false
	for _, declaration := range doc.Components[0].Declarations {
		if declaration.Version == "1" {
			found = declaration.Optional != nil && *declaration.Optional && len(declaration.Exclusions) == 1 && declaration.DeclaredScope == "compile"
		}
	}
	if !found {
		t.Fatal("optional/exclusion evidence missing")
	}
	if err := inventory.ValidateReferences(doc); err != nil {
		t.Fatal(err)
	}
	for _, framework := range []string{"net6.0", "net8.0"} {
		first.AppendChild(&model.DepGraph{Name: "json", Version: "1", PackageURL: "pkg:nuget/json@1", Context: map[string]string{"target_framework": framework}})
	}
	doc, err = FromGraphs([]*model.DepGraph{first}, inventory.Limits{})
	if err != nil || len(doc.Components) != 3 {
		t.Fatalf("framework identity collapsed: components=%+v err=%v", doc.Components, err)
	}
}

func TestDecisionContextRetainsNativeRuleAndGraphOwnership(t *testing.T) {
	rule := inventory.Decision{Kind: inventory.DecisionOverride, Original: "rule", Context: map[string]string{inventory.NPMOverrideStatus: inventory.NPMOverrideUnverified, inventory.ContextModule: "unbound"}}
	root := &model.DepGraph{Name: "app", Version: "1", Language: model.Lan_Java, Vendor: "fixture", Project: true, Path: "pom.xml", Decisions: []inventory.Decision{rule}}
	doc, err := FromGraphs([]*model.DepGraph{root}, inventory.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Decisions) != 1 || doc.Decisions[0].Context[inventory.NPMOverrideStatus] != inventory.NPMOverrideUnverified || doc.Decisions[0].Context[inventory.ContextModule] != "pom.xml" {
		t.Fatalf("decision context lost or rebound: %+v", doc.Decisions)
	}
	if rule.Context[inventory.ContextModule] != "unbound" {
		t.Fatal("native decision mutated")
	}
}

func TestTransitiveObservationEdgesRespectProjectConsumption(t *testing.T) {
	for _, c := range []struct {
		name                    string
		project, consumed, want bool
	}{
		{"unattached source fact", true, false, false},
		{"consumed project artifact", true, true, true},
		{"external parent", false, false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			parent := &model.DepGraph{Project: c.project, ProjectDependency: c.consumed}
			child := &model.DepGraph{DirectKnown: true}
			if got := verifiedDependencyEdge(parent, child); got != c.want {
				t.Fatalf("edge=%v want=%v", got, c.want)
			}
		})
	}
}
