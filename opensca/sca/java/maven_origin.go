package java

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/logs"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/opensca/v3/opensca/sca/cache"
)

const invalidMavenPOMError = "invalid Maven POM for %s:%s:%s"
const mavenCacheWriteWarning = "could not cache Maven POM for %s"

func mavenOrigin(ctx context.Context, groupId, artifactId, version string, repos ...common.RepoConfig) *Pom {
	if origin, ok := ctx.Value(mavenOriginKey{}).(MavenOrigin); ok {
		return origin(ctx, groupId, artifactId, version)
	}
	dep := PomDependency{GroupId: groupId, ArtifactId: artifactId, Version: version}
	if !validMavenCoordinates(dep) || ctx.Err() != nil {
		return nil
	}
	if p := loadFromM2(ctx, groupId, artifactId, version); p != nil {
		return p
	}
	path := mavenCachePath(ctx, dep, repos)
	if mavenOffline(ctx) || !isMutableSnapshot(version) {
		var p *Pom
		if path != "" {
			cache.Load(path, func(reader io.Reader) { p = ReadPom(ctx, reader) })
		}
		if p != nil && matchesMavenPOM(p, dep) {
			return p
		}
	}
	if mavenOffline(ctx) {
		return nil
	}
	var accepted *Pom
	var content []byte
	ok := DownloadPomFromRepo(ctx, dep, func(reader io.Reader) error {
		data, err := io.ReadAll(reader)
		if err != nil {
			return err
		}
		p := ReadPom(ctx, bytes.NewReader(data))
		if !matchesMavenPOM(p, dep) {
			return fmt.Errorf(invalidMavenPOMError, groupId, artifactId, version)
		}
		accepted, content = p, data
		return nil
	}, repos...)
	if !ok || ctx.Err() != nil {
		return nil
	}
	if path != "" && !cache.Save(path, bytes.NewReader(content)) {
		logs.From(ctx).Warnf(mavenCacheWriteWarning, dep.GAV())
	}
	return accepted
}

func mavenCachePath(ctx context.Context, dep PomDependency, repositories []common.RepoConfig) string {
	path := cache.Path(ctx, dep.GroupId, dep.ArtifactId, dep.Version, model.Lan_Java)
	if state := settingsState(ctx); state != nil {
		identity := struct {
			Repositories []common.RepoConfig
			Settings     mavenSettings
		}{effectiveMavenRepositories(ctx, dep, repositories), state.model}
		data, err := json.Marshal(identity)
		if err != nil {
			model.AddDiagnostic(ctx, "cannot encode Maven repository cache context")
			return ""
		}
		path = filepath.Join(filepath.Dir(path), fmt.Sprintf("%x", sha256.Sum256(data)), filepath.Base(path))
	}
	return path
}

func matchesMavenPOM(p *Pom, dep PomDependency) bool {
	if p == nil {
		return false
	}
	if matchesParent(p, dep) {
		return true
	}
	base := mavenBaseVersion(dep.Version)
	if base == dep.Version {
		return false
	}
	dep.Version = base
	return matchesParent(p, dep)
}

// MavenOrigin supplies task-local Maven metadata and observes task cancellation.
type MavenOrigin func(context.Context, string, string, string) *Pom
type mavenOriginKey struct{}

// RegisterMavenOrigin binds a custom origin to the returned task context.
func RegisterMavenOrigin(ctx context.Context, origin MavenOrigin) context.Context {
	if origin == nil {
		return ctx
	}
	return context.WithValue(ctx, mavenOriginKey{}, origin)
}
