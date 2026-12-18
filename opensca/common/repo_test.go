package common

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestDownloadUrlFromReposRetriesUnusableRepositories(t *testing.T) {
	tests := []struct {
		name          string
		firstResponse func(http.ResponseWriter, *http.Request)
		consume       func(string) error
	}{
		{
			name: "server error",
			firstResponse: func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, "repository unavailable", http.StatusServiceUnavailable)
			},
			consume: func(string) error { return nil },
		},
		{
			name: "invalid response body",
			firstResponse: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, "broken")
			},
			consume: func(body string) error {
				if body == "broken" {
					return errors.New("invalid metadata")
				}
				return nil
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var firstRequests, secondRequests atomic.Int32
			first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				firstRequests.Add(1)
				test.firstResponse(w, r)
			}))
			defer first.Close()
			second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				secondRequests.Add(1)
				_, _ = io.WriteString(w, "usable")
			}))
			defer second.Close()

			var accepted string
			ok := DownloadUrlFromRepos(context.Background(), nil, "artifact.pom", func(_ RepoConfig, reader io.Reader) error {
				data, err := io.ReadAll(reader)
				if err != nil {
					return err
				}
				if err := test.consume(string(data)); err != nil {
					return err
				}
				accepted = string(data)
				return nil
			}, RepoConfig{Url: first.URL}, RepoConfig{Url: second.URL})
			if !ok || accepted != "usable" {
				t.Fatalf("download result = %t, %q; want usable response from fallback repository", ok, accepted)
			}
			if firstRequests.Load() != 1 || secondRequests.Load() != 1 {
				t.Fatalf("repository requests = %d/%d, want 1/1", firstRequests.Load(), secondRequests.Load())
			}
		})
	}
}

func TestDownloadUrlFromReposStopsAfterContextCancellation(t *testing.T) {
	firstStarted := make(chan struct{})
	first := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(firstStarted)
		<-r.Context().Done()
	}))
	defer first.Close()
	var fallbackRequests atomic.Int32
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fallbackRequests.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer second.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	ok := DownloadUrlFromRepos(ctx, nil, "artifact.pom", func(RepoConfig, io.Reader) error { return nil }, RepoConfig{Url: first.URL}, RepoConfig{Url: second.URL})
	if ok || !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Fatalf("download result = %t, context error = %v; want canceled request", ok, ctx.Err())
	}
	select {
	case <-firstStarted:
	case <-time.After(time.Second):
		t.Fatal("first repository was not requested")
	}
	if got := fallbackRequests.Load(); got != 0 {
		t.Fatalf("fallback repository received %d requests after cancellation", got)
	}
}

func TestDownloadUrlFromReposContinuesAfterTransportFailure(t *testing.T) {
	first := httptest.NewServer(http.NotFoundHandler())
	firstURL := first.URL
	first.Close()

	var fallbackRequests atomic.Int32
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fallbackRequests.Add(1)
		_, _ = io.WriteString(w, "usable")
	}))
	defer second.Close()
	var accepted string
	ok := DownloadUrlFromRepos(context.Background(), nil, "artifact.pom", func(_ RepoConfig, reader io.Reader) error {
		data, err := io.ReadAll(reader)
		if err != nil {
			return err
		}
		accepted = string(data)
		return nil
	}, RepoConfig{Url: firstURL}, RepoConfig{Url: second.URL})
	if !ok || accepted != "usable" || fallbackRequests.Load() != 1 {
		t.Fatalf("download result = %t, %q, requests=%d; want usable fallback", ok, accepted, fallbackRequests.Load())
	}
}
