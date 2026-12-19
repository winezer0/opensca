package walk

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/common"
)

func TestDownloadUsesTaskClientForHeadAndBody(t *testing.T) {
	for _, ranged := range []bool{false, true} {
		t.Run(map[bool]string{false: "whole file", true: "ranged"}[ranged], func(t *testing.T) {
			var calls atomic.Int32
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if ranged {
					w.Header().Set("Accept-Ranges", "bytes")
				}
				w.Header().Set("Content-Length", "7")
				if r.Method == http.MethodGet {
					_, _ = io.WriteString(w, "fixture")
				}
			}))
			defer proxy.Close()
			client, err := common.NewHTTPClient(proxy.URL, true, false)
			if err != nil {
				t.Fatal(err)
			}
			defer client.CloseIdleConnections()
			ctx := common.WithRuntime(context.Background(), common.TaskRuntime{HTTPClient: client})
			file := filepath.Join(t.TempDir(), "download")
			if err := downloadFromHttp(ctx, "http://source.invalid/fixture", file); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(file)
			if err != nil || string(data) != "fixture" || calls.Load() != 2 {
				t.Fatalf("data=%q error=%v calls=%d", data, err, calls.Load())
			}
		})
	}
}

func TestDownloadRejectsOfflineRemoteSources(t *testing.T) {
	ctx := common.WithRuntime(context.Background(), common.TaskRuntime{Offline: true})
	for _, source := range []string{"http://source.invalid/file", "https://source.invalid/file", "ftp://source.invalid/file"} {
		cleanup, file, err := download(ctx, source)
		if err == nil || cleanup != "" || file != "" {
			t.Fatalf("offline source=%s: cleanup=%q file=%q error=%v", source, cleanup, file, err)
		}
	}
	ctx = common.WithRuntime(context.Background(), common.TaskRuntime{Optional: common.ExecutionOptions{Proxy: "socks5://proxy.invalid"}})
	if _, _, err := download(ctx, "ftp://source.invalid/file"); err == nil {
		t.Fatal("unsupported proxy was silently bypassed")
	}
}
