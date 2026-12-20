package java

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/common"
)

func TestSettingsProxyAndNonProxyHosts(t *testing.T) {
	port := 8080
	route, err := settingsProxyRouting(settingsProxy{Host: "proxy.invalid", Port: port, Username: "u", Password: "p", NonProxy: "*.internal|localhost|[::1]"})
	if err != nil {
		t.Fatal(err)
	}
	for _, address := range []string{"http://service.internal/pom", "http://localhost/pom", "http://[::1]/pom", "https://public.invalid/pom"} {
		request, err := http.NewRequest(http.MethodGet, address, nil)
		if err != nil {
			t.Fatal(err)
		}
		proxy, err := route(request)
		if err != nil {
			t.Fatal(err)
		}
		if request.URL.Hostname() == "public.invalid" {
			if proxy == nil || proxy.Host != "proxy.invalid:"+strconv.Itoa(port) || proxy.User.Username() != "u" {
				t.Fatalf("incorrect proxy routing: %v", proxy)
			}
		} else if proxy != nil {
			t.Fatalf("nonProxyHosts did not bypass %s", address)
		}
	}
}

func TestFailingSettingsProxyNeverFallsBackToDirect(t *testing.T) {
	var direct, proxied atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { direct.Add(1) }))
	defer target.Close()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { proxied.Add(1); w.WriteHeader(503) }))
	defer proxy.Close()
	u, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	settings := fmt.Sprintf(`<settings><proxies><proxy><host>%s</host><port>%d</port></proxy></proxies></settings>`, u.Hostname(), port)
	ctx := settingsNetworkContext(t, preparedSettings(t, settings, `<settings/>`, Config{}), []common.RepoConfig{{Url: target.URL}})
	if DownloadPomFromRepo(ctx, PomDependency{GroupId: "g", ArtifactId: "a", Version: "1"}, func(io.Reader) error { return nil }) || direct.Load() != 0 || proxied.Load() != 1 {
		t.Fatalf("direct=%d proxied=%d", direct.Load(), proxied.Load())
	}
}

type settingsRoundTripper func(*http.Request) (*http.Response, error)

func (f settingsRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func TestExplicitTransportAndProxyOverrideSettingsWithoutMutation(t *testing.T) {
	ctx := preparedSettings(t, `<settings><proxies><proxy><protocol>invalid</protocol><host>invalid</host></proxy></proxies></settings>`, `<settings/>`, Config{})
	transport := settingsRoundTripper(func(*http.Request) (*http.Response, error) { return nil, fmt.Errorf("fixture") })
	client := &http.Client{Transport: transport}
	ctx, cleanup, err := ConfigureNetwork(ctx, client, true, false)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if _, ok := settingsState(ctx).client.Transport.(settingsRoundTripper); !ok {
		t.Fatal("injected transport replaced")
	}
	for _, settings := range []settingsProxy{{Host: ""}, {Host: "proxy.invalid", Protocol: "invalid"}, {Host: "proxy.invalid", Password: "{ciphertext}"}} {
		if _, err := settingsProxyRouting(settings); err == nil {
			t.Fatal("invalid proxy accepted")
		}
	}
}

func TestEmptySettingsProxyPreservesEnvironmentRouting(t *testing.T) {
	ctx := preparedSettings(t, `<settings/>`, `<settings/>`, Config{})
	var calls atomic.Int32
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = func(*http.Request) (*url.URL, error) {
		calls.Add(1)
		return &url.URL{Scheme: "http", Host: "environment.invalid:80"}, nil
	}
	client := &http.Client{Transport: transport}
	ctx, cleanup, err := ConfigureNetwork(ctx, client, false, false)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://fixture.invalid", nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := settingsState(ctx).client.Transport.(*http.Transport).Proxy(request)
	if err != nil || got.Host != "environment.invalid:80" || calls.Load() != 1 {
		t.Fatal("environment routing replaced")
	}
}
