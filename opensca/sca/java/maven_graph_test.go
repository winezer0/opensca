package java

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/model"
)

func TestMavenRepeatedDependencyEdges(t *testing.T) {
	const app = `<project><groupId>g</groupId><artifactId>app</artifactId><version>1</version><dependencies><dependency><groupId>g</groupId><artifactId>a</artifactId><version>1</version></dependency><dependency><groupId>g</groupId><artifactId>b</artifactId><version>1</version></dependency></dependencies></project>`
	for _, scenario := range []string{"diamond", "conflict", "exclusion", "classifier", "cycle"} {
		t.Run(scenario, func(t *testing.T) {
			child := func(version, extra string) string {
				return `<dependencies><dependency><groupId>g</groupId><artifactId>c</artifactId><version>` + version + `</version>` + extra + `</dependency></dependencies>`
			}
			routes := map[string]string{
				"a:1": child("1", ""), "b:1": child("1", ""),
				"c:1": `<dependencies><dependency><groupId>g</groupId><artifactId>d</artifactId><version>1</version></dependency></dependencies>`,
				"c:2": "", "d:1": "",
			}
			want := []string{"a:1->c:1", "app:1->a:1", "app:1->b:1", "b:1->c:1", "c:1->d:1"}
			if scenario == "conflict" {
				routes["b:1"] = child("2", "")
			}
			if scenario == "exclusion" {
				routes["a:1"] = child("1", `<exclusions><exclusion><groupId>g</groupId><artifactId>d</artifactId></exclusion></exclusions>`)
				// Maven 3.9.11 selects a's occurrence at equal depth; b's
				// omitted occurrence cannot restore its excluded descendants.
				want = []string{"a:1->c:1", "app:1->a:1", "app:1->b:1", "b:1->c:1"}
			}
			if scenario == "classifier" {
				routes["b:1"] = child("1", `<classifier>tests</classifier>`)
				want = []string{"a:1->c:1", "app:1->a:1", "app:1->b:1", "b:1->c:1:tests", "c:1->d:1", "c:1:tests->d:1"}
			}
			if scenario == "cycle" {
				routes["d:1"] = `<dependencies><dependency><groupId>g</groupId><artifactId>c</artifactId><version>1</version></dependency></dependencies>`
			}
			getpom := func(dep PomDependency, _ ...[]Repository) *Pom {
				body, ok := routes[dep.ArtifactId+":"+dep.Version]
				if !ok {
					t.Errorf("unexpected POM %s", dep.GAV())
					return nil
				}
				return ReadPom(context.Background(), strings.NewReader(fmt.Sprintf(`<project><groupId>g</groupId><artifactId>%s</artifactId><version>%s</version>%s</project>`, dep.ArtifactId, dep.Version, body)))
			}
			ctx, diagnostics := model.WithDiagnostics(context.Background())
			root := parsePom(ctx, ReadPom(ctx, strings.NewReader(app)), getpom)
			got := mavenTestEdges(root)
			sort.Strings(want)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("edges=%v want=%v", got, want)
			}
			if (len(diagnostics.List()) > 0) != (scenario == "cycle") {
				t.Fatalf("diagnostics=%v", diagnostics.List())
			}
			if scenario == "diamond" && root.Children[0].Children[0] != root.Children[1].Children[0] {
				t.Fatal("identical expansion contexts did not share a node")
			}
			if scenario == "exclusion" {
				a, b := root.Children[0].Children[0], root.Children[1].Children[0]
				if a != b || len(a.Children) != 0 {
					t.Fatalf("omitted occurrence restored excluded descendants")
				}
			}
			root.Build(false, model.Lan_Java)
			if got := mavenTestEdges(root); !reflect.DeepEqual(got, want) {
				t.Fatalf("Build lost edges: %v", got)
			}
		})
	}
}

