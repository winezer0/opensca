package groovy_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/winezer0/opensca/v3/opensca"
	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/opensca/v3/opensca/sca/groovy"
	"github.com/winezer0/opensca/v3/opensca/sca/java"
	"github.com/winezer0/opensca/v3/opensca/settings"
)

const gradleLibraryPOM = `<project><groupId>fixture</groupId><artifactId>library</artifactId><version>1</version><dependencies><dependency><groupId>fixture</groupId><artifactId>leaf</artifactId><version>3</version></dependency></dependencies></project>`
const gradleLeafPOM = `<project><groupId>fixture</groupId><artifactId>leaf</artifactId><version>3</version></project>`

func gradleWrite(t *testing.T, root, name, data string) string {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return file
}

func gradleConfig(t *testing.T) settings.Config {
	t.Helper()
	dir := t.TempDir()
	settingsPath := gradleWrite(t, dir, "settings.xml", "<settings/>")
	repository := filepath.Join(dir, "repository")
	gradleWrite(t, repository, "fixture/library/1/library-1.pom", gradleLibraryPOM)
	gradleWrite(t, repository, "fixture/library/2/library-2.pom", strings.Replace(gradleLibraryPOM, "<version>1</version>", "<version>2</version>", 1))
	gradleWrite(t, repository, "fixture/leaf/3/leaf-3.pom", gradleLeafPOM)
	return settings.Config{Offline: true, CacheDir: filepath.Join(dir, "cache"), Optional: common.ExecutionOptions{Build: common.BuildOff}, Java: java.Config{LocalRepository: repository, Settings: settingsPath, GlobalSettings: settingsPath, MavenCommand: filepath.Join(dir, "must-not-execute")}}
}

func TestGradleSDKPreservesConfigurationEvidence(t *testing.T) {
	project := t.TempDir()
	gradleWrite(t, project, "build.gradle.kts", "dependencies {\n implementation(\"fixture:library:1\")\n testImplementation(\"fixture:library:2\")\n}")
	result := opensca.RunTask(context.Background(), &opensca.TaskArg{DataOrigin: project, InputType: "project", Config: gradleConfig(t)})
	if result.Error != nil || len(result.Deps) != 1 {
		t.Fatalf("error=%v roots=%d", result.Error, len(result.Deps))
	}
	root := result.Deps[0]
	if len(root.Children) != 2 {
		t.Fatalf("different configurations were mediated together: %+v", root.Children)
	}
	var got []string
	for _, n := range root.Children {
		if !n.Direct || !n.DirectKnown || n.DeclaredVersion != n.Version || !strings.Contains(n.Path, "build.gradle.kts"+string(filepath.Separator)) {
			t.Fatalf("lost declaration evidence: %+v", n)
		}
		if len(n.Children) != 1 || n.Children[0].Name != "leaf" || n.Children[0].Direct || n.Children[0].Develop != n.Develop {
			t.Fatalf("transitive evidence: %+v", n.Children)
		}
		if n.Develop {
			got = append(got, "test:"+n.Version)
		} else {
			got = append(got, "runtime:"+n.Version)
		}
	}
	if !reflect.DeepEqual(got, []string{"runtime:1", "test:2"}) {
		t.Fatal(got)
	}
	if len(result.Diagnostics) != 1 || !strings.HasSuffix(result.Diagnostics[0], "Maven metadata expansion is approximate; Gradle variants and conflict resolution are not evaluated") {
		t.Fatal(result.Diagnostics)
	}
}

