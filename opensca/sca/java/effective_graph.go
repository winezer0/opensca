package java

import (
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/scago/inventory"
)

// Scope evidence belongs to incoming declarations, not expansion-cache keys.
// Exclusions/repositories remain in the selected occurrence's model only.
type mavenOccurrence struct {
	parent, target *model.DepGraph
	dependency     PomDependency
	context        mavenExpansionKey
	declaration    string
}

func (g *mavenGraphState) selectedAncestor(target, parent *model.DepGraph) bool {
	for node := parent; node != nil; node = g.selectedParents[node] {
		if node == target {
			return true
		}
	}
	return false
}

func (g *mavenGraphState) recordOccurrence(parent, target *model.DepGraph, dep *PomDependency, key mavenExpansionKey, declaration string) {
	value := *dep
	value.Exclusions = append([]*PomDependency(nil), dep.Exclusions...)
	g.incoming = append(g.incoming, mavenOccurrence{parent: parent, target: target, dependency: value, context: key, declaration: declaration})
}

// A hard range may reject a nearer literal. Keep its incoming reference, but
// link it to the eligible occurrence after collection so only that occurrence
// supplies exclusions, repositories and descendants. Rebuild in declaration
// order and omit aliases that would close a canonical graph cycle.
func (g *mavenGraphState) finalizeOccurrences() {
	nodes := map[*model.DepGraph]bool{g.root: true}
	for _, edge := range g.incoming {
		nodes[edge.parent], nodes[edge.target] = true, true
	}
	for node := range nodes {
		for len(node.Children) > 0 {
			node.RemoveChild(node.Children[0])
		}
	}
	var effective []mavenOccurrence
	for _, edge := range g.incoming {
		if winner := g.winners[edge.dependency.Index2()]; winner != nil && winner.Version == edge.target.Version {
			edge.target = winner
		}
		if mavenReaches(edge.target, edge.parent) {
			continue
		}
		edge.parent.AppendChild(edge.target)
		effective = append(effective, edge)
	}
	g.incoming = effective
	for node := range nodes {
		node.Declarations = nil
	}
	for _, edge := range effective {
		optional := edge.dependency.Optional
		declaration := model.DependencyDeclaration{Target: edge.target, Version: edge.declaration, Scope: edge.dependency.declaredScope, Optional: &optional}
		if edge.dependency.declarationKnown {
			declaration.Version = edge.dependency.declarationVersion
		}
		declaration.Evidence = append([]inventory.Reference(nil), edge.dependency.declarationEvidence...)
		declaration.DecisionEvidence = append([]inventory.Reference(nil), edge.dependency.managementEvidence...)
		for _, excluded := range edge.dependency.Exclusions {
			if excluded != nil {
				declaration.Exclusions = append(declaration.Exclusions, excluded.GroupId+":"+excluded.ArtifactId)
			}
		}
		edge.parent.Declarations = append(edge.parent.Declarations, declaration)
	}
}

// A direct declaration fixes scope. Otherwise Maven chooses the widest scope
// across reachable incoming references, then propagates it to descendants.
// Sharing the selected node preserves production reachability when a test
// parent is removed, without reviving another occurrence's excluded children.
func (g *mavenGraphState) finalizeScopes() {
	scopes := map[*model.DepGraph]string{g.root: mavenScopeCompile}
	direct := map[*model.DepGraph]bool{}
	adjacency := map[*model.DepGraph][]mavenOccurrence{}
	var queue []*model.DepGraph
	for _, edge := range g.incoming {
		adjacency[edge.parent] = append(adjacency[edge.parent], edge)
		if edge.parent == g.root {
			scopes[edge.target] = edge.dependency.Scope
			direct[edge.target] = true
			queue = append(queue, edge.target)
		}
	}
	for len(queue) > 0 {
		parent := queue[0]
		queue = queue[1:]
		for _, edge := range adjacency[parent] {
			if direct[edge.target] {
				continue
			}
			scope := deriveMavenScope(scopes[parent], edge.dependency.declaredScope)
			if mavenScopeRank(scope) > mavenScopeRank(scopes[edge.target]) {
				scopes[edge.target] = scope
				queue = append(queue, edge.target)
			}
		}
	}
	for node, scope := range scopes {
		if node == g.root {
			continue
		}
		node.Develop = scope == mavenScopeTest
		node.Direct = direct[node]
		if pom, ok := node.Expand.(*Pom); ok {
			pom.Scope = scope
		}
	}
}

func mavenScopeRank(scope string) int {
	switch scope {
	case mavenScopeCompile:
		return 4
	case mavenScopeRuntime:
		return 3
	case mavenScopeProvided:
		return 2
	case mavenScopeTest:
		return 1
	default:
		return 0
	}
}
