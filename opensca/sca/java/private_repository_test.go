package java

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/model"
)

const privateLibraryPOM = `<project><parent><groupId>fixture</groupId><artifactId>private-parent</artifactId><version>1</version><relativePath/></parent><artifactId>library</artifactId><version>1</version><dependencies><dependency><groupId>fixture</groupId><artifactId>leaf</artifactId><version>${leaf.version}</version></dependency></dependencies></project>`
const privateParentPOM = `<project><parent><groupId>fixture</groupId><artifactId>grandparent</artifactId><version>1</version><relativePath/></parent><artifactId>private-parent</artifactId><version>1</version><dependencyManagement><dependencies><dependency><groupId>fixture</groupId><artifactId>private-bom</artifactId><version>1</version><type>pom</type><scope>import</scope></dependency></dependencies></dependencyManagement></project>`
const privateGrandparentPOM = `<project><groupId>fixture</groupId><artifactId>grandparent</artifactId><version>1</version><properties><leaf.version>2</leaf.version></properties></project>`
const privateBOMPOM = `<project><groupId>fixture</groupId><artifactId>private-bom</artifactId><version>1</version><dependencyManagement><dependencies><dependency><groupId>fixture</groupId><artifactId>twig</artifactId><version>3</version></dependency></dependencies></dependencyManagement></project>`
const privateLeafPOM = `<project><parent><groupId>fixture</groupId><artifactId>private-parent</artifactId><version>1</version><relativePath/></parent><artifactId>leaf</artifactId><version>2</version><dependencies><dependency><groupId>fixture</groupId><artifactId>twig</artifactId></dependency></dependencies></project>`
const privateTwigPOM = `<project><groupId>fixture</groupId><artifactId>twig</artifactId><version>3</version></project>`

func TestPrivateRepositoryPathSurvivesPOMSources(t *testing.T) {
	for _, source := range []string{"network", "engine cache", "local Maven repository", "configured BasicAuth"} {
		t.Run(source, func(t *testing.T) {
			var privateRequests, wrongCredentials atomic.Int32
			public := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "" {
					wrongCredentials.Add(1)
				}
				http.NotFound(w, r)
			}))
			defer public.Close()
			routes := map[string]string{
				"/fixture/library/1/library-1.pom":               privateLibraryPOM,
				"/fixture/private-parent/1/private-parent-1.pom": privateParentPOM,
				"/fixture/grandparent/1/grandparent-1.pom":       privateGrandparentPOM,
				"/fixture/private-bom/1/private-bom-1.pom":       privateBOMPOM,
				"/fixture/leaf/2/leaf-2.pom":                     privateLeafPOM,
				"/fixture/twig/3/twig-3.pom":                     privateTwigPOM,
			}
			private := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				privateRequests.Add(1)
				if source == "configured BasicAuth" {
					user, password, ok := r.BasicAuth()
					if !ok || user != "fixture-user" || password != "fixture-password" {
						wrongCredentials.Add(1)
						w.WriteHeader(http.StatusUnauthorized)
						return
					}
				}
				body, ok := routes[r.URL.Path]
				if !ok {
					http.NotFound(w, r)
					return
				}
				_, _ = fmt.Fprint(w, body)
			}))
			defer private.Close()
			cfg := javaConfig(t)
			cfg.Offline = false
			cfg.Java.LocalRepository = t.TempDir()
			cfg.Repo.Maven = []common.RepoConfig{{Url: public.URL}}
			if source == "configured BasicAuth" {
				cfg.Repo.Maven = append(cfg.Repo.Maven, common.RepoConfig{Url: private.URL, Username: "fixture-user", Password: "fixture-password"})
			}
			ctx, diagnostics := model.WithDiagnostics(javaContext(t, cfg))
			if source == "engine cache" {
				if !DownloadPomFromRepo(ctx, PomDependency{GroupId: "fixture", ArtifactId: "library", Version: "1"}, func(r io.Reader) error { _, err := io.ReadAll(r); return err }, common.RepoConfig{Url: private.URL}) {
					t.Fatal("prime shared cache")
				}
				privateRequests.Store(0)
			}
			if source == "local Maven repository" {
				writePom(t, filepath.Join(cfg.Java.LocalRepository, "fixture", "library", "1", "library-1.pom"), privateLibraryPOM)
			}
			project := fmt.Sprintf(`<project><groupId>fixture</groupId><artifactId>app</artifactId><version>1</version><repositories><repository><url>%s</url></repository></repositories><dependencies><dependency><groupId>fixture</groupId><artifactId>library</artifactId><version>1</version></dependency></dependencies></project>`, private.URL)
			p := ReadPom(ctx, strings.NewReader(project))
			var root *model.DepGraph
			ParsePoms(ctx, []*Pom{p}, nil, func(_ *Pom, g *model.DepGraph) { root = g })
			var got []string
			root.ForEachNode(func(_ *model.DepGraph, n *model.DepGraph) bool { got = append(got, n.Name+":"+n.Version); return true })
			sort.Strings(got)
			want := []string{"app:1", "leaf:2", "library:1", "twig:3"}
			if !reflect.DeepEqual(got, want) || len(diagnostics.List()) != 0 {
				t.Fatalf("inventory=%v diagnostics=%v; want %v with complete private chain", got, diagnostics.List(), want)
			}
			wantRequests := int32(6)
			if source == "engine cache" || source == "local Maven repository" {
				wantRequests--
			}
			if privateRequests.Load() != wantRequests || wrongCredentials.Load() != 0 {
				t.Fatalf("private requests=%d want=%d credential failures=%d", privateRequests.Load(), wantRequests, wrongCredentials.Load())
			}
		})
	}
}

func TestRepositoryPathDoesNotPolluteCustomOrigin(t *testing.T) {
	shared := &Pom{Repositories: []Repository{{URL: "https://declared.invalid"}}}
	ctx := RegisterMavenOrigin(context.Background(), func(context.Context, string, string, string) *Pom { return shared })
	resolver := pomResolver{ctx: ctx}
	dep := PomDependency{GroupId: "fixture", ArtifactId: "library", Version: "1"}
	first := resolver.resolve(dep, []Repository{{URL: "https://first.invalid"}, {URL: "https://first.invalid"}})
	second := resolver.resolve(dep, []Repository{{URL: "https://second.invalid"}})
	if !reflect.DeepEqual(first.Repositories, []Repository{{URL: "https://first.invalid"}, {URL: "https://declared.invalid"}}) || !reflect.DeepEqual(second.Repositories, []Repository{{URL: "https://second.invalid"}, {URL: "https://declared.invalid"}}) || !reflect.DeepEqual(shared.Repositories, []Repository{{URL: "https://declared.invalid"}}) {
		t.Fatalf("repository paths leaked: first=%v second=%v origin=%v", first.Repositories, second.Repositories, shared.Repositories)
	}
}
