package inventory

import (
	"fmt"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/scago/inventory"
)

const moduleContext = inventory.ContextModule

// A reused native pointer belongs to a separate occurrence in each root graph.
type occurrenceKey struct {
	root int
	node *model.DepGraph
}

// retainOccurrences keeps source nodes distinct even when their package PURLs match.
func retainOccurrences(document *inventory.Document, roots []*model.DepGraph, limit int) error {
	document.Origin = inventory.Origin{Kind: inventory.OriginAnalyzer, AnalyzerID: "opensca", AnalyzerVersion: inventory.ModuleVersion("github.com/winezer0/opensca/v3")}
	document.Nodes, document.Relations = nil, nil
	document.ProjectComponents = nil
	indexes := make(map[string]int, len(document.Components))
	for i := range document.Components {
		component := &document.Components[i]
		component.ID = inventory.ComponentID(*component, document.Origin)
		component.Declarations, component.Evidence = nil, nil
		indexes[component.ID] = i
	}
	type entry struct {
		node *model.DepGraph
		ref  string
		root int
	}
	stack := make([]entry, 0, len(roots))
	graphs := make(map[int]inventory.Graph, len(roots))
	for i, root := range roots {
		if root == nil {
			continue
		}
		module := root.Path
		if module == "" {
			module = root.SourcePath
		}
		graph := inventory.Graph{Origin: document.Origin, Module: module, OriginalRef: fmt.Sprint(i)}
		graph.ID = inventory.GraphID(graph)
		graphs[i] = graph
		document.Graphs = append(document.Graphs, graph)
		stack = append(stack, entry{root, fmt.Sprint(i), i})
	}
	refs := make(map[occurrenceKey]string)
	nodes := make(map[occurrenceKey]inventory.Node)
	for len(stack) > 0 {
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if current.node == nil {
			continue
		}
		key := occurrenceKey{current.root, current.node}
		if _, exists := nodes[key]; exists {
			continue
		}
		if len(nodes) >= limit {
			return fmt.Errorf("native inventory exceeds %d occurrences", limit)
		}
		component := graphComponent(graphPURL(current.node), current.node)
		if component.BOMRef == "" {
			component.BOMRef = current.ref
		}
		component.ID = inventory.ComponentID(component, document.Origin)
		ref := current.ref
		if previous, exists := refs[key]; exists {
			ref = previous
		} else {
			refs[key] = ref
		}
		graph := graphs[current.root]
		node := inventory.Occurrence(component, document.Origin, ref, map[string]string{moduleContext: graph.Module})
		node.GraphID = graph.ID
		node.Project = current.node.Project && !current.node.ProjectDependency || current.node.Name == "" && component.PURL == ""
		nodes[key] = node
		sourcePath := current.node.SourcePath
		if sourcePath == "" {
			sourcePath = current.node.Path
		}
		evidence := inventory.Reference{NodeID: ref}
		if sourcePath != "" {
			evidence.Location = &inventory.Location{Path: sourcePath, LineBase: -1, ColumnBase: -1}
		}
		node.Evidence = append(append([]inventory.Reference(nil), current.node.Evidence...), evidence)
		for _, d := range current.node.UnpropagatedDeclarations {
			if len(document.Declarations) >= inventory.DefaultMaxEdges {
				return fmt.Errorf("native inventory exceeds declaration limit")
			}
			d.ID = ""
			d.Context = cloneUnpropagatedContext(d.Context, graph.Module)
			document.Declarations = append(document.Declarations, d)
		}
		for _, diagnostic := range current.node.Diagnostics {
			diagnostic.Occurrences = []inventory.DiagnosticOccurrence{{ComponentRef: component.ID, NodeRef: node.ID, Module: graph.Module, Scope: dependencyScope(current.node), Evidence: node.Evidence}}
			// A graph-attached problem affects this resolved instance. Task-level
			// diagnostics are separately retained with unknown attribution.
			diagnostic.AttributionComplete = true
			document.Diagnostics = append(document.Diagnostics, diagnostic)
		}
		nodes[key] = node
		document.Nodes = append(document.Nodes, node)
		for _, decision := range current.node.Decisions {
			decision.Evidence = append(append([]inventory.Reference(nil), decision.Evidence...), evidence)
			document.Decisions = append(document.Decisions, decision)
		}
		declaration := inventory.Declaration{NodeID: node.ID, Version: current.node.DeclaredVersion, Scope: dependencyScope(current.node), Evidence: node.Evidence}
		if node.Project {
			component.Evidence = []inventory.Reference{evidence}
			document.ProjectComponents = append(document.ProjectComponents, component)
		} else {
			index, exists := indexes[component.ID]
			if !exists {
				index = len(document.Components)
				indexes[component.ID] = index
				document.Components = append(document.Components, component)
			}
			document.Components[index].Declarations = append(document.Components[index].Declarations, declaration)
			document.Components[index].Evidence = append(document.Components[index].Evidence, node.Evidence...)
		}
		for i, child := range current.node.Children {
			childRef := fmt.Sprint(ref, "/", i)
			childKey := occurrenceKey{current.root, child}
			if _, exists := refs[childKey]; !exists {
				refs[childKey] = childRef
			}
			stack = append(stack, entry{child, childRef, current.root})
		}
	}
	// Native per-parent declarations are authoritative when the resolver exposes them.
	nativeTargets := make(map[string]bool)
	for original := range nodes {
		for _, declaration := range original.node.Declarations {
			if target, exists := nodes[occurrenceKey{original.root, declaration.Target}]; exists {
				nativeTargets[target.ID] = true
			}
		}
	}
	for i := range document.Components {
		var retained []inventory.Declaration
		for _, declaration := range document.Components[i].Declarations {
			if !nativeTargets[declaration.NodeID] {
				retained = append(retained, declaration)
			}
		}
		document.Components[i].Declarations = retained
	}
	for original, node := range nodes {
		for _, child := range original.node.Children {
			childKey := occurrenceKey{original.root, child}
			target, exists := nodes[childKey]
			if !exists {
				continue
			}
			relation := inventory.Dependency(node.ID, target.ID)
			for _, native := range original.node.Declarations {
				if native.Target != child {
					continue
				}
				optional := native.Optional
				evidence := inventory.Reference{NodeID: refs[childKey], EdgeID: relation.ID, Location: &inventory.Location{Path: original.node.SourcePath, LineBase: -1, ColumnBase: -1}}
				declaration := inventory.Declaration{NodeID: target.ID, Version: native.Version, Scope: native.Scope, DeclaredScope: native.Scope, Conditions: append([]string(nil), native.Conditions...), Optional: optional, Exclusions: append([]string(nil), native.Exclusions...), Evidence: []inventory.Reference{evidence}}
				declaration.Evidence = append(append([]inventory.Reference(nil), native.Evidence...), evidence)
				if child.Develop {
					declaration.Scope = inventory.ScopeDevelopment
				}
				if native.EffectiveScope != "" {
					declaration.Scope, declaration.EffectiveScope = native.EffectiveScope, native.EffectiveScope
				}
				declaration.ID = inventory.DeclarationID(target.ComponentID, declaration)
				if index, exists := indexes[target.ComponentID]; exists {
					document.Components[index].Declarations = append(document.Components[index].Declarations, declaration)
				}
				relation.DeclarationIDs = append(relation.DeclarationIDs, declaration.ID)
				if child.Version != "" && native.Version != child.Version && (native.Version != "" || len(native.Evidence) > 0) {
					decisionEvidence := append(append([]inventory.Reference(nil), native.DecisionEvidence...), declaration.Evidence...)
					document.Decisions = append(document.Decisions, inventory.Decision{ID: relation.ID + "/" + declaration.ID, Kind: inventory.DecisionMediation, NodeID: target.ID, DeclarationIDs: []string{declaration.ID}, Original: native.Version, Effective: child.Version, Context: target.Context, Evidence: decisionEvidence})
				}
			}
			document.Relations = append(document.Relations, relation)
		}
	}
	return nil
}

func cloneUnpropagatedContext(source map[string]string, module string) map[string]string {
	result := make(map[string]string, len(source)+1)
	for k, v := range source {
		result[k] = v
	}
	result[moduleContext] = module
	return result
}
