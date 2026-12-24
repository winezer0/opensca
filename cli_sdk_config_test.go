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
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/titanous/json5"

	"github.com/winezer0/opensca/v3/cmd/config"
	"github.com/winezer0/opensca/v3/cmd/detail"
	"github.com/winezer0/opensca/v3/opensca"
	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/sca/java"
	"github.com/winezer0/opensca/v3/opensca/settings"
)

const parityProjectPOM = `<project><groupId>fixture</groupId><artifactId>app</artifactId><version>1</version><dependencies><dependency><groupId>fixture</groupId><artifactId>library</artifactId><version>1</version></dependency></dependencies></project>`
const parityLibraryPOM = `<project><groupId>fixture</groupId><artifactId>library</artifactId><version>1</version><dependencies><dependency><groupId>fixture</groupId><artifactId>leaf</artifactId><version>2</version></dependency></dependencies></project>`
const parityLeafPOM = `<project><groupId>fixture</groupId><artifactId>leaf</artifactId><version>2</version></project>`

func TestCLIAndSDKScanDefaultsMatch(t *testing.T) {
	var cli config.Config
	if err := json5.Unmarshal(defaultConfig, &cli); err != nil {
		t.Fatal(err)
	}
	cliCtx, closeCLI, err := settings.Assemble(context.Background(), cli.ScanConfig())
	if err != nil {
		t.Fatal(err)
	}
	defer closeCLI()
	sdkCtx, closeSDK, err := settings.Assemble(context.Background(), settings.Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer closeSDK()
	a, b := settings.From(cliCtx), settings.From(sdkCtx)
	if !reflect.DeepEqual(a.Repo, b.Repo) || !reflect.DeepEqual(a.Java, b.Java) || a.Optional.Build != b.Optional.Build || a.Optional.Proxy != b.Optional.Proxy || a.Optional.VerifyTLS() != b.Optional.VerifyTLS() || a.Offline != b.Offline || a.CacheDir != b.CacheDir {
		t.Fatalf("CLI defaults=%+v SDK defaults=%+v", a, b)
	}
	if common.Client(cliCtx) == common.Client(sdkCtx) {
		t.Fatal("tasks share an HTTP client")
	}
}

// TestCLIAndSDKConfigurationParity executes a built CLI, rather than simulating
// its initialization, against the same local project and JSON configuration.
func TestCLIAndSDKConfigurationParity(t *testing.T) {
	workspace := t.TempDir()
	binary := filepath.Join(workspace, "opensca-cli")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command("go", "build", "-mod=readonly", "-o", binary, ".")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}
	t.Setenv("SCA_VERSION_DIRECTORY_OFFLINE", "true")

	var repositoryCalls, rejectedAuth, proxyCalls atomic.Int32
	libraryPOM := parityLibraryPOM
	uniqueSnapshot := false
	servePOM := func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/fixture/library/1/library-1.pom":
			fmt.Fprint(w, libraryPOM)
		case "/fixture/library/1-SNAPSHOT/library-1-SNAPSHOT.pom":
			if uniqueSnapshot {
				http.NotFound(w, r)
				return
			}
			fmt.Fprint(w, libraryPOM)
		case "/fixture/library/1-SNAPSHOT/maven-metadata.xml":
			fmt.Fprint(w, `<metadata><versioning><lastUpdated>20261219010000</lastUpdated><snapshotVersions><snapshotVersion><extension>pom</extension><value>1-20261219.000000-1</value><updated>20261219000000</updated></snapshotVersion></snapshotVersions></versioning></metadata>`)
		case "/fixture/library/1-SNAPSHOT/library-1-20261219.000000-1.pom":
			fmt.Fprint(w, libraryPOM)
		case "/fixture/leaf/2/leaf-2.pom":
			fmt.Fprint(w, parityLeafPOM)
		case "/fixture/parent/1/parent-1.pom":
			fmt.Fprint(w, `<project><groupId>fixture</groupId><artifactId>parent</artifactId><version>1</version><properties><leaf.version>2</leaf.version></properties></project>`)
		default:
			http.NotFound(w, r)
		}
	}
	repository := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		repositoryCalls.Add(1)
		user, password, _ := r.BasicAuth()
		if user != "fixture" || password != "fixture-password" {
			rejectedAuth.Add(1)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		servePOM(w, r)
	}))
	defer repository.Close()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyCalls.Add(1)
		servePOM(w, r)
	}))
	defer proxy.Close()
	failed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	defer failed.Close()
	invalid := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `<project>`) }))
	defer invalid.Close()
	unavailable := httptest.NewServer(http.HandlerFunc(servePOM))
	unavailable.Close()
	tlsServer := httptest.NewTLSServer(http.HandlerFunc(servePOM))
	defer tlsServer.Close()
	trustedRepo := common.RepoConfig{Url: repository.URL, Username: "fixture", Password: "fixture-password"}
	manifestServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		repositoryCalls.Add(1)
		if r.Header.Get("Authorization") != "" {
			rejectedAuth.Add(1)
		}
		servePOM(w, r)
	}))
	defer manifestServer.Close()
	verify, insecure := true, false
	for _, test := range []struct {
		name                      string
		repos                     []common.RepoConfig
		proxy                     string
		offline                   bool
		tlsVerify                 *bool
		wantPartial               bool
		wantRepository, wantProxy int32
		mode                      common.BuildMode
		wantNodes                 int
		libraryPOM                string
		libraryVersion            string
		uniqueSnapshot            bool
		manifestRepository        bool
		sharedDirectLeaf          bool
		wantEdges                 int
	}{
		{name: "network enabled with builds off", repos: []common.RepoConfig{trustedRepo}, wantRepository: 2},
		{name: "shared direct and transitive dependency keeps both edges", repos: []common.RepoConfig{trustedRepo}, sharedDirectLeaf: true, wantRepository: 2, wantEdges: 3},
		{name: "manifest private repository reaches parent and transitive POMs", repos: []common.RepoConfig{{Url: failed.URL}}, manifestRepository: true, wantRepository: 3,
			libraryPOM: `<project><parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>1</version><relativePath/></parent><artifactId>library</artifactId><version>1</version><dependencies><dependency><groupId>fixture</groupId><artifactId>leaf</artifactId><version>${leaf.version}</version></dependency></dependencies></project>`},
		{name: "plain SNAPSHOT expands transitive dependencies", repos: []common.RepoConfig{trustedRepo}, libraryVersion: "1-SNAPSHOT", wantRepository: 2},
		{name: "timestamped SNAPSHOT metadata expands transitive dependencies", repos: []common.RepoConfig{trustedRepo}, libraryVersion: "1-SNAPSHOT", uniqueSnapshot: true, wantRepository: 4},
		{name: "pinned timestamp uses SNAPSHOT directory", repos: []common.RepoConfig{trustedRepo}, libraryVersion: "1-20261219.000000-1", uniqueSnapshot: true, wantRepository: 2},
		{name: "node issues are task diagnostics", repos: []common.RepoConfig{trustedRepo}, wantRepository: 2, wantPartial: true, wantNodes: 3,
			libraryPOM: strings.Replace(parityLibraryPOM, "</project>", `<profiles><profile><id>external-file</id><activation><file><exists>marker</exists></file></activation><properties><leaf.version>2</leaf.version></properties></profile></profiles></project>`, 1)},
		{name: "build-only unknown activation is informational in CLI and SDK", repos: []common.RepoConfig{trustedRepo}, wantRepository: 2, wantNodes: 3,
			libraryPOM: strings.Replace(parityLibraryPOM, "</project>", `<profiles><profile><id>docs</id><activation><file><exists>target-marker</exists></file></activation><build><plugins/></build></profile></profiles></project>`, 1)},
		{name: "unknown target environment stays partial in CLI and SDK", repos: []common.RepoConfig{trustedRepo}, wantRepository: 2, wantPartial: true, wantNodes: 3,
			libraryPOM: strings.Replace(parityLibraryPOM, "</project>", `<profiles><profile><id>target</id><activation><jdk>99</jdk><os><family>windows</family><arch>unknown-target</arch></os><property><name>env.OPENSCA_PROFILE_TARGET</name><value>target</value></property></activation><properties><leaf.version>2</leaf.version></properties></profile></profiles></project>`, 1)},
		{name: "HTTP error fallback", repos: []common.RepoConfig{{Url: failed.URL}, trustedRepo}, wantRepository: 2},
		{name: "invalid POM fallback", repos: []common.RepoConfig{{Url: invalid.URL}, trustedRepo}, wantRepository: 2},
		{name: "malformed URL fallback", repos: []common.RepoConfig{{Url: "http://[bad"}, trustedRepo}, wantRepository: 2},
		{name: "all repositories failed", repos: []common.RepoConfig{{Url: failed.URL}}, wantPartial: true},
		{name: "offline", repos: []common.RepoConfig{trustedRepo}, offline: true, wantPartial: true},
		{name: "proxy routes metadata", repos: []common.RepoConfig{{Url: "http://repository.invalid"}}, proxy: proxy.URL, wantProxy: 2},
		{name: "failed proxy cannot bypass", repos: []common.RepoConfig{trustedRepo}, proxy: unavailable.URL, wantPartial: true},
		{name: "failed SOCKS5 proxy cannot bypass", repos: []common.RepoConfig{trustedRepo}, proxy: strings.Replace(unavailable.URL, "http://", "socks5://", 1), wantPartial: true},
		{name: "failed SOCKS5h proxy cannot bypass", repos: []common.RepoConfig{trustedRepo}, proxy: strings.Replace(unavailable.URL, "http://", "socks5h://", 1), wantPartial: true},
		{name: "TLS verification rejects untrusted server", repos: []common.RepoConfig{{Url: tlsServer.URL}}, tlsVerify: &verify, wantPartial: true},
		{name: "explicit TLS opt out", repos: []common.RepoConfig{{Url: tlsServer.URL}}, tlsVerify: &insecure},
		{name: "direct task after proxy and TLS tasks", repos: []common.RepoConfig{trustedRepo}, wantRepository: 2},
		{name: "auto build failure uses static parsing", repos: []common.RepoConfig{trustedRepo}, mode: common.BuildAuto, wantPartial: true, wantNodes: 3, wantRepository: 2},
		{name: "enabled build failure uses static parsing", repos: []common.RepoConfig{trustedRepo}, mode: common.BuildOn, wantPartial: true, wantNodes: 3, wantRepository: 2},
		{name: "offline overrides enabled builds", repos: []common.RepoConfig{trustedRepo}, mode: common.BuildOn, offline: true, wantPartial: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			libraryPOM = parityLibraryPOM
			uniqueSnapshot = test.uniqueSnapshot
			if test.libraryPOM != "" {
				libraryPOM = test.libraryPOM
			}
			projectPOM := parityProjectPOM
			if test.sharedDirectLeaf {
				projectPOM = strings.Replace(projectPOM, "</dependencies>", "<dependency><groupId>fixture</groupId><artifactId>leaf</artifactId><version>2</version></dependency></dependencies>", 1)
			}
			if test.manifestRepository {
				projectPOM = strings.Replace(projectPOM, "</project>", "<repositories><repository><url>"+manifestServer.URL+"</url></repository></repositories></project>", 1)
			}
			if test.libraryVersion != "" {
				projectPOM = strings.Replace(projectPOM, "<artifactId>library</artifactId><version>1</version>", "<artifactId>library</artifactId><version>"+test.libraryVersion+"</version>", 1)
				libraryPOM = strings.Replace(libraryPOM, "<version>1</version>", "<version>1-SNAPSHOT</version>", 1)
			}
			project := t.TempDir()
			if err := os.WriteFile(filepath.Join(project, "pom.xml"), []byte(projectPOM), 0600); err != nil {
				t.Fatal(err)
			}
			cfg := settings.Config{CacheDir: filepath.Join(t.TempDir(), "cache"), Java: java.Config{LocalRepository: t.TempDir(), MavenCommand: filepath.Join(project, "must-not-execute")},
				Offline: test.offline, Repo: common.Repositories{Maven: test.repos},
				Optional: common.ExecutionOptions{Build: common.BuildOff, Proxy: test.proxy, TLSVerify: test.tlsVerify}}
			if test.mode != "" {
				cfg.Optional.Build = test.mode
			}
			input, err := json.Marshal(cfg)
			if err != nil {
				t.Fatal(err)
			}
			var sdkConfig settings.Config
			if err := json.Unmarshal(input, &sdkConfig); err != nil {
				t.Fatal(err)
			}
			repositoryCalls.Store(0)
			proxyCalls.Store(0)
			result := opensca.RunTask(context.Background(), &opensca.TaskArg{DataOrigin: project, InputType: "project", Config: sdkConfig})
			if result.Error != nil || len(result.Deps) != 1 {
				t.Fatalf("SDK: error=%v graphs=%d", result.Error, len(result.Deps))
			}
			checkRequests := func() {
				if repositoryCalls.Load() != test.wantRepository || proxyCalls.Load() != test.wantProxy || rejectedAuth.Load() != 0 {
					t.Fatalf("requests repository=%d proxy=%d auth failures=%d", repositoryCalls.Load(), proxyCalls.Load(), rejectedAuth.Load())
				}
			}
			checkRequests()
			sdkGraph := detail.NewDepDetailGraph(result.Deps[0])
			sdkDiagnostics := append([]string(nil), result.Diagnostics...)
			if (len(sdkDiagnostics) > 0) != test.wantPartial {
				t.Fatalf("SDK diagnostics=%v", sdkDiagnostics)
			}

			// Use an empty cache for the CLI so SDK downloads cannot hide a mismatch.
			var cliConfig map[string]any
			if err := json.Unmarshal(input, &cliConfig); err != nil {
				t.Fatal(err)
			}
			cliConfig["cache_dir"] = filepath.Join(t.TempDir(), "cache")
			cliConfig["path"], cliConfig["input_type"], cliConfig["deps_only"] = project, "project", true
			output := filepath.Join(t.TempDir(), "result.json")
			cliConfig["out"], cliConfig["log"] = output, filepath.Join(t.TempDir(), "scan.log")
			configPath := filepath.Join(t.TempDir(), "config.json")
			data, err := json.Marshal(cliConfig)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(configPath, data, 0600); err != nil {
				t.Fatal(err)
			}
			repositoryCalls.Store(0)
			proxyCalls.Store(0)
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, binary, "-config", configPath)
			command.Dir = workspace
			logs, runErr := command.CombinedOutput()
			wantExit := 0
			if test.wantPartial {
				wantExit = scanExitPartial
			}
			if command.ProcessState == nil || command.ProcessState.ExitCode() != wantExit {
				t.Fatalf("CLI exit: %v\n%s", runErr, logs)
			}
			checkRequests()
			data, err = os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			var cliGraph detail.DepDetailGraph
			if err := json.Unmarshal(data, &cliGraph); err != nil {
				t.Fatal(err)
			}
			var report struct {
				TaskInfo struct {
					Diagnostics []string `json:"diagnostics"`
				} `json:"task_info"`
			}
			if err := json.Unmarshal(data, &report); err != nil {
				t.Fatal(err)
			}
			if got, want := parityGraph(&cliGraph), parityGraph(sdkGraph); !reflect.DeepEqual(got, want) {
				t.Fatalf("CLI=%v\nSDK=%v", got, want)
			}
			if strings.Join(sdkDiagnostics, "\n") != strings.Join(report.TaskInfo.Diagnostics, "\n") {
				t.Fatalf("CLI diagnostics=%v SDK=%v", report.TaskInfo.Diagnostics, sdkDiagnostics)
			}
			wantNodes := 3
			if test.wantPartial {
				wantNodes = 2
			}
			if test.wantNodes != 0 {
				wantNodes = test.wantNodes
			}
			wantEdges := wantNodes - 1
			if test.wantEdges != 0 {
				wantEdges = test.wantEdges
			}
			if got := parityGraph(sdkGraph); len(got) != wantNodes+wantEdges {
				t.Fatalf("incomplete graph: %v", got)
			}
		})
	}
}

func parityGraph(root *detail.DepDetailGraph) []string {
	set := map[string]bool{}
	key := func(n *detail.DepDetailGraph) string {
		return fmt.Sprintf("%s:%s:%s:project=%t:direct=%t:dev=%t", n.Vendor, n.Name, n.Version, n.Project, n.Direct, n.Develop)
	}
	var visit func(*detail.DepDetailGraph)
	visit = func(n *detail.DepDetailGraph) {
		if n == nil || set["node:"+key(n)] {
			return
		}
		set["node:"+key(n)] = true
		for _, child := range n.Children {
			set["edge:"+key(n)+"->"+key(child)] = true
			visit(child)
		}
	}
	visit(root)
	result := make([]string, 0, len(set))
	for item := range set {
		result = append(result, item)
	}
	sort.Strings(result)
	return result
}
