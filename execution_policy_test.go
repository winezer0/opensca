package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/winezer0/opensca/v4/opensca"
	"github.com/winezer0/opensca/v4/opensca/common"
	"github.com/winezer0/opensca/v4/opensca/model"
	"github.com/winezer0/opensca/v4/opensca/sca/golang"
	"github.com/winezer0/opensca/v4/opensca/sca/groovy"
	"github.com/winezer0/opensca/v4/opensca/sca/java"
	"github.com/winezer0/opensca/v4/opensca/sca/python"
	"github.com/winezer0/opensca/v4/opensca/settings"
	"github.com/winezer0/scago/inventory"
)

// policyTools runs fixed, local programs instead of Maven/Go/Gradle/pipenv.
// No project-provided build code or external repository is executed by these tests.
func policyTools(t *testing.T) string {
	t.Helper()
	const source = `package main
import("fmt";"os";"path/filepath";"strings")
func main(){
 name:=strings.TrimSuffix(filepath.Base(os.Args[0]),".exe")
 f,err:=os.OpenFile(os.Getenv("OPENSCA_TEST_BUILD_LOG"),os.O_CREATE|os.O_APPEND|os.O_WRONLY,0600);if err!=nil{panic(err)}
 if _,err=fmt.Fprintln(f,name);err!=nil{panic(err)};if err=f.Close();err!=nil{panic(err)}
 if os.Getenv("OPENSCA_TEST_BUILD_FAIL")=="true"{os.Exit(1)}
 switch name{
 case "mvn":
 if os.Getenv("OPENSCA_TEST_MAVEN_DETAIL_FAIL")=="true"{for _,arg:=range os.Args[1:]{if arg=="-Dverbose=true"{os.Exit(1)}}}
 for _,arg:=range os.Args[1:]{
 if strings.HasPrefix(arg,"-DoutputFile="){
 data:="{\"groupId\":\"fixture\",\"artifactId\":\"app\",\"version\":\"1\",\"type\":\"jar\",\"children\":[{\"groupId\":\"fixture\",\"artifactId\":\"leaf\",\"version\":\"3\",\"type\":\"jar\",\"scope\":\"compile\",\"optional\":\"false\",\"children\":[]}]}";
 if err:=os.WriteFile(strings.TrimPrefix(arg,"-DoutputFile="),[]byte(data),0600);err!=nil{panic(err)}
 }}
 case "go":fmt.Print("fixture/app fixture/leaf@v3.0.0\n")
 case "gradle":fmt.Print("openscaDepStart[{\"groupId\":\"fixture\",\"artifactId\":\"leaf\",\"version\":\"3\"}]openscaDepEnd")
 case "pipenv":if len(os.Args)>1&&os.Args[1]=="graph"{fmt.Println("leaf==3")}
 }
}`
	dir := t.TempDir()
	path := filepath.Join(dir, "main.go")
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, "stub")
	command := exec.Command("go", "build", "-o", binary, path)
	command.Env = append(os.Environ(), "CGO_ENABLED=0")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build controlled tool: %v %s", err, output)
	}
	data, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"mvn", "go", "gradle", "python", "pipenv"} {
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}

func TestParserBuildPolicyIndependentOfNetwork(t *testing.T) {
	policyTools(t)
	for _, offline := range []bool{false, true} {
		for _, mode := range []common.BuildMode{"", common.BuildOff, common.BuildAuto, common.BuildOn} {
			t.Run(fmt.Sprintf("offline=%t/build=%s", offline, mode), func(t *testing.T) {
				root := t.TempDir()
				ctx, closeResources, err := settings.Assemble(context.Background(), settings.Config{Offline: offline, CacheDir: t.TempDir(), Optional: common.ExecutionOptions{Build: mode}})
				if err != nil {
					t.Fatal(err)
				}
				defer closeResources()
				write := func(name, content string) *model.File {
					path := filepath.Join(root, name)
					if err := os.WriteFile(path, []byte(content), 0600); err != nil {
						t.Fatal(err)
					}
					return model.NewFile(path, name)
				}
				pomFile := write("pom.xml", `<project><groupId>fixture</groupId><artifactId>app</artifactId><version>1</version></project>`)
				pom := &java.Pom{File: pomFile}
				pom.GroupId, pom.ArtifactId, pom.Version = "fixture", "app", "1"
				mod := write("go.mod", "module fixture/app\n\ngo 1.22\n")
				requirements := write("requirements.txt", "leaf==3\n")
				parsers := []struct {
					name string
					run  func(context.Context) bool
				}{
					{"maven", func(ctx context.Context) bool { return java.MvnTree(ctx, pom) != nil }},
					{"go", func(ctx context.Context) bool { return golang.GoModGraph(ctx, mod) != nil }},
					{"gradle", func(ctx context.Context) bool { return len(groovy.GradleTree(ctx, model.NewFile(root, "."))) > 0 }},
					{"python", func(ctx context.Context) bool { return python.ParsePythonWithEnv(ctx, requirements) != nil }},
				}
				for _, parser := range parsers {
					t.Run(parser.name, func(t *testing.T) {
						log := filepath.Join(t.TempDir(), "build.log")
						t.Setenv("OPENSCA_TEST_BUILD_LOG", log)
						want := mode != common.BuildOff
						if got := parser.run(ctx); got != want {
							t.Fatalf("resolved=%t, want=%t", got, want)
						}
						_, err := os.Stat(log)
						if want && err != nil || !want && !os.IsNotExist(err) {
							t.Fatalf("external command evidence: %v; want execution=%t", err, want)
						}
						canceled, cancel := context.WithCancel(ctx)
						cancel()
						if parser.run(canceled) {
							t.Fatal("canceled build produced a graph")
						}
					})
				}
			})
		}
	}
}

