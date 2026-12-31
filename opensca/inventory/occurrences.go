package inventory

import (
	"fmt"
	"github.com/winezer0/opensca/v4/opensca/model"
	"github.com/winezer0/scago/inventory"
	"maps"
)

const moduleContext = inventory.ContextModule

// retainOccurrences keeps source nodes distinct even when their package PURLs match.
func retainOccurrences(document *inventory.Document, roots []*model.DepGraph, limit int) error {
	document.Origin = inventory.Origin{Kind: inventory.OriginAnalyzer, AnalyzerID: "opensca", AnalyzerVersion: inventory.ModuleVersion("github.com/winezer0/opensca/v4")}
	document.Nodes, document.Relations = nil, nil
	document.ProjectComponents = nil
	indexes := make(map[string]int, len(document.Components))
	for i := range document.Components {
		component := &document.Components[i]
		component.ID = inventory.ComponentID(*component, document.Origin)
		component.Declarations, component.Evidence = nil, nil
		indexes[component.ID] = i
	}
	for i, root := range roots {
		if root == nil {
			continue
		}
		if err := retainGraphOccurrences(document, root, i, limit, indexes); err != nil {
			return err
		}
	}
	bindNativeDecisions(document)
	return nil
}

// retainGraphOccurrences shares nodes within one native DAG, never across roots.
func retainGraphOccurrences(document *inventory.Document, root *model.DepGraph, rootIndex, limit int, indexes map[string]int) error {
	graphContext := cloneUnpropagatedContext(root.Context, root.Path)
	if root.SourcePath != "" {
		graphContext[inventory.ContextEntry] = root.SourcePath
	} else {
		graphContext[inventory.ContextEntry] = root.Path
	}
	graph := inventory.Graph{Origin: document.Origin, Entry: graphContext[inventory.ContextEntry], Module: root.Path,
		Scenario: graphContext[inventory.ContextScenario], OriginalRef: fmt.Sprint(rootIndex)}
	if graph.Module == "" {
		graph.Module = graph.Entry
	}
	graph.ID = inventory.GraphID(graph)
	document.Graphs = append(document.Graphs, graph)
	type entry struct {
		node *model.DepGraph
		ref  string
	}
	stack := []entry{{root, fmt.Sprint(rootIndex)}}
	refs := make(map[*model.DepGraph]string)
	nodes := make(map[*model.DepGraph]inventory.Node)
	for len(stack) > 0 {
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if current.node == nil {
			continue
		}
		if _, exists := nodes[current.node]; exists {
			continue
		}
		if len(document.Nodes) >= limit {
			return fmt.Errorf("native inventory exceeds %d occurrences", limit)
		}
		component := graphComponent(graphPURL(current.node), current.node)
		if component.BOMRef == "" {
			component.BOMRef = current.ref
		}
		component.ID = inventory.ComponentID(component, document.Origin)
		ref := current.ref
		if previous, exists := refs[current.node]; exists {
			ref = previous
		} else {
			refs[current.node] = ref
		}
		context := cloneUnpropagatedContext(current.node.Context, graph.Module)
		context[inventory.ContextEntry], context[inventory.ContextScenario] = graph.Entry, graph.Scenario
		node := inventory.Occurrence(component, document.Origin, ref, context)
		node.GraphID = graph.ID
		if current.node.DirectKnown {
			node.Directness = inventory.DirectnessTransitive
			if current.node.Direct {
				node.Directness = inventory.DirectnessDirect
			}
		}
		node.Project = current.node.Project && !current.node.ProjectDependency || current.node.Name == "" && component.PURL == ""
		nodes[current.node] = node
		sourcePath := current.node.SourcePath
		if sourcePath == "" {
			sourcePath = current.node.Path
		}
		evidence := inventory.Reference{NodeID: ref}
		if sourcePath != "" && sourcePath == graph.Entry {
			evidence.Kind = inventory.EvidenceModuleEntry
		}
		if sourcePath != "" {
			evidence.Location = &inventory.Location{Path: sourcePath, LineBase: -1, ColumnBase: -1}
		}
		node.Evidence = append(append([]inventory.Reference(nil), current.node.Evidence...), evidence)
		for _, d := range current.node.UnpropagatedDeclarations {
			if len(document.Declarations) >= inventory.DefaultMaxEdges {
				return fmt.Errorf("native inventory exceeds declaration limit")
			}
			d.ID, d.NodeID = "", node.ID
			d.Context = cloneUnpropagatedContext(d.Context, graph.Module)
			d.Context[inventory.ContextEntry], d.Context[inventory.ContextScenario] = graph.Entry, graph.Scenario
			document.Declarations = append(document.Declarations, d)
		}
		for _, diagnostic := range current.node.Diagnostics {
			diagnostic.Occurrences = []inventory.DiagnosticOccurrence{{ComponentRef: component.ID, NodeRef: node.ID, Module: graph.Module, Scope: dependencyScope(current.node), Evidence: node.Evidence}}
			// A graph-attached problem affects this resolved instance. Task-level
			// diagnostics are separately retained with unknown attribution.
			diagnostic.AttributionComplete = true
			document.Diagnostics = append(document.Diagnostics, diagnostic)
		}
		nodes[current.node] = node
		document.Nodes = append(document.Nodes, node)
		for _, decision := range current.node.Decisions {
			decision.ID, decision.NodeID, decision.DeclarationIDs = "", node.ID, nil
			decision.Context = cloneUnpropagatedContext(decision.Context, graph.Module)
			maps.Copy(decision.Context, node.Context)
			decision.Evidence = append(append([]inventory.Reference(nil), decision.Evidence...), evidence)
			document.Decisions = append(document.Decisions, decision)
		}
		declaration := inventory.Declaration{NodeID: node.ID, Context: node.Context, Version: current.node.DeclaredVersion, Scope: dependencyScope(current.node), Evidence: node.Evidence}
		declaration.ID = inventory.DeclarationID(component.ID, declaration)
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
			if _, exists := refs[child]; !exists {
				refs[child] = childRef
			}
			stack = append(stack, entry{child, childRef})
		}
	}
	// Native per-parent declarations are authoritative when the resolver exposes them.
	nativeTargets := make(map[string]bool)
	for original := range nodes {
		for _, declaration := range original.Declarations {
			if target, exists := nodes[declaration.Target]; exists {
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
		for _, child := range original.Children {
			target, exists := nodes[child]
			if !exists || !verifiedDependencyEdge(original, child) {
				continue
			}
			relation := inventory.Dependency(node.ID, target.ID)
			for _, native := range original.Declarations {
				if native.Target != child {
					continue
				}
				optional := native.Optional
				evidence := inventory.Reference{NodeID: refs[child], EdgeID: relation.ID, Location: &inventory.Location{Path: original.SourcePath, LineBase: -1, ColumnBase: -1}}
				declaration := inventory.Declaration{NodeID: target.ID, Context: target.Context, Version: native.Version, Scope: native.Scope, DeclaredScope: native.Scope, Conditions: append([]string(nil), native.Conditions...), Optional: optional, Exclusions: append([]string(nil), native.Exclusions...), Evidence: []inventory.Reference{evidence}}
				declaration.Evidence = nativeDeclarationEvidence(native.Evidence, evidence)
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
				if child.Version != "" && native.Version != child.Version && !native.ConstraintOnly && (native.Version != "" || len(native.Evidence) > 0) {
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

// bindNativeDecisions links version observations only to declarations on their
// reported node with the same original expression. Module rules remain unbound.
func bindNativeDecisions(document *inventory.Document) {
	type subject struct{ node, version string }
	declarations := make(map[subject][]string)
	for _, component := range document.Components {
		for _, declaration := range component.Declarations {
			key := subject{declaration.NodeID, declaration.Version}
			declarations[key] = append(declarations[key], declaration.ID)
		}
	}
	for i := range document.Decisions {
		decision := &document.Decisions[i]
		if decision.NodeID == "" || len(decision.DeclarationIDs) != 0 || decision.ValueKind == inventory.DecisionValuePackage {
			continue
		}
		decision.DeclarationIDs = append([]string(nil), declarations[subject{decision.NodeID, decision.Original}]...)
	}
}

// nativeDeclarationEvidence retains explicit source roles and fills only missing
// native bindings. Module ownership is a fallback, never another declaration.
func nativeDeclarationEvidence(references []inventory.Reference, fallback inventory.Reference) []inventory.Reference {
	if len(references) == 0 {
		return []inventory.Reference{fallback}
	}
	result := append([]inventory.Reference(nil), references...)
	for i := range result {
		if result[i].NodeID == "" {
			result[i].NodeID = fallback.NodeID
		}
		if result[i].EdgeID == "" {
			result[i].EdgeID = fallback.EdgeID
		}
	}
	return result
}
