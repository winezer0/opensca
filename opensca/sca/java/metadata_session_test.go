package java

import (
	"context"
	"github.com/winezer0/scago/inventory"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/scago/dependencycache"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/versionaudit/mavenversion"
)

func TestMetadataSessionReusesBytesWithoutSharingProfileModels(t *testing.T) {
	const raw = `<project><groupId>g</groupId><artifactId>a</artifactId><version>1</version><profiles><profile><id>eight</id><activation><jdk>[1.8,1.9)</jdk></activation><properties><selected>8</selected></properties></profile><profile><id>twenty-one</id><activation><jdk>[21,22)</jdk></activation><properties><selected>21</selected></properties></profile></profiles></project>`
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Set-Cookie", "repository=ephemeral")
		io.WriteString(w, raw)
	}))
	defer server.Close()
	ctx := preparedSettings(t, `<settings/>`, `<settings/>`, Config{DependencyCache: dependencycache.Config{Refresh: true}})
	targets, err := mavenversion.Targets("8,21", "")
	if err != nil {
		t.Fatal(err)
	}
	results, _, err := mavenversion.Explore(ctx, targets, inventory.MavenExplorationLimits{}, func(branch context.Context) (string, error) {
		var data []byte
		ok := common.DownloadUrlFromRepos(branch, mavenRepositoryClient(branch), "a.pom", func(_ common.RepoConfig, reader io.Reader) error {
			var e error
			data, e = io.ReadAll(reader)
			return e
		}, common.RepoConfig{Url: server.URL})
		if !ok {
			t.Fatal("metadata unavailable")
		}
		model := ReadPom(branch, strings.NewReader(string(data)))
		value := model.Properties["selected"].Value
		model.Properties["selected"].Value = "mutated"
		return value, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(results)
	if len(results) != 2 || results[0] != "21" || results[1] != "8" {
		t.Fatal("scenario models contaminated", results)
	}
	if requests.Load() != 1 {
		t.Fatalf("metadata downloads=%d want=1 despite forced disk refresh", requests.Load())
	}
}

func TestMetadataSessionRateLimitKeepsRepositoryFallback(t *testing.T) {
	var primaryCalls, fallbackCalls atomic.Int32
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		primaryCalls.Add(1)
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Retry-After", "900")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer primary.Close()
	fallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fallbackCalls.Add(1)
		io.WriteString(w, "<project/>")
	}))
	defer fallback.Close()
	ctx := preparedSettings(t, `<settings/>`, `<settings/>`, Config{})
	for range 3 {
		var body string
		ok := common.DownloadUrlFromRepos(ctx, mavenRepositoryClient(ctx), "a.pom", func(_ common.RepoConfig, r io.Reader) error {
			data, err := io.ReadAll(r)
			body = string(data)
			return err
		}, common.RepoConfig{Url: primary.URL}, common.RepoConfig{Url: fallback.URL})
		if !ok || body != "<project/>" {
			t.Fatal("rate-limited repository blocked fallback", ok, body)
		}
	}
	if primaryCalls.Load() != 1 || fallbackCalls.Load() != 1 {
		t.Fatal("metadata or retry-after not shared", primaryCalls.Load(), fallbackCalls.Load())
	}
}
