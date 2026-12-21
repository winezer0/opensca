package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/winezer0/opensca/v3/cmd/detail"
	"github.com/winezer0/opensca/v3/opensca"
	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/opensca/v3/opensca/sca/java"
	"github.com/winezer0/opensca/v3/opensca/settings"
)

func TestCLISDKMavenRangeContract(t *testing.T) {
	t.Setenv("SCA_VERSION_DIRECTORY_OFFLINE", "true")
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
	dependency := func(name, version string) string {
		return `<dependency><groupId>fixture</groupId><artifactId>` + name + `</artifactId><version>` + version + `</version></dependency>`
	}
	pom := func(name, version, children string) string {
		return `<project><groupId>fixture</groupId><artifactId>` + name + `</artifactId><version>` + version + `</version><dependencies>` + children + `</dependencies></project>`
	}
	for _, test := range []struct {
		name, left, right, want string
		partial                 bool
		models                  bool
		profiles                []string
		modules                 bool
	}{
		{name: "hard pin", left: "[2]", right: "1", want: "2"},
		{name: "intersection", left: "[1,4)", right: "[2,3]", want: "3"},
		{name: "conflict", left: "[2]", right: "[3]", partial: true},
		{name: "parent and BOM ranges", left: "[1,3)", right: "[1,3)", want: "2", models: true},
		{name: "missing parent range", left: "[8,9)", right: "[1,3)", partial: true, models: true},
		{name: "missing BOM range", left: "[1,3)", right: "[8,9)", partial: true, models: true},
		{name: "inactive property module", want: "2", modules: true},
		{name: "enabled property module", want: "2", modules: true, profiles: []string{"selected"}},
		{name: "disabled property module", want: "2", modules: true, profiles: []string{"selected", "!selected"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			repository := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				u, p, ok := r.BasicAuth()
				if !ok || u != "fixture" || p != "secret" {
					t.Error("wrong metadata/POM credentials")
					w.WriteHeader(401)
					return
				}
				parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
				if len(parts) == 3 && parts[2] == "maven-metadata.xml" {
					fmt.Fprintf(w, `<metadata><groupId>fixture</groupId><artifactId>%s</artifactId><versioning><versions><version>1</version><version>2</version><version>3</version><version>4</version></versions></versioning></metadata>`, parts[1])
					return
				}
				if len(parts) != 4 {
					http.NotFound(w, r)
					return
				}
				name, version := parts[1], parts[2]
				if name == "parent" {
					fmt.Fprintf(w, `<project><groupId>fixture</groupId><artifactId>parent</artifactId><version>%s</version><properties><bom.version>%s</bom.version></properties></project>`, version, test.right)
					return
				}
				if name == "bom" {
					fmt.Fprintf(w, `<project><groupId>fixture</groupId><artifactId>bom</artifactId><version>%s</version><dependencyManagement><dependencies>%s</dependencies></dependencyManagement></project>`, version, dependency("target", version))
					return
				}
				children := ""
				switch name {
				case "left":
					children = dependency("target", test.left)
				case "right":
					children = dependency("target", test.right)
				case "target":
					children = dependency("leaf"+version, "1")
				}
				fmt.Fprint(w, pom(name, version, children))
			}))
			defer repository.Close()
			project := t.TempDir()
			write := func(path, content string) {
				t.Helper()
				if err := os.WriteFile(path, []byte(content), 0600); err != nil {
					t.Fatal(err)
				}
			}
			write(filepath.Join(project, "pom.xml"), pom("app", "1", dependency("left", "1")+dependency("right", "1")))
			if test.models {
				write(filepath.Join(project, "pom.xml"), `<project><parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>`+test.left+`</version><relativePath/></parent><groupId>fixture</groupId><artifactId>app</artifactId><version>9</version><dependencyManagement><dependencies>`+strings.Replace(dependency("bom", "${bom.version}"), "</dependency>", "<type>pom</type><scope>import</scope></dependency>", 1)+`</dependencies></dependencyManagement><dependencies>`+dependency("target", "")+`</dependencies></project>`)
			}
			if test.modules {
				write(filepath.Join(project, "pom.xml"), `<project><groupId>fixture</groupId><artifactId>app</artifactId><version>1</version><dependencies>`+dependency("target", "[2]")+`</dependencies><profiles><profile><id>selected</id><properties><module.name>child</module.name></properties><modules><module>${module.name}</module></modules></profile></profiles></project>`)
				if err := os.Mkdir(filepath.Join(project, "child"), 0700); err != nil {
					t.Fatal(err)
				}
				write(filepath.Join(project, "child", "pom.xml"), pom("child", "1", dependency("module-leaf", "1")))
			}
			user, global := filepath.Join(workspace, "user.xml"), filepath.Join(workspace, "global.xml")
			write(user, fmt.Sprintf(`<settings><mirrors><mirror><id>private</id><mirrorOf>*</mirrorOf><url>%s</url></mirror></mirrors></settings>`, repository.URL))
			write(global, `<settings><servers><server><id>private</id><username>fixture</username><password>secret</password></server></servers></settings>`)
			cfg := settings.Config{CacheDir: t.TempDir(), Java: java.Config{Settings: user, GlobalSettings: global, LocalRepository: t.TempDir()}, Optional: common.ExecutionOptions{Build: common.BuildOff}}
			cfg.Java.Profiles = test.profiles
			result := opensca.RunTask(context.Background(), &opensca.TaskArg{DataOrigin: project, InputType: "project", Config: cfg})
			wantRoots := 1
			if test.modules && len(test.profiles) == 1 {
				wantRoots = 2
			}
			if result.Error != nil || len(result.Deps) != wantRoots {
				t.Fatalf("SDK result: %v", result.Error)
			}
			if wantRoots == 2 {
				combined := &model.DepGraph{}
				for _, root := range result.Deps {
					combined.AppendChild(root)
				}
				result.Deps = []*model.DepGraph{combined}
			}
			if (len(result.Diagnostics) > 0) != test.partial {
				t.Fatalf("SDK diagnostics=%v", result.Diagnostics)
			}
			sdk := detail.NewDepDetailGraph(result.Deps[0])
			seen := false
			result.Deps[0].ForEachNode(func(_, node *model.DepGraph) bool {
				if node.Name == "target" {
					seen = true
					if node.Version != test.want {
						t.Fatalf("target version=%q", node.Version)
					}
					if test.partial && len(node.Children) != 0 {
						t.Fatal("conflict has descendants")
					}
				}
				if strings.HasPrefix(node.Name, "leaf") && node.Name != "leaf"+test.want {
					t.Fatalf("stale child=%s", node.Name)
				}
				return true
			})
			if !seen {
				t.Fatal("target identity lost")
			}
			cfg.CacheDir = t.TempDir()
			data, err := json.Marshal(cfg)
			if err != nil {
				t.Fatal(err)
			}
			var cli map[string]any
			if err := json.Unmarshal(data, &cli); err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(t.TempDir(), "result.json")
			cli["path"], cli["input_type"], cli["deps_only"], cli["out"], cli["log"] = project, "project", true, out, filepath.Join(t.TempDir(), "cli.log")
			data, err = json.Marshal(cli)
			if err != nil {
				t.Fatal(err)
			}
			configPath := filepath.Join(t.TempDir(), "config.json")
			write(configPath, string(data))
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, binary, "-config", configPath)
			command.Dir = workspace
			output, err := command.CombinedOutput()
			wantExit := 0
			if test.partial {
				wantExit = scanExitPartial
			}
			if command.ProcessState == nil || command.ProcessState.ExitCode() != wantExit {
				t.Fatalf("CLI: %v\n%s", err, output)
			}
			data, err = os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			var report detail.DepDetailGraph
			if err := json.Unmarshal(data, &report); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(parityGraph(&report), parityGraph(sdk)) {
				t.Fatalf("CLI/SDK graph mismatch: %v / %v", parityGraph(&report), parityGraph(sdk))
			}
			report.ForEach(func(node *detail.DepDetailGraph) bool {
				if node.Name == "target" {
					source := model.VersionSourceResolved
					if test.partial {
						source = model.VersionSourceUnresolved
					}
					if test.name == "conflict" {
						// The conflicting exact pin remains declaration provenance;
						// the empty Version and absent children show no selection.
						source = "declared_exact"
					}
					if !test.models && node.VersionSource != source {
						t.Errorf("CLI source=%s want=%s", node.VersionSource, source)
					}
				}
				return true
			})
		})
	}
}
