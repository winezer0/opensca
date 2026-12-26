package java

import (
	"context"
	"strings"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/scago/mavenrepo"
)

const (
	blockedMirrorDiagnostic                = "Maven mirror blocks repository: "
	mavenCentralID                         = "central"
	unsupportedKeyAuthenticationDiagnostic = "Maven server key authentication unsupported; repository disabled: "
	auditPublicRepositoryID                = "audit-public-fallback"
)

func effectiveMavenRepositories(ctx context.Context, dep PomDependency, path []common.RepoConfig) []common.RepoConfig {
	base := mavenRepositories(ctx)
	policies, _ := ctx.Value(mavenRepositoryPathKey{}).([]Repository)
	var allowedBase []common.RepoConfig
	for _, repository := range base {
		allowed := true
		for _, policy := range policies {
			if policy.ID != "" && policy.ID == repository.ID {
				allowed = policy.allows(dep.Version)
				break
			}
		}
		if allowed {
			allowedBase = append(allowedBase, repository)
		}
	}
	base = allowedBase
	state := settingsState(ctx)
	if state == nil {
		return appendAuditPublicRepositories(ctx, dep, append(append([]common.RepoConfig(nil), base...), path...))
	}
	selected := repositoryConfigs(dep.Version, state.repositories)
	selected = append(selected, path...)
	if state.explicitRepositories {
		selected = append(append([]common.RepoConfig(nil), base...), selected...)
	} else {
		reserved := map[string]bool{}
		for _, repository := range selected {
			reserved[repository.ID] = repository.ID != ""
		}
		for _, repository := range state.repositories {
			if repository.ID != "" {
				reserved[repository.ID] = true
			}
		}
		for _, repository := range policies {
			if repository.ID != "" {
				reserved[repository.ID] = true
			}
		}
		for _, repository := range base {
			if !reserved[repository.ID] {
				selected = append(selected, repository)
			}
		}
	}
	var routed []common.RepoConfig
	for _, repository := range selected {
		if mirror := selectedMirror(state.model.Mirrors, repository); mirror != nil {
			if mirror.Blocked {
				model.AddDiagnostic(ctx, blockedMirrorDiagnostic+mirror.ID)
				continue
			}
			repository = common.RepoConfig{ID: mirror.ID, Url: mirror.URL}
		}
		allowed := true
		for _, server := range state.model.Servers {
			if server.ID != repository.ID {
				continue
			}
			if server.PrivateKey != "" && server.Password == "" {
				model.AddDiagnostic(ctx, unsupportedKeyAuthenticationDiagnostic+server.ID)
				allowed = false
				break
			}
			if encryptedCredential(server.Username) || encryptedCredential(server.Password) {
				model.AddDiagnostic(ctx, encryptedServerDiagnostic+server.ID)
				allowed = false
			} else if repository.Username == "" && repository.Password == "" {
				repository.Username, repository.Password = server.Username, server.Password
			}
			break
		}
		if allowed {
			routed = append(routed, repository)
		}
	}
	return appendAuditPublicRepositories(ctx, dep, routed)
}

func appendAuditPublicRepositories(ctx context.Context, dep PomDependency, repositories []common.RepoConfig) []common.RepoConfig {
	if !ConfigFrom(ctx).AuditPublicFallback || isMutableSnapshot(dep.Version) || mavenOffline(ctx) {
		return repositories
	}
	// Explicit audit routing is independent of build mirrors and server credentials.
	// It never replaces a successful native route or invents private dependencies.
	for _, repository := range DefaultRepositories() {
		repository.ID = auditPublicRepositoryID
		repositories = append(repositories, repository)
	}
	return repositories
}

func encryptedCredential(value string) bool {
	value = strings.TrimSpace(value)
	return strings.HasPrefix(value, "{") && strings.HasSuffix(value, "}")
}

func selectedMirror(mirrors []settingsMirror, repository common.RepoConfig) *settingsMirror {
	shared := make([]mavenrepo.Mirror, len(mirrors))
	for i, mirror := range mirrors {
		shared[i] = mavenrepo.Mirror{ID: mirror.ID, URL: mirror.URL, MirrorOf: mirror.MirrorOf, Blocked: mirror.Blocked}
	}
	index := mavenrepo.SelectMirror(shared, mavenrepo.Repository{ID: repository.ID, URL: repository.Url})
	if index < 0 {
		return nil
	}
	return &mirrors[index]
}
