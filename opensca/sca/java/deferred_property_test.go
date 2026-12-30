package java

import (
	"context"
	"fmt"
	"github.com/winezer0/scago/inventory"
	"slices"
	"strings"
	"testing"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/versionaudit/mavenversion"
)

func TestDeferredProfileProperties(t *testing.T) {
	for _, mode := range []string{"unused", "inherited", "overridden", "missing", "empty", "nested", "default_used", "default_unused", "ordered"} {
		t.Run(mode, func(t *testing.T) {
			var profiles strings.Builder
			count := 100
			if mode == "default_used" {
				count = 1
			}
			if mode == "ordered" {
				count = 2
			}
			for i := 0; i < count; i++ {
				if mode == "ordered" {
					fmt.Fprintf(&profiles, "<profile><id>p%d</id><activation><file><exists>flag%d</exists></file></activation><properties><p0>%d</p0></properties></profile>", i, i, i+2)
					continue
				}
				fmt.Fprintf(&profiles, "<profile><id>p%d</id><activation><file><exists>flag%d</exists></file></activation><properties><p%d>2</p%d></properties></profile>", i, i, i, i)
			}
			model := "<project><groupId>g</groupId><artifactId>parent</artifactId><version>1</version><properties><p0>1</p0><nested>" + string('$') + "{p0}</nested></properties><profiles>" + profiles.String() + "</profiles></project>"
			if mode == "empty" {
				model = strings.Replace(model, "<p0>1</p0>", "<p0>1</p0><p1></p1>", 1)
			}
			if strings.HasPrefix(mode, "default_") {
				model = strings.Replace(model, "</profiles>", "<profile><id>fallback</id><activation><activeByDefault>true</activeByDefault></activation><properties><p0>9</p0></properties></profile></profiles>", 1)
			}
			targets, _ := mavenversion.Targets("21", "")
			cfg := javaConfig(t)
			cfg.Java.JDK = "21"
			results, _, err := mavenversion.Explore(javaContext(t, cfg), targets, inventory.MavenExplorationLimits{}, func(branch context.Context) (string, error) {
				parent := ReadPom(branch, strings.NewReader(model))
				child := &Pom{Properties: PomProperties{}}
				for k, v := range parent.Properties {
					child.Properties[k] = inheritProperty(child.Properties[k], v)
				}
				if mode == "unused" || mode == "default_unused" {
					return "unused", nil
				}
				if mode == "overridden" {
					child.Properties["p0"] = &Property{Value: "3"}
				}

				key := "p0"
				if mode == "missing" || mode == "empty" {
					key = "p1"
				}
				if mode == "nested" {
					key = "nested"
				}
				v, _ := child.update("$" + "{" + key + "}")
				return v, nil
			})
			want := 1
			if mode == "inherited" || mode == "missing" || mode == "empty" || mode == "nested" || mode == "default_used" {
				want = 2
			}
			if mode == "ordered" {
				want = 3
			}
			if err != nil || len(results) != want {
				t.Fatalf("results=%v want=%d err=%v", results, want, err)
			}
			if mode == "inherited" || mode == "nested" {
				if results[0] != "1" || results[1] != "2" {
					t.Fatalf("inherited values=%v", results)
				}
			}
			if mode == "default_used" && (results[0] != "9" || results[1] != "2") {
				t.Fatalf("default suppression=%v", results)
			}
			if mode == "ordered" {
				slices.Sort(results)
				if !slices.Equal(slices.Compact(results), []string{"1", "2", "3"}) {
					t.Fatalf("ordered values=%v", results)
				}
			}
			if mode == "overridden" && results[0] != "3" {
				t.Fatalf("override=%v", results)
			}
			if mode == "missing" && results[0] != "${p1}" {
				t.Fatalf("absent fallback=%v", results)
			}
			if mode == "empty" && results[0] != "" {
				t.Fatalf("empty fallback=%v", results)
			}
		})
	}
}
