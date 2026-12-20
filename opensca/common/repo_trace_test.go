package common

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRepositoryTLSHandshakeTimeoutIsRetriedOnce(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() { <-release; _ = conn.Close() }()
		}
	}()
	t.Cleanup(func() { close(release); _ = listener.Close(); <-done })
	transport := &http.Transport{TLSHandshakeTimeout: 25 * time.Millisecond}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	result := requestRepository(ctx, client, "model", nil, RepoConfig{Url: "https://" + listener.Addr().String()})
	if !result.retry || repositoryErrorKind(result.err) != repositoryKindTLS {
		t.Fatalf("result=%+v", result)
	}
	// The same real TLS failure must recover through a configured independent
	// repository after the bounded retry, without changing verification settings.
	backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "model") }))
	defer backup.Close()
	if !DownloadUrlFromRepos(ctx, client, "model", nil, RepoConfig{Url: "https://" + listener.Addr().String()}, RepoConfig{Url: backup.URL}) {
		t.Fatal("TLS timeout blocked explicit backup")
	}
}

func TestRepositoryTraceMeasuresTLSAndResponse(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(15 * time.Millisecond)
		_, _ = io.WriteString(w, "model")
	}))
	defer server.Close()
	trace := newRepositoryTrace()
	request, err := http.NewRequestWithContext(trace.context(context.Background()), http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	trace.mu.Lock()
	defer trace.mu.Unlock()
	if trace.handshake <= 0 || len(trace.connects) != 0 || trace.wait <= 0 || trace.firstByte < 10*time.Millisecond {
		t.Fatalf("missing timings: tls=%s tcp=%s wait=%s first=%s", trace.handshake, trace.tcp, trace.wait, trace.firstByte)
	}
}
