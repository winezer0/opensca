package java

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/common"
)

func TestMavenResolverSharesAcceptedModelsWithinReactor(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = io.WriteString(w, snapshotFixturePOM)
	}))
	defer server.Close()
	cfg := javaConfig(t)
	cfg.Offline = false
	cfg.Java.LocalRepository = t.TempDir()
	cfg.Repo.Maven = []common.RepoConfig{{Url: server.URL}}
	ctx := javaContext(t, cfg)
	resolver := pomResolver{ctx: ctx, models: &mavenModelRequests{}}
	dep := PomDependency{GroupId: "fixture", ArtifactId: "library", Version: "1.0-SNAPSHOT"}
	const consumers = 8
	results := make(chan *Pom, consumers)
	var wait sync.WaitGroup
	for i := 0; i < consumers; i++ {
		wait.Add(1)
		go func() { defer wait.Done(); results <- resolver.resolve(dep) }()
	}
	wait.Wait()
	close(results)
	seen := map[*Pom]bool{}
	for result := range results {
		if result == nil || seen[result] {
			t.Fatal("consumer did not receive its own model")
		}
		seen[result] = true
		result.ArtifactId = "mutated"
	}
	if calls.Load() != 1 || resolver.resolve(dep).ArtifactId != "library" {
		t.Fatalf("accepted model fetched %d times or shared mutable state", calls.Load())
	}
	// A new reactor owns parsed models but may reuse a still-fresh raw snapshot.
	other := pomResolver{ctx: ctx, models: &mavenModelRequests{}}
	if other.resolve(dep) == nil || calls.Load() != 1 {
		t.Fatalf("new reactor did not reuse fresh shared metadata: requests=%d", calls.Load())
	}
}

func TestMavenModelRequestsDoNotRetainFailuresOrCrossKeys(t *testing.T) {
	requests := &mavenModelRequests{}
	calls := 0
	fetch := func() *Pom { calls++; return nil }
	if requests.load(context.Background(), "a", fetch) != nil || requests.load(context.Background(), "a", fetch) != nil || calls != 2 {
		t.Fatal("failure prevented later recovery")
	}
	accepted := func() *Pom { calls++; return &Pom{PomDependency: PomDependency{ArtifactId: "accepted"}} }
	for _, key := range []string{"a", "a", "b"} {
		if requests.load(context.Background(), key, accepted) == nil {
			t.Fatal("accepted model missing")
		}
	}
	if calls != 4 {
		t.Fatalf("repository identities were not isolated: calls=%d", calls)
	}
}

func TestMavenResolverRequestPathsRemainIsolated(t *testing.T) {
	calls := 0
	ctx := RegisterMavenOrigin(context.Background(), func(ctx context.Context, group, artifact, version string) *Pom {
		calls++
		path, _ := ctx.Value(mavenRepositoryPathKey{}).([]Repository)
		return &Pom{PomDependency: PomDependency{GroupId: group, ArtifactId: artifact, Version: version}, ID: path[0].ID}
	})
	resolver := pomResolver{ctx: ctx, models: &mavenModelRequests{}}
	dep := PomDependency{GroupId: "fixture", ArtifactId: "library", Version: "1"}
	for _, id := range []string{"first", "second", "first"} {
		got := resolver.resolve(dep, []Repository{{ID: id, URL: "https://repository.example/" + id}})
		if got == nil || got.ID != id {
			t.Fatalf("repository path %q received model %+v", id, got)
		}
	}
	if calls != 2 {
		t.Fatalf("request path reuse made %d origin calls", calls)
	}
}

func TestMavenModelRequestWaiterCancellation(t *testing.T) {
	requests := &mavenModelRequests{}
	started, release, completed := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(completed)
		requests.load(context.Background(), "fixture", func() *Pom {
			close(started)
			<-release
			return &Pom{}
		})
	}()
	<-started
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if requests.load(ctx, "fixture", func() *Pom { t.Error("canceled waiter fetched a model"); return nil }) != nil {
		t.Error("canceled waiter received a model")
	}
	close(release)
	<-completed
	if requests.load(context.Background(), "fixture", func() *Pom { t.Error("accepted model not reused"); return nil }) == nil {
		t.Error("waiter cancellation affected owner")
	}
}
