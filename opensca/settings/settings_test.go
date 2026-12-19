package settings

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/sca/java"
)

func TestAssembleSnapshotsConfiguration(t *testing.T) {
	verify := true
	cfg := Config{Java: java.Config{Profiles: []string{"one"}, Properties: map[string]string{"key": "one"}},
		Repo:     common.Repositories{Maven: []common.RepoConfig{{Url: "https://one.example"}}},
		Optional: common.ExecutionOptions{TLSVerify: &verify}}
	ctx, closeResources, err := Assemble(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer closeResources()
	cfg.Java.Profiles[0] = "two"
	cfg.Java.Properties["key"] = "two"
	cfg.Repo.Maven[0].Url = "https://two.example"
	verify = false
	got := From(ctx)
	if got.Java.Profiles[0] != "one" || got.Java.Properties["key"] != "one" || got.Repo.Maven[0].Url != "https://one.example" || !got.Optional.VerifyTLS() {
		t.Fatalf("caller mutations reached task snapshot: %+v", got)
	}
	if got.Optional.Dynamic != common.DynamicAuto || got.CacheDir == "" {
		t.Fatalf("defaults not resolved: %+v", got)
	}
}

func TestTaskNetworkPoliciesAreIsolated(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	defer server.Close()
	baseClient, baseTransport := http.DefaultClient, http.DefaultTransport
	for _, offline := range []bool{true, false, true, false} {
		ctx, closeResources, err := Assemble(context.Background(), Config{Offline: offline, Optional: common.ExecutionOptions{Dynamic: common.DynamicOn}})
		if err != nil {
			t.Fatal(err)
		}
		response, err := common.Client(ctx).Get(server.URL)
		if response != nil {
			response.Body.Close()
		}
		closeResources()
		if (err != nil) != offline {
			t.Fatalf("offline=%v: error=%v", offline, err)
		}
		if offline && From(ctx).Optional.Dynamic != common.DynamicOff {
			t.Fatal("offline permitted builds")
		}
	}
	if http.DefaultClient != baseClient || http.DefaultTransport != baseTransport {
		t.Fatal("task changed default HTTP resources")
	}
}

func TestAssembleValidationAndEnvironment(t *testing.T) {
	for _, test := range []struct {
		name    string
		options common.ExecutionOptions
	}{
		{"invalid dynamic", common.ExecutionOptions{Dynamic: "invalid"}},
		{"relative proxy", common.ExecutionOptions{Proxy: "proxy:8080"}},
		{"unsupported proxy", common.ExecutionOptions{Proxy: "ftp://proxy.example"}},
		{"malformed proxy", common.ExecutionOptions{Proxy: "http://[bad"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, closeResources, err := Assemble(context.Background(), Config{Optional: test.options}); err == nil {
				closeResources()
				t.Fatal("invalid configuration accepted")
			}
		})
	}
	t.Setenv("OPENSCA_CACHE_DIR", filepath.Join(t.TempDir(), "environment"))
	for _, directory := range []string{"", t.TempDir()} {
		ctx, closeResources, err := Assemble(nil, Config{CacheDir: directory})
		if err != nil {
			t.Fatal(err)
		}
		closeResources()
		if directory != "" && From(ctx).CacheDir != directory {
			t.Fatal("environment overrode explicit cache")
		}
		if directory == "" && filepath.Base(From(ctx).CacheDir) != "environment" {
			t.Fatal("cache environment ignored")
		}
	}
}

func TestExecutionOptionsJSON(t *testing.T) {
	for _, test := range []struct {
		data   string
		want   common.DynamicMode
		verify bool
	}{
		{`{"dynamic":"off"}`, common.DynamicOff, true},
		{`{"dynamic":false,"tls":false}`, common.DynamicOff, false},
		{`{"dynamic":true,"tls":true}`, common.DynamicOn, true},
		{`{"dynamic":"auto"}`, common.DynamicAuto, true},
	} {
		var options common.ExecutionOptions
		if err := json.Unmarshal([]byte(test.data), &options); err != nil {
			t.Fatal(err)
		}
		if options.Dynamic != test.want || options.VerifyTLS() != test.verify {
			t.Fatalf("%s: %+v", test.data, options)
		}
	}
	for _, value := range []string{`"bad"`, `123`, `null`} {
		var mode common.DynamicMode
		if err := json.Unmarshal([]byte(value), &mode); err == nil {
			t.Fatalf("accepted %s", value)
		}
	}
}
