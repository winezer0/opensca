package java

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func preparedSettings(t *testing.T, user, global string, cfg Config) context.Context {
	t.Helper()
	base := t.TempDir()
	cfg.Settings = filepath.Join(base, "user.xml")
	cfg.GlobalSettings = filepath.Join(base, "global.xml")
	writePom(t, cfg.Settings, user)
	writePom(t, cfg.GlobalSettings, global)
	if cfg.DependencyCache.Directory == "" {
		cfg.DependencyCache.Directory = t.TempDir()
	}
	ctx, err := PrepareSettings(WithConfig(context.Background(), cfg))
	if err != nil {
		t.Fatal(err)
	}
	return ctx
}

func TestSettingsLayersActivationAndPropertyPrecedence(t *testing.T) {
	t.Setenv("OPENSCA_SETTINGS_TEST_PASSWORD", "environment-secret")
	global := `<settings><servers><server><id>private</id><username>global</username><password>global-secret</password></server><server><id>other</id><password>${env.OPENSCA_SETTINGS_TEST_PASSWORD}</password></server></servers><activeProfiles><activeProfile>selected</activeProfile></activeProfiles><profiles><profile><id>selected</id><properties><version>global</version><globalOnly>yes</globalOnly></properties></profile></profiles></settings>`
	user := `<settings><localRepository>${user.home}/audit-repository</localRepository><servers><server><id>private</id><username>user</username></server></servers><profiles><profile><id>selected</id><properties><version>user</version></properties><repositories><repository><id>private</id><url>https://private.invalid</url></repository></repositories></profile></profiles></settings>`
	for _, disabled := range []bool{false, true} {
		cfg := Config{Properties: map[string]string{"version": "explicit"}}
		if disabled {
			cfg.Profiles = []string{"!selected"}
		}
		ctx := preparedSettings(t, user, global, cfg)
		got, state := ConfigFrom(ctx), settingsState(ctx)
		if got.Properties["version"] != "explicit" || got.Properties["globalOnly"] != "" {
			t.Fatalf("incorrect property merge: %v", got.Properties)
		}
		if state.model.Servers[0].Username != "user" || state.model.Servers[0].Password != "" || state.model.Servers[1].Password != "environment-secret" {
			t.Fatal("server precedence/interpolation incorrect")
		}
		wantRepositories := 1
		if disabled {
			wantRepositories = 0
		}
		if len(state.repositories) != wantRepositories {
			t.Fatalf("disabled=%t repositories=%v", disabled, state.repositories)
		}
		home, err := os.UserHomeDir()
		if err != nil {
			t.Fatal(err)
		}
		if got.LocalRepository != filepath.Join(home, "audit-repository") && filepath.Clean(got.LocalRepository) != filepath.Join(home, "audit-repository") {
			t.Fatal("home interpolation incorrect")
		}
		pom := ReadPom(ctx, strings.NewReader(`<project><artifactId>app</artifactId><profiles><profile><id>selected</id><modules><module>child</module></modules></profile></profiles></project>`))
		if len(pom.Modules) != wantRepositories {
			t.Fatal("settings activeProfiles not propagated to project")
		}
	}
}

func TestInvalidSettingsNeverSilentlyFallback(t *testing.T) {
	for _, body := range []string{"", "<settings>", "<project/>", `<settings><servers><server><password>secret-${missing.settings.property}</password></server></servers></settings>`} {
		cfg := Config{Settings: filepath.Join(t.TempDir(), "settings.xml"), GlobalSettings: filepath.Join(t.TempDir(), "global.xml")}
		writePom(t, cfg.Settings, body)
		writePom(t, cfg.GlobalSettings, `<settings/>`)
		_, err := PrepareSettings(WithConfig(context.Background(), cfg))
		if err == nil || strings.Contains(err.Error(), "secret-") {
			t.Fatalf("invalid settings not rejected safely: %v", err)
		}
	}
	_, err := PrepareSettings(WithConfig(context.Background(), Config{Settings: filepath.Join(t.TempDir(), "missing.xml")}))
	if err == nil {
		t.Fatal("explicit missing settings silently ignored")
	}
}

func TestGlobalSettingsUsesInstallationConfDirectory(t *testing.T) {
	installation := t.TempDir()
	t.Setenv("MAVEN_HOME", "")
	t.Setenv("M2_HOME", installation)
	if got := defaultGlobalSettings(Config{}); got != filepath.Join(installation, "conf", "settings.xml") {
		t.Fatalf("global path=%s", got)
	}
}

func TestSettingsInterpolationPreservesLiteralDollarsAndProxyPort(t *testing.T) {
	t.Setenv("OPENSCA_SETTINGS_PROXY_PORT", "8123")
	ctx := preparedSettings(t, `<settings><servers><server><id>private</id><password>literal$dollar</password></server></servers><proxies><proxy><host>proxy.invalid</host><port>${env.OPENSCA_SETTINGS_PROXY_PORT}</port></proxy></proxies></settings>`, `<settings/>`, Config{})
	state := settingsState(ctx)
	if state.model.Servers[0].Password != "literal$dollar" || state.model.Proxies[0].Port != 8123 {
		t.Fatal("settings interpolation changed literal credentials or proxy port")
	}
}

func TestPreparedSettingsDoNotRereadChangedFiles(t *testing.T) {
	ctx := preparedSettings(t, `<settings/>`, `<settings/>`, Config{})
	writePom(t, ConfigFrom(ctx).Settings, `<settings><localRepository>changed-after-snapshot</localRepository></settings>`)
	repository, err := localRepository(ctx)
	if err != nil || strings.Contains(repository, "changed-after-snapshot") {
		t.Fatalf("snapshot reread settings: %s %v", repository, err)
	}
}
