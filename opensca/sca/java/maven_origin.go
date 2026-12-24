package java

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/scago/inventory"
)

const invalidMavenPOMError = "invalid Maven POM for %s:%s:%s"

func mavenOrigin(ctx context.Context, groupId, artifactId, version string, repos ...common.RepoConfig) *Pom {
	ctx = context.WithValue(ctx, dependencyModelKey{}, true)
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
	var accepted *Pom
	ctx, failures := common.WithRepositoryFailures(ctx)
	ok := DownloadPomFromRepo(ctx, dep, func(reader io.Reader) error {
		data, err := io.ReadAll(reader)
		if err != nil {
			return err
		}
		p := ReadPom(ctx, bytes.NewReader(data))
		if !matchesMavenPOM(p, dep) {
			return fmt.Errorf("%w: "+invalidMavenPOMError, inventory.ErrInvalidMetadata, groupId, artifactId, version)
		}
		accepted = p
		return nil
	}, repos...)
	if !ok || ctx.Err() != nil {
		for _, code := range failures.Codes() {
			model.AddStructuredDiagnostic(ctx, inventory.Diagnostic{Code: code, Message: code + " " + dep.GAV(), Category: inventory.DiagnosticCoverage, CoverageImpact: inventory.CoverageIncomplete, POM: dep.GAV()})
		}
		return nil
	}
	return accepted
}

// mavenResolutionKey identifies task-local parsed-model sharing, not disk storage.
func mavenResolutionKey(ctx context.Context, dep PomDependency, repositories []common.RepoConfig) string {
	data, err := json.Marshal(struct {
		GAV          string
		Repositories []common.RepoConfig
		Settings     mavenSettings
		Config       Config
	}{dep.GAV(), effectiveMavenRepositories(ctx, dep, repositories), settingsModel(ctx), ConfigFrom(ctx)})
	if err != nil {
		model.AddDiagnostic(ctx, "cannot encode Maven repository resolution context")
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
func settingsModel(ctx context.Context) mavenSettings {
	if state := settingsState(ctx); state != nil {
		return state.model
	}
	return mavenSettings{}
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
