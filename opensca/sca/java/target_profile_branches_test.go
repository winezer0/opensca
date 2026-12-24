package java

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/winezer0/scago/versionaudit/mavenversion"
)

func TestTargetProfilesSkipGraphNeutralBranches(t *testing.T) {
	for _, defaultDependency := range []bool{false, true} {
		t.Run(fmt.Sprint(defaultDependency), func(t *testing.T) {
			var profiles strings.Builder
			count := 9
			if defaultDependency {
				count = 1
				profiles.WriteString(`<profile><id>default</id><activation><activeByDefault>true</activeByDefault></activation><dependencies><dependency><groupId>g</groupId><artifactId>target</artifactId><version>1</version></dependency></dependencies></profile>`)
			}
			for i := 0; i < count; i++ {
				fmt.Fprintf(&profiles, `<profile><id>docs-%d</id><activation><file><exists>docs-%d</exists></file></activation><build><plugins/></build></profile>`, i, i)
			}
			cfg := javaConfig(t)
			cfg.Java.JDK = "21"
			targets, err := mavenversion.Targets("21", "")
			if err != nil {
				t.Fatal(err)
			}
			results, _, err := mavenversion.Explore(javaContext(t, cfg), targets, func(branch context.Context) (*Pom, error) {
				return ReadPom(branch, strings.NewReader(`<project><groupId>g</groupId><artifactId>root</artifactId><version>1</version><profiles>`+profiles.String()+`</profiles></project>`)), nil
			})
			if err != nil {
				t.Fatal(err)
			}
			want := 1
			if defaultDependency {
				want = 2
			}
			if len(results) != want {
				t.Fatalf("native scenarios=%d want=%d", len(results), want)
			}
			if defaultDependency && len(results[0].Dependencies)+len(results[1].Dependencies) != 1 {
				t.Fatal("build-only activation lost default dependency suppression")
			}
			if !defaultDependency && len(results[0].Diagnostics) == 0 {
				t.Fatal("unknown activation diagnostic lost")
			}
		})
	}
}
