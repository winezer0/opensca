package detail

import (
	"encoding/json"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/model"
)

func TestDetailConversionPreservesSharedEdges(t *testing.T) {
	root, a, b, c, d := &model.DepGraph{Name: "root"}, &model.DepGraph{Name: "a"}, &model.DepGraph{Name: "b"}, &model.DepGraph{Name: "c"}, &model.DepGraph{Name: "d"}
	root.AppendChild(a)
	root.AppendChild(b)
	a.AppendChild(c)
	b.AppendChild(c)
	c.AppendChild(d)
	c.Expand = "parser evidence"
	graph := NewDepDetailGraph(root)
	if len(graph.Children) != 2 || len(graph.Children[0].Children) != 1 || len(graph.Children[1].Children) != 1 {
		t.Fatalf("lost incoming shared edge: %+v", graph)
	}
	if graph.Children[0].Children[0].Name != "c" || graph.Children[1].Children[0].Name != "c" {
		t.Fatal("wrong shared component")
	}
	if c.Expand != "parser evidence" {
		t.Fatal("conversion overwrote SDK evidence")
	}
	if _, err := json.Marshal(graph); err != nil {
		t.Fatal(err)
	}
}

func TestSharedIndirectVulnerabilities(t *testing.T) {
	root, a, b, c, d := &model.DepGraph{Name: "root"}, &model.DepGraph{Name: "a"}, &model.DepGraph{Name: "b"}, &model.DepGraph{Name: "c"}, &model.DepGraph{Name: "d"}
	root.AppendChild(a)
	root.AppendChild(b)
	a.AppendChild(c)
	b.AppendChild(c)
	c.AppendChild(d)
	graph := NewDepDetailGraph(root)
	graph.ForEach(func(n *DepDetailGraph) bool {
		if n.Name == "d" {
			n.Vulnerabilities = []*Vuln{{Id: "CVE-fixture"}, {Id: "CVE-fixture"}}
		}
		return true
	})
	calculateIndirectVulnerabilities(graph)
	graph.ForEach(func(n *DepDetailGraph) bool {
		if n.IndirectVulnerabilities != 1 {
			t.Errorf("%s indirect vulnerabilities=%d want 1", n.Name, n.IndirectVulnerabilities)
		}
		return true
	})
}

func TestDetailConversionBoundsCyclicGraphs(t *testing.T) {
	a, b := &model.DepGraph{Name: "a"}, &model.DepGraph{Name: "b"}
	a.AppendChild(b)
	b.AppendChild(a)
	graph := NewDepDetailGraph(a)
	count := 0
	graph.ForEach(func(n *DepDetailGraph) bool {
		count++
		if n.Name == "b" {
			n.Vulnerabilities = []*Vuln{{Id: "fixture"}}
		}
		return true
	})
	if count != 3 {
		t.Fatalf("cyclic graph projected to %d occurrences want 3", count)
	}
	calculateIndirectVulnerabilities(graph)
	graph.ForEach(func(n *DepDetailGraph) bool {
		if n.IndirectVulnerabilities != 1 {
			t.Errorf("cycle lost vulnerability at %s", n.Name)
		}
		return true
	})
	if _, err := json.Marshal(graph); err != nil {
		t.Fatal(err)
	}
	if NewDepDetailGraph(nil) != nil {
		t.Fatal("nil input was not preserved")
	}
}
