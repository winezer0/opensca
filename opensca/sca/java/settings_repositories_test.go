package java

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/model"
)

func settingsNetworkContext(t *testing.T, ctx context.Context, repositories []common.RepoConfig) context.Context {
	t.Helper()
	client, err := common.NewHTTPClient("", true, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.CloseIdleConnections)
	ctx = common.WithRuntime(ctx, common.TaskRuntime{HTTPClient: client, Repo: common.Repositories{Maven: repositories}, CacheDir: t.TempDir()})
	ctx, cleanup, err := ConfigureNetwork(ctx, client, false, len(repositories) > 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	return ctx
}

func TestSettingsMirrorRoutesCredentialsAndNeverBypasses(t *testing.T) {
	var originalRequests, mirrorRequests atomic.Int32
	original := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { originalRequests.Add(1); w.WriteHeader(500) }))
	defer original.Close()
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mirrorRequests.Add(1)
		user, password, ok := r.BasicAuth()
		if !ok || user != "mirror-user" || password != "mirror-secret" {
			t.Error("wrong mirror credentials")
			w.WriteHeader(401)
			return
		}
		w.WriteHeader(404)
	}))
	defer mirror.Close()
	settings := fmt.Sprintf(`<settings><mirrors><mirror><id>mirror</id><mirrorOf>*</mirrorOf><url>%s</url></mirror></mirrors><servers><server><id>mirror</id><username>mirror-user</username><password>mirror-secret</password></server></servers></settings>`, mirror.URL)
	ctx := settingsNetworkContext(t, preparedSettings(t, settings, `<settings/>`, Config{}), []common.RepoConfig{{ID: "central", Url: original.URL, Username: "original", Password: "original-secret"}})
	if DownloadPomFromRepo(ctx, PomDependency{GroupId: "g", ArtifactId: "a", Version: "1"}, func(io.Reader) error { return nil }) {
		t.Fatal("failed mirror reported success")
	}
	if originalRequests.Load() != 0 || mirrorRequests.Load() != 1 {
		t.Fatalf("original=%d mirror=%d", originalRequests.Load(), mirrorRequests.Load())
	}
}

func TestMirrorMatchingExactExclusionAndExternal(t *testing.T) {
	mirrors := []settingsMirror{{ID: "wildcard", MirrorOf: "*"}, {ID: "exact", MirrorOf: "central"}}
	if got := selectedMirror(mirrors, common.RepoConfig{ID: "central", Url: "https://repo.invalid"}); got == nil || got.ID != "exact" {
		t.Fatal("exact mirror did not win")
	}
	for _, test := range []struct {
		pattern, id, address string
		want                 bool
	}{
		{"*,!private", "private", "https://repo.invalid", false},
		{"external:*", "local", "http://127.0.0.1", false},
		{"external:http:*", "public", "https://repo.invalid", false},
		{"external:http:*", "public", "http://repo.invalid", true},
	} {
		mirrors := []settingsMirror{{ID: "matched", MirrorOf: test.pattern}}
		if got := selectedMirror(mirrors, common.RepoConfig{ID: test.id, Url: test.address}) != nil; got != test.want {
			t.Fatalf("mirror %s %s=%t", test.pattern, test.address, got)
		}
	}
}

func TestEncryptedServerDoesNotSendCiphertext(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1) }))
	defer server.Close()
	ctx := preparedSettings(t, `<settings><servers><server><id>private</id><password>{encrypted-value}</password></server></servers></settings>`, `<settings/>`, Config{})
	ctx = settingsNetworkContext(t, ctx, []common.RepoConfig{{ID: "private", Url: server.URL}})
	ctx, diagnostics := model.WithDiagnostics(ctx)
	if DownloadPomFromRepo(ctx, PomDependency{GroupId: "g", ArtifactId: "a", Version: "1"}, func(io.Reader) error { return nil }) || requests.Load() != 0 {
		t.Fatal("encrypted credential repository contacted")
	}
	if issues := strings.Join(diagnostics.List(), ";"); !strings.Contains(issues, encryptedServerDiagnostic) || strings.Contains(issues, "encrypted-value") {
		t.Fatalf("unsafe or absent diagnostic: %s", issues)
	}
}

func TestMavenCredentialsCannotRedirectAcrossOrigins(t *testing.T) {
	var requests atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1) }))
	defer target.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, http.StatusFound) }))
	defer source.Close()
	ctx := settingsNetworkContext(t, preparedSettings(t, `<settings/>`, `<settings/>`, Config{}), []common.RepoConfig{{Url: source.URL, Username: "u", Password: "secret"}})
	if DownloadPomFromRepo(ctx, PomDependency{GroupId: "g", ArtifactId: "a", Version: "1"}, func(io.Reader) error { return nil }) || requests.Load() != 0 {
		t.Fatal("authenticated cross-origin redirect followed")
	}
}

func TestSettingsCacheContextSeparatesCredentials(t *testing.T) {
	first := preparedSettings(t, `<settings><servers><server><id>private</id><password>one</password></server></servers></settings>`, `<settings/>`, Config{})
	second := preparedSettings(t, `<settings><servers><server><id>private</id><password>two</password></server></servers></settings>`, `<settings/>`, Config{})
	dep := PomDependency{GroupId: "g", ArtifactId: "a", Version: "1"}
	if mavenResolutionKey(first, dep, nil) == mavenResolutionKey(second, dep, nil) {
		t.Fatal("credential contexts share cache")
	}
}

func TestDisabledRepositoryPolicyDoesNotRestoreDefault(t *testing.T) {
	ctx := preparedSettings(t, `<settings><activeProfiles><activeProfile>selected</activeProfile></activeProfiles><profiles><profile><id>selected</id><repositories><repository><id>central</id><url>https://disabled.invalid</url><releases><enabled>false</enabled></releases></repository></repositories></profile></profiles></settings>`, `<settings/>`, Config{})
	got := effectiveMavenRepositories(ctx, PomDependency{Version: "1"}, nil)
	if len(got) != 0 {
		t.Fatalf("disabled releases restored default repositories: %+v", got)
	}
}
