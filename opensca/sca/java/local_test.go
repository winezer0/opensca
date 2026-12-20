package java

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/model"
)

func writePom(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

type javaTestConfig struct {
	Offline  bool
	CacheDir string
	Java     Config
	Optional common.ExecutionOptions
	Repo     common.Repositories
}

func javaConfig(t *testing.T) *javaTestConfig {
	t.Helper()
	return &javaTestConfig{Offline: true, CacheDir: t.TempDir(), Optional: common.ExecutionOptions{Build: common.BuildOff}}
}
func javaContext(t *testing.T, cfg *javaTestConfig) context.Context {
	t.Helper()
	client, err := common.NewHTTPClient(cfg.Optional.Proxy, cfg.Optional.VerifyTLS(), cfg.Offline)
	ctx := WithConfig(context.Background(), cfg.Java)
	ctx = common.WithRuntime(ctx, common.TaskRuntime{Offline: cfg.Offline, CacheDir: cfg.CacheDir, Optional: cfg.Optional, Repo: cfg.Repo, HTTPClient: client})
	closeResources := client.CloseIdleConnections
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeResources)
	return ctx
}
func TestLocalRepositorySettingsFallback(t *testing.T) {
	cfg := javaConfig(t)
	settingsFile := filepath.Join(t.TempDir(), "settings.xml")
	writePom(t, settingsFile, "<settings/>")
	cfg.Java.Settings = settingsFile
	t.Setenv("MAVEN_REPO_LOCAL", "")
	got, err := localRepository(javaContext(t, cfg))
	home, _ := os.UserHomeDir()
	if err != nil || got != filepath.Join(home, ".m2", "repository") {
		t.Fatal(got, err)
	}
	repo := t.TempDir()
	writePom(t, settingsFile, "<settings><localRepository>"+repo+"</localRepository></settings>")
	got, err = localRepository(javaContext(t, cfg))
	if err != nil || got != repo {
		t.Fatal(got, err)
	}
	cfg.Java.LocalRepository = t.TempDir()
	if got, _ = localRepository(javaContext(t, cfg)); got != cfg.Java.LocalRepository {
		t.Fatal(got)
	}
}
func TestOfflineParentAndTransitiveMetadata(t *testing.T) {
	cfg := javaConfig(t)
	repo := t.TempDir()
	cfg.Java.LocalRepository = repo
	writePom(t, filepath.Join(repo, "g", "parent", "1", "parent-1.pom"), `<project><groupId>g</groupId><artifactId>parent</artifactId><version>1</version><properties><v>2</v></properties></project>`)
	writePom(t, filepath.Join(repo, "g", "a", "2", "a-2.pom"), `<project><groupId>g</groupId><artifactId>a</artifactId><version>2</version><dependencies><dependency><groupId>g</groupId><artifactId>b</artifactId><version>3</version><scope>runtime</scope></dependency></dependencies></project>`)
	writePom(t, filepath.Join(repo, "g", "b", "3", "b-3.pom"), `<project><groupId>g</groupId><artifactId>b</artifactId><version>3</version></project>`)
	p := ReadPom(javaContext(t, cfg), strings.NewReader(`<project><parent><groupId>g</groupId><artifactId>parent</artifactId><version>1</version><relativePath/></parent><artifactId>app</artifactId><dependencies><dependency><groupId>g</groupId><artifactId>a</artifactId><version>${v}</version></dependency></dependencies></project>`))
	ctx, diags := model.WithDiagnostics(javaContext(t, cfg))
	var root *model.DepGraph
	ParsePoms(ctx, []*Pom{p}, nil, func(_ *Pom, r *model.DepGraph) { root = r })
	if len(diags.List()) != 0 || root == nil || len(root.Children) != 1 || root.Children[0].Version != "2" || len(root.Children[0].Children) != 1 {
		t.Fatalf("root=%+v diags=%v", root, diags.List())
	}
}
func TestRelativeParentOutsideScan(t *testing.T) {
	cfg := javaConfig(t)
	dir := t.TempDir()
	parent := filepath.Join(dir, "pom.xml")
	writePom(t, parent, `<project><groupId>g</groupId><artifactId>parent</artifactId><version>1</version></project>`)
	child := filepath.Join(dir, "child", "pom.xml")
	writePom(t, child, `<project><parent><groupId>g</groupId><artifactId>parent</artifactId><version>1</version></parent><artifactId>child</artifactId></project>`)
	p := readPomFile(javaContext(t, cfg), child)
	if relativeParent(javaContext(t, cfg), p.Parent) == nil {
		t.Fatal("default relativePath not resolved")
	}
	p.Parent.RelativePath = ".."
	if relativeParent(javaContext(t, cfg), p.Parent) == nil {
		t.Fatal("directory relativePath")
	}
	p.Parent.Version = "2"
	if relativeParent(javaContext(t, cfg), p.Parent) != nil {
		t.Fatal("accepted mismatched coordinates")
	}
	p = ReadPomAt(javaContext(t, cfg), strings.NewReader(`<project><parent><groupId>g</groupId><artifactId>parent</artifactId><version>1</version><relativePath/></parent><artifactId>child</artifactId></project>`), child)
	if relativeParent(javaContext(t, cfg), p.Parent) != nil {
		t.Fatal("explicit empty relativePath must disable filesystem lookup")
	}
}
func TestProfilesUseActivationAndOverride(t *testing.T) {
	cfg := javaConfig(t)
	cfg.Java.JDK = "21.0.1"
	data := `<project><groupId>g</groupId><artifactId>app</artifactId><version>1</version><properties><x>base</x></properties><profiles><profile><id>old</id><activation><jdk>1.8</jdk></activation><properties><x>old</x></properties></profile><profile><id>default</id><activation><activeByDefault>true</activeByDefault></activation><properties><x>default</x></properties></profile><profile><id>new</id><activation><jdk>[17,)</jdk><property><name>enable</name></property></activation><properties><x>new</x></properties></profile></profiles></project>`
	p := ReadPom(javaContext(t, cfg), strings.NewReader(data))
	if p.Properties["x"].Value != "default" {
		t.Fatal(p.Properties)
	}
	cfg.Java.Properties = map[string]string{"enable": "true"}
	p = ReadPom(javaContext(t, cfg), strings.NewReader(data))
	if p.Properties["x"].Value != "new" {
		t.Fatal(p.Properties)
	}
	cfg.Java.Profiles = []string{"old"}
	cfg.Java.Properties = nil
	p = ReadPom(javaContext(t, cfg), strings.NewReader(data))
	if p.Properties["x"].Value != "old" {
		t.Fatal(p.Properties)
	}
	cfg.Java.Properties = map[string]string{"x": "user"}
	p = ReadPom(javaContext(t, cfg), strings.NewReader(data))
	if p.Properties["x"].Value != "user" {
		t.Fatal(p.Properties)
	}
}

