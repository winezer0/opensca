package java

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/endpoint"
	"github.com/winezer0/opensca/v3/opensca/model"
)

func rangeDependency(name, version string) string {
	return `<dependency><groupId>g</groupId><artifactId>` + name + `</artifactId><version>` + version + `</version></dependency>`
}

func rangePom(name, version, dependencies string) string {
	return `<project><groupId>g</groupId><artifactId>` + name + `</artifactId><version>` + version + `</version><dependencies>` + dependencies + `</dependencies></project>`
}

func rangeContext(t *testing.T, versions []string) (context.Context, *model.Diagnostics) {
	t.Helper()
	path := t.TempDir()
	if versions != nil {
		directory := filepath.Join(path, "g", "target")
		if err := os.MkdirAll(directory, 0700); err != nil {
			t.Fatal(err)
		}
		body := `<metadata><groupId>g</groupId><artifactId>target</artifactId><versioning><versions>`
		for _, version := range versions {
			body += `<version>` + version + `</version>`
		}
		body += `</versions></versioning></metadata>`
		if err := os.WriteFile(filepath.Join(directory, "maven-metadata-local.xml"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	ctx := common.WithRuntime(context.Background(), common.TaskRuntime{Offline: true})
	ctx = WithConfig(ctx, Config{LocalRepository: path})
	return model.WithDiagnostics(ctx)
}

// Expected selections were checked with Maven 3.9.9 dependency:tree against a
// file repository containing exactly these versions and the same bridge range.
func TestMavenDirectVersionWithTransitiveRange(t *testing.T) {
	for _, tc := range []struct{ name, declaration, want string }{
		{"ordinary", "33.7.2-jre", "33.7.2-jre"},
		{"strict", "[33.7.2-jre]", "33.7.2-jre"},
		{"outside range", "9.0", "33.8.0-jre"},
	} {
		for _, reversed := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/reverse=%t", tc.name, reversed), func(t *testing.T) {
				ctx, diagnostics := rangeContext(t, []string{"9.0", "33.7.2-jre", "33.8.0-jre"})
				deps := rangeDependency("target", tc.declaration) + rangeDependency("bridge", "1")
				if reversed {
					deps = rangeDependency("bridge", "1") + rangeDependency("target", tc.declaration)
				}
				get := func(dep PomDependency, _ ...[]Repository) *Pom {
					children := ""
					if dep.ArtifactId == "bridge" {
						children = rangeDependency("target", "[10.+,)")
					}
					return ReadPom(ctx, strings.NewReader(rangePom(dep.ArtifactId, dep.Version, children)))
				}
				graph := parsePom(ctx, ReadPom(ctx, strings.NewReader(rangePom("app", "1", deps))), get)
				count := 0
				graph.ForEachNode(func(_, node *model.DepGraph) bool {
					if node.Name == "target" {
						count++
						if node.Version != tc.want {
							t.Errorf("version=%s want=%s", node.Version, tc.want)
						}
					}
					return true
				})
				if count != 1 || len(diagnostics.List()) != 0 {
					t.Fatalf("targets=%d diagnostics=%v", count, diagnostics.List())
				}
			})
		}
	}
}

func TestMavenHardRequirementsAndSelectedSubgraph(t *testing.T) {
	for _, scenario := range []struct {
		name, left, right, want string
		catalog                 []string
		issue                   bool
	}{
		{"hard pin", "[2]", "1", "2", nil, false},
		{"intersection", "[1,4)", "[2,3]", "3", []string{"1", "2", "3", "4"}, false},
		{"union", "(,1],[3,)", "[2,4)", "3", []string{"1", "2", "3", "4"}, false},
		{"qualifiers", "[1,2)", "[1,)", "1.5", []string{"1", "1.5-rc1", "1.5", "2"}, false},
		{"ordinary version satisfies range", "1.5", "[1,2)", "1.5", []string{"1", "1.5", "1.9"}, false},
		{"ordinary version outside range", "1", "[2,4)", "3", []string{"1", "2", "3"}, false},
		{"guava literal plus lower bound", "33.7.2-jre", "[10.+,)", "33.7.2-jre", []string{"33.7.2-jre", "33.8.0-jre"}, false},
		{"pin conflict", "[2]", "[3]", "", nil, true},
		{"empty intersection", "[1,2)", "[3,4)", "", []string{"1", "2", "3"}, true},
		{"ordinary preference needs no catalog", "[1,3]", "1", "1", nil, false},
		{"unavailable catalog", "[2,3]", "1", "", nil, true},
		{"malformed", "[broken", "1", "", nil, true},
	} {
		for _, reversed := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/reverse=%t", scenario.name, reversed), func(t *testing.T) {
				ctx, diagnostics := rangeContext(t, scenario.catalog)
				left, right := rangeDependency("left", "1"), rangeDependency("right", "1")
				if reversed {
					left, right = right, left
				}
				routes := map[string]string{"left:1": rangeDependency("target", scenario.left), "right:1": rangeDependency("target", scenario.right)}
				get := func(dep PomDependency, _ ...[]Repository) *Pom {
					if strings.ContainsAny(dep.Version, "[](),") {
						t.Fatalf("constraint fetched as concrete POM: %s", dep.GAV())
					}
					body := routes[dep.ArtifactId+":"+dep.Version]
					if dep.ArtifactId == "target" {
						body = rangeDependency("leaf"+dep.Version, "1")
					}
					return ReadPom(ctx, strings.NewReader(rangePom(dep.ArtifactId, dep.Version, body)))
				}
				input := ReadPom(ctx, strings.NewReader(rangePom("app", "1", left+right)))
				graph := parsePom(ctx, input, get)
				var targets []*model.DepGraph
				graph.ForEachNode(func(_, n *model.DepGraph) bool {
					if n.Name == "target" {
						targets = append(targets, n)
					}
					if strings.HasPrefix(n.Name, "leaf") && n.Name != "leaf"+scenario.want {
						t.Errorf("stale descendant: %s", n.Name)
					}
					return true
				})
				if len(targets) == 0 {
					t.Fatal("missing constrained identity")
				}
				for _, target := range targets {
					if target.Version != scenario.want {
						t.Fatalf("target=%s want=%s", target.Version, scenario.want)
					}
					if scenario.want == "" && (target.VersionSource != model.VersionSourceUnresolved || len(target.Children) != 0) {
						t.Fatalf("conflict graph: %#v", target)
					}
					if scenario.want != "" && (target.VersionSource != model.VersionSourceResolved || len(target.Children) != 1) {
						t.Fatalf("resolved graph: %#v", target)
					}
				}
				if (len(diagnostics.List()) > 0) != scenario.issue {
					t.Fatalf("diagnostics=%v", diagnostics.List())
				}
				expanded := endpoint.Expand(ctx, graph, nil)
				if len(expanded) != 1 || !reflect.DeepEqual(mavenTestEdges(graph), mavenTestEdges(expanded[0])) {
					t.Fatal("post-resolution audit changed native edges")
				}
				if input.Dependencies[0].Version != "1" {
					t.Fatal("source model mutated")
				}
			})
		}
	}
}

