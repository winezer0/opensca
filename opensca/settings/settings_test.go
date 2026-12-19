package settings

import (
	"context"
	"encoding/json"
	"fmt"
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
	if got.Optional.Dynamic != common.DynamicOff || got.Offline || got.CacheDir == "" {
		t.Fatalf("defaults not resolved: %+v", got)
	}
}

func TestTaskNetworkPoliciesAreIsolated(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	t.Cleanup(server.Close)
	baseClient, baseTransport := http.DefaultClient, http.DefaultTransport
	t.Cleanup(func() {
		if http.DefaultClient != baseClient || http.DefaultTransport != baseTransport {
			t.Error("task changed default HTTP resources")
		}
	})
	for _, offline := range []bool{true, false} {
		for _, mode := range []common.DynamicMode{common.DynamicOff, common.DynamicOn} {
			t.Run(fmt.Sprintf("offline=%t/build=%s", offline, mode), func(t *testing.T) {
				t.Parallel()
				ctx, closeResources, err := Assemble(context.Background(), Config{Offline: offline, Optional: common.ExecutionOptions{Dynamic: mode}})
				if err != nil {
					t.Fatal(err)
				}
				defer closeResources()
				response, err := common.Client(ctx).Get(server.URL)
				if response != nil {
					if err := response.Body.Close(); err != nil {
						t.Fatal(err)
					}
				}
				if (err != nil) != offline {
					t.Fatalf("offline=%v: error=%v", offline, err)
				}
				if From(ctx).Optional.Dynamic != mode {
					t.Fatal("network policy changed explicit build policy")
				}
			})
		}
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