func TestCustomMavenOriginsUseIsolatedTaskConfiguration(t *testing.T) {
	cfg := javaConfig(t)
	cfg.Java.Properties = map[string]string{"leaf.version": "2"}
	source := func(ctx context.Context, group, artifact, version string) *Pom {
		if artifact == "library" {
			return ReadPom(ctx, strings.NewReader(`<project><groupId>fixture</groupId><artifactId>library</artifactId><version>1</version><dependencies><dependency><groupId>fixture</groupId><artifactId>leaf</artifactId><version>${leaf.version}</version></dependency></dependencies></project>`))
		}
		return ReadPom(ctx, strings.NewReader(fmt.Sprintf(`<project><groupId>%s</groupId><artifactId>%s</artifactId><version>%s</version></project>`, group, artifact, version)))
	}
	first := RegisterMavenOrigin(javaContext(t, cfg), source)
	cfg.Java.Properties["leaf.version"] = "3"
	second := RegisterMavenOrigin(javaContext(t, cfg), source)
	for _, test := range []struct {
		name string
		ctx  context.Context
		want string
	}{
		{"first task retains its configuration", first, "2"},
		{"second task uses new configuration", second, "3"},
		{"unregistered task has no custom source", javaContext(t, cfg), ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			pom := ReadPom(test.ctx, strings.NewReader(`<project><groupId>fixture</groupId><artifactId>app</artifactId><version>1</version><dependencies><dependency><groupId>fixture</groupId><artifactId>library</artifactId><version>1</version></dependency></dependencies></project>`))
			ctx, diagnostics := model.WithDiagnostics(test.ctx)
			var root *model.DepGraph
			ParsePoms(ctx, []*Pom{pom}, nil, func(_ *Pom, graph *model.DepGraph) { root = graph })
			if root == nil || len(root.Children) != 1 {
				t.Fatalf("project graph lost: %+v", root)
			}
			if test.want == "" {
				if len(root.Children[0].Children) != 0 || len(diagnostics.List()) == 0 {
					t.Fatal("custom origin leaked into unregistered task")
				}
				return
			}
			children := root.Children[0].Children
			if len(children) != 1 || children[0].Version != test.want || len(diagnostics.List()) != 0 {
				t.Fatalf("children=%v diagnostics=%v", children, diagnostics.List())
			}
		})
	}
}
