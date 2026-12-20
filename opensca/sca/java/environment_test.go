package java

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestSettingsAndProjectShareOneJavaProbe(t *testing.T) {
	base := t.TempDir()
	user, global := filepath.Join(base, "settings.xml"), filepath.Join(base, "global.xml")
	writePom(t, user, `<settings><profiles><profile><id>jdk</id><activation><jdk>21</jdk></activation><properties><jdk.selected>yes</jdk.selected></properties></profile></profiles></settings>`)
	writePom(t, global, `<settings/>`)
	ctx := WithConfig(context.Background(), Config{Settings: user, GlobalSettings: global})
	environment := ctx.Value(javaEnvironmentKey{}).(*javaEnvironment)
	var calls atomic.Int32
	environment.probe = func(context.Context) string { calls.Add(1); return "21.0.1" }
	ctx, err := PrepareSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	pom := ReadPom(ctx, strings.NewReader(`<project><artifactId>app</artifactId><profiles><profile><id>project-jdk</id><activation><jdk>21</jdk></activation><modules><module>child</module></modules></profile></profiles></project>`))
	if ctx.Value(javaEnvironmentKey{}) != environment || calls.Load() != 1 || len(pom.Modules) != 1 || ConfigFrom(ctx).Properties["jdk.selected"] != "yes" {
		t.Fatalf("JDK context reset: probes=%d modules=%v", calls.Load(), pom.Modules)
	}
}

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
