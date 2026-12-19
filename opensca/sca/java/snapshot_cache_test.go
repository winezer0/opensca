package java

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/opensca/v3/opensca/sca/cache"
)

func TestSnapshotCacheFreshnessPolicy(t *testing.T) {
	for _, test := range []struct {
		name                 string
		offline, fail, local bool
		want                 string
		wantCalls            bool
	}{
		{name: "online refresh replaces old snapshot", want: "new", wantCalls: true},
		{name: "online failure does not pretend cached snapshot is current", fail: true, wantCalls: true},
		{name: "offline uses cached snapshot", offline: true, want: "old"},
		{name: "local Maven repository keeps priority", local: true, want: "local"},
	} {
		t.Run(test.name, func(t *testing.T) {
			pom := func(marker string) string {
				return strings.Replace(snapshotFixturePOM, "</project>", "<description>"+marker+"</description><properties><marker>"+marker+"</marker></properties></project>", 1)
			}
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if test.fail {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				_, _ = io.WriteString(w, pom("new"))
			}))
			defer server.Close()
			cfg := javaConfig(t)
			cfg.Offline = test.offline
			cfg.Java.LocalRepository = t.TempDir()
			cfg.Repo.Maven = []common.RepoConfig{{Url: server.URL}}
			ctx := javaContext(t, cfg)
			path := cache.Path(ctx, "fixture", "library", "1.0-SNAPSHOT", model.Lan_Java)
			writePom(t, path, pom("old"))
			if test.local {
				writePom(t, filepath.Join(cfg.Java.LocalRepository, "fixture", "library", "1.0-SNAPSHOT", "library-1.0-SNAPSHOT.pom"), pom("local"))
			}
			resolved := mavenOrigin(ctx, "fixture", "library", "1.0-SNAPSHOT")
			got := ""
			if resolved != nil {
				got = resolved.Properties["marker"].Value
			}
			if got != test.want || (calls.Load() > 0) != test.wantCalls {
				t.Fatalf("marker=%q requests=%d; want %q, requests=%v", got, calls.Load(), test.want, test.wantCalls)
			}
			data, err := os.ReadFile(path)
			wantCache := "old"
			if !test.offline && !test.local && !test.fail {
				wantCache = "new"
			}
			if err != nil || string(data) != pom(wantCache) {
				t.Fatalf("cache=%q error=%v", data, err)
			}
		})
	}
}

func TestSnapshotRefreshFailurePreservesCache(t *testing.T) {
	for _, stage := range []string{"invalid POM", "metadata cancellation", "POM cancellation"} {
		t.Run(stage, func(t *testing.T) {
			cfg := javaConfig(t)
			cfg.Offline = false
			cfg.Java.LocalRepository = t.TempDir()
			var cancel context.CancelFunc
			var fallbackCalls atomic.Int32
			fallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fallbackCalls.Add(1)
				http.NotFound(w, r)
			}))
			defer fallback.Close()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if stage == "invalid POM" {
					_, _ = io.WriteString(w, strings.ReplaceAll(snapshotFixturePOM, "library", "wrong-library"))
					return
				}
				if strings.HasSuffix(r.URL.Path, "-SNAPSHOT.pom") {
					http.NotFound(w, r)
					return
				}
				if strings.HasSuffix(r.URL.Path, "maven-metadata.xml") && stage == "POM cancellation" {
					_, _ = io.WriteString(w, snapshotFixtureMetadata)
					return
				}
				cancel()
				<-r.Context().Done()
			}))
			defer server.Close()
			cfg.Repo.Maven = []common.RepoConfig{{Url: server.URL}, {Url: fallback.URL}}
			ctx, stop := context.WithCancel(javaContext(t, cfg))
			cancel = stop
			defer cancel()
			path := cache.Path(ctx, "fixture", "library", "1.0-SNAPSHOT", model.Lan_Java)
			writePom(t, path, snapshotFixturePOM)
			resolved := mavenOrigin(ctx, "fixture", "library", "1.0-SNAPSHOT")
			if resolved != nil {
				t.Fatal("failed refresh returned a POM")
			}
			if stage != "invalid POM" && fallbackCalls.Load() != 0 {
				t.Fatal("cancellation attempted the next repository")
			}
			data, err := os.ReadFile(path)
			if err != nil || string(data) != snapshotFixturePOM {
				t.Fatalf("old cache changed: %q, %v", data, err)
			}
		})
	}
}

func TestSnapshotOnlineReadsSeeNewPublication(t *testing.T) {
	var publication atomic.Int32
	publication.Store(1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		marker := "first"
		if publication.Load() == 2 {
			marker = "second"
		}
		_, _ = io.WriteString(w, strings.Replace(snapshotFixturePOM, "</project>", "<properties><marker>"+marker+"</marker></properties></project>", 1))
	}))
	defer server.Close()
	cfg := javaConfig(t)
	cfg.Offline = false
	cfg.Java.LocalRepository = t.TempDir()
	cfg.Repo.Maven = []common.RepoConfig{{Url: server.URL}}
	ctx := javaContext(t, cfg)
	for i, want := range []string{"first", "second"} {
		publication.Store(int32(i + 1))
		got := mavenOrigin(ctx, "fixture", "library", "1.0-SNAPSHOT")
		if got == nil || got.Properties["marker"].Value != want {
			t.Fatalf("read %d did not resolve publication %q", i, want)
		}
	}
}

func TestImmutableMavenMetadataSources(t *testing.T) {
	for _, test := range []struct {
		name, version string
		local         bool
	}{
		{name: "release cache", version: "1.0"},
		{name: "pinned timestamp cache", version: "1.0-20261219.110000-2"},
		{name: "pinned timestamp local Maven directory", version: "1.0-20261219.110000-2", local: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				http.NotFound(w, r)
			}))
			defer server.Close()
			cfg := javaConfig(t)
			cfg.Offline = false
			cfg.Java.LocalRepository = t.TempDir()
			cfg.Repo.Maven = []common.RepoConfig{{Url: server.URL}}
			ctx := javaContext(t, cfg)
			body := snapshotFixturePOM
			if test.version == "1.0" {
				body = strings.ReplaceAll(body, "1.0-SNAPSHOT", "1.0")
			}
			path := cache.Path(ctx, "fixture", "library", test.version, model.Lan_Java)
			if test.local {
				path = filepath.Join(cfg.Java.LocalRepository, "fixture", "library", "1.0-SNAPSHOT", "library-"+test.version+".pom")
			}
			writePom(t, path, body)
			if got := mavenOrigin(ctx, "fixture", "library", test.version); got == nil || calls.Load() != 0 {
				t.Fatalf("existing immutable POM not reused: pom=%v requests=%d", got, calls.Load())
			}
		})
	}
}
