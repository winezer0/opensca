package php

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/common"
)

func TestRegistryFallbackRejectsInvalidMetadata(t *testing.T) {
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "{") }))
	defer first.Close()
	var calls atomic.Int32
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = io.WriteString(w, `{"packages":{"example/library":[{"name":"example/library","version":"1.0.0"}]}}`)
	}))
	defer second.Close()
	client, err := common.NewHTTPClient("", true, false)
	ctx := common.WithRuntime(context.Background(), common.TaskRuntime{CacheDir: t.TempDir(), HTTPClient: client, Repo: common.Repositories{Composer: []common.RepoConfig{{Url: first.URL}, {Url: second.URL}}}})
	closeResources := client.CloseIdleConnections
	if err != nil {
		t.Fatal(err)
	}
	defer closeResources()
	got := composerOrigin(ctx, "example/library", "1.0.0")
	if got == nil || got.Name != "example/library" || got.Version != "1.0.0" || calls.Load() != 1 {
		t.Fatalf("registry fallback=%#v requests=%d", got, calls.Load())
	}
}
