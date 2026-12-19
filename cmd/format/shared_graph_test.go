package format

import (
	"strings"
	"testing"

	"github.com/winezer0/opensca/v3/cmd/detail"
	"github.com/winezer0/opensca/v3/opensca/model"
)

func TestSharedGraphExportsAndStatistics(t *testing.T) {
	node := func(name string) *model.DepGraph {
		return &model.DepGraph{Vendor: "fixture", Name: name, Version: "1", Language: model.Lan_Java}
	}
	root, a, b, c, d := node("root"), node("a"), node("b"), node("c"), node("d")
	root.Project = true
	root.AppendChild(a)
	root.AppendChild(b)
	a.AppendChild(c)
	b.AppendChild(c)
	c.AppendChild(d)
	graph := detail.NewDepDetailGraph(root)
	graph.ForEach(func(n *detail.DepDetailGraph) bool {
		if n.Name == "c" {
			n.Vulnerabilities = []*detail.Vuln{{Id: "fixture", SecurityLevelId: 2}}
		}
		return true
	})
	components, vulnerabilities := Statis(Report{DepDetailGraph: graph})
	if components != "Components:5 C:0 H:1 M:0 L:0" || vulnerabilities != "\nVulnerabilities:1 C:0 H:1 M:0 L:0" {
		t.Fatalf("duplicate statistics: %q %q", components, vulnerabilities)
	}
	bom := CycloneDXBOM(graph)
	if len(*bom.Components) != 4 {
		t.Fatalf("CycloneDX components=%d want 4", len(*bom.Components))
	}
	count := 0
	for _, edge := range *bom.Dependencies {
		count += len(*edge.Dependencies)
	}
	if count != 5 {
		t.Fatalf("CycloneDX edges=%d want 5", count)
	}
	doc := spdxDoc(Report{DepDetailGraph: graph})
	if len(doc.Packages) != 5 {
		t.Fatalf("SPDX packages=%d want 5", len(doc.Packages))
	}
	depends := 0
	for _, relation := range doc.Relationships {
		if strings.Contains(relation.RelationshipType, "DEPENDS_ON") {
			depends++
		}
	}
	if depends != 5 {
		t.Fatalf("SPDX dependency relationships=%d want 5", depends)
	}
}

func TestSharedComponentKeepsAnyDirectEvidence(t *testing.T) {
	root := component("root")
	root.Project = true
	first, second := component("shared"), component("shared")
	first.DirectKnown = true
	second.DirectKnown, second.Direct = true, true
	root.Children = []*detail.DepDetailGraph{first, second}
	bom := CycloneDXBOM(root)
	if len(*bom.Components) != 1 {
		t.Fatal("shared component duplicated")
	}
	for _, property := range *(*bom.Components)[0].Properties {
		if property.Name == model.CycloneDXDirectProperty && property.Value == "true" {
			return
		}
	}
	t.Fatal("later direct evidence was lost during component deduplication")
}
