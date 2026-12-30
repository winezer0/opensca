package java

import (
	"context"
	"strings"
	"testing"
)

func TestParentIdentityProperties(t *testing.T) {
	p := ReadPom(context.Background(), strings.NewReader(`<project><groupId>g</groupId><artifactId>parent</artifactId><version>${revision}</version><properties><revision>1</revision></properties></project>`))
	if !matchesParent(p, PomDependency{GroupId: "g", ArtifactId: "parent", Version: "1"}) {
		t.Fatal("resolved parent version rejected")
	}
	if matchesParent(p, PomDependency{GroupId: "g", ArtifactId: "parent", Version: "2"}) {
		t.Fatal("different concrete version accepted")
	}
	if matchesParent(p, PomDependency{GroupId: "other", ArtifactId: "parent", Version: "${revision}"}) {
		t.Fatal("different group accepted")
	}
}

func TestReadPomPreservesVersionRangeForEndpointSelection(t *testing.T) {
	p := ReadPom(context.Background(), strings.NewReader(`<project><groupId>g</groupId><artifactId>app</artifactId><version>1</version><dependencies><dependency><groupId>g</groupId><artifactId>lib</artifactId><version>[2.0,2.14.1]</version></dependency></dependencies></project>`))
	if p == nil || len(p.Dependencies) != 1 {
		t.Fatalf("parsed POM = %#v", p)
	}
	if got := p.Dependencies[0].Version; got != "[2.0,2.14.1]" {
		t.Fatalf("declared range = %q, want it preserved for endpoint selection", got)
	}
}
