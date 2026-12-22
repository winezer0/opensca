package java

import (
	"context"
	"strings"
	"testing"
)

func TestUnknownJDKIncludesDependenciesAndModulesUnlessDisabled(t *testing.T) {
	for _, profiles := range [][]string{nil, {"!unknown"}} {
		ctx := WithConfig(context.Background(), Config{JDK: "17", Profiles: profiles})
		p := ReadPom(ctx, strings.NewReader(`<project><artifactId>app</artifactId><profiles><profile><id>unknown</id><activation><jdk>[17</jdk></activation><modules><module>child</module></modules><dependencies><dependency><groupId>g</groupId><artifactId>leaf</artifactId><version>1</version></dependency></dependencies></profile></profiles></project>`))
		want := 1
		if len(profiles) > 0 {
			want = 0
		}
		if len(p.Dependencies) != want || len(p.Modules) != want || len(p.Issues) != want {
			t.Fatalf("profiles=%v modules=%v dependencies=%v issues=%v", profiles, p.Modules, p.Dependencies, p.Issues)
		}
	}
}
