package common

import (
	"context"
	"crypto/x509"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRepositoryBoundedStatusRetries(t *testing.T) {
	for _, status := range []int{408, 429, 502, 503, 504, 401, 403, 404, 500} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) == 1 {
					w.WriteHeader(status)
					return
				}
				_, _ = io.WriteString(w, "accepted")
			}))
			defer server.Close()
			var body string
			ok := DownloadUrlFromRepos(context.Background(), server.Client(), "model", func(_ RepoConfig, r io.Reader) error { data, err := io.ReadAll(r); body = string(data); return err }, RepoConfig{Url: server.URL})
			want := retryableRepositoryStatus(status)
			if ok != want || want && (calls.Load() != 2 || body != "accepted") || !want && calls.Load() != 1 {
				t.Fatalf("ok=%v calls=%d body=%q", ok, calls.Load(), body)
			}
		})
	}
}

func TestRepositoryRetryAfterAndCancellation(t *testing.T) {
	for _, mode := range []string{"budget", "cancel", "maximum"} {
		t.Run(mode, func(t *testing.T) {
			var calls atomic.Int32
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if mode == "budget" {
					w.Header().Set("Retry-After", "120")
				}
				w.WriteHeader(http.StatusTooManyRequests)
				if mode == "cancel" {
					cancel()
				}
			}))
			defer server.Close()
			if DownloadUrlFromRepos(ctx, server.Client(), "model", nil, RepoConfig{Url: server.URL}) {
				t.Fatal("failed request accepted")
			}
			want := int32(1)
			if mode == "maximum" {
				want = 2
			}
			if calls.Load() != want {
				t.Fatalf("calls=%d want=%d", calls.Load(), want)
			}
		})
	}
	now := time.Now().UTC().Truncate(time.Second)
	for _, value := range []string{"2", now.Add(2 * time.Second).Format(http.TimeFormat)} {
		if delay := repositoryRetryAfter(value, now); delay != 2*time.Second {
			t.Fatalf("Retry-After %q = %s", value, delay)
		}
	}
}

func TestRepositoryTransportAndContentRetryBoundary(t *testing.T) {
	for _, mode := range []string{"timeout", "interrupted", "certificate", "content"} {
		t.Run(mode, func(t *testing.T) {
			calls := 0
			client := &http.Client{Transport: repositoryTestTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if calls == 1 {
					switch mode {
					case "timeout":
						return nil, context.DeadlineExceeded
					case "interrupted":
						return nil, io.EOF
					case "certificate":
						return nil, x509.UnknownAuthorityError{}
					}
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("pom")), Header: make(http.Header)}, nil
			})}
			ok := DownloadUrlFromRepos(context.Background(), client, "model", func(RepoConfig, io.Reader) error {
				if mode == "content" {
					return errors.New("invalid XML")
				}
				return nil
			}, RepoConfig{Url: "https://repository.invalid"})
			want := mode == "timeout" || mode == "interrupted"
			if ok != want || want && calls != 2 || !want && calls != 1 {
				t.Fatalf("ok=%v calls=%d", ok, calls)
			}
		})
	}
}

func TestRepositoryEndpointRemovesSecrets(t *testing.T) {
	got := repositoryEndpoint("https://user:password@example.test/repository?token=secret#fragment", "")
	if got != "https://example.test/repository" {
		t.Fatalf("unsafe endpoint %q", got)
	}
}

func TestRepositoryRetryWaitHonorsServerAndCancellation(t *testing.T) {
	for _, cancelWait := range []bool{false, true} {
		t.Run(map[bool]string{false: "retry-after", true: "cancel-backoff"}[cancelWait], func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) == 1 {
					w.Header().Set("Retry-After", "1")
					w.WriteHeader(http.StatusTooManyRequests)
					if cancelWait {
						time.AfterFunc(20*time.Millisecond, cancel)
					}
					return
				}
				_, _ = io.WriteString(w, "model")
			}))
			defer server.Close()
			start := time.Now()
			ok := DownloadUrlFromRepos(ctx, server.Client(), "model", nil, RepoConfig{Url: server.URL}, RepoConfig{Url: "http://must-not-be-used.invalid"})
			if cancelWait {
				if ok || calls.Load() != 1 || time.Since(start) > 500*time.Millisecond {
					t.Fatalf("cancellation did not interrupt retry: ok=%v calls=%d elapsed=%s", ok, calls.Load(), time.Since(start))
				}
			} else if !ok || calls.Load() != 2 || time.Since(start) < time.Second {
				t.Fatalf("Retry-After ignored: ok=%v calls=%d elapsed=%s", ok, calls.Load(), time.Since(start))
			}
		})
	}
}
