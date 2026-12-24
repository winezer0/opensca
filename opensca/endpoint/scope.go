package endpoint

import (
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/scago/inventory"
)

// Project copies a graph while excluding development-only paths when requested.
// Metadata, shared identities and cycles are preserved without aliasing edges.
func Project(root *model.DepGraph, excludeDev bool) *model.DepGraph {
	return copyGraph(root, excludeDev, (*model.DepGraph).CloneMetadata)
}

func copyGraph(root *model.DepGraph, excludeDev bool, transform func(*model.DepGraph) *model.DepGraph) *model.DepGraph {
	if root == nil || excludeDev && root.Develop {
		return nil
	}
	copies := map[*model.DepGraph]*model.DepGraph{root: transform(root)}
	queue := []*model.DepGraph{root}
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		for _, child := range node.Children {
			if child == nil || excludeDev && child.Develop {
				continue
			}
			if copies[child] == nil {
				copies[child] = transform(child)
				queue = append(queue, child)
			}
			copies[node].AppendChild(copies[child])
		}
	}
	for original, copy := range copies {
		copy.Declarations = nil
		for _, declaration := range original.Declarations {
			if target := copies[declaration.Target]; target != nil {
				declaration.Target = target
				declaration.Exclusions = append([]string(nil), declaration.Exclusions...)
				declaration.Conditions = append([]string(nil), declaration.Conditions...)
				declaration.Evidence = append([]inventory.Reference(nil), declaration.Evidence...)
				declaration.DecisionEvidence = append([]inventory.Reference(nil), declaration.DecisionEvidence...)
				copy.Declarations = append(copy.Declarations, declaration)
			}
		}
	}
	return copies[root]
}
