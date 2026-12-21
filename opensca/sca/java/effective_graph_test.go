package java

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/model"
)

// These inventories follow Maven 3.9.11, including first declaration at
// equal depth and exclusion context of the selected occurrence.
func TestMavenEffectiveGraphExclusionMediation(t *testing.T) {
	dep := func(name, extra string) string {
		return `<dependency><groupId>g</groupId><artifactId>` + name + `</artifactId><version>1</version>` + extra + `</dependency>`
	}
	exclude := `<exclusions><exclusion><groupId>g</groupId><artifactId>leaf</artifactId></exclusion></exclusions>`
	for _, tc := range []struct {
		name, roots string
		wantLeaf    bool
	}{
		{"direct excluded first", dep("shared", exclude) + dep("open", ""), false},
		{"direct excluded last", dep("open", "") + dep("shared", exclude), false},
		{"same depth excluded first", dep("restricted", "") + dep("open", ""), false},
		{"same depth open first", dep("open", "") + dep("restricted", ""), true},
		{"test first scope promoted", dep("restricted", `<scope>test</scope>`) + dep("open", ""), false},
		{"unexcluded control", dep("shared", "") + dep("open", ""), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			poms := map[string]string{"restricted": dep("shared", exclude), "open": dep("shared", ""), "shared": dep("leaf", ""), "leaf": ""}
			pom := func(name, deps string) *Pom {
				return ReadPom(context.Background(), strings.NewReader(fmt.Sprintf(`<project><groupId>g</groupId><artifactId>%s</artifactId><version>1</version><dependencies>%s</dependencies></project>`, name, deps)))
			}
			root := parsePom(context.Background(), pom("app", tc.roots), func(d PomDependency, _ ...[]Repository) *Pom { return pom(d.ArtifactId, poms[d.ArtifactId]) })
			found := false
			for _, edge := range mavenTestEdges(root) {
				found = found || strings.Contains(edge, "leaf:1")
			}
			if found != tc.wantLeaf {
				t.Fatalf("leaf present=%t, want=%t", found, tc.wantLeaf)
			}
		})
	}
}

func TestMavenEffectiveGraphDropsOmittedConstraintsAndDiagnostics(t *testing.T) {
	dep := func(name, version, extra string) string {
		return `<dependency><groupId>g</groupId><artifactId>` + name + `</artifactId><version>` + version + `</version>` + extra + `</dependency>`
	}
	exclude := `<exclusions><exclusion><groupId>g</groupId><artifactId>leaf</artifactId></exclusion><exclusion><groupId>g</groupId><artifactId>missing</artifactId></exclusion></exclusions>`
	pom := func(name, children string) *Pom {
		return ReadPom(context.Background(), strings.NewReader(fmt.Sprintf(`<project><groupId>g</groupId><artifactId>%s</artifactId><version>1</version><dependencies>%s</dependencies></project>`, name, children)))
	}
	ctx, diagnostics := model.WithDiagnostics(context.Background())
	root := parsePom(ctx, pom("app", dep("shared", "1", exclude)+dep("open", "1", "")+dep("leaf", "1", "")), func(d PomDependency, _ ...[]Repository) *Pom {
		switch d.ArtifactId {
		case "shared":
			return pom("shared", dep("leaf", "[3]", "")+dep("missing", "1", ""))
		case "open":
			return pom("open", dep("shared", "1", ""))
		case "leaf":
			if d.Version != "1" {
				t.Errorf("omitted descendant forced version %s", d.Version)
			}
			return pom("leaf", "")
		default:
			t.Errorf("omitted metadata was requested: %s", d.GAV())
			return nil
		}
	})
	if got := root.Children[2]; got.Name != "leaf" || got.Version != "1" {
		t.Fatalf("independent root changed: %+v", got)
	}
	if len(diagnostics.List()) != 0 {
		t.Fatalf("omitted path produced diagnostics: %v", diagnostics.List())
	}
}

