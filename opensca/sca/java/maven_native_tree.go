package java

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/winezer0/opensca/v4/opensca/model"
	"github.com/winezer0/scago/inventory"
)

const (
	mavenWorkspacePrefix      = "opensca-maven-tree-"
	mavenCommandName          = "mvn"
	mavenDependencyTreeGoal   = "org.apache.maven.plugins:maven-dependency-plugin:3.9.0:tree"
	mavenNonRecursiveArgument = "-N"
	mavenJSONArgument         = "-DoutputType=json"
	mavenOutputArgument       = "-DoutputFile="
	mavenVerboseArgument      = "-Dverbose="
	mavenNoAppendArgument     = "-DappendOutput=false"
	mavenNoSkipArgument       = "-Dskip=false"
	mavenSelectedFile         = "selected.json"
	mavenDetailedFile         = "paths.json"
	mavenTreeMaxBytes         = 64 << 20
	mavenTreeMaxDepth         = 256
	mavenTreeMaxNodes         = inventory.DefaultMaxNodes
	mavenTreeInvalid          = "invalid or excessive Maven dependency JSON"
	mavenPathsCode            = "maven_native_paths_unverified"
	mavenPathsMessage         = "Maven selected dependencies were retained, but detailed dependency paths could not be fully verified."
	mavenCleanupFailure       = "Maven observation cleanup failed: %v"
)

// These are the plugin's physical coordinates and effective scope, not source
// declarations. This adapter produces OpenSCA's native DepGraph.
type nativeMavenTree struct {
	Group      string             `json:"groupId"`
	Name       string             `json:"artifactId"`
	Version    string             `json:"version"`
	Type       string             `json:"type"`
	Classifier string             `json:"classifier"`
	Scope      string             `json:"scope"`
	Optional   string             `json:"optional"`
	Children   []*nativeMavenTree `json:"children"`
}
type nativeMavenVariant struct{ group, name, typ, classifier string }

