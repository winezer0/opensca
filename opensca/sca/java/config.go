package java

import (
	"context"
	"maps"
	"slices"
)

// Config configures local and external Maven resolution.
type Config struct {
	// AuditPublicFallback allows independent public release metadata after native routes fail.
	AuditPublicFallback bool              `json:"audit_public_fallback"`
	MavenCommand        string            `json:"maven_command"`
	LocalRepository     string            `json:"local_repository"`
	Settings            string            `json:"settings"`
	GlobalSettings      string            `json:"global_settings"`
	Profiles            []string          `json:"profiles"`
	Properties          map[string]string `json:"properties"`
	JDK                 string            `json:"jdk"`
}

type configKey struct{}

// WithConfig snapshots Maven configuration into a task context.
func WithConfig(ctx context.Context, cfg Config) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx = context.WithValue(ctx, javaEnvironmentKey{}, &javaEnvironment{probe: probeJavaVersion})
	return withMavenConfig(ctx, cfg)
}

// withMavenConfig updates settings-derived configuration in the same task,
// retaining its environment snapshot. WithConfig starts a new task instead.
func withMavenConfig(ctx context.Context, cfg Config) context.Context {
	cfg.Profiles = slices.Clone(cfg.Profiles)
	cfg.Properties = maps.Clone(cfg.Properties)
	return context.WithValue(ctx, configKey{}, cfg)
}

// ConfigFrom returns the read-only Maven configuration of the current task.
func ConfigFrom(ctx context.Context) Config {
	if ctx != nil {
		if cfg, ok := ctx.Value(configKey{}).(Config); ok {
			return cfg
		}
	}
	return Config{}
}
