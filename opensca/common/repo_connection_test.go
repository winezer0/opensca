package common

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRepositoryHTTPFailuresReuseConnections(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusUnauthorized, http.StatusServiceUnavailable} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			var connections atomic.Int32
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, "unavailable", status)
			}))
			server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
				if state == http.StateNew {
					connections.Add(1)
				}
			}
			server.Start()
			defer server.Close()
			client := server.Client()
			defer client.CloseIdleConnections()
			for range 2 {
				result := requestRepository(context.Background(), client, "artifact.pom", nil, RepoConfig{Url: server.URL})
				if result.status != status || result.err == nil {
					t.Fatalf("HTTP outcome changed: %+v", result)
				}
			}
			if got := connections.Load(); got != 1 {
				t.Fatalf("small error responses opened %d connections; want one reused connection", got)
			}
		})
	}
}

func TestRepositoryErrorCleanupIsBounded(t *testing.T) {
	for _, length := range []int64{-1, repositoryErrorDrainBytes + 1} {
		t.Run(strconv.FormatInt(length, 10), func(t *testing.T) {
			body := &repositoryDrainBody{Reader: strings.NewReader(strings.Repeat("x", repositoryErrorDrainBytes*2))}
			closeRepositoryResponse(context.Background(), &http.Response{StatusCode: http.StatusNotFound, ContentLength: length, Body: body})
			want := repositoryErrorDrainBytes
			if length > repositoryErrorDrainBytes {
				want = 0
			}
			if !body.closed || repositoryErrorDrainBytes*2-body.Len() != want {
				t.Fatalf("cleanup closed=%v read=%d; want closed and %d bytes", body.closed, repositoryErrorDrainBytes*2-body.Len(), want)
			}
		})
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusNotFound)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	result := requestRepository(ctx, server.Client(), "artifact.pom", nil, RepoConfig{Url: server.URL})
	if result.status != http.StatusNotFound || result.err == nil || ctx.Err() != context.DeadlineExceeded {
		t.Fatalf("stalled cleanup changed HTTP outcome or ignored cancellation: %+v, %v", result, ctx.Err())
	}
}

type repositoryDrainBody struct {
	*strings.Reader
	closed bool
}

func (b *repositoryDrainBody) Close() error {
	b.closed = true
	return nil
}

var _ io.ReadCloser = (*repositoryDrainBody)(nil)
