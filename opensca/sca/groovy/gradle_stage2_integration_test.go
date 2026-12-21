package groovy_test

import (
	"context"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/winezer0/opensca/v3/cmd/detail"
	reportformat "github.com/winezer0/opensca/v3/cmd/format"
	"github.com/winezer0/opensca/v3/opensca"
	"github.com/winezer0/opensca/v3/opensca/model"
)

const gradleBOMPOM = `<project><groupId>fixture</groupId><artifactId>bom</artifactId><version>1</version><dependencyManagement><dependencies><dependency><groupId>fixture</groupId><artifactId>library</artifactId><version>1</version></dependency></dependencies></dependencyManagement></project>`

func TestGradleSDKPlatforms(t *testing.T) {
	for _, test := range []struct {
		name, source string
		versions     []string
		diagnostic   string
		managed      bool
	}{
		{"order independent", "dependencies {\n implementation('fixture:library')\n implementation(platform('fixture:bom:1'))\n}", []string{"1"}, "", true},
		{"enforced platform", "dependencies {\n implementation(enforcedPlatform('fixture:bom:1'))\n implementation('fixture:library')\n}", []string{"1"}, "", true},
		{"explicit inheritance", "configurations {\n shared\n implementation.extendsFrom(shared)\n}\ndependencies {\n shared(platform('fixture:bom:1'))\n implementation('fixture:library')\n}", []string{"1"}, "", true},
		{"configuration isolation", "dependencies {\n testImplementation(platform('fixture:bom:1'))\n implementation('fixture:library')\n}", []string{""}, "missing, dynamic or unsupported dependency version", false},
		{"conflict remains versionless", "dependencies {\n implementation(platform('fixture:bom:1'))\n implementation(platform('fixture:bom:2'))\n implementation('fixture:library')\n}", []string{""}, "conflicting managed versions for fixture:library: 1, 2", false},
		{"incomplete metadata", "dependencies {\n implementation(platform('fixture:bom:1'))\n implementation(platform('fixture:absent:1'))\n implementation('fixture:library')\n}", []string{""}, "applicable platform metadata is incomplete", false},
		{"explicit declaration retained", "dependencies {\n implementation(platform('fixture:bom:1'))\n implementation('fixture:library:2')\n}", []string{"2"}, "", false},
		{"managed catalog bundle", "dependencies {\n implementation(libs.bundles.all.libs)\n implementation(platform(libs.fixture.bom))\n}", []string{"1"}, "", true},
		{"unmanaged identity retained", "dependencies { implementation('fixture:library') }", []string{""}, "missing, dynamic or unsupported dependency version", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := gradleConfig(t)
			gradleWrite(t, cfg.Java.LocalRepository, "fixture/bom/1/bom-1.pom", gradleBOMPOM)
			gradleWrite(t, cfg.Java.LocalRepository, "fixture/bom/2/bom-2.pom", strings.ReplaceAll(gradleBOMPOM, "<version>1</version>", "<version>2</version>"))
			project := t.TempDir()
			gradleWrite(t, project, "build.gradle", test.source)
			gradleWrite(t, project, "gradle/libs.versions.toml", "[libraries]\nfixture-lib={module='fixture:library'}\nfixture-bom='fixture:bom:1'\n[bundles]\nall-libs=['fixture-lib']")
			result := opensca.RunTask(context.Background(), &opensca.TaskArg{DataOrigin: project, InputType: "project", Config: cfg})
			if result.Error != nil || len(result.Deps) != 1 {
				t.Fatalf("error=%v roots=%v", result.Error, result.Deps)
			}
			var versions []string
			for _, n := range result.Deps[0].Children {
				if n.Name != "library" {
					t.Fatalf("platform artifact reported as a runtime library: %+v", n)
				}
				versions = append(versions, n.Version)
				if !n.Direct || !n.DirectKnown {
					t.Fatalf("directness=%+v", n)
				}
				if test.managed && (n.VersionSource != model.VersionSourceGradleBOM || n.DeclaredVersion != "") {
					t.Fatalf("managed evidence=%+v", n)
				}
				if n.Version == "" && (n.VersionSource != model.VersionSourceUnresolved || len(n.Children) > 0) {
					t.Fatalf("fabricated selection or metadata edges=%+v", n)
				}
			}
			if !reflect.DeepEqual(versions, test.versions) {
				t.Fatalf("versions=%v diagnostics=%v", versions, result.Diagnostics)
			}
			if test.diagnostic != "" && !strings.Contains(strings.Join(result.Diagnostics, "\n"), test.diagnostic) {
				t.Fatal(result.Diagnostics)
			}
			if test.managed {
				bom := reportformat.CycloneDXBOM(detail.NewDepDetailGraph(result.Deps[0]))
				found := false
				for _, component := range *bom.Components {
					if component.Name != "library" || component.Properties == nil {
						continue
					}
					for _, property := range *component.Properties {
						if property.Name == model.CycloneDXVersionSourceProperty && property.Value == model.VersionSourceGradleBOM {
							found = true
						}
					}
				}
				if !found {
					t.Fatal("BOM declaration provenance lost in CycloneDX")
				}
			}
		})
	}
}

