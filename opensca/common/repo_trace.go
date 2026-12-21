package common

import (
	"context"
	"crypto/tls"
	"net/http/httptrace"
	"net/url"
	"sync"
	"time"

	"github.com/winezer0/opensca/v3/opensca/logs"
)

const repositoryTimingLog = "repository timing endpoint=%s status=%d kind=%s reused=%t total=%s connection_wait=%s dns=%s tcp=%s tls=%s first_byte=%s read=%s"

// repositoryTrace belongs to one request. Hooks can run concurrently, including
// after a failed connection attempt, so all timing state is protected.
type repositoryTrace struct {
	mu                                        sync.Mutex
	start, getConn, dnsStart, tlsStart, wrote time.Time
	connects                                  map[string]time.Time
	wait, dns, tcp, handshake, firstByte      time.Duration
	reused                                    bool
}

func newRepositoryTrace() *repositoryTrace {
	return &repositoryTrace{start: time.Now(), connects: make(map[string]time.Time)}
}

func (t *repositoryTrace) context(ctx context.Context) context.Context {
	return httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GetConn: func(string) { t.mu.Lock(); defer t.mu.Unlock(); t.getConn = time.Now() },
		GotConn: func(info httptrace.GotConnInfo) {
			t.mu.Lock()
			defer t.mu.Unlock()
			if !t.getConn.IsZero() {
				t.wait += time.Since(t.getConn)
			}
			t.getConn = time.Time{}
			t.reused = info.Reused
		},
		DNSStart: func(httptrace.DNSStartInfo) { t.mu.Lock(); defer t.mu.Unlock(); t.dnsStart = time.Now() },
		DNSDone: func(httptrace.DNSDoneInfo) {
			t.mu.Lock()
			defer t.mu.Unlock()
			if !t.dnsStart.IsZero() {
				t.dns += time.Since(t.dnsStart)
			}
			t.dnsStart = time.Time{}
		},
		ConnectStart: func(network, address string) {
			t.mu.Lock()
			defer t.mu.Unlock()
			t.connects[network+address] = time.Now()
		},
		ConnectDone: func(network, address string, _ error) {
			t.mu.Lock()
			defer t.mu.Unlock()
			key := network + address
			if start, ok := t.connects[key]; ok {
				t.tcp += time.Since(start)
				delete(t.connects, key)
			}
		},
		TLSHandshakeStart: func() { t.mu.Lock(); defer t.mu.Unlock(); t.tlsStart = time.Now() },
		TLSHandshakeDone: func(tls.ConnectionState, error) {
			t.mu.Lock()
			defer t.mu.Unlock()
			// Transports and redirects can finish a stage without a matching
			// outstanding start. An absent stage contributes no measurement.
			if !t.tlsStart.IsZero() {
				t.handshake += time.Since(t.tlsStart)
			}
			t.tlsStart = time.Time{}
		},
		WroteRequest: func(httptrace.WroteRequestInfo) { t.mu.Lock(); defer t.mu.Unlock(); t.wrote = time.Now() },
		GotFirstResponseByte: func() {
			t.mu.Lock()
			defer t.mu.Unlock()
			if !t.wrote.IsZero() {
				t.firstByte += time.Since(t.wrote)
				t.wrote = time.Time{}
			}
		},
	})
}

func (t *repositoryTrace) log(ctx context.Context, u *url.URL, result *repositoryAttempt) {
	t.mu.Lock()
	defer t.mu.Unlock()
	// Include unfinished stages when the request deadline interrupts a hook.
	wait, dns, handshake := t.wait, t.dns, t.handshake
	if !t.getConn.IsZero() {
		wait += time.Since(t.getConn)
	}
	if !t.dnsStart.IsZero() {
		dns += time.Since(t.dnsStart)
	}
	if !t.tlsStart.IsZero() {
		handshake += time.Since(t.tlsStart)
	}
	tcp := t.tcp
	for _, start := range t.connects {
		tcp += time.Since(start)
	}
	firstByte := t.firstByte
	if !t.wrote.IsZero() {
		firstByte += time.Since(t.wrote)
	}
	kind := "success"
	if result.err != nil {
		kind = repositoryErrorKind(result.err)
	}
	logs.From(ctx).Debugf(repositoryTimingLog, repositoryEndpoint(u.String(), ""), result.status, kind, t.reused, time.Since(t.start), wait, dns, tcp, handshake, firstByte, result.read)
}
