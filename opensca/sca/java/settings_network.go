package java

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/sca/cache"
	"github.com/winezer0/tanspec/dependencycache"
)

const (
	invalidSettingsProxyError    = "invalid active Maven settings proxy"
	encryptedProxyError          = "encrypted Maven proxy credentials are unsupported"
	repositoryRedirectLimitError = "Maven repository redirect limit exceeded"
	defaultMavenProxyPort        = 8080
)

// ConfigureNetwork binds Maven-only settings routing to an assembled task.
// Explicit caller clients/proxies take precedence. The returned cleanup owns
// only a cloned transport, never the caller's client or transport.
func ConfigureNetwork(ctx context.Context, client *http.Client, explicitClient, explicitRepositories bool) (context.Context, func(), error) {
	cleanup := func() {}
	state := settingsState(ctx)
	if state == nil {
		return ctx, cleanup, nil
	}
	state.explicitRepositories = explicitRepositories
	owned := *client
	if !explicitClient && !common.Execution(ctx).Offline {
		for _, proxy := range state.model.Proxies {
			if proxy.Active != nil && !*proxy.Active {
				continue
			}
			routing, err := settingsProxyRouting(proxy)
			if err != nil {
				return ctx, nil, err
			}
			transport, ok := owned.Transport.(*http.Transport)
			if !ok {
				break
			}
			cloned := transport.Clone()
			cloned.Proxy = routing
			owned.Transport = cloned
			cleanup = cloned.CloseIdleConnections
			break
		}
	}
	state.client = &owned
	return ctx, cleanup, nil
}

func settingsProxyRouting(proxy settingsProxy) (func(*http.Request) (*url.URL, error), error) {
	if encryptedCredential(proxy.Username) || encryptedCredential(proxy.Password) {
		return nil, fmt.Errorf(encryptedProxyError)
	}
	protocol := strings.ToLower(strings.TrimSpace(proxy.Protocol))
	if protocol == "" {
		protocol = "http"
	}
	if protocol != "http" && protocol != "https" && protocol != "socks5" && protocol != "socks5h" {
		return nil, fmt.Errorf(invalidSettingsProxyError)
	}
	if strings.TrimSpace(proxy.Host) == "" || strings.ContainsAny(proxy.Host, "/@?# ") || proxy.Port < 0 || proxy.Port > 65535 {
		return nil, fmt.Errorf(invalidSettingsProxyError)
	}
	port := proxy.Port
	if port == 0 {
		port = defaultMavenProxyPort
	}
	address := &url.URL{Scheme: protocol, Host: net.JoinHostPort(strings.Trim(proxy.Host, "[]"), strconv.Itoa(port))}
	if proxy.Username != "" || proxy.Password != "" {
		address.User = url.UserPassword(proxy.Username, proxy.Password)
	}
	var bypass []*regexp.Regexp
	for _, pattern := range strings.Split(proxy.NonProxy, "|") {
		pattern = strings.ToLower(strings.Trim(strings.TrimSpace(pattern), "[]"))
		if pattern == "" {
			continue
		}
		bypass = append(bypass, regexp.MustCompile("^"+strings.ReplaceAll(regexp.QuoteMeta(pattern), `\*`, ".*")+"$"))
	}
	return func(request *http.Request) (*url.URL, error) {
		for _, pattern := range bypass {
			if pattern.MatchString(strings.ToLower(request.URL.Hostname())) {
				return nil, nil
			}
		}
		return address, nil
	}, nil
}

func mavenRepositoryClient(ctx context.Context) *http.Client {
	base := common.Client(ctx)
	if state := settingsState(ctx); state != nil && state.client != nil {
		base = state.client
	}
	client := *base
	if state := settingsState(ctx); state != nil && state.network != nil {
		client.Transport = state.network.transport(base.Transport)
	}
	cacheConfig := ConfigFrom(ctx).DependencyCache
	if cacheConfig.Directory == "" {
		base := common.Execution(ctx).CacheDir
		if base == "" {
			base = cache.DefaultDirectory()
		}
		cacheConfig.Directory = filepath.Join(base, "remote-maven")
	}
	cacheConfig.Offline = mavenOffline(ctx)
	client.Transport = dependencycache.New(client.Transport, cacheConfig)
	previous := base.CheckRedirect
	client.CheckRedirect = func(request *http.Request, via []*http.Request) error {
		if len(via) > 0 && via[0].Header.Get("Authorization") != "" {
			origin := via[0].URL
			if request.URL.Scheme != origin.Scheme || !strings.EqualFold(request.URL.Host, origin.Host) {
				return http.ErrUseLastResponse
			}
		}
		if previous != nil {
			return previous(request, via)
		}
		if len(via) >= 10 {
			return fmt.Errorf(repositoryRedirectLimitError)
		}
		return nil
	}
	return &client
}
