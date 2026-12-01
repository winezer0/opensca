package ruby

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/model"
)

func TestParseGemfileLockStripsPlatformSuffix(t *testing.T) {
	content := `GEM
  remote: https://rubygems.org/
  specs:
    nokogiri (1.13.1-x86_64-linux)
    ffi (1.15.5-java)
    sqlite3 (1.4.4-x64-mingw-ucrt)
    universal-gem (2.0.0-universal-java-17)
    prerelease (2.8.0-rc.1)
    dotted-prerelease (2.8.0.pre.1)
`
	path := filepath.Join(t.TempDir(), "Gemfile.lock")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	root := ParseGemfileLock(model.NewFile(path, "Gemfile.lock"))
	got := make(map[string]string, len(root.Children))
	for _, dep := range root.Children {
		got[dep.Name] = dep.Version
	}
	want := map[string]string{
		"nokogiri": "1.13.1", "ffi": "1.15.5", "sqlite3": "1.4.4",
		"universal-gem": "2.0.0", "prerelease": "2.8.0-rc.1", "dotted-prerelease": "2.8.0.pre.1",
	}
	if len(got) != len(want) {
		t.Fatalf("parsed dependencies = %#v, want %#v", got, want)
	}
	for name, version := range want {
		if got[name] != version {
			t.Errorf("%s version = %q, want %q", name, got[name], version)
		}
	}
}
