package erlang

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/model"
)

func TestParseRebarLockPreservesSemVerVersions(t *testing.T) {
	content := `{<<"cowlib">>,{pkg,<<"cowlib">>,<<"2.11.0">>},0,#{}}.
{<<"gun">>,{pkg,<<"gun">>,<<"2.0.0-rc.2">>},0,#{}}.
{<<"jsx">>,{pkg,<<"jsx">>,<<"3.1.0+build.7">>},0,#{}}.`
	path := filepath.Join(t.TempDir(), "rebar.lock")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	root := ParseRebarLock(model.NewFile(path, "rebar.lock"))
	got := make(map[string]string, len(root.Children))
	for _, dep := range root.Children {
		got[dep.Name] = dep.Version
	}
	want := map[string]string{"cowlib": "2.11.0", "gun": "2.0.0-rc.2", "jsx": "3.1.0+build.7"}
	if len(got) != len(want) {
		t.Fatalf("parsed dependencies = %#v, want %#v", got, want)
	}
	for name, version := range want {
		if got[name] != version {
			t.Errorf("%s version = %q, want %q", name, got[name], version)
		}
	}
}
