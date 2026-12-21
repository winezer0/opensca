package java

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"syscall"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/common"
)

func TestAuditPublicFallbackUsesIndependentCredentialRoute(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(map[bool]string{false: "disabled", true: "enabled"}[enabled], func(t *testing.T) {
			var dead, public int
			ctx := preparedSettings(t, `<settings><mirrors><mirror><id>private</id><mirrorOf>*</mirrorOf><url>http://private.invalid:8881/repo</url></mirror></mirrors><servers><server><id>private</id><username>private-user</username><password>private-secret</password></server></servers></settings>`, `<settings/>`, Config{AuditPublicFallback: enabled})
			client := &http.Client{Transport: auditTestTransport(func(r *http.Request) (*http.Response, error) {
				if r.URL.Host == "private.invalid:8881" {
					dead++
					if user, password, _ := r.BasicAuth(); user != "private-user" || password != "private-secret" {
						t.Error("native credentials lost")
					}
					return nil, &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}
				}
				public++
				if r.Header.Get("Authorization") != "" {
					t.Error("private credentials sent to public fallback")
				}
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`<project/>`))}, nil
			})}
			ctx = common.WithRuntime(ctx, common.TaskRuntime{HTTPClient: client})
			ctx, cleanup, err := ConfigureNetwork(ctx, client, true, false)
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup()
			for _, artifact := range []string{"library", "another"} {
				ok := DownloadPomFromRepo(ctx, PomDependency{GroupId: "fixture", ArtifactId: artifact, Version: "1"}, func(r io.Reader) error { _, err := io.ReadAll(r); return err })
				if ok != enabled {
					t.Fatalf("fallback enabled=%t resolved=%t", enabled, ok)
				}
			}
			if dead != 1 || enabled != (public > 0) {
				t.Fatalf("dead=%d public=%d", dead, public)
			}
		})
	}
}

func TestAuditPublicFallbackIsReleaseOnlyAndOfflineAware(t *testing.T) {
	ctx := WithConfig(context.Background(), Config{AuditPublicFallback: true})
	if repos := appendAuditPublicRepositories(ctx, PomDependency{Version: "1-SNAPSHOT"}, nil); len(repos) != 0 {
		t.Fatal("snapshot gained public release route")
	}
	ctx = common.WithRuntime(ctx, common.TaskRuntime{Offline: true})
	if repos := appendAuditPublicRepositories(ctx, PomDependency{Version: "1"}, nil); len(repos) != 0 {
		t.Fatal("offline scan gained public route")
	}
}

func TestAuditCatalogFallsBackOnlyWhenNativeCatalogUnavailable(t *testing.T) {
	for _, native := range []string{"unavailable", "empty", "published"} {
		t.Run(native, func(t *testing.T) {
			public := 0
			ctx := preparedSettings(t, `<settings><mirrors><mirror><id>native</id><mirrorOf>*</mirrorOf><url>http://native.test</url></mirror></mirrors></settings>`, `<settings/>`, Config{AuditPublicFallback: true})
			client := &http.Client{Transport: auditTestTransport(func(r *http.Request) (*http.Response, error) {
				versions := `<version>2</version><version>3-SNAPSHOT</version>`
				if r.URL.Host == "native.test" {
					if native == "unavailable" {
						return nil, &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}
					}
					versions = ""
					if native == "published" {
						versions = `<version>1</version>`
					}
				} else {
					public++
				}
				body := `<metadata><versioning><versions>` + versions + `</versions></versioning></metadata>`
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			ctx = common.WithRuntime(ctx, common.TaskRuntime{HTTPClient: client})
			ctx, cleanup, err := ConfigureNetwork(ctx, client, true, false)
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup()
			result := mavenCatalogResult{}
			catalog := &mavenVersionCatalog{}
			catalog.readRepositories(ctx, mavenRequirement{dependency: PomDependency{GroupId: "fixture", ArtifactId: "library"}}, &result)
			want := map[string]string{"unavailable": "2", "empty": "", "published": "1"}[native]
			if !result.available || strings.Join(result.versions, ",") != want || (public > 0) != (native == "unavailable") {
				t.Fatalf("catalog=%+v public=%d", result, public)
			}
		})
	}
}
