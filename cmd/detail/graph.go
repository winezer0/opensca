package detail

import "github.com/winezer0/opensca/v3/opensca/model"

// NewDepDetailGraph projects all SDK edges into the existing serializable report
// tree. Shared nodes appear as leaf references after their first expansion, so
// conversion is bounded by graph size and does not mutate SDK parser evidence.
// Nil input returns nil. Repeated references retain component identity metadata.
func NewDepDetailGraph(dep *model.DepGraph) *DepDetailGraph {
	if dep == nil {
		return nil
	}
	root := &DepDetailGraph{ID: ID()}
	root.Update(dep)
	type pair struct {
		source *model.DepGraph
		target *DepDetailGraph
	}
	queue := []pair{{dep, root}}
	expanded := map[*model.DepGraph]bool{dep: true}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, source := range current.source.Children {
			if source == nil {
				continue
			}
			child := &DepDetailGraph{ID: ID(), Parent: current.target}
			child.Update(source)
			current.target.Children = append(current.target.Children, child)
			if !expanded[source] {
				expanded[source] = true
				queue = append(queue, pair{source, child})
			}
		}
	}
	return root
}

type dependencyIdentity struct {
	component string
	anonymous *DepDetailGraph
}

func reportDependencyIdentity(n *DepDetailGraph) dependencyIdentity {
	if n.Name == "" {
		return dependencyIdentity{anonymous: n}
	}
	return dependencyIdentity{component: n.Key()}
}

// calculateIndirectVulnerabilities works on component adjacency, not a report
// occurrence's children: a leaf reference still reaches the shared descendants.
// Reverse propagation visits each (component, advisory) pair once and terminates
// even when another parser supplies a cyclic dependency graph.
func calculateIndirectVulnerabilities(root *DepDetailGraph) {
	parents := map[dependencyIdentity]map[dependencyIdentity]bool{}
	issues := map[dependencyIdentity]map[string]bool{}
	type finding struct {
		node     dependencyIdentity
		advisory string
	}
	var queue []finding
	add := func(node dependencyIdentity, advisory string) {
		if issues[node] == nil {
			issues[node] = map[string]bool{}
		}
		if !issues[node][advisory] {
			issues[node][advisory] = true
			queue = append(queue, finding{node, advisory})
		}
	}
	root.ForEach(func(n *DepDetailGraph) bool {
		key := reportDependencyIdentity(n)
		for _, v := range n.Vulnerabilities {
			if v != nil && v.Id != "" {
				add(key, v.Id)
			}
		}
		for _, child := range n.Children {
			childKey := reportDependencyIdentity(child)
			if parents[childKey] == nil {
				parents[childKey] = map[dependencyIdentity]bool{}
			}
			parents[childKey][key] = true
		}
		return true
	})
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for parent := range parents[current.node] {
			add(parent, current.advisory)
		}
	}
	root.ForEach(func(n *DepDetailGraph) bool {
		n.IndirectVulnerabilities = len(issues[reportDependencyIdentity(n)])
		return true
	})
}
