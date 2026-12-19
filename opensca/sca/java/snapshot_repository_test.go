package java

import (
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/common"
)

const snapshotFixturePOM = `<project><groupId>fixture</groupId><artifactId>library</artifactId><version>1.0-SNAPSHOT</version></project>`
const snapshotFixtureMetadata = `<metadata><groupId>fixture</groupId><artifactId>library</artifactId><version>1.0-SNAPSHOT</version><versioning><lastUpdated>20261219120000</lastUpdated><snapshotVersions><snapshotVersion><extension>jar</extension><value>1.0-20261219.120000-3</value><updated>20261219120000</updated></snapshotVersion><snapshotVersion><extension>pom</extension><classifier>sources</classifier><value>1.0-20261219.120000-3</value><updated>20261219120000</updated></snapshotVersion><snapshotVersion><extension>pom</extension><value>1.0-20261219.110000-2</value><updated>20261219110000</updated></snapshotVersion></snapshotVersions></versioning></metadata>`

func TestSnapshotRepositoryResolution(t *testing.T) {
	const plain = "/fixture/library/1.0-SNAPSHOT/library-1.0-SNAPSHOT.pom"
	const metadata = "/fixture/library/1.0-SNAPSHOT/maven-metadata.xml"
	const unique = "/fixture/library/1.0-SNAPSHOT/library-1.0-20261219.110000-2.pom"
	for _, test := range []struct {
		name         string
		version      string
		routes       map[string]string
		wantRequests []string
	}{
		{name: "plain snapshot stops after success", version: "1.0-SNAPSHOT", routes: map[string]string{plain: snapshotFixturePOM}, wantRequests: []string{plain}},
		{name: "POM selection is independent of global update and jar classifier", version: "1.0-SNAPSHOT", routes: map[string]string{metadata: snapshotFixtureMetadata, unique: snapshotFixturePOM}, wantRequests: []string{plain, metadata, unique}},
		{name: "legacy timestamp and build number", version: "1.0-SNAPSHOT", routes: map[string]string{metadata: `<metadata><versioning><snapshot><timestamp>20261219.110000</timestamp><buildNumber>2</buildNumber></snapshot></versioning></metadata>`, unique: snapshotFixturePOM}, wantRequests: []string{plain, metadata, unique}},
		{name: "pinned timestamp uses base directory", version: "1.0-20261219.110000-2", routes: map[string]string{unique: snapshotFixturePOM}, wantRequests: []string{unique}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var mu sync.Mutex
			var requests []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				requests = append(requests, r.URL.Path)
				mu.Unlock()
				if body, ok := test.routes[r.URL.Path]; ok {
					_, _ = io.WriteString(w, body)
					return
				}
				http.NotFound(w, r)
			}))
			defer server.Close()
			cfg := javaConfig(t)
			cfg.Offline = false
			cfg.Repo.Maven = []common.RepoConfig{{Url: server.URL}}
			var accepted string
			ok := DownloadPomFromRepo(javaContext(t, cfg), PomDependency{GroupId: "fixture", ArtifactId: "library", Version: test.version}, func(r io.Reader) error {
				data, err := io.ReadAll(r)
				accepted = string(data)
				return err
			})
			mu.Lock()
			got := append([]string(nil), requests...)
			mu.Unlock()
			if !ok || accepted != snapshotFixturePOM || !reflect.DeepEqual(got, test.wantRequests) {
				t.Fatalf("body=%q requests=%v; want POM and %v", accepted, got, test.wantRequests)
			}
		})
	}
}

func TestSnapshotRepositoryKeepsMetadataAndPOMTogether(t *testing.T) {
	var firstCalls, secondCalls []string
	var mu sync.Mutex
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		firstCalls = append(firstCalls, r.URL.Path)
		mu.Unlock()
		if r.URL.Path == "/fixture/library/1.0-SNAPSHOT/maven-metadata.xml" {
			_, _ = io.WriteString(w, snapshotFixtureMetadata)
			return
		}
		http.NotFound(w, r)
	}))
	defer first.Close()
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		secondCalls = append(secondCalls, r.URL.Path)
		mu.Unlock()
		switch r.URL.Path {
		case "/fixture/library/1.0-SNAPSHOT/maven-metadata.xml":
			_, _ = io.WriteString(w, snapshotFixtureMetadata)
		case "/fixture/library/1.0-SNAPSHOT/library-1.0-20261219.110000-2.pom":
			_, _ = io.WriteString(w, snapshotFixturePOM)
		default:
			http.NotFound(w, r)
		}
	}))
	defer second.Close()
	cfg := javaConfig(t)
	cfg.Offline = false
	cfg.Repo.Maven = []common.RepoConfig{{Url: first.URL}, {Url: second.URL}}
	var accepted string
	ok := DownloadPomFromRepo(javaContext(t, cfg), PomDependency{GroupId: "fixture", ArtifactId: "library", Version: "1.0-SNAPSHOT"}, func(r io.Reader) error {
		data, err := io.ReadAll(r)
		accepted = string(data)
		return err
	})
	mu.Lock()
	defer mu.Unlock()
	if !ok || accepted != snapshotFixturePOM || len(firstCalls) != 3 || !reflect.DeepEqual(firstCalls, secondCalls) {
		t.Fatalf("cross-repository snapshot failed: accepted=%q first=%v second=%v", accepted, firstCalls, secondCalls)
	}
}
