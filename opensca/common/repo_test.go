package common

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDownloadUrlFromReposRetriesUnusableRepositories(t *testing.T) {
	tests := []struct {
		name          string
		firstResponse func(http.ResponseWriter, *http.Request)
		consume       func(string) error
		firstAttempts int32
	}{
		{
			name:          "server error",
			firstAttempts: 2,
			firstResponse: func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, "repository unavailable", http.StatusServiceUnavailable)
			},
			consume: func(string) error { return nil },
		},
		{
			name:          "invalid response body",
			firstAttempts: 1,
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
			if firstRequests.Load() != test.firstAttempts || secondRequests.Load() != 1 {
				t.Fatalf("repository requests = %d/%d, want %d/1", firstRequests.Load(), secondRequests.Load(), test.firstAttempts)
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

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	go func() {
		select {
		case <-firstStarted:
			cancel()
		case <-ctx.Done():
		}
	}()
	ok := DownloadUrlFromRepos(ctx, nil, "artifact.pom", func(RepoConfig, io.Reader) error { return nil }, RepoConfig{Url: first.URL}, RepoConfig{Url: second.URL})
	if ok || !errors.Is(ctx.Err(), context.Canceled) {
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

func TestRepositoryFallbackSkipsMalformedURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "usable") }))
	defer server.Close()
	ok := DownloadUrlFromRepos(context.Background(), server.Client(), "artifact.pom", func(_ RepoConfig, r io.Reader) error { _, err := io.ReadAll(r); return err }, RepoConfig{Url: "http://[bad"}, RepoConfig{Url: server.URL})
	if !ok {
		t.Fatal("malformed first repository prevented valid fallback")
	}
}

func TestRepositoryAttemptBoundaries(t *testing.T) {
	for _, scenario := range []string{"first succeeds", "all unavailable", "duplicate URL", "canceled before request", "canceled in consumer", "body read fails"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if scenario == "canceled before request" {
				cancel()
			}
			calls := 0
			bodies := []*repositoryTestBody{}
			client := &http.Client{Transport: repositoryTestTransport(func(request *http.Request) (*http.Response, error) {
				if calls > 0 && !bodies[calls-1].closed {
					t.Error("previous response body not closed before fallback")
				}
				calls++
				body := &repositoryTestBody{Reader: strings.NewReader("metadata")}
				if scenario == "body read fails" && calls == 1 {
					body.readError = io.ErrUnexpectedEOF
				}
				bodies = append(bodies, body)
				status := http.StatusOK
				if scenario == "all unavailable" || scenario == "duplicate URL" {
					status = http.StatusServiceUnavailable
				}
				return &http.Response{StatusCode: status, Header: make(http.Header), Body: body, Request: request}, nil
			})}
			repos := []RepoConfig{{Url: "https://first.invalid"}, {Url: "https://second.invalid"}}
			if scenario == "duplicate URL" {
				repos[1] = repos[0]
			}
			ok := DownloadUrlFromRepos(ctx, client, "artifact.pom", func(_ RepoConfig, reader io.Reader) error {
				if scenario == "canceled in consumer" {
					cancel()
				}
				_, err := io.ReadAll(reader)
				return err
			}, repos...)
			wantCalls := 1
			wantOK := true
			switch scenario {
			case "all unavailable":
				wantCalls = 4
				wantOK = false
			case "duplicate URL":
				wantCalls = 2
				wantOK = false
			case "canceled in consumer":
				wantOK = false
			case "canceled before request":
				wantCalls = 0
				wantOK = false
			case "body read fails":
				wantCalls = 2
			}
			if ok != wantOK || calls != wantCalls {
				t.Fatalf("result=%v requests=%d; want %v/%d", ok, calls, wantOK, wantCalls)
			}
			for _, body := range bodies {
				if !body.closed {
					t.Error("response body left open")
				}
			}
		})
	}
}

type repositoryTestTransport func(*http.Request) (*http.Response, error)

func (transport repositoryTestTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

type repositoryTestBody struct {
	*strings.Reader
	closed    bool
	readError error
}

func (body *repositoryTestBody) Read(buffer []byte) (int, error) {
	if body.readError != nil {
		return 0, body.readError
	}
	return body.Reader.Read(buffer)
}
func (body *repositoryTestBody) Close() error { body.closed = true; return nil }
