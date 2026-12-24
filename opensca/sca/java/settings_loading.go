package java

import (
	"context"
	"encoding/xml"
	"fmt"
	"github.com/winezer0/scago/dependencycache"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type mavenSettingsKey struct{}

type effectiveSettings struct {
	model                mavenSettings
	repositories         []Repository
	diagnostics          []string
	explicitRepositories bool
	client               *http.Client
	network              *repositoryNetwork
}

const (
	settingsReadError              = "cannot read Maven settings %s"
	settingsXMLError               = "invalid Maven settings XML %s"
	settingsInterpolationError     = "unresolved Maven settings property %s"
	encryptedServerDiagnostic      = "encrypted Maven server credential unsupported; repository disabled: "
	settingsProfileArtifact        = "settings-profiles"
	invalidSettingsRepositoryError = "invalid Maven settings repository URL"
	defaultSettingsItemID          = "default"
)

// PrepareSettings snapshots and merges global/user Maven settings for a scan.
// Explicit settings paths are required; absent default files are optional.
// No credentials or file contents are included in returned errors.
func PrepareSettings(ctx context.Context) (context.Context, error) {
	cfg := ConfigFrom(ctx)
	if ctx == nil {
		ctx = WithConfig(ctx, cfg)
	}
	ctx = dependencycache.WithSession(ctx)
	home, err := os.UserHomeDir()
	if err != nil {
		return ctx, err
	}
	globalPath := cfg.GlobalSettings
	if globalPath == "" {
		globalPath = defaultGlobalSettings(cfg)
	}
	userPath := cfg.Settings
	if userPath == "" {
		userPath = filepath.Join(home, ".m2", "settings.xml")
	}
	global, err := readSettings(globalPath, cfg.GlobalSettings != "", home)
	if err != nil {
		return ctx, err
	}
	user, err := readSettings(userPath, cfg.Settings != "", home)
	if err != nil {
		return ctx, err
	}
	state := &effectiveSettings{model: mergeSettings(global, user), network: &repositoryNetwork{hosts: map[string]*repositoryHost{}}}
	cfg.Profiles = append(append([]string(nil), state.model.Active...), cfg.Profiles...)
	ctx = withMavenConfig(ctx, cfg)
	pom := &Pom{PomDependency: PomDependency{ArtifactId: settingsProfileArtifact}}
	for _, profile := range state.model.Profiles {
		properties := PomProperties{}
		for name, value := range profile.Properties {
			properties[name] = &Property{Key: name, Value: value}
		}
		pom.Profiles = append(pom.Profiles, Pom{ID: profile.ID, Activation: profile.Activation, Properties: properties, Repositories: profile.Repositories})
	}
	pom.applyProfiles(ctx)
	state.repositories = pom.Repositories
	state.diagnostics = pom.Issues
	if cfg.Properties == nil {
		cfg.Properties = map[string]string{}
	}
	for name, value := range pom.Properties {
		cfg.Properties[name] = value.Value
	}
	if cfg.LocalRepository == "" && os.Getenv("MAVEN_REPO_LOCAL") == "" {
		cfg.LocalRepository = state.model.Local
	}
	ctx = withMavenConfig(ctx, cfg)
	return context.WithValue(ctx, mavenSettingsKey{}, state), nil
}

func defaultGlobalSettings(cfg Config) string {
	for _, name := range []string{"MAVEN_HOME", "M2_HOME"} {
		if home := os.Getenv(name); home != "" {
			return filepath.Join(home, "conf", "settings.xml")
		}
	}
	command := cfg.MavenCommand
	if command == "" {
		command = "mvn"
	}
	if path, err := exec.LookPath(command); err == nil {
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			path = resolved
		}
		return filepath.Join(filepath.Dir(filepath.Dir(path)), "conf", "settings.xml")
	}
	return ""
}

