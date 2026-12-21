package java

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/tanspec/dependencycache"
)

// repositoryNetwork retains only connection failures, never artifact, HTTP,
// authentication or document errors. Its lifetime is one assembled task.
type repositoryNetwork struct {
	mu    sync.Mutex
	hosts map[string]*repositoryHost
}

type repositoryHost struct {
	ready  chan struct{}
	failed bool
}

type repositoryTransport struct {
	base    http.RoundTripper
	network *repositoryNetwork
}

func (t repositoryTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	key := strings.ToLower(request.URL.Scheme + "://" + request.URL.Host)
	for {
		if err := request.Context().Err(); err != nil {
			return nil, err
		}
		t.network.mu.Lock()
		host := t.network.hosts[key]
		if host == nil {
			host = &repositoryHost{ready: make(chan struct{})}
			t.network.hosts[key] = host
			t.network.mu.Unlock()
			return t.probe(request, host)
		}
		ready, failed := host.ready, host.failed
		t.network.mu.Unlock()
		if failed {
			return nil, common.ErrRepositoryHostUnavailable
		}
		if ready == nil {
			return t.probe(request, host)
		}
		select {
		case <-request.Context().Done():
			return nil, request.Context().Err()
		case <-ready:
		}
	}
}

func (t repositoryTransport) probe(request *http.Request, host *repositoryHost) (*http.Response, error) {
	response, err := t.base.RoundTrip(request)
	var connection *net.OpError
	var dns *net.DNSError
	unreachable := errors.As(err, &connection) && connection.Op == "dial" || errors.As(err, &dns)
	t.network.mu.Lock()
	defer t.network.mu.Unlock()
	if unreachable && !errors.Is(err, context.Canceled) {
		host.failed = true
	}
	if host.ready != nil {
		close(host.ready)
		host.ready = nil
	}
	return response, err
}

func (n *repositoryNetwork) transport(base http.RoundTripper) http.RoundTripper {
	if cached, ok := base.(*dependencycache.Transport); ok {
		base = cached.Unwrap()
	}
	if current, ok := base.(repositoryTransport); ok && current.network == n {
		return base
	}
	if base == nil {
		base = http.DefaultTransport
	}
	return repositoryTransport{base: base, network: n}
}
