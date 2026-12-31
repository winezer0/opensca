package opensca

import (
	"fmt"
	"github.com/winezer0/opensca/v3/opensca/settings"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npmsource"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestTaskPnpmRemoteSourcesNeverDownload(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	source := server.URL + "/xlsx@999.0.0.tgz"
	for _, major := range []int{5, 6, 9} {
		for _, tc := range []struct {
			name, metadata string
			unresolved     bool
		}{
			{"locked", "name: fixture, version: 0.20.3,", false},
			{"missing", "", true},
			{"invalid-version", "version: '^0.20.3',", true},
			{"conflict", "name: different, version: 0.20.3,", true},
		} {
			t.Run(fmt.Sprintf("v%d/%s", major, tc.name), func(t *testing.T) {
				root := t.TempDir()
				lock := strings.ReplaceAll(localLock(major, tc.metadata, true), "file:vendor/renamed_pkg@build.tgz", source)
				if err := os.WriteFile(filepath.Join(root, "pnpm-lock.yaml"), []byte(lock), 0600); err != nil {
					t.Fatal(err)
				}
				result := RunTask(t.Context(), &TaskArg{Name: "remote-source", DataOrigin: root, InputType: "project", Config: settings.Config{CacheDir: t.TempDir()}})
				if result.Error != nil {
					t.Fatal(result.Error)
				}
				docResult, err := result.InventoryResult(inventory.Limits{})
				doc := docResult.Document
				if err != nil {
					t.Fatal(err)
				}
				if err := inventory.ValidateReferences(doc); err != nil {
					t.Fatal(err)
				}
				found := false
				for _, c := range doc.Components {
					if c.Name != "fixture" {
						continue
					}
					found = true
					if c.DeclaredVersion != source || c.Context[npmsource.ContextSource] != source {
						t.Fatalf("source lost %+v", c)
					}
					if tc.unresolved {
						if c.Version != "" || len(doc.Diagnostics) == 0 {
							t.Fatalf("unresolved source invented identity %+v", c)
						}
					} else if c.Version != "0.20.3" || c.VersionSource != npmsource.VersionSourceRemoteLockfile {
						t.Fatalf("remote identity %+v", c)
					}
				}
				if !found || len(doc.Components) != 2 {
					t.Fatalf("unrelated components lost %+v", doc.Components)
				}
			})
		}
	}
	if requests.Load() != 0 {
		t.Fatalf("downloaded remote archive %d times", requests.Load())
	}
}
