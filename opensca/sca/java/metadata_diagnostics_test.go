package java

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/winezer0/opensca/v3/opensca/common"
	nativeinventory "github.com/winezer0/opensca/v3/opensca/inventory"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/scago/inventory"
)

func TestMetadataFailureHasOneAuthoritativeDiagnostic(t *testing.T) {
	for _, test := range []struct {
		name    string
		status  int
		code    string
		recover bool
	}{
		{"not found", 404, inventory.MetadataNotFound, false},
		{"authentication", 401, inventory.MetadataAuthentication, false},
		{"permission", 403, inventory.MetadataAuthorization, false},
		{"server unavailable", 503, inventory.MetadataUnavailable, false},
		{"fallback recovers", 404, "", true},
		{"custom source unknown failure", 0, inventory.MetadataUnavailable, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := javaConfig(t)
			cfg.Offline = false
			cfg.Java.LocalRepository = t.TempDir()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(test.status) }))
			defer server.Close()
			cfg.Repo.Maven = []common.RepoConfig{{Url: server.URL}}
			if test.recover {
				backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					fmt.Fprint(w, `<project><groupId>fixture</groupId><artifactId>library</artifactId><version>1</version></project>`)
				}))
				defer backup.Close()
				cfg.Repo.Maven = append(cfg.Repo.Maven, common.RepoConfig{Url: backup.URL})
			}
			ctx, diagnostics := model.WithDiagnostics(javaContext(t, cfg))
			if test.status == 0 {
				ctx = RegisterMavenOrigin(ctx, func(context.Context, string, string, string) *Pom { return nil })
			}
			resolved := (pomResolver{ctx: ctx}).resolve(PomDependency{GroupId: "fixture", ArtifactId: "library", Version: "1"})
			if (resolved != nil) != test.recover {
				t.Fatalf("resolved=%v", resolved)
			}
			document, err := nativeinventory.FromAnalysis(nativeinventory.Analysis{Diagnostics: diagnostics.List(), StructuredDiagnostics: diagnostics.Structured()}, inventory.Limits{})
			if err != nil {
				t.Fatal(err)
			}
			if test.recover {
				if len(document.Diagnostics) != 0 {
					t.Fatalf("recovered failure retained: %+v", document.Diagnostics)
				}
				return
			}
			if len(document.Diagnostics) != 1 {
				t.Fatalf("duplicate or lost diagnostic: %+v", document.Diagnostics)
			}
			d := document.Diagnostics[0]
			if d.Code != test.code || d.POM != "fixture:library:1" || !d.Incomplete() || d.Message != "missing Maven metadata: fixture:library:1" {
				t.Fatalf("diagnostic=%+v", d)
			}
		})
	}
}

func TestMetadataCancellationRetainsOneTypedCoverageGap(t *testing.T) {
	for _, timeout := range []bool{false, true} {
		t.Run(fmt.Sprint("timeout=", timeout), func(t *testing.T) {
			ctx, diagnostics := model.WithDiagnostics(javaContext(t, javaConfig(t)))
			code := inventory.MetadataFailureCode(context.Canceled)
			if timeout {
				var cancel context.CancelFunc
				ctx, cancel = context.WithDeadline(ctx, time.Now().Add(-time.Second))
				defer cancel()
				code = inventory.MetadataFailureCode(context.DeadlineExceeded)
			} else {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			p := mavenOrigin(ctx, "fixture", "library", "1")
			if p != nil {
				t.Fatal("canceled source returned a model")
			}
			document, err := nativeinventory.FromAnalysis(nativeinventory.Analysis{Diagnostics: diagnostics.List(), StructuredDiagnostics: diagnostics.Structured()}, inventory.Limits{})
			if err != nil {
				t.Fatal(err)
			}
			if len(document.Diagnostics) != 1 || document.Diagnostics[0].Code != code || !document.Diagnostics[0].Incomplete() {
				t.Fatalf("cancellation diagnostics=%+v", document.Diagnostics)
			}
		})
	}
}