func TestMavenSDKCLIIndependentExecutionPolicy(t *testing.T) {
	tools := policyTools(t)
	t.Setenv("SCA_VERSION_DIRECTORY_OFFLINE", "true")
	for _, offline := range []bool{false, true} {
		for _, mode := range []common.BuildMode{common.BuildOff, common.BuildOn, common.BuildAuto} {
			t.Run(fmt.Sprintf("offline=%t/build=%s", offline, mode), func(t *testing.T) {
				root := t.TempDir()
				project := `<project><groupId>fixture</groupId><artifactId>app</artifactId><version>1</version><dependencies><dependency><groupId>fixture</groupId><artifactId>leaf</artifactId><version>2</version></dependency></dependencies></project>`
				if err := os.WriteFile(filepath.Join(root, "pom.xml"), []byte(project), 0600); err != nil {
					t.Fatal(err)
				}
				cfg := settings.Config{Offline: offline, CacheDir: t.TempDir(), Optional: common.ExecutionOptions{Build: mode}}
				cfg.Java.LocalRepository = t.TempDir()
				maven := "mvn"
				if runtime.GOOS == "windows" {
					maven += ".exe"
				}
				cfg.Java.MavenCommand = filepath.Join(tools, maven)
				path := filepath.Join(cfg.Java.LocalRepository, "fixture", "leaf", "2", "leaf-2.pom")
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(`<project><groupId>fixture</groupId><artifactId>leaf</artifactId><version>2</version></project>`), 0600); err != nil {
					t.Fatal(err)
				}
				t.Setenv("OPENSCA_TEST_BUILD_LOG", filepath.Join(t.TempDir(), "build.log"))
				result := opensca.RunTask(context.Background(), &opensca.TaskArg{DataOrigin: root, InputType: "project", Config: cfg})
				if result.Error != nil || len(result.Diagnostics) != 0 {
					t.Fatalf("SDK error=%v diagnostics=%v", result.Error, result.Diagnostics)
				}
				want := "2"
				if mode != common.BuildOff {
					want = "3"
				}
				found := false
				for _, graph := range result.Deps {
					graph.ForEachNode(func(_, node *model.DepGraph) bool {
						if node.Name == "leaf" && node.Version == want {
							found = true
						}
						return true
					})
				}
				if !found {
					t.Fatalf("SDK did not select leaf@%s", want)
				}
				t.Run("built CLI", func(t *testing.T) {
					binary := os.Getenv("OPENSCA_TEST_CLI_BINARY")
					if binary == "" {
						t.Skip("set OPENSCA_TEST_CLI_BINARY to the reviewed CLI")
					}
					body, err := json.Marshal(cfg)
					if err != nil {
						t.Fatal(err)
					}
					configPath, report := filepath.Join(t.TempDir(), "config.json"), filepath.Join(t.TempDir(), "inventory.cdx.json")
					if err := os.WriteFile(configPath, body, 0600); err != nil {
						t.Fatal(err)
					}
					command := exec.Command(binary, "-config", configPath, "-path", root, "-out", report, "-log", filepath.Join(t.TempDir(), "cli.log"), "-deps-only", fmt.Sprintf("-offline=%t", offline), "-build", string(mode))
					if output, err := command.CombinedOutput(); err != nil {
						t.Fatalf("CLI: %v %s", err, output)
					}
					data, err := os.ReadFile(report)
					if err != nil {
						t.Fatal(err)
					}
					if !strings.Contains(string(data), "pkg:maven/fixture/leaf@"+want) {
						t.Fatalf("CLI did not select leaf@%s: %s", want, data)
					}
				})
			})
		}
	}
}

