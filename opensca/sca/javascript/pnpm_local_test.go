package javascript

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	nativeinventory "github.com/winezer0/opensca/v3/opensca/inventory"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/localpackage"
	"os"
	"path/filepath"
	"testing"
)

func writeLocalArchive(t *testing.T, root, name, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "package/package.json", Mode: 0600, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []interface{ Close() error }{tw, gz, f} {
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func localLock(major int, metadata string, snapshot bool) string {
	source := "file:vendor/renamed_pkg@build.tgz"
	if major == 5 {
		return fmt.Sprintf("lockfileVersion: 5.4\ndependencies: {fixture: '%s', control: 1.0.0}\npackages:\n  '%s': {%s dependencies: {control: 1.0.0}}\n  /control/1.0.0: {}\n", source, source, metadata)
	}
	if major == 6 {
		return fmt.Sprintf("lockfileVersion: '6.0'\ndependencies: {fixture: {version: '%s'}, control: {version: 1.0.0}}\npackages:\n  '%s': {%s dependencies: {control: 1.0.0}}\n  /control@1.0.0: {}\n", source, source, metadata)
	}
	snapshots := ""
	if snapshot {
		snapshots = fmt.Sprintf("  'fixture@%s': {dependencies: {control: 1.0.0}}\n", source)
	}
	return fmt.Sprintf("lockfileVersion: '9.0'\nimporters:\n  .:\n    dependencies: {fixture: {version: '%s'}, control: {version: 1.0.0}}\npackages:\n  'fixture@%s': {%s}\n  control@1.0.0: {}\nsnapshots:\n%s  control@1.0.0: {}\n", source, source, metadata, snapshots)
}

func TestPnpmLocalIdentityAndPartialGraph(t *testing.T) {
	for _, major := range []int{5, 6, 9} {
		for _, tc := range []struct {
			name, metadata, body, wantSource string
			unresolved, snapshot             bool
		}{
			{"archive", "", `{"name":"fixture","version":"2.9.3"}`, localpackage.VersionSourceArchive, false, true},
			{"lock-metadata", "name: fixture, version: 2.9.3,", "", localpackage.VersionSourceLockfile, false, true},
			{"missing", "", "", "unresolved", true, true},
			{"corrupt", "", "not-json", "unresolved", true, true},
			{"conflict", "", `{"name":"different","version":"2.9.3"}`, "unresolved", true, true},
			{"missing-snapshot", "", `{"name":"fixture","version":"2.9.3"}`, localpackage.VersionSourceArchive, false, false},
		} {
			t.Run(fmt.Sprintf("v%d/%s", major, tc.name), func(t *testing.T) {
				root := t.TempDir()
				body := tc.body
				if body != "" {
					writeLocalArchive(t, root, "vendor/renamed_pkg@build.tgz", body)
				}
				lock := localLock(major, tc.metadata, tc.snapshot)
				if err := os.WriteFile(filepath.Join(root, "pnpm-lock.yaml"), []byte(lock), 0600); err != nil {
					t.Fatal(err)
				}
				graph, _, err := readPnpmLock(t.Context(), nil, model.NewFile(filepath.Join(root, "pnpm-lock.yaml"), "pnpm-lock.yaml"), nil)
				if err != nil {
					t.Fatal(err)
				}
				graph.Build(false, model.Lan_JavaScript)
				doc, err := nativeinventory.FromGraphs([]*model.DepGraph{graph}, inventory.Limits{})
				if err != nil {
					t.Fatal(err)
				}
				if err := inventory.ValidateReferences(doc); err != nil {
					t.Fatal(err)
				}
				var local, control *inventory.Component
				for i := range doc.Components {
					c := &doc.Components[i]
					if c.Name == "fixture" {
						local = c
					}
					if c.Name == "control" {
						control = c
					}
				}
				if local == nil || control == nil {
					t.Fatalf("partial graph lost: %+v", doc.Components)
				}
				if (local.Version == "") != tc.unresolved || local.VersionSource != tc.wantSource {
					t.Fatalf("local identity %+v", local)
				}
				if !tc.unresolved && local.Version != "2.9.3" {
					t.Fatalf("archive filename became version: %+v", local)
				}
				if local.Context[localpackage.ContextSource] != "file:vendor/renamed_pkg@build.tgz" {
					t.Fatalf("source lost %+v", local)
				}
				if tc.unresolved {
					if len(doc.Diagnostics) == 0 {
						t.Fatal("missing typed diagnostic")
					}
					d := doc.Diagnostics[0]
					if d.Code == "legacy_diagnostic" || len(d.Evidence) == 0 || d.Evidence[0].Location == nil || d.Evidence[0].Location.Path != "pnpm-lock.yaml" {
						t.Fatalf("diagnostic evidence %+v", d)
					}
				}
				if tc.snapshot || major != 9 {
					if len(doc.Relations) < 3 {
						t.Fatalf("local package children lost: %+v", doc.Relations)
					}
				} else if len(doc.Diagnostics) == 0 {
					t.Fatal("missing snapshot diagnostic")
				}
			})
		}
	}
}
