package java

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/common"
)

func TestSnapshotSharedCacheFreshnessAndExplicitRefresh(t *testing.T) {
	var publication atomic.Int32
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if publication.Load() == 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		marker := "first"
		if publication.Load() == 2 {
			marker = "second"
		}
		io.WriteString(w, strings.Replace(snapshotFixturePOM, "</project>", "<properties><marker>"+marker+"</marker></properties></project>", 1))
	}))
	defer server.Close()
	cfg := javaConfig(t)
	cfg.Offline = false
	cfg.Java.LocalRepository = t.TempDir()
	cfg.Repo.Maven = []common.RepoConfig{{Url: server.URL}}
	ctx := javaContext(t, cfg)
	publication.Store(1)
	if p := mavenOrigin(ctx, "fixture", "library", "1.0-SNAPSHOT"); p == nil || p.Properties["marker"].Value != "first" {
		t.Fatal(p)
	}
	publication.Store(2)
	if p := mavenOrigin(ctx, "fixture", "library", "1.0-SNAPSHOT"); p == nil || p.Properties["marker"].Value != "first" {
		t.Fatal("fresh snapshot was not reused")
	}
	if requests.Load() != 1 {
		t.Fatal(requests.Load())
	}
	cfg.Offline = true
	if p := mavenOrigin(javaContext(t, cfg), "fixture", "library", "1.0-SNAPSHOT"); p == nil || p.Properties["marker"].Value != "first" {
		t.Fatal("offline cache reuse failed")
	}
	if requests.Load() != 1 {
		t.Fatal("offline accessed network")
	}
	cfg.Offline = false
	cfg.Java.DependencyCache.Refresh = true
	if p := mavenOrigin(javaContext(t, cfg), "fixture", "library", "1.0-SNAPSHOT"); p == nil || p.Properties["marker"].Value != "second" {
		t.Fatal("force refresh failed")
	}
	publication.Store(3)
	if p := mavenOrigin(javaContext(t, cfg), "fixture", "library", "1.0-SNAPSHOT"); p != nil {
		t.Fatal("failed refresh served stale POM")
	}
}
func TestSharedCacheReleaseAndTimestampSources(t *testing.T) {
	for _, version := range []string{"1.0", "1.0-20261219.110000-2"} {
		t.Run(version, func(t *testing.T) {
			var requests atomic.Int32
			body := snapshotFixturePOM
			if version == "1.0" {
				body = strings.ReplaceAll(body, "1.0-SNAPSHOT", "1.0")
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); io.WriteString(w, body) }))
			defer server.Close()
			cfg := javaConfig(t)
			cfg.Offline = false
			cfg.Java.LocalRepository = t.TempDir()
			cfg.Repo.Maven = []common.RepoConfig{{Url: server.URL}}
			for i := 0; i < 2; i++ {
				if mavenOrigin(javaContext(t, cfg), "fixture", "library", version) == nil {
					t.Fatal("missing POM")
				}
			}
			if requests.Load() != 1 {
				t.Fatal(requests.Load())
			}
		})
	}
}
func TestLocalMavenRepositoryPrecedesSharedCache(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); http.NotFound(w, r) }))
	defer server.Close()
	cfg := javaConfig(t)
	cfg.Offline = false
	cfg.Java.LocalRepository = t.TempDir()
	cfg.Repo.Maven = []common.RepoConfig{{Url: server.URL}}
	writePom(t, filepath.Join(cfg.Java.LocalRepository, "fixture", "library", "1.0-SNAPSHOT", "library-1.0-SNAPSHOT.pom"), snapshotFixturePOM)
	if p := mavenOrigin(javaContext(t, cfg), "fixture", "library", "1.0-SNAPSHOT"); p == nil {
		t.Fatal("local source lost")
	}
	if requests.Load() != 0 {
		t.Fatal("local repository priority changed")
	}
}
