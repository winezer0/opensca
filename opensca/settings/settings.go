// Package settings owns task configuration and assembles isolated scan resources.
// It does not depend on CLI configuration or a hosting application.
package settings

import (
	"context"
	"maps"

	"github.com/winezer0/opensca/v3/internal/versionaudit"
	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/sca/cache"
	"github.com/winezer0/opensca/v3/opensca/sca/java"
	"github.com/winezer0/opensca/v3/opensca/sca/javascript"
	"github.com/winezer0/opensca/v3/opensca/sca/php"
)

// Config is the configuration shared by CLI and SDK dependency scans.
type Config struct {
	// Offline disables built-in networking, independently of external build tools.
	Offline      bool                    `json:"offline"`
	CacheDir     string                  `json:"cache_dir"`
	Java         java.Config             `json:"java"`
	Optional     common.ExecutionOptions `json:"optional"`
	Repo         common.Repositories     `json:"repo"`
	VersionAudit versionaudit.Settings   `json:"version_audit"`
}

type contextKey struct{}

// Assemble validates and snapshots config, returning a context owning its HTTP
// client. Close releases idle connections after all task workers have stopped.
// Callers must not mutate config concurrently with this call.
func Assemble(ctx context.Context, cfg Config) (context.Context, func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if cfg.Optional.Build == "" {
		cfg.Optional.Build = common.BuildAuto
	}
	if err := cfg.Optional.Build.Validate(); err != nil {
		return ctx, nil, err
	}
	explicitRepositories := len(cfg.Repo.Maven) > 0
	callerClient := common.Execution(ctx).HTTPClient
	ctx = java.WithConfig(ctx, cfg.Java)
	var err error
	ctx, err = java.PrepareSettings(ctx)
	if err != nil {
		return ctx, nil, err
	}
	cfg.Java = java.ConfigFrom(ctx)
	cfg.VersionAudit.Registries = maps.Clone(cfg.VersionAudit.Registries)
	if cfg.Optional.TLSVerify != nil {
		verify := *cfg.Optional.TLSVerify
		cfg.Optional.TLSVerify = &verify
	}
	cfg.Repo.Maven = common.TrimRepo(cfg.Repo.Maven...)
	if len(cfg.Repo.Maven) == 0 {
		cfg.Repo.Maven = java.DefaultRepositories()
	}
	cfg.Repo.Npm = common.TrimRepo(cfg.Repo.Npm...)
	if len(cfg.Repo.Npm) == 0 {
		cfg.Repo.Npm = javascript.DefaultRepositories()
	}
	cfg.Repo.Composer = common.TrimRepo(cfg.Repo.Composer...)
	if len(cfg.Repo.Composer) == 0 {
		cfg.Repo.Composer = php.DefaultRepositories()
	}
	if cfg.CacheDir == "" {
		cfg.CacheDir = cache.DefaultDirectory()
	}
	client, err := common.NewHTTPClient(cfg.Optional.Proxy, cfg.Optional.VerifyTLS(), cfg.Offline)
	if err != nil {
		return ctx, nil, err
	}
	closeClient := client.CloseIdleConnections
	if callerClient != nil && !cfg.Offline {
		client.CloseIdleConnections()
		client = callerClient
		closeClient = func() {}
	}
	ctx = common.WithRuntime(ctx, common.TaskRuntime{Offline: cfg.Offline, CacheDir: cfg.CacheDir, Optional: cfg.Optional, Repo: cfg.Repo, HTTPClient: client})
	ctx, closeMaven, err := java.ConfigureNetwork(ctx, client, callerClient != nil || cfg.Optional.Proxy != "", explicitRepositories)
	if err != nil {
		closeClient()
		return ctx, nil, err
	}
	return context.WithValue(ctx, contextKey{}, cfg), func() { closeMaven(); closeClient() }, nil
}

// From returns the effective task configuration. Returned slices and maps are
// read-only. An unassembled context uses zero configuration.
func From(ctx context.Context) Config {
	if ctx != nil {
		if value, ok := ctx.Value(contextKey{}).(Config); ok {
			return value
		}
	}
	return Config{}
}
