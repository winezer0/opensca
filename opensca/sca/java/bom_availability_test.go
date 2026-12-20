package java

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/model"
)

// A missing managed BOM can change every transitive version in a family. Such
// a graph is partial even when every remaining concrete component is fetchable.
func TestBOMTimeoutAndExplicitBackupKeepCoverageTruthful(t *testing.T) {
	for _, backupEnabled := range []bool{false, true} {
		t.Run(fmt.Sprint("backup=", backupEnabled), func(t *testing.T) {
			var originalCalls, mirrorCalls, backupCalls atomic.Int32
			original := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				originalCalls.Add(1)
				t.Error("mirror was bypassed")
				w.WriteHeader(500)
			}))
			defer original.Close()
			mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mirrorCalls.Add(1)
				u, p, _ := r.BasicAuth()
				if u != "mirror" || p != "m" {
					t.Error("mirror credentials differ")
				}
				<-r.Context().Done()
			}))
			defer mirror.Close()
			backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				backupCalls.Add(1)
				u, p, _ := r.BasicAuth()
				if u != "backup" || p != "b" {
					t.Error("backup credentials differ")
				}
				if r.URL.Path != "/fixture/bom/2/bom-2.pom" {
					t.Errorf("unexpected backup path %s", r.URL.Path)
					http.NotFound(w, r)
					return
				}
				fmt.Fprint(w, `<project><groupId>fixture</groupId><artifactId>bom</artifactId><version>2</version><dependencyManagement><dependencies><dependency><groupId>fixture</groupId><artifactId>target</artifactId><version>2</version></dependency></dependencies></dependencyManagement></project>`)
			}))
			defer backup.Close()
			repo := t.TempDir()
			writePom(t, filepath.Join(repo, "fixture", "library", "1", "library-1.pom"), `<project><groupId>fixture</groupId><artifactId>library</artifactId><version>1</version><dependencies><dependency><groupId>fixture</groupId><artifactId>target</artifactId><version>1</version></dependency></dependencies></project>`)
			for _, v := range []string{"1", "2"} {
				writePom(t, filepath.Join(repo, "fixture", "target", v, "target-"+v+".pom"), `<project><groupId>fixture</groupId><artifactId>target</artifactId><version>`+v+`</version><dependencies><dependency><groupId>fixture</groupId><artifactId>leaf`+v+`</artifactId><version>1</version></dependency></dependencies></project>`)
				writePom(t, filepath.Join(repo, "fixture", "leaf"+v, "1", "leaf"+v+"-1.pom"), `<project><groupId>fixture</groupId><artifactId>leaf`+v+`</artifactId><version>1</version></project>`)
			}
			settings := fmt.Sprintf(`<settings><mirrors><mirror><id>mirror</id><mirrorOf>central</mirrorOf><url>%s</url></mirror></mirrors><servers><server><id>mirror</id><username>mirror</username><password>m</password></server><server><id>backup</id><username>backup</username><password>b</password></server></servers></settings>`, mirror.URL)
			repositories := []common.RepoConfig{{ID: "central", Url: original.URL}}
			if backupEnabled {
				repositories = append(repositories, common.RepoConfig{ID: "backup", Url: backup.URL})
			}
			ctx := settingsNetworkContext(t, preparedSettings(t, settings, `<settings/>`, Config{LocalRepository: repo}), repositories)
			client := *mavenRepositoryClient(ctx)
			client.Timeout = 50 * time.Millisecond
			ctx, closeClient, err := ConfigureNetwork(ctx, &client, true, true)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(closeClient)
			ctx, diagnostics := model.WithDiagnostics(ctx)
			p := ReadPom(ctx, strings.NewReader(`<project><groupId>fixture</groupId><artifactId>app</artifactId><version>1</version><dependencyManagement><dependencies><dependency><groupId>fixture</groupId><artifactId>bom</artifactId><version>2</version><type>pom</type><scope>import</scope></dependency></dependencies></dependencyManagement><dependencies><dependency><groupId>fixture</groupId><artifactId>library</artifactId><version>1</version></dependency></dependencies></project>`))
			var root *model.DepGraph
			ParsePoms(ctx, []*Pom{p}, nil, func(_ *Pom, r *model.DepGraph) { root = r })
			want := "1"
			if backupEnabled {
				want = "2"
			}
			if root == nil || len(root.Children) != 1 || len(root.Children[0].Children) != 1 {
				t.Fatalf("known library/target lost: %+v", root)
			}
			target := root.Children[0].Children[0]
			if target.Version != want || len(target.Children) != 1 || target.Children[0].Name != "leaf"+want {
				t.Fatalf("target=%+v children=%v", target, target.Children)
			}
			if (len(diagnostics.List()) == 0) != backupEnabled {
				t.Fatalf("backup=%t diagnostics=%v", backupEnabled, diagnostics.List())
			}
			if !backupEnabled && !strings.Contains(strings.Join(diagnostics.List(), ";"), "missing Maven metadata: fixture:bom:2") {
				t.Fatal(diagnostics.List())
			}
			if originalCalls.Load() != 0 || mirrorCalls.Load() != 2 || backupCalls.Load() != map[bool]int32{false: 0, true: 1}[backupEnabled] {
				t.Fatalf("requests=%d/%d/%d", originalCalls.Load(), mirrorCalls.Load(), backupCalls.Load())
			}
		})
	}
}
