package java

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/winezer0/opensca/v3/cmd/config"
	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/opensca/v3/opensca/sca/cache"
)

func TestStaticMavenRepositoryFallback(t *testing.T) {
	const library = `<project><groupId>example</groupId><artifactId>library</artifactId><version>1</version><dependencies><dependency><groupId>example</groupId><artifactId>leaf</artifactId><version>2</version></dependency></dependencies></project>`
	const leaf = `<project><groupId>example</groupId><artifactId>leaf</artifactId><version>2</version></project>`
	for _, failure := range []string{"server error", "invalid POM", "transport failure", "malformed repository URL", "all repositories unavailable"} {
		t.Run(failure, func(t *testing.T) {
			javaConfig(t)
			restoreCache := cache.SetTaskCacheDir(t.TempDir())
			defer restoreCache()
			config.Conf().Offline = false
			config.Conf().Optional.Dynamic = config.DynamicOff
			config.Conf().Java.LocalRepository = t.TempDir()
			var firstRequests, secondRequests atomic.Int32
			first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				firstRequests.Add(1)
				if failure == "invalid POM" {
					_, _ = fmt.Fprint(w, `<project>`)
					return
				}
				http.Error(w, "unavailable", http.StatusServiceUnavailable)
			}))
			firstURL := first.URL
			if failure == "transport failure" {
				first.Close()
			} else {
				defer first.Close()
			}
			if failure == "malformed repository URL" {
				firstURL = "http://[bad"
			}
			second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				secondRequests.Add(1)
				if failure == "all repositories unavailable" {
					http.Error(w, "unavailable", http.StatusServiceUnavailable)
					return
				}
				switch r.URL.Path {
				case "/example/library/1/library-1.pom":
					_, _ = fmt.Fprint(w, library)
				case "/example/leaf/2/leaf-2.pom":
					_, _ = fmt.Fprint(w, leaf)
				default:
					http.NotFound(w, r)
				}
			}))
			defer second.Close()
			previous := append([]common.RepoConfig(nil), defaultMavenRepo...)
			RegisterMavenRepo(common.RepoConfig{Url: firstURL}, common.RepoConfig{Url: second.URL})
			defer RegisterMavenRepo(previous...)
			pom := ReadPom(strings.NewReader(`<project><groupId>example</groupId><artifactId>application</artifactId><version>1</version><dependencies><dependency><groupId>example</groupId><artifactId>library</artifactId><version>1</version></dependency></dependencies></project>`))
			ctx, diagnostics := model.WithDiagnostics(context.Background())
			var root *model.DepGraph
			ParsePoms(ctx, []*Pom{pom}, nil, func(_ *Pom, graph *model.DepGraph) { root = graph })
			if root == nil || len(root.Children) != 1 || root.Children[0].Name != "library" || root.Children[0].Version != "1" {
				t.Fatalf("known dependency lost: %#v", root)
			}
			child := root.Children[0]
			if failure == "all repositories unavailable" {
				if len(child.Children) != 0 || len(diagnostics.List()) == 0 {
					t.Fatalf("unknown descendants or missing coverage diagnostic: children=%v diagnostics=%v", child.Children, diagnostics.List())
				}
				if firstRequests.Load() != 1 || secondRequests.Load() != 1 {
					t.Fatalf("all-failed repository attempts=%d/%d", firstRequests.Load(), secondRequests.Load())
				}
				return
			}
			if len(child.Children) != 1 || child.Children[0].Name != "leaf" || child.Children[0].Version != "2" {
				t.Fatalf("fallback failed to expand known dependency: children=%v diagnostics=%v", child.Children, diagnostics.List())
			}
			if len(diagnostics.List()) != 0 {
				t.Fatalf("recovered download retained coverage failures: %v", diagnostics.List())
			}
			if secondRequests.Load() != 2 {
				t.Fatalf("fallback requests=%d, want library and leaf", secondRequests.Load())
			}
		})
	}
}

func TestStaticMavenCancellationStopsRepositoryFallback(t *testing.T) {
	javaConfig(t)
	restoreCache := cache.SetTaskCacheDir(t.TempDir())
	defer restoreCache()
	config.Conf().Offline = false
	config.Conf().Java.LocalRepository = t.TempDir()
	started := make(chan struct{})
	first := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { close(started); <-r.Context().Done() }))
	defer first.Close()
	var fallbackRequests atomic.Int32
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fallbackRequests.Add(1); w.WriteHeader(http.StatusOK) }))
	defer second.Close()
	previous := append([]common.RepoConfig(nil), defaultMavenRepo...)
	RegisterMavenRepo(common.RepoConfig{Url: first.URL}, common.RepoConfig{Url: second.URL})
	defer RegisterMavenRepo(previous...)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	go func() {
		select {
		case <-started:
			cancel()
		case <-ctx.Done():
		}
	}()
	pom := mavenOrigin(ctx, "example", "library", "1")
	if pom != nil || ctx.Err() != context.Canceled || fallbackRequests.Load() != 0 {
		t.Fatalf("canceled lookup: pom=%v context=%v fallback=%d", pom, ctx.Err(), fallbackRequests.Load())
	}
	cachePath := cache.Path("example", "library", "1", model.Lan_Java)
	if _, err := os.Stat(cachePath); !os.IsNotExist(err) {
		t.Fatalf("canceled download wrote metadata cache %s: %v", filepath.Base(cachePath), err)
	}
}
