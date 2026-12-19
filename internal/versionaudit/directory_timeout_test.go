package versionaudit

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"deps.dev/util/semver"
)

type directoryDeadlineTransport struct{ t *testing.T }

func (transport directoryDeadlineTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	deadline, ok := r.Context().Deadline()
	if !ok || time.Until(deadline) <= 0 || time.Until(deadline) > 10*time.Second {
		transport.t.Errorf("custom client bypassed directory deadline: %v, %v", deadline, ok)
	}
	return nil, context.DeadlineExceeded
}

func TestDirectoryDeadlineWithCustomClient(t *testing.T) {
	client := &http.Client{Transport: directoryDeadlineTransport{t}}
	directory := &CachedDirectory{Client: client}
	_, err := directory.Versions(context.Background(), Package{System: semver.NPM, Name: "fixture", Registry: "https://registry.invalid"})
	if err == nil || client.Timeout != 0 {
		t.Fatalf("error=%v custom client timeout=%v", err, client.Timeout)
	}
}

func TestDirectoryStalledResponseDoesNotPoisonCache(t *testing.T) {
	for _, phase := range []string{"headers", "body"} {
		t.Run(phase, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if phase == "body" {
					w.Header().Set("Content-Length", "100")
					_, _ = io.WriteString(w, `{"versions":`)
					w.(http.Flusher).Flush()
				}
				<-r.Context().Done()
			}))
			defer server.Close()
			client := server.Client()
			defer client.CloseIdleConnections()
			directory := &CachedDirectory{Client: client, CacheDir: t.TempDir()}
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			_, err := directory.Versions(ctx, Package{System: semver.NPM, Name: "fixture", Registry: server.URL})
			if err == nil || ctx.Err() != nil {
				t.Fatalf("error=%v task=%v, want request expiry before task expiry", err, ctx.Err())
			}
			files, err := os.ReadDir(directory.CacheDir)
			if err != nil || len(files) != 0 {
				t.Fatalf("failed metadata cached: %v, %v", files, err)
			}
		})
	}
}
