// Package endpoint expands unresolved declarations before PURL generation.
package endpoint

import (
	"context"
	"fmt"

	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/versionaudit"
)

const missingConcreteVersionDiagnostic = "actual dependency version is undetermined: "

// Expand preserves graph identity and expands range nodes into audit candidates.
// Candidates have no inferred transitive edges: a declaration is insufficient
// evidence for the dependency graph of either selected release.
func Expand(ctx context.Context, root *model.DepGraph, directory versionaudit.Directory) []*model.DepGraph {
	if root == nil {
		return nil
	}
	variants := map[*model.DepGraph][]*model.DepGraph{}
	var original []*model.DepGraph
	queue := []*model.DepGraph{root}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		if n == nil {
			continue
		}
		if _, ok := variants[n]; ok {
			continue
		}
		variants[n] = candidates(ctx, n, directory)
		original = append(original, n)
		queue = append(queue, n.Children...)
	}
	for _, n := range original {
		for _, candidate := range variants[n] {
			unresolvedDeclaration := candidate.VersionSource == "unresolved" && (n.DeclaredVersion != "" || versionaudit.IsConstraint(n.Version))
			if unresolvedDeclaration || candidate.VersionSource == string(versionaudit.PublishedEndpoint) || candidate.VersionSource == string(versionaudit.BoundaryFallback) {
				continue
			}
			connect(candidate, n, variants)
		}
	}
	return variants[root]
}

// candidates resolves one declaration while retaining manifest evidence.
func candidates(ctx context.Context, n *model.DepGraph, directory versionaudit.Directory) []*model.DepGraph {
	base := n.CloneMetadata()
	if n.Project {
		// Reactor modules may also be reached through dependency edges. Their
		// project version is model evidence, not that incoming declaration.
		base.DeclaredVersion = ""
		return []*model.DepGraph{base}
	}
	if n.Name == "" {
		return []*model.DepGraph{base}
	}
	if n.Language == model.Lan_Java && (n.VersionSource == model.VersionSourceResolved || n.VersionSource == model.VersionSourceUnresolved) {
		return []*model.DepGraph{base}
	}
	if model.IsConcreteVersion(n.Version) && !versionaudit.IsConstraint(n.Version) {
		return []*model.DepGraph{base}
	}
	declaration := n.DeclaredVersion
	if declaration == "" && versionaudit.IsConstraint(n.Version) {
		declaration = n.Version
	}
	if declaration == "" {
		if base.Version == "" {
			base.Issues = append(base.Issues, missingConcreteVersionDiagnostic+nameForDiagnostic(n))
		}
		if base.VersionSource == "" {
			base.VersionSource = string(versionaudit.Actual)
			if base.Version == "" {
				base.VersionSource = "unresolved"
			}
		}
		return []*model.DepGraph{base}
	}
	name := n.Name
	if n.Language == model.Lan_Java {
		name = n.Vendor + ":" + n.Name
	}
	result, err := versionaudit.ResolveDeclaration(ctx, versionaudit.Declaration{Ecosystem: string(n.Language), Name: name, Constraint: declaration}, directory)
	if err != nil || len(result.Candidates) == 0 {
		base.Version, base.PackageURL = "", ""
		base.VersionSource = "unresolved"
		base.Issues = append(base.Issues, fmt.Sprintf("component has no valid PURL: %s@", name))
		return []*model.DepGraph{base}
	}
	var nodes []*model.DepGraph
	for _, item := range result.Candidates {
		node := n.CloneMetadata()
		node.Version, node.VersionSource, node.PackageURL = item.Version, string(item.Source), ""
		nodes = append(nodes, node)
	}
	return nodes
}

func nameForDiagnostic(n *model.DepGraph) string {
	if n.Language == model.Lan_Java {
		return n.Vendor + ":" + n.Name
	}
	return n.Name
}

// connect binds candidate nodes using the original graph's verified edges.
func connect(parent, original *model.DepGraph, variants map[*model.DepGraph][]*model.DepGraph) {
	for _, child := range original.Children {
		for _, target := range variants[child] {
			parent.AppendChild(target)
		}
	}
	for _, declaration := range original.Declarations {
		for _, target := range variants[declaration.Target] {
			copy := declaration
			copy.Target = target
			copy.Exclusions = append([]string(nil), declaration.Exclusions...)
			copy.Conditions = append([]string(nil), declaration.Conditions...)
			copy.Evidence = append([]inventory.Reference(nil), declaration.Evidence...)
			copy.DecisionEvidence = append([]inventory.Reference(nil), declaration.DecisionEvidence...)
			parent.Declarations = append(parent.Declarations, copy)
		}
	}
}
