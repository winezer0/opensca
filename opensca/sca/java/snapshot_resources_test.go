package java

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/common"
)

type snapshotTransport func(*http.Request) (*http.Response, error)

func (f snapshotTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type snapshotBody struct {
	io.Reader
	closed *bool
}

func (b snapshotBody) Close() error { *b.closed = true; return nil }

func TestSnapshotRequestsReleasePreviousResponse(t *testing.T) {
	closed, calls := true, 0
	client := &http.Client{Transport: snapshotTransport(func(r *http.Request) (*http.Response, error) {
		if !closed {
			t.Error("next request started while previous response was open")
		}
		closed = false
		calls++
		status, body := http.StatusOK, snapshotFixturePOM
		if strings.HasSuffix(r.URL.Path, "-SNAPSHOT.pom") {
			status, body = http.StatusNotFound, ""
		}
		if strings.HasSuffix(r.URL.Path, "maven-metadata.xml") {
			body = snapshotFixtureMetadata
		}
		return &http.Response{StatusCode: status, Header: make(http.Header), Body: snapshotBody{strings.NewReader(body), &closed}, Request: r}, nil
	})}
	cfg := javaConfig(t)
	cfg.Offline = false
	cfg.Repo.Maven = []common.RepoConfig{{Url: "https://fixture.invalid"}}
	ctx := javaContext(t, cfg)
	resources := common.Execution(ctx)
	resources.HTTPClient = client
	ctx = common.WithRuntime(ctx, resources)
	ok := DownloadPomFromRepo(ctx, PomDependency{GroupId: "fixture", ArtifactId: "library", Version: "1.0-SNAPSHOT"}, func(r io.Reader) error {
		_, err := io.ReadAll(r)
		return err
	})
	if !ok || calls != 3 || !closed {
		t.Fatalf("accepted=%v requests=%d response closed=%v", ok, calls, closed)
	}
}