func TestGradleSDKProjectDependencies(t *testing.T) {
	project := t.TempDir()
	files := map[string]string{
		"settings.gradle.kts":       "include(\":app\",\":core\",\":empty\")\nproject(\":core\").projectDir = file(\"modules/core\")",
		"app/build.gradle.kts":      "dependencies {\n implementation(project(\":core\"))\n testImplementation(project(path = \":empty\"))\n}",
		"modules/core/build.gradle": "configurations {\n privateCompile\n compileOnly.extendsFrom(privateCompile)\n}\ndependencies {\n api('fixture:library:1')\n testImplementation('fixture:library:2')\n privateCompile('fixture:library:2')\n}",
	}
	for name, data := range files {
		gradleWrite(t, project, name, data)
	}
	result := opensca.RunTask(context.Background(), &opensca.TaskArg{DataOrigin: project, InputType: "project", Config: gradleConfig(t)})
	if result.Error != nil {
		t.Fatal(result.Error)
	}
	app, core := findGradleRoot(result.Deps, "app/build.gradle.kts"), findGradleRoot(result.Deps, "modules/core/build.gradle")
	if app == nil || core == nil || len(app.Children) != 2 || len(core.Children) != 3 {
		t.Fatalf("app=%+v core=%+v diagnostics=%v", app, core, result.Diagnostics)
	}
	child := app.Children[0]
	if !child.Project || child.Name != ":core" || !child.Direct || !child.DirectKnown || child.Version != "" || child.Vendor != "" || len(child.Children) != 1 {
		t.Fatalf("source project relation=%+v", child)
	}
	dependency := child.Children[0]
	if dependency.Version != "1" || dependency.Direct || !dependency.DirectKnown || dependency.Develop || !strings.Contains(filepath.ToSlash(dependency.Path), "modules/core/build.gradle") {
		t.Fatalf("runtime export=%+v", dependency)
	}
	if len(dependency.Children) != 1 || dependency.Children[0].Direct {
		t.Fatal(dependency.Children)
	}
	if !app.Children[1].Project || !app.Children[1].Develop || app.Children[1].Name != ":empty" {
		t.Fatalf("empty test project=%+v", app.Children[1])
	}
	if dependency == core.Children[0] || !core.Children[0].Direct {
		t.Fatal("mutable nodes shared between root graphs")
	}
	bom := reportformat.CycloneDXBOM(detail.NewDepDetailGraph(app))
	projectRef, libraryRef := "", ""
	for _, component := range *bom.Components {
		if component.Name == ":core" {
			projectRef = component.BOMRef
		}
		if component.Name == "library" {
			libraryRef = component.BOMRef
		}
	}
	found := false
	for _, edge := range *bom.Dependencies {
		if edge.Ref != projectRef || edge.Dependencies == nil {
			continue
		}
		for _, ref := range *edge.Dependencies {
			found = found || ref == libraryRef
		}
	}
	if projectRef == "" || libraryRef == "" || !found {
		t.Fatal("source project relationship lost in CycloneDX")
	}
}

func TestGradleSDKProjectBoundaries(t *testing.T) {
	for _, test := range []struct {
		name, settings, source, other string
		diagnostic                    string
	}{
		{"unknown project", "include(':app')", "implementation(project(':missing'))", "", "project mapping: :missing"},
		{"cycle", "include(':app',':core')", "implementation(project(':core'))", "dependencies { implementation(project(':app')) }", "project dependency: :app"},
		{"nested build", "include(':app',':core')", "implementation(project(':core'))", "dependencies { api('fixture:library:1') }", "project mapping: :core"},
	} {
		t.Run(test.name, func(t *testing.T) {
			project := t.TempDir()
			gradleWrite(t, project, "settings.gradle", test.settings)
			gradleWrite(t, project, "app/build.gradle", "dependencies { "+test.source+" }")
			if test.other != "" {
				gradleWrite(t, project, "core/build.gradle", test.other)
			}
			if test.name == "nested build" {
				gradleWrite(t, project, "core/settings.gradle", "rootProject.name='separate'")
			}
			result := opensca.RunTask(context.Background(), &opensca.TaskArg{DataOrigin: project, InputType: "project", Config: gradleConfig(t)})
			if result.Error != nil || !strings.Contains(strings.Join(result.Diagnostics, "\n"), test.diagnostic) {
				t.Fatalf("error=%v diagnostics=%v", result.Error, result.Diagnostics)
			}
		})
	}
}

func findGradleRoot(roots []*model.DepGraph, suffix string) *model.DepGraph {
	sort.SliceStable(roots, func(i, j int) bool { return roots[i].Path < roots[j].Path })
	for _, root := range roots {
		if strings.HasSuffix(filepath.ToSlash(root.Path), suffix) {
			return root
		}
	}
	return nil
}
