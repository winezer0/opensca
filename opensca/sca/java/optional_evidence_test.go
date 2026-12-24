package java

import (
	"context"
	"github.com/winezer0/scago/inventory"
	"strings"
	"testing"
)

func TestExternalOptionalEvidenceDoesNotCreateDependency(t *testing.T) {
	root := &Pom{}
	owner := ReadPomAt(context.Background(), strings.NewReader(`<project><groupId>g</groupId><artifactId>library</artifactId><version>1</version><dependencies><dependency><groupId>g</groupId><artifactId>target</artifactId><version>1</version><optional>true</optional></dependency></dependencies></project>`), "library.pom")
	observed := prepareMavenOwnerDeclaration(owner, owner.Dependencies[0], nil)
	if prepareMavenDependency(root, owner, owner.Dependencies[0], nil, nil) != nil {
		t.Fatal("optional propagated")
	}
	d := unpropagatedOptional(owner, observed)
	if d.SubjectPURL != "pkg:maven/g/target@1" || d.OwnerPURL != "pkg:maven/g/library@1" || d.Reason != inventory.ReasonExternalOptional || len(d.Evidence) != 1 || d.Evidence[0].Location.Path != "library.pom" || d.NodeID != "" {
		t.Fatalf("%+v", d)
	}
	if prepareMavenDependency(owner, owner, owner.Dependencies[0], nil, nil) == nil {
		t.Fatal("root optional lost")
	}
}
