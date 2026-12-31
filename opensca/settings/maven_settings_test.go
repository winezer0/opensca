package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/winezer0/opensca/v4/opensca/common"
	nativeinventory "github.com/winezer0/opensca/v4/opensca/inventory"
	"github.com/winezer0/opensca/v4/opensca/model"
	"github.com/winezer0/opensca/v4/opensca/sca/java"
	"github.com/winezer0/scago/inventory"
)

func writeSettingsFixture(t *testing.T, name, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMavenSettingsReachParentBOMAndTransitiveDependencies(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		user, password, ok := r.BasicAuth()
		if !ok || user != "fixture" || password != "secret" {
			w.WriteHeader(401)
			return
		}
		var pom string
		switch r.URL.Path {
		case "/g/parent/1/parent-1.pom":
			pom = `<project><groupId>g</groupId><artifactId>parent</artifactId><version>1</version></project>`
		case "/g/bom/1/bom-1.pom":
			pom = `<project><groupId>g</groupId><artifactId>bom</artifactId><version>1</version><dependencyManagement><dependencies><dependency><groupId>g</groupId><artifactId>library</artifactId><version>${library.version}</version></dependency></dependencies></dependencyManagement></project>`
		case "/g/library/1/library-1.pom":
			pom = `<project><groupId>g</groupId><artifactId>library</artifactId><version>1</version><dependencies><dependency><groupId>g</groupId><artifactId>leaf</artifactId><version>${leaf.version}</version></dependency></dependencies></project>`
		case "/g/leaf/2/leaf-2.pom":
			pom = `<project><groupId>g</groupId><artifactId>leaf</artifactId><version>2</version></project>`
		default:
			w.WriteHeader(404)
			return
		}
		if _, err := fmt.Fprint(w, pom); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	global := fmt.Sprintf(`<settings><mirrors><mirror><id>private</id><mirrorOf>*</mirrorOf><url>%s</url></mirror></mirrors><servers><server><id>private</id><username>fixture</username><password>secret</password></server></servers></settings>`, server.URL)
	user := `<settings><activeProfiles><activeProfile>selected</activeProfile></activeProfiles><profiles><profile><id>selected</id><properties><library.version>1</library.version><leaf.version>2</leaf.version></properties></profile></profiles></settings>`
	cfg := Config{CacheDir: t.TempDir(), Optional: common.ExecutionOptions{Build: common.BuildOff}, Java: java.Config{LocalRepository: t.TempDir(), Settings: writeSettingsFixture(t, "user.xml", user), GlobalSettings: writeSettingsFixture(t, "global.xml", global)}}
	ctx, cleanup, err := Assemble(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	ctx, diagnostics := model.WithDiagnostics(ctx)
	pom := java.ReadPom(ctx, strings.NewReader(`<project><parent><groupId>g</groupId><artifactId>parent</artifactId><version>1</version><relativePath/></parent><artifactId>app</artifactId><dependencyManagement><dependencies><dependency><groupId>g</groupId><artifactId>bom</artifactId><version>1</version><type>pom</type><scope>import</scope></dependency></dependencies></dependencyManagement><profiles><profile><id>selected</id><dependencies><dependency><groupId>g</groupId><artifactId>library</artifactId></dependency></dependencies></profile></profiles></project>`))
	var root *model.DepGraph
	java.ParsePoms(ctx, []*java.Pom{pom}, nil, func(_ *java.Pom, graph *model.DepGraph) { root = graph })
	if root == nil || len(root.Children) != 1 || root.Children[0].Name != "library" || root.Children[0].Version != "1" || len(root.Children[0].Children) != 1 || root.Children[0].Children[0].Version != "2" {
		t.Fatalf("settings did not reach full resolver chain: %+v diagnostics=%v", root, diagnostics.List())
	}
	if requests.Load() != 4 || len(diagnostics.List()) != 0 {
		t.Fatalf("requests=%d diagnostics=%v", requests.Load(), diagnostics.List())
	}
	document, err := nativeinventory.FromAnalysis(nativeinventory.Analysis{Graphs: []*model.DepGraph{root}}, inventory.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	result, err := inventory.NewResult(document, inventory.Execution{})
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var read inventory.Result
	if err := json.Unmarshal(data, &read); err != nil {
		t.Fatal(err)
	}
	if read.Status != inventory.StatusPartial || len(inventory.ForMatching(read.Document).Components) != 2 || len(read.Document.Relations) != 2 || requests.Load() != 4 {
		t.Fatal("native parent/BOM/profile/transitive facts changed during publication")
	}
}

func TestAssembleRetainsCallerHTTPClient(t *testing.T) {
	client := &http.Client{Transport: http.DefaultTransport.(*http.Transport).Clone()}
	ctx := common.WithRuntime(context.Background(), common.TaskRuntime{HTTPClient: client})
	cfg := Config{Java: java.Config{Settings: writeSettingsFixture(t, "user.xml", `<settings><proxies><proxy><protocol>invalid</protocol><host>invalid</host></proxy></proxies></settings>`), GlobalSettings: writeSettingsFixture(t, "global.xml", `<settings/>`)}}
	assembled, cleanup, err := Assemble(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	cleanup()
	if common.Client(assembled) != client {
		t.Fatal("caller-owned client was replaced")
	}
}
