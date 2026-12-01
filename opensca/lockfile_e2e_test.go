package opensca

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/winezer0/opensca/v3/cmd/config"
	"github.com/winezer0/opensca/v3/cmd/detail"
	"github.com/winezer0/opensca/v3/cmd/format"
	"github.com/winezer0/opensca/v3/opensca/model"
)

func TestLockfileFixesReachCycloneDXOutput(t *testing.T) {
	previous := *config.Conf()
	t.Cleanup(func() { *config.Conf() = previous })
	config.Conf().Offline = true

	project := t.TempDir()
	fixtures := map[string]string{
		"rebar.lock": `{<<"cowlib">>,{pkg,<<"cowlib">>,<<"2.11.0">>},0,#{}}.
{<<"gun">>,{pkg,<<"gun">>,<<"2.0.0-rc.2">>},0,#{}}.
{<<"jsx">>,{pkg,<<"jsx">>,<<"3.1.0+build.7">>},0,#{}}.`,
		"Gemfile.lock": `GEM
  remote: https://rubygems.org/
  specs:
    nokogiri (1.13.1-x86_64-linux)
    ffi (1.15.5-java)
    prerelease (2.8.0-rc.1)
`,
		"package.json":      `{"name":"demo","version":"1.0.0","dependencies":{"safe-lodash":"npm:lodash@^4.17.0"}}`,
		"package-lock.json": `{"name":"demo","version":"1.0.0","lockfileVersion":3,"packages":{"":{"name":"demo","version":"1.0.0","dependencies":{"safe-lodash":"npm:lodash@^4.17.0"}},"node_modules/safe-lodash":{"name":"lodash","version":"4.17.21"}}}`,
	}
	for name, content := range fixtures {
		if err := os.WriteFile(filepath.Join(project, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}

	result := RunTask(context.Background(), &TaskArg{
		Name:       "lockfile-fixtures",
		DataOrigin: project,
		InputType:  "project",
		CacheDir:   t.TempDir(),
	})
	if result.Error != nil {
		t.Fatalf("RunTask() error = %v (diagnostics: %v)", result.Error, result.Diagnostics)
	}

	combined := &model.DepGraph{Name: "lockfile-fixtures", Project: true}
	for _, root := range result.Deps {
		combined.AppendChild(root)
	}
	output := filepath.Join(t.TempDir(), "lockfile-fixtures.cdx.json")
	if err := format.Save(format.Report{DepDetailGraph: detail.NewDepDetailGraph(combined)}, output); err != nil {
		t.Fatalf("write CycloneDX output: %v", err)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	var bom struct {
		Components []struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"components"`
	}
	if err := json.Unmarshal(data, &bom); err != nil {
		t.Fatalf("decode CycloneDX output: %v", err)
	}
	components := make(map[string]string, len(bom.Components))
	for _, component := range bom.Components {
		components[component.Name] = component.Version
	}
	want := map[string]string{
		"cowlib": "2.11.0", "gun": "2.0.0-rc.2", "jsx": "3.1.0+build.7",
		"nokogiri": "1.13.1", "ffi": "1.15.5", "prerelease": "2.8.0-rc.1", "lodash": "4.17.21",
	}
	for name, version := range want {
		if components[name] != version {
			t.Errorf("CycloneDX component %s version = %q, want %q; components=%v", name, components[name], version, components)
		}
	}
	if _, exists := components["safe-lodash"]; exists {
		t.Errorf("CycloneDX reported npm alias instead of resolved package name: %v", components)
	}
}
