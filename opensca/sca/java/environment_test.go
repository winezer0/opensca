package java

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
)

func TestJavaProbeRunsOncePerTaskIncludingFailures(t *testing.T) {
	for _, version := range []string{"21.0.1", ""} {
		ctx := WithConfig(context.Background(), Config{})
		state := ctx.Value(javaEnvironmentKey{}).(*javaEnvironment)
		var calls atomic.Int32
		state.probe = func(context.Context) string { calls.Add(1); return version }
		var workers sync.WaitGroup
		for range 20 {
			workers.Add(1)
			go func() {
				defer workers.Done()
				if got := configuredJavaVersion(ctx); got != version {
					t.Errorf("version=%q want=%q", got, version)
				}
			}()
		}
		workers.Wait()
		if calls.Load() != 1 {
			t.Fatalf("probe calls=%d", calls.Load())
		}
		next := WithConfig(ctx, Config{JDK: "17"})
		if configuredJavaVersion(next) != "17" || next.Value(javaEnvironmentKey{}) == state {
			t.Fatal("task environment leaked")
		}
	}
}