func TestMavenRebuildRemovesAbandonedConstraints(t *testing.T) {
	ctx, diagnostics := rangeContext(t, nil)
	routes := map[string]string{
		"app:1":    rangeDependency("left", "1") + rangeDependency("right", "1"),
		"left:1":   rangeDependency("target", "1"),
		"right:1":  rangeDependency("target", "[2]"),
		"target:1": rangeDependency("old", "[3]"),
		"target:2": rangeDependency("fresh", "1"),
	}
	get := func(dep PomDependency, _ ...[]Repository) *Pom {
		return ReadPom(ctx, strings.NewReader(rangePom(dep.ArtifactId, dep.Version, routes[dep.ArtifactId+":"+dep.Version])))
	}
	graph := parsePom(ctx, get(PomDependency{ArtifactId: "app", Version: "1"}), get)
	graph.ForEachNode(func(_, n *model.DepGraph) bool {
		if n.Name == "old" {
			t.Fatal("abandoned subgraph survived")
		}
		return true
	})
	if len(diagnostics.List()) != 0 {
		t.Fatalf("obsolete constraint diagnostic: %v", diagnostics.List())
	}
}

func TestMavenNonconvergingRequirementsStayUnresolved(t *testing.T) {
	ctx, diagnostics := rangeContext(t, nil)
	routes := map[string]string{"app:1": rangeDependency("target", "1"), "target:1": rangeDependency("bridge", "1"), "bridge:1": rangeDependency("target", "[2]")}
	get := func(dep PomDependency, _ ...[]Repository) *Pom {
		return ReadPom(ctx, strings.NewReader(rangePom(dep.ArtifactId, dep.Version, routes[dep.ArtifactId+":"+dep.Version])))
	}
	graph := parsePom(ctx, get(PomDependency{ArtifactId: "app", Version: "1"}), get)
	if len(graph.Children) != 1 || graph.Children[0].Version != "" || len(graph.Children[0].Children) != 0 {
		t.Fatalf("transient graph survived: %v", mavenTestEdges(graph))
	}
	if !strings.Contains(strings.Join(diagnostics.List(), ";"), mavenMediationUnstable) {
		t.Fatalf("diagnostics=%v", diagnostics.List())
	}
}

func TestMavenVersionlessVariantsKeepDeclaredEdges(t *testing.T) {
	ctx, diagnostics := rangeContext(t, nil)
	children := strings.Replace(rangeDependency("native", ""), "</dependency>", "<type>test-jar</type><classifier>linux</classifier></dependency>", 1)
	children += strings.Replace(rangeDependency("native", "${unknown.version}"), "</dependency>", "<type>test-jar</type><classifier>osx</classifier></dependency>", 1)
	graph := parsePom(ctx, ReadPom(ctx, strings.NewReader(rangePom("app", "1", children))), func(dep PomDependency, _ ...[]Repository) *Pom {
		t.Fatalf("unresolved version fetched: %s", dep.GAV())
		return nil
	})
	graph.Build(false, model.Lan_Java)
	if len(graph.Children) != 2 || len(diagnostics.List()) != 2 {
		t.Fatalf("children=%d diagnostics=%v", len(graph.Children), diagnostics.List())
	}
	for _, node := range graph.Children {
		if node.Version != "" || node.VersionSource != model.VersionSourceUnresolved || len(node.Children) != 0 || model.QualifiedPurl(node.Vendor, node.Name, node.Version, node.Language, node.PackageType, node.Classifier) != "pkg:maven/g/native?classifier="+node.Classifier+"&type=test-jar" {
			t.Fatalf("unknown qualified identity: %+v", node)
		}
	}
}
