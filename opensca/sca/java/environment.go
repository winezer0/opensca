package java

import (
	"context"
	"os"
	"os/exec"
	"regexp"
	"sync"
	"time"
)

type javaEnvironmentKey struct{}

// javaEnvironment belongs to one WithConfig snapshot, never to the process.
type javaEnvironment struct {
	once    sync.Once
	version string
	probe   func(context.Context) string
}

const javaProbeTimeout = 2 * time.Second

var javaVersionPattern = regexp.MustCompile(`version "([^"]+)"`)

func configuredJavaVersion(ctx context.Context) string {
	if version := ConfigFrom(ctx).JDK; version != "" {
		return version
	}
	if ctx != nil {
		if environment, ok := ctx.Value(javaEnvironmentKey{}).(*javaEnvironment); ok {
			environment.once.Do(func() { environment.version = environment.probe(ctx) })
			return environment.version
		}
	}
	return probeJavaVersion(ctx)
}

func probeJavaVersion(ctx context.Context) string {
	if version := os.Getenv("JAVA_VERSION"); version != "" {
		return version
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, javaProbeTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "java", "-version").CombinedOutput()
	if err != nil {
		return ""
	}
	match := javaVersionPattern.FindSubmatch(out)
	if len(match) == 2 {
		return string(match[1])
	}
	return ""
}
