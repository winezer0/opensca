package java

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/model"
)

func TestMavenPropertyInterpolationIsBounded(t *testing.T) {
	p := &Pom{Properties: PomProperties{}}
	for i := 0; i < 30; i++ {
		key := fmt.Sprint("p", i)
		next := fmt.Sprint("${p", i+1, "}")
		p.Properties[key] = &Property{Key: key, Value: next + next}
	}
	p.Properties["p30"] = &Property{Key: "p30", Value: "leaf"}
	value, _ := p.update("${p0}")
	if len(value) > maxMavenPropertyBytes || !strings.Contains(value, "${") {
		t.Fatalf("unbounded property expansion: length=%d", len(value))
	}
}

func TestReactorBasedirAndEmptyModuleProperty(t *testing.T) {
	cfg := javaConfig(t)
	cfg.Java.LocalRepository = t.TempDir()
	ctx, diagnostics := model.WithDiagnostics(javaContext(t, cfg))
	base := t.TempDir()
	root := ReadPomAt(ctx, strings.NewReader(`<project><artifactId>root</artifactId><properties><empty/></properties><modules><module>${basedir}/child/pom.xml</module><module>${empty}</module></modules></project>`), filepath.Join(base, "pom.xml"))
	child := ReadPomAt(ctx, strings.NewReader(`<project><artifactId>child</artifactId></project>`), filepath.Join(base, "child", "pom.xml"))
	if selected := selectedReactorPoms(ctx, []*Pom{root, child}); len(selected) != 2 || len(diagnostics.List()) != 1 {
		t.Fatalf("selection=%v diagnostics=%v", selected, diagnostics.List())
	}
}

func TestReactorInterpolatesProfileModulePaths(t *testing.T) {
	for _, profiles := range [][]string{nil, {"selected"}, {"selected", "!selected"}} {
		t.Run(strings.Join(profiles, ","), func(t *testing.T) {
			cfg := javaConfig(t)
			cfg.Java.LocalRepository = t.TempDir()
			cfg.Java.Profiles = profiles
			ctx := javaContext(t, cfg)
			base := t.TempDir()
			root := ReadPomAt(ctx, strings.NewReader(`<project><groupId>g</groupId><artifactId>root</artifactId><version>1</version><properties><base>modules</base><shared>${base}/shared</shared></properties><modules><module>${shared}</module></modules><profiles><profile><id>selected</id><properties><child.path>${base}/child</child.path></properties><modules><module>${child.path}</module><module>${shared}</module></modules></profile></profiles></project>`), filepath.Join(base, "pom.xml"))
			poms := []*Pom{root}
			for _, name := range []string{"shared", "child", "independent"} {
				poms = append(poms, ReadPomAt(ctx, strings.NewReader(`<project><artifactId>`+name+`</artifactId></project>`), filepath.Join(base, "modules", name, "pom.xml")))
			}
			selected := selectedReactorPoms(ctx, poms)
			want := 3
			if len(profiles) == 1 {
				want = 4
			}
			if len(selected) != want {
				t.Fatalf("selected=%d want=%d profiles=%v", len(selected), want, profiles)
			}
		})
	}
}

func TestReactorModulePropertiesFromParentAndUser(t *testing.T) {
	for _, override := range []bool{false, true} {
		cfg := javaConfig(t)
		cfg.Java.LocalRepository = t.TempDir()
		if override {
			cfg.Java.Properties = map[string]string{"child.path": "other"}
		}
		ctx := javaContext(t, cfg)
		base := t.TempDir()
		parent := filepath.Join(base, "parent.xml")
		writePom(t, parent, `<project><groupId>g</groupId><artifactId>parent</artifactId><version>1</version><properties><child.path>child</child.path></properties></project>`)
		root := ReadPomAt(ctx, strings.NewReader(`<project><parent><groupId>g</groupId><artifactId>parent</artifactId><version>1</version><relativePath>parent.xml</relativePath></parent><artifactId>root</artifactId><version>1</version><profiles><profile><id>inactive</id><modules><module>${child.path}</module></modules></profile></profiles></project>`), filepath.Join(base, "pom.xml"))
		child := ReadPomAt(ctx, strings.NewReader(`<project><artifactId>child</artifactId></project>`), filepath.Join(base, "child", "pom.xml"))
		other := ReadPomAt(ctx, strings.NewReader(`<project><artifactId>other</artifactId></project>`), filepath.Join(base, "other", "pom.xml"))
		selected := selectedReactorPoms(ctx, []*Pom{root, child, other})
		if len(selected) != 2 || selected[1] == child && !override || selected[1] == other && override {
			t.Fatalf("override=%t selected=%v", override, selected)
		}
	}
}

func TestUnresolvedModulePathRetainsIndependentProjects(t *testing.T) {
	cfg := javaConfig(t)
	cfg.Java.LocalRepository = t.TempDir()
	ctx, diagnostics := model.WithDiagnostics(javaContext(t, cfg))
	base := t.TempDir()
	root := ReadPomAt(ctx, strings.NewReader(`<project><artifactId>root</artifactId><properties><a>${b}</a><b>${a}</b></properties><modules><module>${a}</module><module>${missing}</module></modules></project>`), filepath.Join(base, "pom.xml"))
	child := ReadPomAt(ctx, strings.NewReader(`<project><artifactId>child</artifactId></project>`), filepath.Join(base, "child", "pom.xml"))
	if got := selectedReactorPoms(ctx, []*Pom{root, child}); len(got) != 2 || len(diagnostics.List()) != 2 {
		t.Fatalf("selected=%v diagnostics=%v", got, diagnostics.List())
	}
}
