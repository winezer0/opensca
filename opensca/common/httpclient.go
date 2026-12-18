package common

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"time"
)

type offlineTransport struct{ base http.RoundTripper }

func (t offlineTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return nil, fmt.Errorf("offline mode blocks network request: %s", r.URL.Host)
}

// SetOffline wraps every HTTP path used by the CLI before starting workers.
func SetOffline(enabled bool) {
	for _, client := range []*http.Client{HttpDownloadClient, MavenHTTPClient, HttpSaasClient, http.DefaultClient} {
		if enabled {
			if _, ok := client.Transport.(offlineTransport); !ok {
				base := client.Transport
				if base == nil {
					base = http.DefaultTransport
				}
				client.Transport = offlineTransport{base}
			}
		} else if t, ok := client.Transport.(offlineTransport); ok {
			client.Transport = t.base
		}
	}
}

// AllowMavenRemote temporarily allows static Maven repository requests in offline mode.
// The caller must restore the returned function after the task completes.
func AllowMavenRemote() func() {
	previous := MavenHTTPClient.Transport
	blocked, ok := previous.(offlineTransport)
	if !ok {
		return func() {}
	}
	MavenHTTPClient.Transport = blocked.base
	return func() { MavenHTTPClient.Transport = previous }
}

var HttpDownloadClient = &http.Client{
	Transport: &http.Transport{
		MaxIdleConns:        50,
		MaxConnsPerHost:     50,
		MaxIdleConnsPerHost: 50,
		IdleConnTimeout:     30 * time.Second,
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: false,
		},
	},
}

// MavenHTTPClient is reserved for requests to Maven repositories.
var MavenHTTPClient = &http.Client{
	Transport: &http.Transport{
		MaxIdleConns:        50,
		MaxConnsPerHost:     50,
		MaxIdleConnsPerHost: 50,
		IdleConnTimeout:     30 * time.Second,
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: false,
		},
	},
}

func SetHttpDownloadClient(do func(c *http.Client)) {
	if do != nil {
		do(HttpDownloadClient)
	}
}

// SetMavenHTTPClient configures the client used for Maven repository requests.
func SetMavenHTTPClient(do func(c *http.Client)) {
	if do != nil {
		do(MavenHTTPClient)
	}
}

// SetMavenHTTPTransport configures the Maven repository transport and returns
// a function that restores its previous transport. Offline blocking remains in
// place while the transport is replaced.
func SetMavenHTTPTransport(transport http.RoundTripper) func() {
	if transport == nil {
		transport = http.DefaultTransport
	}
	previous := MavenHTTPClient.Transport
	if _, ok := previous.(offlineTransport); ok {
		MavenHTTPClient.Transport = offlineTransport{base: transport}
	} else {
		MavenHTTPClient.Transport = transport
	}
	return func() { MavenHTTPClient.Transport = previous }
}

var HttpSaasClient = &http.Client{
	Transport: &http.Transport{
		MaxIdleConns:        1,
		MaxConnsPerHost:     1,
		MaxIdleConnsPerHost: 1,
		IdleConnTimeout:     30 * time.Second,
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: false,
		},
	},
}

func SetHttpSaasClient(do func(c *http.Client)) {
	if do != nil {
		do(HttpSaasClient)
	}
}
