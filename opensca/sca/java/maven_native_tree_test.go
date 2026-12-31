package java

import (
	"encoding/json"
	"strings"
	"testing"

	nativeinventory "github.com/winezer0/opensca/v4/opensca/inventory"
	"github.com/winezer0/opensca/v4/opensca/model"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/sbom"
)

func nativeFixture(name, version, scope string, children ...*nativeMavenTree) *nativeMavenTree {
	return &nativeMavenTree{Group: "g", Name: name, Version: version, Type: "jar", Scope: scope, Optional: "false", Children: children}
}
func nativeResult(t *testing.T, root *model.DepGraph) inventory.Result {
	t.Helper()
	doc, err := nativeinventory.FromGraphs([]*model.DepGraph{root}, inventory.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	result, err := inventory.NewResult(doc, inventory.Execution{})
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var read inventory.Result
	if err = json.Unmarshal(data, &read); err != nil {
		t.Fatal(err)
	}
	return read
}
func TestNativeMavenDuplicatePathsAndScopeRoundTrip(t *testing.T) {
	selected := nativeFixture("app", "1", "",
		nativeFixture("test-parent", "1", "test", nativeFixture("shared", "2", "runtime")),
		nativeFixture("runtime-parent", "1", "compile"))
	detailed := nativeFixture("app", "1", "",
		nativeFixture("test-parent", "1", "test", nativeFixture("shared", "2", "test")),
		nativeFixture("runtime-parent", "1", "compile", nativeFixture("shared", "2", "compile")))
	root := reconcileMavenTrees(selected, detailed, "pom.xml")
	if len(root.Diagnostics) != 0 || len(root.Children) != 2 || len(root.Children[0].Children) != 1 || len(root.Children[1].Children) != 1 {
		t.Fatalf("paths not verified: %+v", root)
	}
	left, right := root.Children[0].Children[0], root.Children[1].Children[0]
	if left != right || left.Develop || right.Develop || right.Direct || !right.DirectKnown {
		t.Fatal("selected artifact identity or directness contaminated")
	}
	if root.Children[0].Declarations[0].EffectiveScope != inventory.ScopeDevelopment || root.Children[1].Declarations[0].EffectiveScope == inventory.ScopeDevelopment {
		t.Fatal("incoming path scopes were not preserved independently")
	}
	root.Build(false, model.Lan_Java)
	result := nativeResult(t, root)
	for _, component := range result.Document.Components {
		for _, declaration := range component.Declarations {
			if declaration.Version != "" || declaration.DeclaredScope != "" {
				t.Fatal("native effective values were presented as source declarations")
			}
		}
	}
	for _, test := range []struct {
		name  string
		scope inventory.Scope
		want  int
	}{
		{"all", inventory.Scope{}, 3},
		{"runtime", inventory.Scope{ExcludeDev: true}, 2},
		{"direct", inventory.Scope{DirectOnly: true}, 2},
		{"runtime direct", inventory.Scope{ExcludeDev: true, DirectOnly: true}, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			view, err := result.ForScope(test.scope)
			if err != nil {
				t.Fatal(err)
			}
			matches := inventory.ForMatching(view.Document)
			if len(matches.Components) != test.want {
				t.Fatalf("candidates=%+v want=%d", matches.Components, test.want)
			}
			parsed, err := sbom.Validate(matches)
			if err != nil || parsed.Scannable != test.want {
				t.Fatalf("SBOM candidates=%+v err=%v", parsed, err)
			}
			encoded, err := sbom.MarshalCycloneDXResult(view)
			if err != nil {
				t.Fatal(err)
			}
			imported, err := sbom.Parse(encoded, sbom.FormatCycloneDXJSON, "", 0, 0)
			if err != nil || len(inventory.ForMatching(imported.Document).Components) != test.want {
				t.Fatalf("CycloneDX roundtrip lost scoped candidates: %+v %v", imported, err)
			}
		})
	}
}
func TestNativeMavenConflictLoserDoesNotContributeChildren(t *testing.T) {
	selected := nativeFixture("app", "1", "",
		nativeFixture("a", "1", "compile", nativeFixture("shared", "2", "compile", nativeFixture("good", "1", "compile"))),
		nativeFixture("b", "1", "compile"))
	detailed := nativeFixture("app", "1", "",
		nativeFixture("a", "1", "compile", nativeFixture("shared", "2", "compile", nativeFixture("good", "1", "compile"))),
		nativeFixture("b", "1", "compile", nativeFixture("shared", "1", "compile", nativeFixture("loser-child", "9", "compile"))))
	root := reconcileMavenTrees(selected, detailed, "pom.xml")
	if len(root.Diagnostics) != 0 || root.Children[0].Children[0] != root.Children[1].Children[0] {
		t.Fatal("winner path not restored")
	}
	matches := inventory.ForMatching(nativeResult(t, root).Document)
	if len(matches.Components) != 4 {
		t.Fatalf("unexpected candidates: %+v", matches.Components)
	}
	for _, c := range matches.Components {
		if c.Name == "loser-child" || c.Name == "shared" && c.Version != "2" {
			t.Fatal("loser leaked into audit candidates")
		}
	}
}
func TestNativeMavenPhysicalVariantsRemainIndependent(t *testing.T) {
	jar := nativeFixture("shared", "1", "compile")
	tests := nativeFixture("shared", "2", "test")
	tests.Classifier = "tests"
	other := nativeFixture("shared", "3", "runtime")
	other.Type = "zip"
	root := nativeFixture("app", "1", "", jar, tests, other)
	graph := reconcileMavenTrees(root, root, "pom.xml")
	if len(graph.Diagnostics) != 0 || len(graph.Children) != 3 {
		t.Fatal("physical variants merged")
	}
	if n := len(inventory.ForMatching(nativeResult(t, graph).Document).Components); n != 3 {
		t.Fatalf("variants=%d", n)
	}
}
func TestNativeMavenFailedReconciliationKeepsSelectedCandidates(t *testing.T) {
	selected := nativeFixture("app", "1", "", nativeFixture("library", "2", "compile"))
	for _, test := range []struct {
		name   string
		detail *nativeMavenTree
	}{
		{"missing", nil},
		{"other root", nativeFixture("other", "1", "")},
		{"unknown candidate", nativeFixture("app", "1", "", nativeFixture("new", "1", "compile"))},
		{"missing candidate", nativeFixture("app", "1", "")},
		{"lost directness", nativeFixture("app", "1", "", nativeFixture("library", "2", "compile", nativeFixture("other", "1", "compile")))},
		{"cyclic selected path", nativeFixture("app", "1", "", nativeFixture("library", "2", "compile", nativeFixture("library", "1", "compile")))},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := reconcileMavenTrees(selected, test.detail, "pom.xml")
			if len(root.Diagnostics) != 1 || root.Diagnostics[0].Code != mavenPathsCode {
				t.Fatal("coverage gap not recorded")
			}
			result := nativeResult(t, root)
			if result.Status != inventory.StatusPartial {
				t.Fatalf("status=%s", result.Status)
			}
			candidates := inventory.ForMatching(result.Document).Components
			if len(candidates) != 1 || candidates[0].Name != "library" || candidates[0].Version != "2" {
				t.Fatalf("selected candidate lost: %+v", candidates)
			}
		})
	}
}
func TestDecodeNativeMavenJSON(t *testing.T) {
	fixture := nativeFixture("app", "1", "", nativeFixture("lib", "2", "provided"))
	data, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := decodeMavenTree(strings.NewReader(string(data)))
	if err != nil || parsed.Children[0].Scope != "provided" {
		t.Fatalf("decode: %+v %v", parsed, err)
	}
	for _, test := range []struct{ name, input string }{
		{"truncated", string(data[:len(data)-2])},
		{"extra tree", string(data) + string(data)},
		{"null", "null"},
		{"invalid scope", strings.Replace(string(data), "provided", "unknown", 1)},
		{"invalid child", strings.Replace(string(data), string(mustJSON(t, fixture.Children[0])), "null", 1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			if tree, err := decodeMavenTree(strings.NewReader(test.input)); tree != nil || err == nil {
				t.Fatalf("accepted invalid output: %+v %v", tree, err)
			}
		})
	}
	deep := nativeFixture("app", "1", "")
	for i := 0; i < mavenTreeMaxDepth+1; i++ {
		deep = nativeFixture("app", "1", "compile", deep)
	}
	if validNativeMavenTree(deep) {
		t.Fatal("unbounded depth accepted")
	}
}
func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestNativeMavenDirectnessMustAgreeWithSelectedTree(t *testing.T) {
	selected := nativeFixture("app", "1", "", nativeFixture("parent", "1", "compile"), nativeFixture("shared", "1", "compile"))
	detailed := nativeFixture("app", "1", "", nativeFixture("parent", "1", "compile", nativeFixture("shared", "1", "compile")))
	root := reconcileMavenTrees(selected, detailed, "pom.xml")
	if len(root.Diagnostics) != 1 || len(root.Children) != 2 || !root.Children[1].Direct {
		t.Fatal("unverified detailed tree changed a known direct dependency")
	}
}

