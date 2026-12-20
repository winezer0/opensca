package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/winezer0/opensca/v3/cmd/detail"
	"github.com/winezer0/opensca/v3/cmd/format"
)

func TestDependencyTreeExpandsSharedReferencesWithoutMutatingReport(t *testing.T) {
	node := func(name string) *detail.DepDetailGraph {
		n := &detail.DepDetailGraph{}
		n.Name, n.Version = name, "1"
		return n
	}
	root, a, b, shared, ref := node("root"), node("a"), node("b"), node("shared"), node("shared")
	root.Children, a.Children, b.Children, shared.Children = []*detail.DepDetailGraph{a, b}, []*detail.DepDetailGraph{shared}, []*detail.DepDetailGraph{ref}, []*detail.DepDetailGraph{a}
	report := format.Report{DepDetailGraph: root}
	tree := DepTree(report)
	selectNode := func(n *tview.TreeNode) {
		tree.SetCurrentNode(n)
		tree.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone), func(tview.Primitive) {})
	}
	for _, branch := range tree.GetRoot().GetChildren() {
		selectNode(branch)
		child := branch.GetChildren()[0]
		selectNode(child)
		if len(child.GetChildren()) != 1 || !strings.Contains(child.GetChildren()[0].GetText(), "a:1") {
			t.Fatalf("shared reference did not load its descendants: %s", child.GetText())
		}
	}
	first := tree.GetRoot().GetChildren()[0].GetChildren()[0].GetChildren()[0]
	selectNode(first)
	if !strings.Contains(first.GetText(), cycleDependencyLabel) || len(first.GetChildren()) != 0 {
		t.Fatal("cycle was not visibly stopped")
	}
	if root.Expand != nil || a.Expand != nil || shared.Expand != nil || len(ref.Children) != 0 {
		t.Fatal("view mutated the report")
	}
	other := DepTree(report)
	if other.GetRoot() == tree.GetRoot() || other.GetRoot().GetChildren()[0].GetChildren()[0].GetText() != lazyDependencyLabel {
		t.Fatal("views share expansion state")
	}
}

func TestDependencyTreeReportsDisplayLimitWithoutTruncatingReport(t *testing.T) {
	root := &detail.DepDetailGraph{}
	root.Name = "root"
	for i := 0; i <= maxDependencyTreeOccurrences; i++ {
		child := &detail.DepDetailGraph{}
		child.Name = fmt.Sprint(i)
		root.Children = append(root.Children, child)
	}
	tree := DepTree(format.Report{DepDetailGraph: root})
	children := tree.GetRoot().GetChildren()
	if len(children) != maxDependencyTreeOccurrences || children[len(children)-1].GetText() != limitedDependencyLabel || len(root.Children) != maxDependencyTreeOccurrences+1 {
		t.Fatal("display limit was silent or changed the dependency report")
	}
}
