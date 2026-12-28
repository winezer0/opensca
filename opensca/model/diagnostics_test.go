package model

import (
	"context"
	"reflect"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func TestDiagnosticsMergeTaskAndGraphIssues(t *testing.T) {
	ctx, diagnostics := WithDiagnostics(context.Background())
	AddDiagnostic(ctx, "shared")
	AddDiagnostic(ctx, "")
	AddDiagnostic(context.Background(), "outside task")
	root := &DepGraph{Issues: []string{"root", "shared"}}
	leaf := &DepGraph{Issues: []string{"leaf", "shared", " \t"}, Diagnostics: []inventory.Diagnostic{
		{Code: inventory.DiagnosticDependencyVersionUnresolved, Message: "unresolved", CoverageImpact: inventory.CoverageIncomplete},
		{Message: "shared", CoverageImpact: inventory.CoverageIncomplete},
		{Message: "informational", CoverageImpact: inventory.CoverageNone},
	}}
	root.AppendChild(leaf)
	leaf.AppendChild(root)
	root.Children = append(root.Children, nil)
	for _, roots := range [][]*DepGraph{nil, {root, leaf, nil, root}} {
		diagnostics.AddGraphs(roots...)
	}
	want := []string{"leaf", "root", "shared", "unresolved"}
	if got := diagnostics.List(); !reflect.DeepEqual(got, want) {
		t.Fatalf("diagnostics=%v, want %v", got, want)
	}
	snapshot := diagnostics.List()
	snapshot[0] = "changed"
	if got := diagnostics.List(); !reflect.DeepEqual(got, want) {
		t.Fatalf("snapshot mutation changed diagnostics: %v", got)
	}
	if !reflect.DeepEqual(leaf.Issues, []string{"leaf", "shared", " \t"}) || len(root.Children) != 2 || len(leaf.Diagnostics) != 3 {
		t.Fatal("collecting diagnostics changed the graph")
	}
}