func TestMavenEffectiveGraphSharedProductionDescendantsSurviveFiltering(t *testing.T) {
	const app = `<project><groupId>g</groupId><artifactId>app</artifactId><version>1</version><dependencies><dependency><groupId>g</groupId><artifactId>tests</artifactId><version>1</version><scope>test</scope></dependency><dependency><groupId>g</groupId><artifactId>prod</artifactId><version>1</version></dependency></dependencies></project>`
	root := parsePom(context.Background(), ReadPom(context.Background(), strings.NewReader(app)), func(d PomDependency, _ ...[]Repository) *Pom {
		child := ""
		if d.ArtifactId == "tests" || d.ArtifactId == "prod" {
			child = "shared"
		} else if d.ArtifactId == "shared" {
			child = "leaf"
		}
		children := ""
		if child != "" {
			children = `<dependencies><dependency><groupId>g</groupId><artifactId>` + child + `</artifactId><version>1</version></dependency></dependencies>`
		}
		return ReadPom(context.Background(), strings.NewReader(fmt.Sprintf(`<project><groupId>g</groupId><artifactId>%s</artifactId><version>1</version>%s</project>`, d.ArtifactId, children)))
	})
	root.Build(false, model.Lan_Java)
	root.RemoveDevelop()
	want := []string{"app:1->prod:1", "prod:1->shared:1", "shared:1->leaf:1"}
	if got := mavenTestEdges(root); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("effective production edges=%v, want=%v", got, want)
	}
}

func TestMavenEffectiveGraphDirectScopeIsAuthoritative(t *testing.T) {
	root := &model.DepGraph{Name: "app"}
	state := mavenGraphState{root: root, ctx: context.Background()}
	shared, _ := state.attach(root, &Pom{}, &PomDependency{GroupId: "g", ArtifactId: "shared", Version: "1", Scope: mavenScopeTest}, "1")
	prod, _ := state.attach(root, &Pom{}, &PomDependency{GroupId: "g", ArtifactId: "prod", Version: "1", Scope: mavenScopeCompile}, "1")
	alias, _ := state.attach(prod, &Pom{}, &PomDependency{GroupId: "g", ArtifactId: "shared", Version: "1", Scope: mavenScopeCompile}, "1")
	state.finalizeScopes()
	if shared != alias || !shared.Develop {
		t.Fatal("transitive scope overrode the direct test declaration")
	}
}

func TestMavenEffectiveGraphHardRangeSelectsExpansionOccurrence(t *testing.T) {
	exclude := `<exclusions><exclusion><groupId>g</groupId><artifactId>leaf</artifactId></exclusion></exclusions>`
	for _, tc := range []struct {
		name, directVersion, directExtra, transitiveExtra string
		wantLeaf                                          bool
	}{
		{"rejected direct exclusion", "1", exclude, "", true},
		{"selected transitive exclusion", "1", "", exclude, false},
		{"compatible direct range", "[1,2]", exclude, "", false},
		{"rejected direct test scope", "1", exclude + `<scope>test</scope>`, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, diagnostics := rangeContext(t, []string{"1", "2"})
			dep := func(name, version, extra string) string {
				return strings.Replace(rangeDependency(name, version), "</dependency>", extra+"</dependency>", 1)
			}
			routes := map[string]string{
				"app:1":    dep("target", tc.directVersion, tc.directExtra) + dep("parent", "1", ""),
				"parent:1": dep("target", "[2]", tc.transitiveExtra),
				"target:2": dep("leaf", "1", ""),
			}
			get := func(d PomDependency, _ ...[]Repository) *Pom {
				return ReadPom(ctx, strings.NewReader(rangePom(d.ArtifactId, d.Version, routes[d.ArtifactId+":"+d.Version])))
			}
			root := parsePom(ctx, get(PomDependency{ArtifactId: "app", Version: "1"}), get)
			found := false
			root.ForEachNode(func(_, n *model.DepGraph) bool {
				found = found || n.Name == "leaf"
				if n.Name == "target" && n.Version != "2" {
					t.Fatalf("wrong selected version: %+v", n)
				}
				if tc.name == "rejected direct test scope" && (n.Name == "target" || n.Name == "leaf") && !n.Develop {
					t.Fatalf("direct scope lost during version mediation: %+v", n)
				}
				return true
			})
			if found != tc.wantLeaf {
				t.Fatalf("leaf present=%t, want=%t", found, tc.wantLeaf)
			}
			if len(diagnostics.List()) != 0 {
				t.Fatalf("unexpected diagnostics: %v", diagnostics.List())
			}
		})
	}
}
