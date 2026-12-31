package java

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/winezer0/opensca/v4/opensca/model"
)

func TestMavenAuditScopePaths(t *testing.T) {
	for _, scope := range []string{"compile", "runtime", "provided", "test", "system"} {
		t.Run(scope, func(t *testing.T) {
			app := fmt.Sprintf(`<project><groupId>g</groupId><artifactId>app</artifactId><version>1</version><dependencies><dependency><groupId>g</groupId><artifactId>a</artifactId><version>1</version><scope>%s</scope><optional>true</optional></dependency></dependencies></project>`, scope)
			reads := 0
			root := parsePom(context.Background(), ReadPom(context.Background(), strings.NewReader(app)), func(dep PomDependency, _ ...[]Repository) *Pom {
				reads++
				children := ""
				if dep.ArtifactId == "a" {
					children = `<dependencies><dependency><groupId>g</groupId><artifactId>b</artifactId><version>1</version></dependency><dependency><groupId>g</groupId><artifactId>hidden</artifactId><version>1</version><optional>true</optional></dependency></dependencies>`
				}
				return ReadPom(context.Background(), strings.NewReader(fmt.Sprintf(`<project><groupId>g</groupId><artifactId>%s</artifactId><version>1</version>%s</project>`, dep.ArtifactId, children)))
			})
			if len(root.Children) != 1 {
				t.Fatalf("root declaration omitted: %+v", root.Children)
			}
			a := root.Children[0]
			if a.Develop != (scope == "test") {
				t.Fatal("provided/optional misclassified as development")
			}
			if scope == "system" {
				if reads != 0 || len(a.Children) != 0 {
					t.Fatal("system dependency queried remotely")
				}
				return
			}
			if len(a.Children) != 1 || a.Children[0].Name != "b" {
				t.Fatalf("transitive optional handling: %+v", a.Children)
			}
			if got := a.Children[0].Expand.(*Pom).Scope; got != scope {
				t.Fatalf("effective scope=%s want=%s", got, scope)
			}
		})
	}
}

func TestMavenTransitiveScopeExclusions(t *testing.T) {
	root, owner := &Pom{}, &Pom{}
	for _, scope := range []string{"provided", "test", "system", "import"} {
		t.Run(scope, func(t *testing.T) {
			if prepareMavenDependency(root, owner, &PomDependency{Scope: scope}, nil, nil) != nil {
				t.Fatalf("transitive %s retained", scope)
			}
		})
	}
}

func TestMavenSystemParentDoesNotExpand(t *testing.T) {
	root, owner := &Pom{}, &Pom{PomDependency: PomDependency{Scope: mavenScopeSystem}}
	if prepareMavenDependency(root, owner, &PomDependency{GroupId: "g", ArtifactId: "child", Version: "1"}, nil, nil) != nil {
		t.Fatal("system owner contributed transitive dependencies")
	}
}

func TestMavenArtifactDefaultClassifier(t *testing.T) {
	for typ, classifier := range map[string]string{"test-jar": "tests", "java-source": "sources", "javadoc": "javadoc", "ejb-client": "client"} {
		t.Run(typ, func(t *testing.T) {
			dep := &PomDependency{GroupId: "g", ArtifactId: "a", Type: typ}
			explicit := *dep
			explicit.Classifier = classifier
			if dep.Index2() != explicit.Index2() {
				t.Fatal("implicit classifier uses a different management identity")
			}
			root := &Pom{}
			got := prepareMavenDependency(root, root, dep, nil, nil)
			if got.Classifier != classifier || dep.Classifier != "" {
				t.Fatalf("defaults or immutability: %+v", got)
			}
		})
	}
}

func TestMavenSharedScopeReferencesUseEffectiveScope(t *testing.T) {
	const app = `<project><groupId>g</groupId><artifactId>app</artifactId><version>1</version><dependencies><dependency><groupId>g</groupId><artifactId>a</artifactId><version>1</version><scope>provided</scope></dependency><dependency><groupId>g</groupId><artifactId>b</artifactId><version>1</version><scope>runtime</scope></dependency></dependencies></project>`
	root := parsePom(context.Background(), ReadPom(context.Background(), strings.NewReader(app)), func(dep PomDependency, _ ...[]Repository) *Pom {
		children := ""
		if dep.ArtifactId == "a" || dep.ArtifactId == "b" {
			children = `<dependencies><dependency><groupId>g</groupId><artifactId>shared</artifactId><version>1</version></dependency></dependencies>`
		}
		return ReadPom(context.Background(), strings.NewReader(fmt.Sprintf(`<project><groupId>g</groupId><artifactId>%s</artifactId><version>1</version>%s</project>`, dep.ArtifactId, children)))
	})
	left, right := root.Children[0].Children[0], root.Children[1].Children[0]
	if left != right || left.Expand.(*Pom).Scope != "runtime" {
		t.Fatal("shared references did not use Maven's effective runtime scope")
	}
}

func TestMavenNativeProvidedIsAuditable(t *testing.T) {
	tree := &nativeMavenTree{Group: "g", Name: "app", Type: "jar", Version: "1", Children: []*nativeMavenTree{
		{Group: "g", Name: "a", Type: "jar", Version: "1", Scope: mavenScopeProvided},
		{Group: "g", Name: "b", Type: "test-jar", Classifier: "tests", Version: "1", Scope: mavenScopeTest},
	}}
	root := reconcileMavenTrees(tree, tree, "pom.xml")
	if root == nil || len(root.Children) != 2 || root.Children[0].Develop || !root.Children[1].Develop || root.Children[1].Classifier != "tests" {
		t.Fatalf("native scope/default identity lost: %+v", root)
	}
}

func TestMavenRootManagementDoesNotInjectTransitiveOptional(t *testing.T) {
	root, owner := &Pom{}, &Pom{}
	dep := &PomDependency{GroupId: "g", ArtifactId: "a", Version: "1"}
	managed := &PomDependency{GroupId: "g", ArtifactId: "a", Version: "2", Optional: true}
	got := prepareMavenDependency(root, owner, dep, nil, map[string]*PomDependency{dep.Index2(): managed})
	if got == nil || got.Optional || got.Version != "2" {
		t.Fatalf("root management removed consumer dependency: %+v", got)
	}
}

func TestMavenCycleAcrossScopeContextsIsRejected(t *testing.T) {
	ctx, diagnostics := model.WithDiagnostics(context.Background())
	root := &model.DepGraph{Name: "app"}
	state := mavenGraphState{ctx: ctx, root: root, forced: map[string]string{}}
	parent, ok := state.attach(root, &Pom{}, &PomDependency{GroupId: "g", ArtifactId: "a", Version: "1", Scope: "provided"}, "1")
	if !ok {
		t.Fatal("initial declaration missing")
	}
	child, expanded := state.attach(parent, &Pom{}, &PomDependency{GroupId: "g", ArtifactId: "a", Version: "1", Scope: "runtime"}, "1")
	if child != nil || expanded || len(parent.Children) != 0 || len(diagnostics.List()) != 1 {
		t.Fatal("identity cycle survived different scopes")
	}
}
