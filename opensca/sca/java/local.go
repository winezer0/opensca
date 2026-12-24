package java

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/winezer0/scago/dependencycache"
	"github.com/winezer0/scago/versionaudit/mavenversion"

	"github.com/winezer0/opensca/v3/opensca/model"
)

func localRepository(ctx context.Context) (string, error) {
	cfg := ConfigFrom(ctx)
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	path := cfg.LocalRepository
	if path == "" {
		path = os.Getenv("MAVEN_REPO_LOCAL")
	}
	if path == "" && settingsState(ctx) == nil {
		settings := cfg.Settings
		if settings == "" {
			settings = filepath.Join(home, ".m2", "settings.xml")
		}
		data, err := os.ReadFile(settings)
		if err == nil {
			var s struct {
				Local string `xml:"localRepository"`
			}
			if err := xml.Unmarshal(data, &s); err != nil {
				return "", fmt.Errorf("read Maven settings: %w", err)
			}
			path = strings.TrimSpace(s.Local)
		} else if !os.IsNotExist(err) || cfg.Settings != "" {
			return "", err
		}
	}
	if path == "" {
		path = filepath.Join(home, ".m2", "repository")
	}
	path = strings.ReplaceAll(path, "${user.home}", home)
	path = os.Expand(path, func(k string) string { return os.Getenv(strings.TrimPrefix(k, "env.")) })
	return filepath.Abs(path)
}

func readPomFile(ctx context.Context, path string) *Pom {
	data, err := dependencycache.ReadFile(ctx, path)
	if err != nil {
		return nil
	}
	p := ReadPomAt(ctx, bytes.NewReader(data), path)
	if p != nil {
		p.File = model.NewFile(path, path)
	}
	return p
}

func loadFromM2(ctx context.Context, group, artifact, version string) *Pom {
	dep := PomDependency{GroupId: group, ArtifactId: artifact, Version: version}
	if !validMavenCoordinates(dep) {
		return nil
	}
	repo, err := localRepository(ctx)
	if err != nil {
		return nil
	}
	p := readPomFile(ctx, filepath.Join(repo, filepath.FromSlash(strings.ReplaceAll(group, ".", "/")), artifact, mavenBaseVersion(version), artifact+"-"+version+".pom"))
	if p != nil && (p.GAV() == dep.GAV() || (mavenBaseVersion(version) != version && matchesMavenPOM(p, dep))) {
		return p
	}
	return nil
}

func validMavenCoordinates(dep PomDependency) bool {
	for _, part := range []string{dep.GroupId, dep.ArtifactId, dep.Version} {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, "/\\:$") {
			return false
		}
	}
	return true
}

func relativeParent(ctx context.Context, dep PomDependency) *Pom {
	ctx = context.WithValue(ctx, dependencyModelKey{}, true)
	if dep.Define == nil || dep.RelativePath == "" || dep.Define.File.Abspath() == "" {
		return nil
	}
	path := filepath.Join(filepath.Dir(dep.Define.File.Abspath()), dep.RelativePath)
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		path = filepath.Join(path, "pom.xml")
	}
	p := readPomFile(ctx, path)
	if p == nil {
		return nil
	}
	p.Update(&p.PomDependency)
	if !matchesParent(p, dep) {
		return nil
	}
	return p
}

// Resolve identity before checking a local parent. CI-friendly versions can
// still contain properties inherited from that parent; defer that comparison
// until inheritance, while always rejecting a different group or artifact.
func matchesParent(p *Pom, dep PomDependency) bool {
	identity := p.PomDependency
	p.Update(&identity)
	if identity.GroupId != dep.GroupId || identity.ArtifactId != dep.ArtifactId {
		return false
	}
	if strings.ContainsAny(dep.Version, "[](),") {
		constraint, err := mavenversion.ParseConstraints([]string{dep.Version})
		return err == nil && constraint.Matches(identity.Version)
	}
	return identity.Version == dep.Version || strings.Contains(identity.Version, "${") || strings.Contains(dep.Version, "${")
}
