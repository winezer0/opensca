package common

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"
)

type offlineTransport struct{}

const offlineRequestError = "offline mode blocks network request: %s"
const invalidProxyError = "proxy requires an http, https, socks5, or socks5h URL with a host"

func (t offlineTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return nil, fmt.Errorf(offlineRequestError, r.URL.Host)
}

// NewHTTPClient creates an independently owned client without changing globals.
// A nonempty proxy overrides the standard environment routing. An empty proxy
// leaves that routing unchanged; offline blocks requests before dialing.
func NewHTTPClient(proxy string, verifyTLS, offline bool) (*http.Client, error) {
	transport := &http.Transport{
		Proxy:        http.ProxyFromEnvironment,
		DialContext:  (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		MaxIdleConns: 50, MaxConnsPerHost: 50, MaxIdleConnsPerHost: 50,
		IdleConnTimeout: 30 * time.Second, TLSHandshakeTimeout: 10 * time.Second,
		TLSClientConfig: &tls.Config{InsecureSkipVerify: !verifyTLS},
	}
	if proxy != "" {
		u, err := url.Parse(proxy)
		if err != nil || u.Host == "" {
			return nil, fmt.Errorf(invalidProxyError)
		}
		switch u.Scheme {
		case "http", "https", "socks5", "socks5h":
			transport.Proxy = http.ProxyURL(u)
		default:
			return nil, fmt.Errorf(invalidProxyError)
		}
	}
	if offline {
		return &http.Client{Transport: offlineTransport{}}, nil
	}
	return &http.Client{Transport: transport}, nil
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

func SetHttpDownloadClient(do func(c *http.Client)) {
	if do != nil {
		do(HttpDownloadClient)
	}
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
