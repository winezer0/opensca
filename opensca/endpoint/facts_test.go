package endpoint

import (
	"testing"

	"github.com/winezer0/opensca/v4/opensca/model"
)

func TestFactsPreservesSharedCycleAndParserOwnership(t *testing.T) {
	root := &model.DepGraph{Name: "app", Project: true}
	a := &model.DepGraph{Name: "a", Version: "1", DeclaredVersion: ">=1"}
	b := &model.DepGraph{Name: "b", Version: "^2"}
	root.AppendChild(a)
	root.AppendChild(b)
	a.AppendChild(b)
	b.AppendChild(a)
	got := Facts(root)
	if got == root || got.Children[0] == a || got.Children[1] == b {
		t.Fatal("facts aliases the parser graph")
	}
	ga, gb := got.Children[0], got.Children[1]
	if ga.Version != "1" || ga.DeclaredVersion != ">=1" || ga.VersionSource != "actual" {
		t.Fatalf("concrete evidence changed: %#v", ga)
	}
	if gb.Version != "" || gb.DeclaredVersion != "^2" || gb.VersionSource != model.VersionSourceUnresolved || len(gb.Diagnostics) == 0 {
		t.Fatalf("range was not retained as unresolved: %#v", gb)
	}
	if ga.Children[0] != gb || gb.Children[0] != ga || b.Version != "^2" || len(b.Issues) != 0 {
		t.Fatal("shared edges, cycle or parser ownership changed")
	}
}
