package common

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOfflineBlocksHTTP(t *testing.T) {
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; w.WriteHeader(200) }))
	defer s.Close()
	SetOffline(true)
	defer SetOffline(false)
	for _, c := range []*http.Client{HttpDownloadClient, MavenHTTPClient, HttpSaasClient, http.DefaultClient} {
		if _, e := c.Get(s.URL); e == nil {
			t.Fatal("offline request succeeded")
		}
	}
	if calls != 0 {
		t.Fatal("offline request reached network")
	}
}

func TestOfflineAllowsOnlyScopedMavenRequests(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	SetOffline(true)
	defer SetOffline(false)

	if _, err := MavenHTTPClient.Get(server.URL); err == nil {
		t.Fatal("offline Maven request succeeded before opt-in")
	}
	restore := AllowMavenRemote()
	response, err := MavenHTTPClient.Get(server.URL)
	if err != nil {
		t.Fatalf("scoped Maven request failed: %v", err)
	}
	response.Body.Close()
	if _, err := HttpDownloadClient.Get(server.URL); err == nil {
		t.Fatal("scoped Maven opt-in allowed a general HTTP request")
	}
	restore()
	if _, err := MavenHTTPClient.Get(server.URL); err == nil {
		t.Fatal("Maven request succeeded after scoped opt-in was restored")
	}
	if calls != 1 {
		t.Fatalf("server received %d requests, want only the scoped Maven request", calls)
	}
}

func TestSetMavenHTTPTransportPreservesOfflineAndRestoresTransport(t *testing.T) {
	SetOffline(true)
	defer SetOffline(false)
	previous := MavenHTTPClient.Transport
	custom := &roundTripperMarker{}
	restore := SetMavenHTTPTransport(custom)
	blocked, ok := MavenHTTPClient.Transport.(offlineTransport)
	if !ok || blocked.base != custom {
		t.Fatalf("Maven transport = %#v, want offline wrapper around custom transport", MavenHTTPClient.Transport)
	}
	restore()
	if MavenHTTPClient.Transport != previous {
		t.Fatal("Maven transport was not restored")
	}
}

type roundTripperMarker struct{}

func (*roundTripperMarker) RoundTrip(*http.Request) (*http.Response, error) { return nil, nil }