func (tree *nativeMavenTree) variant() nativeMavenVariant {
	return nativeMavenVariant{tree.Group, tree.Name, tree.Type, tree.Classifier}
}
func readMavenTreeFile(path string) (tree *nativeMavenTree, err error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	return decodeMavenTree(file)
}
func decodeMavenTree(input io.Reader) (*nativeMavenTree, error) {
	data, err := io.ReadAll(io.LimitReader(input, mavenTreeMaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > mavenTreeMaxBytes {
		return nil, errors.New(mavenTreeInvalid)
	}
	var tree nativeMavenTree
	if err := json.Unmarshal(data, &tree); err != nil {
		return nil, err
	}
	if !validNativeMavenTree(&tree) {
		return nil, errors.New(mavenTreeInvalid)
	}
	return &tree, nil
}
func validNativeMavenTree(root *nativeMavenTree) bool {
	type entry struct {
		tree  *nativeMavenTree
		depth int
	}
	pending := []entry{{root, 0}}
	count := 0
	for len(pending) > 0 {
		e := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		count++
		if e.tree == nil || e.depth > mavenTreeMaxDepth || count > mavenTreeMaxNodes {
			return false
		}
		t := e.tree
		if t.Group == "" || t.Name == "" || !model.IsConcreteVersion(t.Version) || t.Type == "" || strings.ContainsAny(t.Group+t.Name+t.Version+t.Type+t.Classifier, " \t\r\n"+"$"+"{}") {
			return false
		}
		if e.depth > 0 && !validNativeMavenScope(t.Scope) {
			return false
		}
		for _, child := range t.Children {
			pending = append(pending, entry{child, e.depth + 1})
		}
	}
	return true
}
func validNativeMavenScope(scope string) bool {
	switch scope {
	case mavenScopeCompile, mavenScopeRuntime, mavenScopeProvided, mavenScopeTest, mavenScopeSystem:
		return true
	}
	return false
}
func markMavenPathsIncomplete(root *model.DepGraph) {
	for _, issue := range root.Diagnostics {
		if issue.Code == mavenPathsCode {
			return
		}
	}
	root.Diagnostics = append(root.Diagnostics, inventory.Diagnostic{
		Code: mavenPathsCode, Message: mavenPathsMessage, POM: root.Path,
		Category: inventory.DiagnosticCoverage, CoverageImpact: inventory.CoverageIncomplete,
	})
}
func nativeMavenNode(tree *nativeMavenTree, scope string) *model.DepGraph {
	return &model.DepGraph{Vendor: tree.Group, Name: tree.Name, Version: tree.Version,
		PackageType: tree.Type, Classifier: tree.Classifier, Language: model.Lan_Java,
		Develop: scope == mavenScopeTest, DirectKnown: true, VersionSource: model.VersionSourceResolved}
}

type nativeMavenSelection struct {
	artifact *nativeMavenTree
	scopes   map[string]bool
	direct   map[string]bool
}
type nativeMavenDAG struct {
	root     *model.DepGraph
	selected map[nativeMavenVariant]*nativeMavenSelection
	nodes    map[nativeMavenVariant]*model.DepGraph
	verified bool
}

// Selected output establishes versions/scopes. Detailed output supplies incoming
// paths, including duplicate and conflict routes; a loser never supplies children.
func reconcileMavenTrees(selected, detailed *nativeMavenTree, path string) *model.DepGraph {
	fallback := selectedMavenGraph(selected, path)
	if detailed == nil || detailed.variant() != selected.variant() || detailed.Version != selected.Version {
		markMavenPathsIncomplete(fallback)
		return fallback
	}
	dag := nativeMavenDAG{root: nativeMavenNode(selected, ""), selected: map[nativeMavenVariant]*nativeMavenSelection{}, nodes: map[nativeMavenVariant]*model.DepGraph{}, verified: true}
	dag.root.Project, dag.root.Path, dag.root.SourcePath = true, path, path
	if !dag.indexSelected(selected) {
		markMavenPathsIncomplete(fallback)
		return fallback
	}
	for _, child := range detailed.Children {
		dag.addPath(dag.root, child)
	}
	if !dag.verified || !dag.coversSelected() {
		markMavenPathsIncomplete(fallback)
		return fallback
	}
	return dag.root
}
func (dag *nativeMavenDAG) indexSelected(root *nativeMavenTree) bool {
	type entry struct {
		tree   *nativeMavenTree
		direct bool
	}
	pending := []entry{}
	for _, child := range root.Children {
		pending = append(pending, entry{child, true})
	}
	for len(pending) > 0 {
		e := pending[0]
		pending = pending[1:]
		t := e.tree
		selection := dag.selected[t.variant()]
		if selection == nil {
			selection = &nativeMavenSelection{artifact: t, scopes: map[string]bool{}, direct: map[string]bool{}}
			dag.selected[t.variant()] = selection
		}
		if selection.artifact.Version != t.Version {
			return false
		}
		selection.scopes[t.Scope] = true
		selection.direct[t.Scope] = selection.direct[t.Scope] || e.direct
		for _, child := range t.Children {
			pending = append(pending, entry{child, false})
		}
	}
	return true
}

func (dag *nativeMavenDAG) pathScope(selection *nativeMavenSelection, reported string, parent *model.DepGraph) (string, bool) {
	if parent.Develop || reported == mavenScopeTest {
		return mavenScopeTest, true
	}
	if selection.scopes[reported] {
		return reported, true
	}
	if len(selection.scopes) != 1 {
		return "", false
	}
	for scope := range selection.scopes {
		return scope, true
	}
	return "", false
}
func (dag *nativeMavenDAG) addPath(parent *model.DepGraph, observed *nativeMavenTree) {
	selection := dag.selected[observed.variant()]
	if selection == nil {
		dag.verified = false
		return
	}
	scope, valid := dag.pathScope(selection, observed.Scope, parent)
	if !valid {
		dag.verified = false
		return
	}
	if parent == dag.root && !selection.direct[scope] {
		dag.verified = false
		return
	}
	key := observed.variant()
	node := dag.nodes[key]
	if node == nil {
		node = nativeMavenNode(selection.artifact, selectedMavenScope(selection))
		dag.nodes[key] = node
	}
	if mavenReaches(node, parent) {
		dag.verified = false
		return
	}
	node.Direct = node.Direct || parent == dag.root
	parent.AppendChild(node)
	effectiveScope := scope
	if scope == mavenScopeTest {
		effectiveScope = inventory.ScopeDevelopment
	}
	parent.Declarations = append(parent.Declarations, model.DependencyDeclaration{Target: node, EffectiveScope: effectiveScope})
	// Native resolved output cannot establish a source version expression.
	if observed.Version != selection.artifact.Version {
		return
	}
	for _, child := range observed.Children {
		dag.addPath(node, child)
	}
}

// Selected scopes describe the mediated artifact, independently of the path
// on which Maven chose to print its children. Only an exclusively test-selected
// artifact is a development node; each incoming declaration retains its own scope.
func selectedMavenScope(selection *nativeMavenSelection) string {
	for scope := range selection.scopes {
		if scope != mavenScopeTest {
			return ""
		}
	}
	return mavenScopeTest
}
func (dag *nativeMavenDAG) coversSelected() bool {
	for variant, selection := range dag.selected {
		node := dag.nodes[variant]
		direct := false
		for _, selectedDirect := range selection.direct {
			direct = direct || selectedDirect
		}
		if node == nil || node.Direct != direct {
			return false
		}
	}
	return true
}
func selectedMavenGraph(selected *nativeMavenTree, path string) *model.DepGraph {
	root := nativeMavenNode(selected, "")
	root.Project, root.Path, root.SourcePath = true, path, path
	type entry struct {
		parent   *model.DepGraph
		tree     *nativeMavenTree
		testPath bool
	}
	pending := []entry{}
	// Maven's selected tree may print production facts only below a test path.
	// Keep separate transitive observations when that route cannot prove their
	// production path. They are facts, not invented direct dependency edges.
	unattached := map[nativeMavenVariant]bool{}
	for _, child := range selected.Children {
		pending = append(pending, entry{root, child, false})
	}
	for len(pending) > 0 {
		e := pending[0]
		pending = pending[1:]
		testPath := e.testPath || e.tree.Scope == mavenScopeTest
		node := nativeMavenNode(e.tree, e.tree.Scope)
		node.Develop = testPath
		node.Direct = e.parent == root
		if e.testPath && e.tree.Scope != mavenScopeTest && !unattached[e.tree.variant()] {
			fact := nativeMavenNode(e.tree, e.tree.Scope)
			root.AppendChild(fact)
			unattached[e.tree.variant()] = true
		}
		e.parent.AppendChild(node)
		for _, child := range e.tree.Children {
			pending = append(pending, entry{node, child, testPath})
		}
	}
	return root
}