func TestClassifiedDescriptorSelfReference(t *testing.T) {
	for _, tc := range []struct {
		name, classifier, nestedClassifier, nestedVersion string
	}{
		{"direct variant", "win", "win", "1"},
		{"different variant", "win", "linux", "1"},
		{"mediated version", "win", "win", "2"},
		{"unresolved variant", "${unknown}", "win", "1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dep := func(classifier, version string) string {
				return `<dependency><groupId>g</groupId><artifactId>native</artifactId><version>` + version + `</version><classifier>` + classifier + `</classifier></dependency>`
			}
			ctx, diagnostics := model.WithDiagnostics(context.Background())
			app := ReadPom(ctx, strings.NewReader(`<project><groupId>g</groupId><artifactId>app</artifactId><version>1</version><dependencies>`+dep(tc.classifier, "1")+`</dependencies></project>`))
			getpom := func(d PomDependency, _ ...[]Repository) *Pom {
				body := ""
				if d.ArtifactId == "native" {
					body = `<dependencies>` + dep(tc.nestedClassifier, tc.nestedVersion) + `<dependency><groupId>g</groupId><artifactId>leaf</artifactId><version>1</version></dependency></dependencies>`
				}
				return ReadPom(ctx, strings.NewReader(`<project><groupId>g</groupId><artifactId>`+d.ArtifactId+`</artifactId><version>`+d.Version+`</version>`+body+`</project>`))
			}
			root := parsePom(ctx, app, getpom)
			edges := mavenTestEdges(root)
			if tc.classifier == "${unknown}" {
				if len(root.Children) == 0 {
					t.Fatal("unresolved declaration lost")
				}
				return
			}
			want := "native:1:" + tc.classifier + "->leaf:1"
			found := false
			for _, edge := range edges {
				found = found || edge == want
				if edge == "native:1:"+tc.classifier+"->native:1:"+tc.classifier {
					t.Fatal("self edge retained")
				}
			}
			if !found {
				t.Fatalf("leaf lost: %v", edges)
			}
			for _, diagnostic := range diagnostics.List() {
				if strings.Contains(fmt.Sprint(diagnostic), "cyclic Maven dependency") {
					t.Fatalf("false cycle: %v", diagnostic)
				}
			}
		})
	}
}

func mavenTestEdges(root *model.DepGraph) []string {
	key := func(n *model.DepGraph) string {
		k := n.Name + ":" + n.Version
		if n.Classifier != "" {
			k += ":" + n.Classifier
		}
		return k
	}
	set := map[string]bool{}
	root.ForEachNode(func(_ *model.DepGraph, n *model.DepGraph) bool {
		for _, c := range n.Children {
			set[key(n)+"->"+key(c)] = true
		}
		return true
	})
	var edges []string
	for edge := range set {
		edges = append(edges, edge)
	}
	sort.Strings(edges)
	return edges
}

func TestMavenSharedLayersExpandOnce(t *testing.T) {
	const levels = 8
	dependencies := func(level int) string {
		if level == levels {
			return ""
		}
		return fmt.Sprintf(`<dependencies><dependency><groupId>g</groupId><artifactId>a%d</artifactId><version>1</version></dependency><dependency><groupId>g</groupId><artifactId>b%d</artifactId><version>1</version></dependency></dependencies>`, level, level)
	}
	calls := 0
	getpom := func(dep PomDependency, _ ...[]Repository) *Pom {
		calls++
		var level int
		if _, err := fmt.Sscanf(dep.ArtifactId[1:], "%d", &level); err != nil {
			t.Fatal(err)
		}
		return ReadPom(context.Background(), strings.NewReader(fmt.Sprintf(`<project><groupId>g</groupId><artifactId>%s</artifactId><version>1</version>%s</project>`, dep.ArtifactId, dependencies(level+1))))
	}
	app := ReadPom(context.Background(), strings.NewReader(`<project><groupId>g</groupId><artifactId>app</artifactId><version>1</version>`+dependencies(0)+`</project>`))
	root := parsePom(context.Background(), app, getpom)
	if calls != 2*levels || len(mavenTestEdges(root)) != 2+4*(levels-1) {
		t.Fatalf("shared layers: reads=%d edges=%d", calls, len(mavenTestEdges(root)))
	}
}

func TestMavenDirectVersionWinsAndDevelopmentPathsStaySeparate(t *testing.T) {
	const app = `<project><groupId>g</groupId><artifactId>app</artifactId><version>1</version><dependencies><dependency><groupId>g</groupId><artifactId>dev</artifactId><version>1</version><scope>test</scope></dependency><dependency><groupId>g</groupId><artifactId>runtime</artifactId><version>1</version></dependency><dependency><groupId>g</groupId><artifactId>c</artifactId><version>2</version></dependency></dependencies></project>`
	getpom := func(dep PomDependency, _ ...[]Repository) *Pom {
		children := ""
		if dep.ArtifactId == "dev" || dep.ArtifactId == "runtime" {
			children = `<dependencies><dependency><groupId>g</groupId><artifactId>c</artifactId><version>1</version></dependency></dependencies>`
		}
		return ReadPom(context.Background(), strings.NewReader(fmt.Sprintf(`<project><groupId>g</groupId><artifactId>%s</artifactId><version>%s</version>%s</project>`, dep.ArtifactId, dep.Version, children)))
	}
	root := parsePom(context.Background(), ReadPom(context.Background(), strings.NewReader(app)), getpom)
	if root.Children[0].Children[0] != root.Children[2] || root.Children[1].Children[0] != root.Children[2] || root.Children[2].Develop || !root.Children[2].Direct {
		t.Fatal("effective direct node or incoming references lost")
	}
	root.Build(false, model.Lan_Java)
	if len(root.Children[0].Children) != 1 || root.Children[0].Children[0] != root.Children[2] || root.Children[1].Children[0].Version != "2" || !root.Children[1].Children[0].Direct || root.Children[1].Children[0].Develop {
		t.Fatal("nearest/direct mediation or development context lost")
	}
	root.RemoveDevelop()
	want := []string{"app:1->c:2", "app:1->runtime:1", "runtime:1->c:2"}
	if got := mavenTestEdges(root); !reflect.DeepEqual(got, want) {
		t.Fatalf("runtime graph after dev filtering=%v", got)
	}
}

