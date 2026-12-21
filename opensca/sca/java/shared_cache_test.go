package java

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/tanspec/dependencycache"
)

func TestSharedCacheOwnsMavenPersistenceAndRefresh(t *testing.T) {
	var requests atomic.Int32
	const pom = `<project><modelVersion>4.0.0</modelVersion><groupId>shared.cache.test</groupId><artifactId>sample</artifactId><version>1.0</version></project>`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); io.WriteString(w, pom) }))
	defer server.Close()
	cfg := Config{DependencyCache: dependencycache.Config{Directory: t.TempDir()}}
	ctx := settingsNetworkContext(t, preparedSettings(t, "<settings/>", "<settings/>", cfg), []common.RepoConfig{{ID: "shared-test", Url: server.URL}})
	repos := []common.RepoConfig{{ID: "shared-test", Url: server.URL}}
	dep := PomDependency{GroupId: "shared.cache.test", ArtifactId: "sample", Version: "1.0"}
	for i := 0; i < 2; i++ {
		if mavenOrigin(ctx, dep.GroupId, dep.ArtifactId, dep.Version, repos...) == nil {
			t.Fatal("missing POM")
		}
	}
	if requests.Load() != 1 {
		t.Fatal(requests.Load())
	}
	legacy := filepath.Join(common.Execution(ctx).CacheDir, "maven", "shared.cache.test", "sample", "1.0", "sample-1.0.pom")
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("legacy cache was written: %v", err)
	}
	// A legacy entry must not bypass shared freshness/forced refresh.
	if err := os.MkdirAll(filepath.Dir(legacy), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte(pom), 0600); err != nil {
		t.Fatal(err)
	}
	cfg.DependencyCache.Refresh = true
	ctx = WithConfig(ctx, cfg)
	if mavenOrigin(ctx, dep.GroupId, dep.ArtifactId, dep.Version, repos...) == nil {
		t.Fatal("refresh lost POM")
	}
	if requests.Load() != 2 {
		t.Fatal("old raw cache bypassed refresh", requests.Load())
	}
}
