package common

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestExplicitProxyRouting(t *testing.T) {
	var directCalls, proxyCalls atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		directCalls.Add(1)
		_, _ = io.WriteString(w, "direct")
	}))
	t.Cleanup(origin.Close)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		proxyCalls.Add(1)
		_, _ = io.WriteString(w, "proxy")
	}))
	t.Cleanup(proxy.Close)
	t.Setenv("HTTP_PROXY", proxy.URL)
	t.Setenv("NO_PROXY", "*")
	for _, tc := range []struct {
		name    string
		proxy   string
		offline bool
		want    string
	}{
		{"explicit proxy ignores NO_PROXY and loopback bypass", proxy.URL, false, "proxy"},
		{"offline blocks explicit proxy", proxy.URL, true, ""},
		{"offline blocks default routing", "", true, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, err := NewHTTPClient(tc.proxy, true, tc.offline)
			if err != nil {
				t.Fatal(err)
			}
			defer client.CloseIdleConnections()
			response, err := client.Get(origin.URL)
			if tc.offline {
				if err == nil {
					response.Body.Close()
					t.Fatal("offline request succeeded")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			body, err := io.ReadAll(response.Body)
			if err != nil || string(body) != tc.want {
				t.Fatalf("body=%q error=%v", body, err)
			}
		})
	}
	if directCalls.Load() != 0 || proxyCalls.Load() != 1 {
		t.Fatalf("direct=%d proxy=%d", directCalls.Load(), proxyCalls.Load())
	}
	proxy.Close()
	client, err := NewHTTPClient(proxy.URL, true, false)
	if err != nil {
		t.Fatal(err)
	}
	defer client.CloseIdleConnections()
	if response, err := client.Get(origin.URL); err == nil {
		response.Body.Close()
		t.Fatal("unavailable proxy fell back to direct")
	}
	if directCalls.Load() != 0 {
		t.Fatal("proxy failure reached origin directly")
	}
}

func TestInvalidProxyPolicy(t *testing.T) {
	for _, proxy := range []string{
		"http://secret:password@[bad", "ftp://secret:password@proxy.example",
	} {
		client, err := NewHTTPClient(proxy, true, false)
		if err == nil {
			client.CloseIdleConnections()
			t.Fatal("invalid policy accepted")
		}
		if strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "password") {
			t.Fatal("error exposed proxy credentials")
		}
	}
}

func TestSystemProxyPolicy(t *testing.T) {
	for _, tc := range []struct{ name, httpProxy, httpsProxy, noProxy, target, want string }{
		{"HTTP environment", "http://proxy.example:80", "", "", "http://metadata.invalid/pom", "http://proxy.example:80"},
		{"HTTPS environment", "", "socks5://proxy.example:1080", "", "https://metadata.invalid/pom", "socks5://proxy.example:1080"},
		{"NO_PROXY bypass", "http://proxy.example:80", "", "metadata.invalid", "http://metadata.invalid/pom", ""},
		{"empty environment", "", "", "", "http://metadata.invalid/pom", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// net/http intentionally caches process proxy variables. Each child models
			// a real CLI process; no test or SDK task mutates another task's environment.
			command := exec.Command(os.Args[0], "-test.run=^TestSystemProxyHelper$")
			command.Env = append(os.Environ(), "OPENSCA_TEST_PROXY_HELPER=true", "HTTP_PROXY="+tc.httpProxy, "http_proxy="+tc.httpProxy, "HTTPS_PROXY="+tc.httpsProxy, "https_proxy="+tc.httpsProxy, "NO_PROXY="+tc.noProxy, "no_proxy="+tc.noProxy, "REQUEST_METHOD=", "OPENSCA_TEST_PROXY_TARGET="+tc.target, "OPENSCA_TEST_PROXY_WANT="+tc.want)
			if output, err := command.CombinedOutput(); err != nil {
				t.Fatalf("system policy: %v %s", err, output)
			}
		})
	}
}

func TestSystemProxyHelper(t *testing.T) {
	if os.Getenv("OPENSCA_TEST_PROXY_HELPER") != "true" {
		return
	}
	client, err := NewHTTPClient("", true, false)
	if err != nil {
		t.Fatal(err)
	}
	defer client.CloseIdleConnections()
	request, err := http.NewRequest(http.MethodGet, os.Getenv("OPENSCA_TEST_PROXY_TARGET"), nil)
	if err != nil {
		t.Fatal(err)
	}
	proxy, err := client.Transport.(*http.Transport).Proxy(request)
	if err != nil {
		t.Fatal(err)
	}
	got := ""
	if proxy != nil {
		got = proxy.String()
	}
	if got != os.Getenv("OPENSCA_TEST_PROXY_WANT") {
		t.Fatalf("unexpected route %q", got)
	}
}

func TestSOCKSProxyRouting(t *testing.T) {
	for _, scheme := range []string{"socks5", "socks5h"} {
		t.Run(scheme, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			done := make(chan error, 1)
			go func() { done <- serveSOCKSFixture(listener) }()
			client, err := NewHTTPClient(scheme+"://"+listener.Addr().String(), true, false)
			if err != nil {
				t.Fatal(err)
			}
			defer client.CloseIdleConnections()
			response, err := client.Get("http://metadata.invalid/pom")
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(response.Body)
			response.Body.Close()
			if err != nil || string(body) != "socks" {
				t.Fatalf("body=%q error=%v", body, err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func serveSOCKSFixture(listener net.Listener) error {
	connection, err := listener.Accept()
	if err != nil {
		return err
	}
	defer connection.Close()
	if err := connection.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return err
	}
	reader := bufio.NewReader(connection)
	header := make([]byte, 2)
	if _, err := io.ReadFull(reader, header); err != nil {
		return err
	}
	if _, err := io.CopyN(io.Discard, reader, int64(header[1])); err != nil {
		return err
	}
	if _, err := connection.Write([]byte{5, 0}); err != nil {
		return err
	}
	request := make([]byte, 5)
	if _, err := io.ReadFull(reader, request); err != nil {
		return err
	}
	if request[0] != 5 || request[1] != 1 || request[3] != 3 {
		return fmt.Errorf("unexpected SOCKS request %v", request)
	}
	domain := make([]byte, int(request[4])+2)
	if _, err := io.ReadFull(reader, domain); err != nil {
		return err
	}
	if string(domain[:len(domain)-2]) != "metadata.invalid" {
		return fmt.Errorf("unexpected SOCKS destination")
	}
	if _, err := connection.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 80}); err != nil {
		return err
	}
	httpRequest, err := http.ReadRequest(reader)
	if err != nil {
		return err
	}
	defer httpRequest.Body.Close()
	_, err = io.WriteString(connection, "HTTP/1.1 200 OK\r\nContent-Length: 5\r\nConnection: close\r\n\r\nsocks")
	return err
}