func TestMavenMissingVersionDoesNotBorrowAnotherPathsVersion(t *testing.T) {
	const app = `<project><groupId>g</groupId><artifactId>app</artifactId><version>1</version><dependencies><dependency><groupId>g</groupId><artifactId>a</artifactId><version>1</version></dependency><dependency><groupId>g</groupId><artifactId>c</artifactId><version>2</version></dependency></dependencies></project>`
	getpom := func(dep PomDependency, _ ...[]Repository) *Pom {
		children := ""
		if dep.ArtifactId == "a" {
			children = `<dependencies><dependency><groupId>g</groupId><artifactId>c</artifactId></dependency></dependencies>`
		}
		return ReadPom(context.Background(), strings.NewReader(fmt.Sprintf(`<project><groupId>g</groupId><artifactId>%s</artifactId><version>%s</version>%s</project>`, dep.ArtifactId, dep.Version, children)))
	}
	ctx, diagnostics := model.WithDiagnostics(context.Background())
	root := parsePom(ctx, ReadPom(ctx, strings.NewReader(app)), getpom)
	if got := mavenTestEdges(root); !reflect.DeepEqual(got, []string{"a:1->c:", "app:1->a:1", "app:1->c:2"}) {
		t.Fatalf("unresolved identity/edge lost or borrowed another version: %v", got)
	}
	if !reflect.DeepEqual(diagnostics.List(), []string{"unresolved Maven dependency: g:c:"}) {
		t.Fatalf("missing-version diagnostic lost: %v", diagnostics.List())
	}
}

func TestMavenMissingDirectVersionKeepsConcreteTransitivePath(t *testing.T) {
	ctx := context.Background()
	root := ReadPom(ctx, strings.NewReader(`<project><groupId>g</groupId><artifactId>app</artifactId><version>1</version><dependencies><dependency><groupId>g</groupId><artifactId>c</artifactId></dependency><dependency><groupId>g</groupId><artifactId>a</artifactId><version>1</version></dependency></dependencies></project>`))
	graph := parsePom(ctx, root, func(dep PomDependency, _ ...[]Repository) *Pom {
		body := ""
		if dep.ArtifactId == "a" {
			body = `<dependencies><dependency><groupId>g</groupId><artifactId>c</artifactId><version>2</version></dependency></dependencies>`
		}
		return ReadPom(ctx, strings.NewReader(fmt.Sprintf(`<project><groupId>g</groupId><artifactId>%s</artifactId><version>%s</version>%s</project>`, dep.ArtifactId, dep.Version, body)))
	})
	if got := mavenTestEdges(graph); !reflect.DeepEqual(got, []string{"a:1->c:2", "app:1->a:1", "app:1->c:"}) {
		t.Fatalf("independent version facts lost: %v", got)
	}
}

func TestMavenDuplicateImportedBOMKeepsFirstImport(t *testing.T) {
	for _, versions := range [][2]string{{"2", "3"}, {"3", "2"}} {
		t.Run(versions[0]+"_then_"+versions[1], func(t *testing.T) {
			ctx := context.Background()
			imp := func(v string) string {
				return `<dependency><groupId>g</groupId><artifactId>bom</artifactId><version>` + v + `</version><type>pom</type><scope>import</scope></dependency>`
			}
			root := ReadPom(ctx, strings.NewReader(`<project><groupId>g</groupId><artifactId>app</artifactId><version>1</version><dependencyManagement><dependencies>`+imp(versions[0])+imp(versions[1])+`</dependencies></dependencyManagement><dependencies><dependency><groupId>g</groupId><artifactId>c</artifactId></dependency></dependencies></project>`))
			graph := parsePom(ctx, root, func(dep PomDependency, _ ...[]Repository) *Pom {
				body := ""
				if dep.ArtifactId == "bom" {
					body = `<dependencyManagement><dependencies><dependency><groupId>g</groupId><artifactId>c</artifactId><version>` + dep.Version + `</version></dependency></dependencies></dependencyManagement>`
				}
				return ReadPom(ctx, strings.NewReader(fmt.Sprintf(`<project><groupId>g</groupId><artifactId>%s</artifactId><version>%s</version>%s</project>`, dep.ArtifactId, dep.Version, body)))
			})
			if len(graph.Children) != 1 || graph.Children[0].Version != versions[0] {
				t.Fatalf("duplicate BOM winner=%+v", graph.Children)
			}
		})
	}
}
