package common

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestRepositoryAttemptHasOwnDeadline(t *testing.T) {
	parent := context.Background()
	var attempts int
	client := &http.Client{Transport: repositoryTestTransport(func(r *http.Request) (*http.Response, error) {
		attempts++
		deadline, ok := r.Context().Deadline()
		if !ok || time.Until(deadline) <= 0 || time.Until(deadline) > 30*time.Second {
			t.Errorf("metadata request has no bounded attempt deadline: %v, %v", deadline, ok)
		}
		return nil, context.DeadlineExceeded
	})}
	if DownloadUrlFromRepos(parent, client, "artifact.pom", nil, RepoConfig{Url: "https://first.invalid"}, RepoConfig{Url: "https://second.invalid"}) {
		t.Fatal("failed attempts reported success")
	}
	if parent.Err() != nil || attempts != 4 || client.Timeout != 0 {
		t.Fatalf("parent=%v attempts=%d client timeout=%v", parent.Err(), attempts, client.Timeout)
	}
}

func TestRepositoryFallbackAfterStalledResponse(t *testing.T) {
	for _, phase := range []string{"headers", "body"} {
		t.Run(phase, func(t *testing.T) {
			t.Parallel()
			closed := make(chan struct{})
			first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if phase == "body" {
					w.Header().Set("Content-Length", "100")
					_, _ = io.WriteString(w, "partial")
					w.(http.Flusher).Flush()
				}
				<-r.Context().Done()
				close(closed)
			}))
			defer first.Close()
			var fallbackCalls atomic.Int32
			second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fallbackCalls.Add(1)
				_, _ = io.WriteString(w, "usable")
			}))
			defer second.Close()
			client, err := NewHTTPClient("", true, false)
			if err != nil {
				t.Fatal(err)
			}
			defer client.CloseIdleConnections()
			// The task outlives each attempt; only attempt expiry may trigger fallback.
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			defer cancel()
			var accepted string
			ok := DownloadUrlFromRepos(ctx, client, "artifact.pom", func(_ RepoConfig, r io.Reader) error {
				data, err := io.ReadAll(r)
				if err == nil {
					accepted = string(data)
				}
				return err
			}, RepoConfig{Url: first.URL}, RepoConfig{Url: second.URL})
			if !ok || accepted != "usable" || fallbackCalls.Load() != 1 || ctx.Err() != nil {
				t.Fatalf("ok=%v body=%q fallback=%d task=%v", ok, accepted, fallbackCalls.Load(), ctx.Err())
			}
			select {
			case <-closed:
			case <-time.After(time.Second):
				t.Fatal("stalled request remains open after fallback")
			}
		})
	}
}
