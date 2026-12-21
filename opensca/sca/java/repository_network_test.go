package java

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/winezer0/tanspec/dependencycache"
)

type auditTestTransport func(*http.Request) (*http.Response, error)

func (f auditTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRepositoryNetworkIsolatesTaskAndHost(t *testing.T) {
	var failed, healthy atomic.Int32
	base := auditTestTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "unreachable.test:8881" {
			failed.Add(1)
			return nil, &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}
		}
		healthy.Add(1)
		return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
	})
	network := &repositoryNetwork{hosts: map[string]*repositoryHost{}}
	client := &http.Client{Transport: network.transport(base)}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := client.Get("http://unreachable.test:8881/repo/artifact.pom")
			if err == nil {
				t.Error("unreachable request succeeded")
			}
		}()
	}
	wg.Wait()
	if failed.Load() != 1 {
		t.Fatalf("dead host dialed %d times", failed.Load())
	}
	for i := 0; i < 3; i++ {
		response, err := client.Get("http://healthy.test/repo/missing.pom")
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
	}
	if healthy.Load() != 3 {
		t.Fatalf("404 latched host: requests=%d", healthy.Load())
	}
	fresh := &http.Client{Transport: (&repositoryNetwork{hosts: map[string]*repositoryHost{}}).transport(base)}
	fresh.Get("http://unreachable.test:8881/new-task.pom")
	if failed.Load() != 2 {
		t.Fatalf("task state leaked: calls=%d", failed.Load())
	}
}

func TestRepositoryNetworkDoesNotLatchHTTPOrCancellation(t *testing.T) {
	for _, status := range []int{200, 401, 403, 404, 503} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var calls int
			client := &http.Client{Transport: (&repositoryNetwork{hosts: map[string]*repositoryHost{}}).transport(auditTestTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("invalid POM")), Header: make(http.Header)}, nil
			}))}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			request, _ := http.NewRequestWithContext(ctx, "GET", "http://fixture.test/a", nil)
			if _, err := client.Do(request); !errors.Is(err, context.Canceled) {
				t.Fatalf("cancellation=%v", err)
			}
			for i := 0; i < 2; i++ {
				response, err := client.Get("http://fixture.test/a")
				if err != nil {
					t.Fatal(err)
				}
				response.Body.Close()
			}
			if calls != 2 {
				t.Fatalf("status blocked healthy endpoint: %d", calls)
			}
		})
	}
}

func TestRepositoryNetworkReconfigurationAndFailureKinds(t *testing.T) {
	for _, failure := range []error{&net.DNSError{Name: "unreachable.test", Err: "no such host", IsNotFound: true}, &net.OpError{Op: "dial", Net: "tcp", Err: context.DeadlineExceeded}} {
		calls := 0
		network := &repositoryNetwork{hosts: map[string]*repositoryHost{}}
		base := auditTestTransport(func(r *http.Request) (*http.Response, error) { calls++; return nil, failure })
		client := &http.Client{Transport: network.transport(network.transport(base))}
		for i := 0; i < 2; i++ {
			client.Get("http://unreachable.test/a")
		}
		if calls != 1 {
			t.Fatalf("connection failure not shared or wrapper nested: calls=%d error=%v", calls, failure)
		}
	}
	calls := 0
	network := &repositoryNetwork{hosts: map[string]*repositoryHost{}}
	client := &http.Client{Transport: network.transport(auditTestTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return nil, &net.OpError{Op: "dial", Net: "tcp", Err: context.Canceled}
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(""))}, nil
	}))}
	client.Get("http://fixture.test/a")
	response, err := client.Get("http://fixture.test/b")
	if err != nil {
		t.Fatalf("cancellation poisoned active task: %v", err)
	}
	response.Body.Close()
}

func TestRepositoryCacheReconfigurationDoesNotWrapItself(t *testing.T) {
	n := &repositoryNetwork{hosts: map[string]*repositoryHost{}}
	base := n.transport(http.DefaultTransport)
	cached := dependencycache.New(base, dependencycache.Config{Directory: t.TempDir()})
	again := n.transport(cached)
	actual, ok := again.(repositoryTransport)
	if !ok || actual.network != n || actual.base != http.DefaultTransport {
		t.Fatalf("reconfiguration nested transport: %#v", again)
	}
}
