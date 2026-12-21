package groovy

import (
	"context"

	"github.com/winezer0/opensca/v3/opensca/model"
)

type gradleDocument struct {
	file   *model.File
	parser *gradleStatic
	layout gradleProjectLayout
}

type gradleInventory struct {
	ctx       context.Context
	inputs    gradleInputs
	documents map[string]*gradleDocument
}

type gradleProjectTraversal struct {
	seen     map[string]bool
	projects int
}

type gradleGraphContext struct {
	traversal             *gradleProjectTraversal
	imported, development bool
}

const gradleProjectLimit = 1024

// Each root owns its nodes: downstream Build/Flush mutates paths and flags.
func (in gradleInventory) graph(name string, scope gradleGraphContext) *model.DepGraph {
	document := in.documents[name]
	root := &model.DepGraph{Path: document.file.Relpath(), Language: model.Lan_Java, Issues: append([]string(nil), document.parser.issues...)}
	root.Issues = append(root.Issues, document.layout.issues...)
	scope.traversal.seen[name] = true
	scope.traversal.projects++
	defer delete(scope.traversal.seen, name)
	for _, d := range document.parser.declarations {
		if scope.imported && !document.parser.exportedDeclaration(d) {
			continue
		}
		if d.project != "" {
			in.projectEdge(root, document, d, scope)
			continue
		}
		if d.platform != "" {
			continue
		}
		d.development = d.development || scope.development
		if d.version == "" {
			root.AppendChild(&model.DepGraph{Vendor: d.group, Name: d.name, Classifier: d.classifier, PackageType: d.packaging, Language: model.Lan_Java, Path: document.file.Relpath(), Direct: !scope.imported, DirectKnown: true, Develop: d.development, VersionSource: model.VersionSourceUnresolved})
			continue
		}
		expandGradleDeclaration(in.ctx, document.file, root, d)
	}
	if scope.imported {
		for _, child := range root.Children {
			child.ForEachNode(func(_, n *model.DepGraph) bool { n.Direct = false; n.DirectKnown = true; return true })
		}
	}
	if len(document.parser.declarations) > 0 {
		root.Issues = append(root.Issues, staticGradleIssue(name, 1, gradleMetadataIssue))
	}
	return root
}

func (in gradleInventory) projectEdge(root *model.DepGraph, document *gradleDocument, d gradleDeclaration, scope gradleGraphContext) {
	directory, exists := document.layout.directories[d.project]
	name, unique := in.inputs.projectScript(directory)
	if !exists || !unique {
		root.Issues = append(root.Issues, staticGradleIssue(document.parser.path, d.line, gradleProjectMappingIssue+d.project))
		return
	}
	if scope.traversal.seen[name] || len(scope.traversal.seen) >= gradleExpressionLimit || scope.traversal.projects >= gradleProjectLimit {
		root.Issues = append(root.Issues, staticGradleIssue(document.parser.path, d.line, gradleProjectCycleIssue+d.project))
		return
	}
	child := &model.DepGraph{Path: directory, Language: model.Lan_Java}
	if target := in.documents[name]; target != nil {
		if target.layout.root != document.layout.root {
			root.Issues = append(root.Issues, staticGradleIssue(document.parser.path, d.line, gradleProjectMappingIssue+d.project))
			return
		}
		childScope := scope
		childScope.imported = true
		childScope.development = scope.development || d.development
		child = in.graph(name, childScope)
	}
	child.Name = d.project
	child.Project = true
	child.Direct = !scope.imported
	child.DirectKnown = true
	child.Develop = scope.development || d.development
	root.AppendChild(child)
	root.Issues = append(root.Issues, staticGradleIssue(document.parser.path, d.line, gradleProjectVariantsIssue))
}

// A project dependency conservatively exposes its runtime declaration union.
// Compile-only, annotation processing and test declarations are not runtime.
func (s *gradleStatic) exportedDeclaration(d gradleDeclaration) bool {
	if d.development {
		return false
	}
	known := false
	for name, dev := range gradleConfigurations {
		if !s.configurations.inherits(name, d.configuration) {
			continue
		}
		known = true
		if !dev && name != gradleCompileOnly && name != gradleAnnotationProcessor {
			return true
		}
	}
	return !known
}
