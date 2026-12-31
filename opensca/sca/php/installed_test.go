package php

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/winezer0/opensca/v4/opensca/model"
)

func TestInstalledProjectResolution(t *testing.T) {
	for _, test := range []struct {
		name, metadata, lock, version string
		dev                           bool
	}{
		{"composer1", `[{"name":"jaeger/querylist","version":"V3.1.2"}]`, "", "V3.1.2", false},
		{"composer2", `{"packages":[{"name":"jaeger/querylist","version":"V3.1.2"}],"dev-package-names":["jaeger/querylist"]}`, "", "V3.1.2", true},
		{"lock takes precedence", `[{"name":"jaeger/querylist","version":"V3.1.2"}]`, `{"packages":[{"name":"jaeger/querylist","version":"V3.1.1"}]}`, "V3.1.1", false},
		{"invalid metadata retains declaration", `{`, "", "^3.1", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			var files []*model.File
			add := func(rel, content string) {
				t.Helper()
				abs := filepath.Join(root, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(abs), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(abs, []byte(content), 0600); err != nil {
					t.Fatal(err)
				}
				files = append(files, model.NewFile(abs, rel))
			}
			add("module/composer.json", `{"require":{"jaeger/querylist":"^3.1"}}`)
			add("module/vendor/composer/installed.json", test.metadata)
			if test.lock != "" {
				add("module/composer.lock", test.lock)
			}
			// Another project must not borrow this module's installed version.
			add("other/composer.json", `{"require":{"jaeger/querylist":"^3.1"}}`)
			found := map[string]*model.DepGraph{}
			Sca{}.Sca(context.Background(), nil, files, func(file *model.File, roots ...*model.DepGraph) { found[file.Relpath()] = roots[0] })
			for path, version := range map[string]string{"module/composer.json": test.version, "other/composer.json": "^3.1"} {
				graph := found[path]
				if graph == nil || len(graph.Children) != 1 || graph.Children[0].Version != version {
					t.Fatalf("%s graph=%+v", path, graph)
				}
			}
			if found["module/composer.json"].Children[0].Develop != test.dev {
				t.Fatal("development scope lost")
			}
			dep := found["module/composer.json"].Children[0]
			if dep.DeclaredVersion != "^3.1" {
				t.Fatalf("declaration lost: %+v", dep)
			}
			if test.name != "invalid metadata retains declaration" && (len(dep.Evidence) != 1 || dep.Evidence[0].Location == nil) {
				t.Fatal("version source evidence lost")
			}
		})
	}
}

func TestInstalledFilter(t *testing.T) {
	for name, want := range map[string]bool{"vendor/composer/installed.json": true, `workspace\vendor\composer\installed.json`: true, "vendor/example/installed.json": false, "installed.json": false} {
		if got := composerInstalledPath(name); got != want {
			t.Fatalf("%s: %t", name, got)
		}
	}
}

func TestInstalledMetadataBoundaries(t *testing.T) {
	for _, test := range []struct {
		name, content string
		wantError     bool
	}{
		{"invalid JSON", "{", true},
		{"oversized", strings.Repeat(" ", installedSizeLimit+1), true},
		{"empty envelope", `{}`, false},
		{"invalid entries", `{"packages":[null,{"name":"example/library"},{"version":"1"}]}`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "installed.json")
			if err := os.WriteFile(file, []byte(test.content), 0600); err != nil {
				t.Fatal(err)
			}
			lock, err := readInstalled(model.NewFile(file, "vendor/composer/installed.json"))
			if (err != nil) != test.wantError {
				t.Fatalf("read error=%v wantError=%t", err, test.wantError)
			}
			if !test.wantError && (len(lock.Packages) != 0 || len(lock.PackagesDev) != 0) {
				t.Fatalf("accepted invalid package identity: %+v", lock)
			}
		})
	}
}

func TestVendorVersionEvidence(t *testing.T) {
	for _, test := range []struct {
		dir, name, version, owner string
		valid                     bool
	}{
		{"module/vendor/jaeger/querylist", "jaeger/querylist", "V3.1.2", "module", true},
		{"vendor/jaeger/querylist", "jaeger/querylist", "V3.1.2", ".", true},
		{"module/vendor/jaeger/querylist", "jaeger/querylist", "^3.1", "", false},
		{"module/vendor/jaeger/querylist/docs", "jaeger/querylist", "3.1.2", "", false},
		{"module/vendor/other/package", "jaeger/querylist", "3.1.2", "", false},
	} {
		owner, pkg := vendorPackage(test.dir, &ComposerJson{Name: test.name, Version: test.version})
		if owner != test.owner || (pkg != nil) != test.valid {
			t.Fatalf("%+v: owner=%s pkg=%+v", test, owner, pkg)
		}
	}
}
