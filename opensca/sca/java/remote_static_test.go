package java

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/winezer0/opensca/v3/cmd/config"
	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/model"
)

func TestStaticResolverFetchesRemotePomsWithoutMaven(t *testing.T) {
	javaConfig(t)
	config.Conf().Offline = true
	config.Conf().Optional.Dynamic = config.DynamicOff
	config.Conf().Java.FetchRemotePoms = true
	config.Conf().Java.MavenCommand = filepath.Join(t.TempDir(), "mvn-must-not-run")
	config.Conf().Java.LocalRepository = t.TempDir()
	common.SetOffline(true)
	defer common.SetOffline(false)
	restoreMavenRemote := common.AllowMavenRemote()
	defer restoreMavenRemote()

	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.URL.Path)
		switch r.URL.Path {
		case "/example/library/1/library-1.pom":
			_, _ = fmt.Fprint(w, `<project><modelVersion>4.0.0</modelVersion><groupId>example</groupId><artifactId>library</artifactId><version>1</version><dependencies><dependency><groupId>example</groupId><artifactId>leaf</artifactId><version>2</version></dependency></dependencies></project>`)
		case "/example/leaf/2/leaf-2.pom":
			_, _ = fmt.Fprint(w, `<project><modelVersion>4.0.0</modelVersion><groupId>example</groupId><artifactId>leaf</artifactId><version>2</version></project>`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	previousRepositories := append([]common.RepoConfig(nil), defaultMavenRepo...)
	RegisterMavenRepo(common.RepoConfig{Url: server.URL})
	t.Cleanup(func() { RegisterMavenRepo(previousRepositories...) })

	pom := ReadPom(strings.NewReader(`<project><modelVersion>4.0.0</modelVersion><groupId>example</groupId><artifactId>application</artifactId><version>1</version><dependencies><dependency><groupId>example</groupId><artifactId>library</artifactId><version>1</version></dependency></dependencies></project>`))
	ctx, diagnostics := model.WithDiagnostics(context.Background())
	var root *model.DepGraph
	ParsePoms(ctx, []*Pom{pom}, nil, func(_ *Pom, graph *model.DepGraph) { root = graph })
	if root == nil || len(root.Children) != 1 || len(root.Children[0].Children) != 1 {
		t.Fatalf("static dependency graph = %#v; diagnostics=%v", root, diagnostics.List())
	}
	if root.Children[0].Version != "1" || root.Children[0].Children[0].Version != "2" {
		t.Fatalf("static dependency versions = %s -> %s", root.Children[0].Version, root.Children[0].Children[0].Version)
	}
	if len(requests) != 2 {
		t.Fatalf("remote POM requests = %v, want library and leaf only", requests)
	}
}
