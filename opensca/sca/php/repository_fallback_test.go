package php

import (
	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/sca/cache"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestRegistryFallbackRejectsInvalidMetadata(t *testing.T) {
	restoreCache := cache.SetTaskCacheDir(t.TempDir())
	defer restoreCache()
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "{") }))
	defer first.Close()
	var calls atomic.Int32
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = io.WriteString(w, `{"packages":{"example/library":[{"name":"example/library","version":"1.0.0"}]}}`)
	}))
	defer second.Close()
	previous := defaultComposerRepo
	defaultComposerRepo = []common.RepoConfig{{Url: first.URL}, {Url: second.URL}}
	defer func() { defaultComposerRepo = previous }()
	got := composerOrigin("example/library", "1.0.0")
	if got == nil || got.Name != "example/library" || got.Version != "1.0.0" || calls.Load() != 1 {
		t.Fatalf("registry fallback=%#v requests=%d", got, calls.Load())
	}
}
