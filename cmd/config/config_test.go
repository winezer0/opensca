package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/common"
)

func TestLoadConfigRejectsInvalidInputAtomically(t *testing.T) {
	before := *_config
	t.Cleanup(func() { *_config = before })
	*_config = Config{}
	_config.Java.Properties = map[string]string{"keep": "original"}
	_config.Optional.Build = common.BuildOff
	for _, input := range []string{
		`{"optional":{"dynamic":"off"}}`,
		`{"optional":{"build":false}}`,
		`{"java":{"properties":{"keep":"changed"}},"optional":{"build":"invalid"}}`,
		`{"java":{"properties":{"keep":"changed"}},"optional":{"proxy":"ftp://proxy.example"}}`,
		`{"offline":true,`,
	} {
		file := filepath.Join(t.TempDir(), "config.json")
		if err := os.WriteFile(file, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadConfig(file); err == nil {
			t.Fatalf("accepted %s", input)
		}
		if _config.Java.Properties["keep"] != "original" || _config.Offline || _config.Optional.Build != common.BuildOff {
			t.Fatalf("invalid input partially changed config: %+v", _config)
		}
	}
}

func TestLoadConfigUsesSharedScanTypes(t *testing.T) {
	before := *_config
	t.Cleanup(func() { *_config = before })
	*_config = Config{}
	file := filepath.Join(t.TempDir(), "config.json")
	input := `{// JSON5 remains supported
		"offline":false,"cache_dir":"fixture-cache","java":{"profiles":["production"]},
		"repo":{"maven":[{"url":"https://repo.example"}]},"optional":{"build":"off","tls":true,"proxy":"http://proxy.example"}}
	`
	if err := os.WriteFile(file, []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadConfig(file); err != nil || got != file {
		t.Fatalf("path=%q error=%v", got, err)
	}
	cfg := _config.ScanConfig()
	if cfg.Offline || cfg.Optional.Build != common.BuildOff || !cfg.Optional.VerifyTLS() || cfg.Optional.Proxy != "http://proxy.example" || cfg.CacheDir != "fixture-cache" || !reflect.DeepEqual(cfg.Java.Profiles, []string{"production"}) || len(cfg.Repo.Maven) != 1 {
		t.Fatalf("configuration was lost at CLI boundary: %+v", cfg)
	}
}
