package java

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/scago/mavenrepo"
)

func TestMavenRangeCatalogUsesMirrorBackupAndCredentials(t *testing.T) {
	var originalCalls, mirrorCalls, backupCalls atomic.Int32
	original := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		originalCalls.Add(1)
		t.Error("original mirror target was bypassed")
	}))
	defer original.Close()
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mirrorCalls.Add(1)
		u, p, _ := r.BasicAuth()
		if u != "mirror" || p != "m" {
			t.Error("wrong mirror authentication")
		}
		w.WriteHeader(503)
	}))
	defer mirror.Close()
	backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		backupCalls.Add(1)
		u, p, _ := r.BasicAuth()
		if u != "backup" || p != "b" {
			t.Error("wrong backup authentication")
		}
		if r.URL.Path != "/g/target/maven-metadata.xml" {
			t.Errorf("metadata route=%s", r.URL.Path)
		}
		fmt.Fprint(w, `<metadata><groupId>g</groupId><artifactId>target</artifactId><versioning><versions><version>1</version><version>2</version></versions></versioning></metadata>`)
	}))
	defer backup.Close()
	settings := fmt.Sprintf(`<settings><mirrors><mirror><id>mirror</id><mirrorOf>central</mirrorOf><url>%s</url></mirror></mirrors><servers><server><id>mirror</id><username>mirror</username><password>m</password></server><server><id>backup</id><username>backup</username><password>b</password></server></servers></settings>`, mirror.URL)
	ctx := settingsNetworkContext(t, preparedSettings(t, settings, `<settings/>`, Config{LocalRepository: t.TempDir()}), []common.RepoConfig{{ID: "central", Url: original.URL}, {ID: "backup", Url: backup.URL}})
	catalog := mavenVersionCatalog{ctx: ctx, entries: map[string]mavenCatalogResult{}}
	request := mavenRequirement{dependency: PomDependency{GroupId: "g", ArtifactId: "target"}}
	for range 2 {
		versions, ok := catalog.versions(request)
		if !ok || !reflect.DeepEqual(versions, []string{"1", "2"}) {
			t.Fatalf("catalog=%v available=%t", versions, ok)
		}
	}
	if originalCalls.Load() != 0 || mirrorCalls.Load() != 2 || backupCalls.Load() != 1 {
		t.Fatalf("requests=%d/%d/%d", originalCalls.Load(), mirrorCalls.Load(), backupCalls.Load())
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	catalog = mavenVersionCatalog{ctx: canceled, entries: map[string]mavenCatalogResult{}}
	if _, ok := catalog.versions(request); ok {
		t.Fatal("canceled catalog succeeded")
	}
	if mirrorCalls.Load() != 2 || backupCalls.Load() != 1 {
		t.Fatal("cancellation did not stop repository attempts")
	}
}

func TestMavenCatalogRejectsInvalidOrForeignMetadata(t *testing.T) {
	dep := PomDependency{GroupId: "g", ArtifactId: "target"}
	for _, body := range []string{`<project/>`, `<metadata>`, `<metadata><groupId>other</groupId></metadata>`, `<metadata><artifactId>other</artifactId></metadata>`, strings.Repeat(" ", mavenrepo.MaxMetadataBytes+1)} {
		if _, err := readMavenCatalog(strings.NewReader(body), dep); err == nil {
			t.Fatal("invalid metadata accepted")
		}
	}
	versions, err := readMavenCatalog(strings.NewReader(`<metadata><versioning><versions><version>2</version><version>../evil</version><version>[3]</version></versions></versioning></metadata>`), dep)
	if err != nil || !reflect.DeepEqual(versions, []string{"2"}) {
		t.Fatalf("versions=%v error=%v", versions, err)
	}
}
