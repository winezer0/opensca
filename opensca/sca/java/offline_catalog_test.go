package java

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/scago/dependencycache"
)

func TestOfflineCatalogReusesDownloadCache(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		io.WriteString(w, `<metadata><groupId>fixture</groupId><artifactId>library</artifactId><versioning><versions><version>1</version><version>2</version></versions></versioning></metadata>`)
	}))
	defer server.Close()
	config := Config{LocalRepository: t.TempDir(), DependencyCache: dependencycache.Config{Directory: t.TempDir()}}
	for _, tc := range []struct {
		name            string
		offline, cached bool
	}{
		{"cold offline", true, false}, {"online warm", false, true}, {"cached offline", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, err := common.NewHTTPClient("", true, tc.offline)
			if err != nil {
				t.Fatal(err)
			}
			defer client.CloseIdleConnections()
			ctx := WithConfig(context.Background(), config)
			ctx = common.WithRuntime(ctx, common.TaskRuntime{Offline: tc.offline, HTTPClient: client, Repo: common.Repositories{Maven: []common.RepoConfig{{ID: "fixture", Url: server.URL}}}})
			catalog := &mavenVersionCatalog{ctx: ctx, entries: map[string]mavenCatalogResult{}}
			versions, available := catalog.versions(mavenRequirement{dependency: PomDependency{GroupId: "fixture", ArtifactId: "library"}})
			if available != tc.cached || tc.cached && !reflect.DeepEqual(versions, []string{"1", "2"}) {
				t.Fatalf("versions=%v available=%t", versions, available)
			}
			want := int32(1)
			if !tc.cached {
				want = 0
			}
			if requests.Load() != want {
				t.Fatalf("network requests=%d want=%d", requests.Load(), want)
			}
		})
	}
}
