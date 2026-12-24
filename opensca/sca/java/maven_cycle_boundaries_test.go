package java

import (
	"context"
	"fmt"
	"github.com/winezer0/opensca/v3/opensca/model"
	"strings"
	"testing"
)

func TestCycleGuardKeepsRealCyclesAndModuleIsolation(t *testing.T) {
	dep := func(name, version, extra string) string {
		return `<dependency><groupId>g</groupId><artifactId>` + name + `</artifactId><version>` + version + `</version>` + extra + `</dependency>`
	}
	for _, classified := range []bool{false, true} {
		name, extra := "plain self", ""
		if classified {
			name, extra = "classified ancestor", `<classifier>win</classifier>`
		}
		t.Run(name, func(t *testing.T) {
			ctx, diagnostics := model.WithDiagnostics(context.Background())
			getpom := func(d PomDependency, _ ...[]Repository) *Pom {
				body := ""
				if d.ArtifactId == "native" {
					back := dep("native", "1", extra)
					if classified {
						back = dep("middle", "1", "")
					}
					body = `<dependencies>` + back + dep("leaf", "1", "") + `</dependencies>`
				}
				if d.ArtifactId == "middle" {
					body = `<dependencies>` + dep("native", "1", extra) + `</dependencies>`
				}
				return ReadPom(ctx, strings.NewReader(fmt.Sprintf(`<project><groupId>g</groupId><artifactId>%s</artifactId><version>%s</version>%s</project>`, d.ArtifactId, d.Version, body)))
			}
			app := ReadPom(ctx, strings.NewReader(`<project><groupId>g</groupId><artifactId>app</artifactId><version>1</version><dependencies>`+dep("native", "1", extra)+`</dependencies></project>`))
			root := parsePom(ctx, app, getpom)
			leaf := "native:1->leaf:1"
			if classified {
				leaf = "native:1:win->leaf:1"
			}
			found := false
			for _, edge := range mavenTestEdges(root) {
				found = found || edge == leaf
			}
			if !found {
				t.Fatalf("leaf lost: %v", mavenTestEdges(root))
			}
			found = false
			for _, diagnostic := range diagnostics.List() {
				found = found || strings.Contains(fmt.Sprint(diagnostic), "cyclic Maven dependency")
			}
			if !found {
				t.Fatalf("real cycle no longer reported: %v", mavenTestEdges(root))
			}
		})
	}
	t.Run("independent module roots", func(t *testing.T) {
		ctx := context.Background()
		getpom := func(d PomDependency, _ ...[]Repository) *Pom {
			body := ""
			if d.ArtifactId == "native" {
				body = `<dependencies>` + dep("leaf", d.Version, "") + `</dependencies>`
			}
			return ReadPom(ctx, strings.NewReader(fmt.Sprintf(`<project><groupId>g</groupId><artifactId>%s</artifactId><version>%s</version>%s</project>`, d.ArtifactId, d.Version, body)))
		}
		for _, module := range []struct{ name, version string }{{"module-a", "1"}, {"module-b", "2"}, {"module-a", "1"}} {
			app := ReadPom(ctx, strings.NewReader(`<project><groupId>g</groupId><artifactId>`+module.name+`</artifactId><version>1</version><dependencies>`+dep("native", module.version, `<classifier>win</classifier>`)+`</dependencies></project>`))
			root := parsePom(ctx, app, getpom)
			if len(root.Children) != 1 || root.Children[0].Version != module.version || len(root.Children[0].Children) != 1 || root.Children[0].Children[0].Version != module.version {
				t.Fatalf("module %s borrowed another resolution: %v", module.name, mavenTestEdges(root))
			}
		}
	})
}