func TestNativeMavenDetailedTreeCannotInventDirectCandidate(t *testing.T) {
	selected := nativeFixture("app", "1", "", nativeFixture("parent", "1", "compile", nativeFixture("shared", "1", "runtime")))
	detailed := nativeFixture("app", "1", "",
		nativeFixture("parent", "1", "compile", nativeFixture("shared", "1", "runtime")),
		nativeFixture("shared", "1", "test"))
	root := reconcileMavenTrees(selected, detailed, "pom.xml")
	if len(root.Diagnostics) != 1 || len(root.Children) != 1 {
		t.Fatal("detailed test occurrence promoted a transitive artifact to direct")
	}
	view, err := nativeResult(t, root).ForScope(inventory.Scope{DirectOnly: true})
	if err != nil || len(inventory.ForMatching(view.Document).Components) != 1 {
		t.Fatalf("direct candidates changed: %+v %v", view, err)
	}
}

// Maven prints the selected compile subtree beneath the first test occurrence,
// then emits only a duplicate leaf beneath the compile parent.
func TestNativeMavenSharedSubtreePrintedOnlyBelowTestPath(t *testing.T) {
	for _, testFirst := range []bool{true, false} {
		t.Run(map[bool]string{true: "test first", false: "compile first"}[testFirst], func(t *testing.T) {
			selected := nativeFixture("app", "1", "",
				nativeFixture("test-parent", "1", "test",
					nativeFixture("shared", "2", "compile", nativeFixture("tail", "1", "compile"))),
				nativeFixture("runtime-parent", "1", "compile"))
			detailed := nativeFixture("app", "1", "",
				nativeFixture("test-parent", "1", "test",
					nativeFixture("shared", "2", "compile", nativeFixture("tail", "1", "compile"))),
				nativeFixture("runtime-parent", "1", "compile", nativeFixture("shared", "2", "compile")))
			if !testFirst {
				selected.Children[0], selected.Children[1] = selected.Children[1], selected.Children[0]
				detailed.Children[0], detailed.Children[1] = detailed.Children[1], detailed.Children[0]
			}
			graph := reconcileMavenTrees(selected, detailed, "pom.xml")
			graph.Build(false, model.Lan_Java)
			result := nativeResult(t, graph)
			if len(graph.Diagnostics) != 0 {
				t.Fatalf("shared graph was not verified: %+v", graph.Diagnostics)
			}
			view, err := result.ForScope(inventory.Scope{ExcludeDev: true})
			if err != nil {
				t.Fatal(err)
			}
			matches := inventory.ForMatching(view.Document)
			if len(matches.Components) != 3 {
				t.Fatalf("production candidates=%+v", matches.Components)
			}
			if err := inventory.ValidateReferences(view.Document); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeMavenMissingPathsRetainProductionFactsWithoutDirectEdges(t *testing.T) {
	selected := nativeFixture("app", "1", "",
		nativeFixture("test-parent", "1", "test",
			nativeFixture("shared", "2", "compile", nativeFixture("tail", "1", "compile"))),
		nativeFixture("runtime-parent", "1", "compile"))
	graph := reconcileMavenTrees(selected, nil, "pom.xml")
	graph.Build(false, model.Lan_Java)
	result := nativeResult(t, graph)
	view, err := result.ForScope(inventory.Scope{ExcludeDev: true})
	if err != nil {
		t.Fatal(err)
	}
	if view.Status != inventory.StatusPartial || len(inventory.ForMatching(view.Document).Components) != 3 {
		t.Fatalf("known production facts lost: %+v", view)
	}
	transitive := map[string]bool{}
	for _, node := range view.Document.Nodes {
		if node.Directness == inventory.DirectnessTransitive && !node.Project {
			transitive[node.ID] = true
		}
	}
	for _, relation := range view.Document.Relations {
		if transitive[relation.To] {
			t.Fatalf("unverified transitive path was invented: %+v", relation)
		}
	}
	direct, err := result.ForScope(inventory.Scope{ExcludeDev: true, DirectOnly: true})
	if err != nil || len(inventory.ForMatching(direct.Document).Components) != 1 {
		t.Fatalf("transitive facts promoted to direct: %+v %v", direct, err)
	}
}