func TestGradleSDKLoadsSnapshotCatalogAndProjectProperties(t *testing.T) {
	project := t.TempDir()
	for name, data := range map[string]string{
		"settings.gradle.kts":       "rootProject.name = \"fixture\"",
		"gradle.properties":         "version=1\n",
		"gradle/libs.versions.toml": "[versions]\nlib='1'\n[libraries]\nfixture-lib={ module='fixture:library', version.ref='lib' }\n",
		"a/build.gradle.kts":        "val version = \"2\"\ndependencies { implementation(\"fixture:library:$version\") }",
		"b/build.gradle.kts":        "dependencies {\n implementation(libs.fixture.lib)\n testImplementation(\"fixture:library:$version\")\n}",
	} {
		gradleWrite(t, project, name, data)
	}
	result := opensca.RunTask(context.Background(), &opensca.TaskArg{DataOrigin: project, InputType: "project", Config: gradleConfig(t)})
	if result.Error != nil {
		t.Fatal(result.Error)
	}
	var versions []string
	for _, root := range result.Deps {
		for _, n := range root.Children {
			if n.Name == "library" {
				versions = append(versions, n.Version)
			}
		}
	}
	sort.Strings(versions)
	if !reflect.DeepEqual(versions, []string{"1", "1", "2"}) {
		t.Fatalf("cross-project variable leak or catalog not scanned: %v diagnostics=%v", versions, result.Diagnostics)
	}
}

func TestGradleSDKReportsUnsupportedDeclarations(t *testing.T) {
	for _, test := range []struct {
		name, data string
		wantNodes  int
		issue      string
	}{
		{"outside", "println(\"fixture:not-a-dependency:1\")", 0, ""},
		{"multiline", "dependencies {\n implementation(group = \"fixture\",\n name = \"library\",\n version = \"1\")\n}", 1, "Maven metadata expansion is approximate"},
		{"catalog", "dependencies { implementation(libs.missing) }", 0, "unresolved or unsupported version catalog alias: missing"},
		{"unresolved", "dependencies { implementation(\"fixture:unknown:$missing\") }", 0, "unresolved or unsupported dependency expression"},
	} {
		t.Run(test.name, func(t *testing.T) {
			project := t.TempDir()
			gradleWrite(t, project, "build.gradle.kts", test.data)
			result := opensca.RunTask(context.Background(), &opensca.TaskArg{DataOrigin: project, InputType: "project", Config: gradleConfig(t)})
			if result.Error != nil || len(result.Deps) != 1 || len(result.Deps[0].Children) != test.wantNodes {
				t.Fatalf("error=%v graphs=%+v", result.Error, result.Deps)
			}
			if test.issue == "" {
				if len(result.Diagnostics) != 0 {
					t.Fatal(result.Diagnostics)
				}
				return
			}
			if len(result.Diagnostics) != 1 || !strings.Contains(result.Diagnostics[0], test.issue) {
				t.Fatal(result.Diagnostics)
			}
		})
	}
}

func TestGradleUnreadableInputIsPartial(t *testing.T) {
	file := model.NewFile(filepath.Join(t.TempDir(), "missing.gradle"), "missing.gradle")
	roots := groovy.ParseGradle(context.Background(), []*model.File{file})
	if len(roots) != 1 || !reflect.DeepEqual(roots[0].Issues, []string{"Gradle static missing.gradle:1: cannot read static input"}) {
		t.Fatalf("%+v", roots)
	}
}

func TestGradleSupplementalFilesDoNotInvokeBuildTools(t *testing.T) {
	t.Setenv("PATH", "")
	ctx, diagnostics := model.WithDiagnostics(context.Background())
	ctx = common.WithRuntime(ctx, common.TaskRuntime{Optional: common.ExecutionOptions{Build: common.BuildOn}})
	dir := t.TempDir()
	for _, name := range []string{"gradle.properties", "gradle/libs.versions.toml"} {
		file := model.NewFile(gradleWrite(t, dir, name, ""), name)
		if !(groovy.Sca{}).Filter(name) {
			t.Fatalf("supplemental input not selected: %s", name)
		}
		(groovy.Sca{}).Sca(ctx, model.NewFile(dir, "project"), []*model.File{file}, func(_ *model.File, _ ...*model.DepGraph) { t.Fatal("supplemental file produced a graph") })
	}
	if len(diagnostics.List()) != 0 {
		t.Fatal(diagnostics.List())
	}
}
