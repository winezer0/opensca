package java

import (
	"context"
	"net"
	"net/url"
	"strings"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/model"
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
	// Maven exact IDs take precedence over wildcard declarations.
	for i := range mirrors {
		if mirrors[i].MirrorOf == repository.ID && repository.ID != "" {
			return &mirrors[i]
		}
	}
	for i := range mirrors {
		if mirrorMatches(mirrors[i].MirrorOf, repository) {
			return &mirrors[i]
		}
	}
	return nil
}

func mirrorMatches(pattern string, repository common.RepoConfig) bool {
	matched := false
	u, _ := url.Parse(repository.Url)
	external := u != nil && u.Scheme != "file" && !localRepositoryHost(u.Hostname())
	for _, token := range strings.Split(pattern, ",") {
		token = strings.TrimSpace(token)
		if token == "!"+repository.ID && repository.ID != "" {
			return false
		}
		if token == repository.ID && repository.ID != "" {
			matched = true
		}
		if token == "*" || token == "external:*" && external || token == "external:http:*" && external && u.Scheme == "http" {
			matched = true
		}
	}
	return matched
}

func localRepositoryHost(host string) bool {
	if strings.EqualFold(host, "localhost") || host == "" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
