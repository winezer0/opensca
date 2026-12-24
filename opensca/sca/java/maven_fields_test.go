package java

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestMavenInheritedFieldsKeepChildDeclaration(t *testing.T) {
	parent := ReadPom(context.Background(), strings.NewReader(`<project><groupId>g</groupId><artifactId>parent</artifactId><version>1</version><dependencies><dependency><groupId>g</groupId><artifactId>a</artifactId><version>2</version><scope>provided</scope><optional>true</optional></dependency></dependencies></project>`))
	child := ReadPom(context.Background(), strings.NewReader(`<project><artifactId>child</artifactId><parent><groupId>g</groupId><artifactId>parent</artifactId><version>1</version></parent><dependencies><dependency><groupId>g</groupId><artifactId>a</artifactId><scope>compile</scope><optional>false</optional></dependency></dependencies></project>`))
	inheritPom(child, func(_ PomDependency, _ ...[]Repository) *Pom { return cloneMavenModel(parent) })
	dep := child.Dependencies[0]
	if len(child.Dependencies) != 1 || dep.Version != "2" || dep.Scope != "compile" || dep.Optional {
		t.Fatalf("child fields lost: %+v", dep)
	}
	if parent.Dependencies[0].Scope != "provided" || !parent.Dependencies[0].Optional {
		t.Fatal("parent modified")
	}
}

func TestMavenOptionalPresenceSurvivesManagement(t *testing.T) {
	for _, optional := range []string{"", "<optional>false</optional>", "<optional>true</optional>"} {
		t.Run(optional, func(t *testing.T) {
			pom := ReadPom(context.Background(), strings.NewReader(fmt.Sprintf(`<project><groupId>g</groupId><artifactId>root</artifactId><version>1</version><dependencyManagement><dependencies><dependency><groupId>g</groupId><artifactId>a</artifactId><version>2</version><scope>runtime</scope><optional>true</optional></dependency></dependencies></dependencyManagement><dependencies><dependency><groupId>g</groupId><artifactId>a</artifactId><version>1</version>%s</dependency></dependencies></project>`, optional)))
			declaration := pom.Dependencies[0]
			got := prepareMavenDependency(pom, pom, declaration, map[string]*PomDependency{declaration.Index2(): pom.DependencyManagement[0]}, nil)
			if optional == "<optional>true</optional>" {
				if got == nil || !got.Optional {
					t.Fatalf("root optional declaration was lost: %+v", got)
				}
				return
			}
			if got == nil || got.Optional || got.Version != "1" || got.Scope != "runtime" {
				t.Fatalf("explicit false/version lost: %+v", got)
			}
			if declaration.Scope != "" {
				t.Fatal("source declaration changed")
			}
		})
	}
}

func TestMavenInheritedDependencyReachesGraph(t *testing.T) {
	parent := ReadPom(context.Background(), strings.NewReader(`<project><groupId>g</groupId><artifactId>parent</artifactId><version>1</version><dependencies><dependency><groupId>g</groupId><artifactId>a</artifactId><version>2</version><scope>provided</scope></dependency></dependencies></project>`))
	child := ReadPom(context.Background(), strings.NewReader(`<project><artifactId>child</artifactId><parent><groupId>g</groupId><artifactId>parent</artifactId><version>1</version></parent><dependencies><dependency><groupId>g</groupId><artifactId>a</artifactId><scope>compile</scope></dependency></dependencies></project>`))
	graph := parsePom(context.Background(), child, func(dep PomDependency, _ ...[]Repository) *Pom {
		if dep.ArtifactId == "parent" {
			return cloneMavenModel(parent)
		}
		return &Pom{PomDependency: dep, Properties: PomProperties{}}
	})
	if len(graph.Children) != 1 || graph.Children[0].Version != "2" {
		t.Fatalf("inherited dependency missing: %+v", graph)
	}
}

func TestMavenManagementKeepsDeclaredFields(t *testing.T) {
	root, owner := &Pom{}, &Pom{}
	dep := &PomDependency{GroupId: "g", ArtifactId: "a", Version: "1", Scope: "runtime", Type: "jar", Classifier: "linux"}
	managed := &PomDependency{GroupId: "g", ArtifactId: "a", Version: "2", Type: "jar", Classifier: "linux"}
	got := prepareMavenDependency(root, owner, dep, nil, map[string]*PomDependency{dep.Index2(): managed})
	if got == nil || got.Version != "2" || got.Scope != "runtime" || got.Type != "jar" || got.Classifier != "linux" || dep.Version != "1" {
		t.Fatalf("management lost declaration: %+v", got)
	}
}

func TestMavenFieldMergeUnionsExclusionsWithoutAliasing(t *testing.T) {
	child := &PomDependency{GroupId: "g", ArtifactId: "a", Exclusions: []*PomDependency{{GroupId: "g", ArtifactId: "x"}}}
	parent := &PomDependency{GroupId: "g", ArtifactId: "a", Version: "2", Exclusions: []*PomDependency{{GroupId: "g", ArtifactId: "x"}, {GroupId: "g", ArtifactId: "y"}}}
	got := mergeMavenFields(child, parent)
	if len(got.Exclusions) != 2 {
		t.Fatalf("exclusions: %+v", got.Exclusions)
	}
	got.Exclusions[0].ArtifactId = "changed"
	if child.Exclusions[0].ArtifactId != "x" || parent.Exclusions[0].ArtifactId != "x" {
		t.Fatal("source exclusions changed")
	}
}

func TestMavenActiveProfileKeepsExplicitOptionalFalse(t *testing.T) {
	pom := ReadPom(context.Background(), strings.NewReader(`<project><groupId>g</groupId><artifactId>root</artifactId><version>1</version><profiles><profile><id>default</id><activation><activeByDefault>true</activeByDefault></activation><dependencies><dependency><groupId>g</groupId><artifactId>a</artifactId><optional>false</optional></dependency></dependencies></profile></profiles></project>`))
	got := mergeMavenFields(pom.Dependencies[0], &PomDependency{Version: "2", Optional: true})
	if got.Optional || got.Version != "2" {
		t.Fatalf("profile presence lost: %+v", got)
	}
}

func TestConsumerManagementCannotReviveIneligibleDependency(t *testing.T) {
	for _, scope := range []string{mavenScopeTest, mavenScopeProvided, mavenScopeSystem, mavenScopeImport} {
		t.Run(scope, func(t *testing.T) {
			root, owner := &Pom{}, &Pom{}
			dep := &PomDependency{GroupId: "g", ArtifactId: "a", Version: "1", Scope: scope}
			managed := &PomDependency{GroupId: "g", ArtifactId: "a", Version: "2", Scope: mavenScopeRuntime}
			got := prepareMavenDependency(root, owner, dep, nil, map[string]*PomDependency{dep.Index2(): managed})
			if got != nil || dep.Scope != scope {
				t.Fatalf("ineligible dependency revived: %+v", got)
			}
		})
	}
}