func readSettings(path string, required bool, home string) (mavenSettings, error) {
	var settings mavenSettings
	if path == "" {
		return settings, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) && !required {
			return settings, nil
		}
		return settings, fmt.Errorf(settingsReadError, path)
	}
	if err := xml.Unmarshal(data, &settings); err != nil {
		return settings, fmt.Errorf(settingsXMLError, path)
	}
	for i := range settings.Profiles {
		if settings.Profiles[i].ID == "" {
			settings.Profiles[i].ID = defaultSettingsItemID
		}
	}
	for i := range settings.Servers {
		if settings.Servers[i].ID == "" {
			settings.Servers[i].ID = defaultSettingsItemID
		}
	}
	for i := range settings.Mirrors {
		if settings.Mirrors[i].ID == "" {
			settings.Mirrors[i].ID = defaultSettingsItemID
		}
	}
	for i := range settings.Proxies {
		if settings.Proxies[i].ID == "" {
			settings.Proxies[i].ID = defaultSettingsItemID
		}
	}
	if err := interpolateSettings(&settings, home); err != nil {
		return settings, err
	}
	for _, mirror := range settings.Mirrors {
		if mirror.Blocked && mirror.URL == "" {
			continue
		}
		if err := validSettingsRepositoryURL(mirror.URL); err != nil {
			return settings, err
		}
	}
	for _, profile := range settings.Profiles {
		for _, repository := range profile.Repositories {
			if err := validSettingsRepositoryURL(repository.URL); err != nil {
				return settings, err
			}
		}
	}
	return settings, nil
}

func validSettingsRepositoryURL(address string) error {
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf(invalidSettingsRepositoryError)
	}
	return nil
}

func interpolateSettings(settings *mavenSettings, home string) error {
	var fields []*string
	fields = append(fields, &settings.Local)
	for i := range settings.Servers {
		server := &settings.Servers[i]
		fields = append(fields, &server.ID, &server.Username, &server.Password)
	}
	for i := range settings.Mirrors {
		mirror := &settings.Mirrors[i]
		fields = append(fields, &mirror.ID, &mirror.URL, &mirror.MirrorOf)
	}
	for i := range settings.Proxies {
		proxy := &settings.Proxies[i]
		fields = append(fields, &proxy.Host, &proxy.Username, &proxy.Password, &proxy.NonProxy, &proxy.RawPort)
	}
	for i := range settings.Profiles {
		profile := &settings.Profiles[i]
		for j := range profile.Repositories {
			fields = append(fields, &profile.Repositories[j].URL, &profile.Repositories[j].ID)
		}
		for name, value := range profile.Properties {
			expanded, err := expandSettingsValue(value, home)
			if err != nil {
				return err
			}
			profile.Properties[name] = expanded
		}
	}
	for _, field := range fields {
		expanded, err := expandSettingsValue(*field, home)
		if err != nil {
			return err
		}
		*field = strings.TrimSpace(expanded)
	}
	for i := range settings.Proxies {
		if settings.Proxies[i].RawPort == "" {
			continue
		}
		port, err := strconv.Atoi(settings.Proxies[i].RawPort)
		if err != nil {
			return fmt.Errorf(invalidSettingsProxyError)
		}
		settings.Proxies[i].Port = port
	}
	return nil
}

func expandSettingsValue(value, home string) (string, error) {
	var missing string
	value = propertyReg.ReplaceAllStringFunc(value, func(expression string) string {
		name := expression[2 : len(expression)-1]
		if name == "user.home" {
			return home
		}
		if strings.HasPrefix(name, "env.") {
			if value, ok := os.LookupEnv(strings.TrimPrefix(name, "env.")); ok {
				return value
			}
		}
		missing = name
		return ""
	})
	if missing != "" {
		return "", fmt.Errorf(settingsInterpolationError, missing)
	}
	return value, nil
}

func settingsState(ctx context.Context) *effectiveSettings {
	if ctx != nil {
		state, _ := ctx.Value(mavenSettingsKey{}).(*effectiveSettings)
		return state
	}
	return nil
}
