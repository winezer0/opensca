package opensca

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/winezer0/opensca/v4/opensca/model"
	"github.com/winezer0/opensca/v4/opensca/sca"
	"github.com/winezer0/opensca/v4/opensca/settings"
	"github.com/winezer0/scago/inventory"
)

type discoveryProbe struct{}

func (discoveryProbe) Language() model.Language { return model.Lan_Java }
func (discoveryProbe) Filter(path string) bool  { return filepath.Base(path) == "outcome.txt" }
func (discoveryProbe) Sca(_ context.Context, _ *model.File, files []*model.File, callback model.ResCallback) {
	root := &model.DepGraph{Name: "app", Project: true}
	root.AppendChild(&model.DepGraph{Name: "lib", PackageURL: "pkg:maven/g/lib@1", Version: "1"})
	callback(files[0], root)
}

func TestTraversalFailureRetainsKnownCandidates(t *testing.T) {
	for _, test := range []struct {
		name, remove string
	}{
		{name: "complete traversal"},
		{name: "removed directory during traversal", remove: "b-missing"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.Mkdir(filepath.Join(root, "b-missing"), 0700); err != nil {
				t.Fatal(err)
			}
			for name, body := range map[string]string{"a-trigger.txt": "trigger", "outcome.txt": "component"} {
				if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0600); err != nil {
					t.Fatal(err)
				}
			}
			result := RunTask(context.Background(), &TaskArg{
				DataOrigin: root, Sca: []sca.Sca{discoveryProbe{}},
				Config: settings.Config{Offline: true, CacheDir: t.TempDir()},
				ExtractFileFilter: func(path string) bool {
					if filepath.Base(path) == "a-trigger.txt" && test.remove != "" {
						if err := os.Remove(filepath.Join(root, test.remove)); err != nil {
							t.Fatalf("remove unread directory: %v", err)
						}
					}
					return false
				},
			})
			if result.Error != nil || len(result.Deps) != 1 {
				t.Fatalf("native result: error=%v graphs=%d", result.Error, len(result.Deps))
			}
			published, err := result.InventoryResult(inventory.Limits{})
			if err != nil || published.Status != inventory.StatusPartial {
				t.Fatalf("publication: %+v %v", published, err)
			}
			if candidates := inventory.ForMatching(published.Document).Components; len(candidates) != 1 || candidates[0].Name != "lib" {
				t.Fatalf("known candidate lost: %+v", candidates)
			}
			seen := false
			for _, diagnostic := range published.AllDiagnostics() {
				if diagnostic.Code == "discovery_read_failed" {
					seen = diagnostic.Incomplete()
				}
			}
			if seen != (test.remove != "") {
				t.Fatalf("traversal diagnostic=%v want=%v", seen, test.remove != "")
			}
			data, err := json.Marshal(published)
			if err != nil {
				t.Fatal(err)
			}
			var read inventory.Result
			if err := json.Unmarshal(data, &read); err != nil || len(inventory.ForMatching(read.Document).Components) != 1 {
				t.Fatalf("result readback: %v %+v", err, read)
			}
		})
	}
}
