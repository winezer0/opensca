package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"testing"
	"time"

	"github.com/winezer0/opensca/v3/cmd/detail"
	"github.com/winezer0/opensca/v3/opensca"
	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/opensca/v3/opensca/sca/java"
	"github.com/winezer0/opensca/v3/opensca/settings"
)

func TestCLIAndSDKGradleStaticParity(t *testing.T) {
	workspace := t.TempDir()
	binary := filepath.Join(workspace, "opensca")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command("go", "build", "-mod=readonly", "-o", binary, ".")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	write := func(root, name, data string) string {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	repository := filepath.Join(workspace, "repository")
	write(repository, "fixture/library/1/library-1.pom", parityLibraryPOM)
	write(repository, "fixture/leaf/2/leaf-2.pom", parityLeafPOM)
	write(repository, "fixture/bom/1/bom-1.pom", `<project><groupId>fixture</groupId><artifactId>bom</artifactId><version>1</version><dependencyManagement><dependencies><dependency><groupId>fixture</groupId><artifactId>library</artifactId><version>1</version></dependency></dependencies></dependencyManagement></project>`)
	settingsPath := write(workspace, "settings.xml", "<settings/>")
	for _, test := range []struct {
		name, source string
		catalog      bool
		children     int
		partial      bool
	}{
		{"literal and development", "dependencies {\n implementation(\"fixture:library:1\")\n testImplementation(\"fixture:library:1\")\n}", false, 2, true},
		{"multiline", "dependencies {\n implementation(group = \"fixture\",\n name = \"library\",\n version = \"1\")\n}", false, 1, true},
		{"catalog", "dependencies { implementation(libs.fixture.lib) }", true, 1, true},
		{"bundle", "dependencies { implementation(libs.bundles.all.libs) }", true, 1, true},
		{"BOM", "dependencies {\n implementation('fixture:library')\n implementation(platform('fixture:bom:1'))\n}", false, 1, true},
		{"custom configuration", "configurations {\n tests\n testImplementation.extendsFrom(tests)\n}\ndependencies { add('tests','fixture:library:1') }", false, 1, true},
		{"projects", "dependencies { implementation(project(':core')) }", false, 2, true},
		{"versionless identity", "dependencies { implementation('fixture:library') }", false, 1, true},
		{"unresolved", "dependencies { implementation(\"fixture:unknown:$missing\") }", false, 0, true},
		{"outside dependency block", "println(\"fixture:not-a-dependency:1\")", false, 0, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			project := t.TempDir()
			write(project, "build.gradle.kts", test.source)
			if test.name == "projects" {
				write(project, "settings.gradle.kts", "include(\":core\")")
				write(project, "core/build.gradle.kts", "dependencies { api(\"fixture:library:1\") }")
			}
			if test.catalog {
				write(project, "gradle/libs.versions.toml", "[libraries]\nfixture-lib='fixture:library:1'\n[bundles]\nall-libs=['fixture-lib']")
			}
			cfg := settings.Config{Offline: true, CacheDir: filepath.Join(t.TempDir(), "cache"), Optional: common.ExecutionOptions{Build: common.BuildOff}, Java: java.Config{LocalRepository: repository, Settings: settingsPath, GlobalSettings: settingsPath}}
			result := opensca.RunTask(context.Background(), &opensca.TaskArg{DataOrigin: project, InputType: "project", Config: cfg})
			children := 0
			for _, root := range result.Deps {
				children += len(root.Children)
			}
			if result.Error != nil || len(result.Deps) == 0 || children != test.children {
				t.Fatalf("SDK error=%v graphs=%+v", result.Error, result.Deps)
			}
			sdkRoot := result.Deps[0]
			if len(result.Deps) > 1 {
				sdkRoot = &model.DepGraph{}
				for _, root := range result.Deps {
					sdkRoot.AppendChild(root)
				}
			}
			sdkGraph := detail.NewDepDetailGraph(sdkRoot)
			output := filepath.Join(t.TempDir(), "result.json")
			data, err := json.Marshal(cfg)
			if err != nil {
				t.Fatal(err)
			}
			var config map[string]any
			if err := json.Unmarshal(data, &config); err != nil {
				t.Fatal(err)
			}
			config["path"], config["input_type"], config["out"], config["deps_only"] = project, "project", output, true
			config["log"], config["cache_dir"] = filepath.Join(t.TempDir(), "scan.log"), filepath.Join(t.TempDir(), "cache")
			config["optional"].(map[string]any)["dev"] = true
			data, err = json.Marshal(config)
			if err != nil {
				t.Fatal(err)
			}
			configPath := write(t.TempDir(), "config.json", string(data))
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, binary, "-config", configPath)
			logs, runErr := command.CombinedOutput()
			wantExit := 0
			if test.partial {
				wantExit = scanExitPartial
			}
			if test.children == 0 {
				wantExit = scanExitEmpty
				if test.partial {
					wantExit = scanExitFailure
				}
			}
			if command.ProcessState == nil || command.ProcessState.ExitCode() != wantExit {
				t.Fatalf("CLI exit: %v\n%s", runErr, logs)
			}
			data, err = os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			var report struct {
				detail.DepDetailGraph
				TaskInfo struct {
					Diagnostics []string `json:"diagnostics"`
				} `json:"task_info"`
			}
			if err := json.Unmarshal(data, &report); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(gradleParityFacts(sdkGraph), gradleParityFacts(&report.DepDetailGraph)) {
				t.Fatalf("CLI/SDK graph mismatch")
			}
			if !reflect.DeepEqual(result.Diagnostics, report.TaskInfo.Diagnostics) && (len(result.Diagnostics) != 0 || len(report.TaskInfo.Diagnostics) != 0) {
				t.Fatalf("CLI diagnostics=%v SDK=%v", report.TaskInfo.Diagnostics, result.Diagnostics)
			}
		})
	}
}

func gradleParityFacts(root *detail.DepDetailGraph) []string {
	facts := parityGraph(root)
	root.ForEach(func(n *detail.DepDetailGraph) bool {
		facts = append(facts, fmt.Sprintf("evidence:%s:%s:%s:%s:%s:directKnown=%t:dev=%t", n.Vendor, n.Name, n.Version, n.DeclaredVersion, n.VersionSource, n.DirectKnown, n.Develop))
		return true
	})
	sort.Strings(facts)
	return facts
}