func TestExternalBuildFailureIsReported(t *testing.T) {
	policyTools(t)
	t.Setenv("OPENSCA_TEST_BUILD_FAIL", "true")
	for _, mode := range []common.BuildMode{common.BuildAuto, common.BuildOn} {
		t.Run(string(mode), func(t *testing.T) {
			ctx, closeResources, err := settings.Assemble(context.Background(), settings.Config{Optional: common.ExecutionOptions{Build: mode}})
			if err != nil {
				t.Fatal(err)
			}
			defer closeResources()
			root := t.TempDir()
			write := func(name, content string) *model.File {
				path := filepath.Join(root, name)
				if err := os.WriteFile(path, []byte(content), 0600); err != nil {
					t.Fatal(err)
				}
				return model.NewFile(path, name)
			}
			pom := &java.Pom{File: write("pom.xml", "<project/>")}
			mod := write("go.mod", "module fixture/app\n")
			requirements := write("requirements.txt", "leaf==3\n")
			for _, parser := range []struct {
				name string
				run  func(context.Context)
			}{
				{"maven", func(ctx context.Context) { java.MvnTree(ctx, pom) }},
				{"go", func(ctx context.Context) { golang.GoModGraph(ctx, mod) }},
				{"gradle", func(ctx context.Context) { groovy.GradleTree(ctx, model.NewFile(root, ".")) }},
				{"python", func(ctx context.Context) { python.ParsePythonWithEnv(ctx, requirements) }},
			} {
				t.Run(parser.name, func(t *testing.T) {
					t.Setenv("OPENSCA_TEST_BUILD_LOG", filepath.Join(t.TempDir(), "build.log"))
					ctx, issues := model.WithDiagnostics(ctx)
					parser.run(ctx)
					prefix := "external dependency resolution failed"
					if mode == common.BuildOn {
						prefix = "build=on requirement not met"
					}
					if got := issues.List(); len(got) == 0 || !strings.Contains(got[0], prefix) {
						t.Fatalf("diagnostics=%v; want %s", got, prefix)
					}
				})
			}
		})
	}
}

func TestMavenDetailedObservationFailureRetainsSelected(t *testing.T) {
	policyTools(t)
	t.Setenv("OPENSCA_TEST_BUILD_LOG", filepath.Join(t.TempDir(), "build.log"))
	t.Setenv("OPENSCA_TEST_MAVEN_DETAIL_FAIL", "true")
	ctx, cleanup, err := settings.Assemble(context.Background(), settings.Config{Offline: true, CacheDir: t.TempDir(), Optional: common.ExecutionOptions{Build: common.BuildOn}})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	ctx, diagnostics := model.WithDiagnostics(ctx)
	path := filepath.Join(t.TempDir(), "pom.xml")
	if err := os.WriteFile(path, []byte("<project/>"), 0600); err != nil {
		t.Fatal(err)
	}
	pom := &java.Pom{File: model.NewFile(path, "pom.xml")}
	pom.GroupId, pom.ArtifactId, pom.Version = "fixture", "app", "1"
	root := java.MvnTree(ctx, pom)
	if root == nil || len(root.Children) != 1 || root.Children[0].Name != "leaf" || root.Children[0].Version != "3" {
		t.Fatalf("selected facts lost: %+v", root)
	}
	if len(root.Diagnostics) != 1 || len(diagnostics.List()) == 0 {
		t.Fatal("second observation failure was hidden")
	}
	native := opensca.TaskResult{Deps: []*model.DepGraph{root}, Diagnostics: diagnostics.List()}
	result, err := native.InventoryResult(inventory.Limits{})
	if err != nil || result.Status != inventory.StatusPartial {
		t.Fatalf("publication: %+v %v", result, err)
	}
	for _, scope := range []inventory.Scope{{}, {ExcludeDev: true}, {DirectOnly: true}} {
		view, err := result.ForScope(scope)
		if err != nil || len(inventory.ForMatching(view.Document).Components) != 1 {
			t.Fatalf("known candidate lost after failure/scope: %+v %v", view, err)
		}
	}
}
