package java

import (
	"context"
	"strings"
	"testing"
)

func TestMavenManagementPreservesOriginalDeclaration(t *testing.T) {
	for _, version := range []string{"2", ""} {
		t.Run("original_"+version, func(t *testing.T) {
			root := ReadPomAt(context.Background(), strings.NewReader(`<project><groupId>g</groupId><artifactId>app</artifactId><version>1</version><dependencyManagement><dependencies><dependency><groupId>g</groupId><artifactId>target</artifactId><version>3</version></dependency></dependencies></dependencyManagement></project>`), "app/pom.xml")
			owner := ReadPomAt(context.Background(), strings.NewReader(`<project><groupId>g</groupId><artifactId>left</artifactId><version>1</version><dependencies><dependency><groupId>g</groupId><artifactId>target</artifactId><version>`+version+`</version></dependency></dependencies></project>`), "left/pom.xml")
			declaration := owner.Dependencies[0]
			manager := root.DependencyManagement[0]
			got := prepareMavenDependency(root, owner, declaration, nil, map[string]*PomDependency{manager.Index2(): manager})
			if got.Version != "3" || got.declarationVersion != version || declaration.Version != version {
				t.Fatalf("source mutated: %+v", got)
			}
			if len(got.declarationEvidence) != 1 || got.declarationEvidence[0].Location.Path != owner.File.Abspath() || len(got.managementEvidence) != 1 || got.managementEvidence[0].Location.Path != root.File.Abspath() {
				t.Fatalf("source/management evidence lost: %+v", got)
			}
		})
	}
}
