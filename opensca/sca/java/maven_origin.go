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

const missingMavenMetadata = "missing Maven metadata: %s"

const invalidMavenPOMError = "invalid Maven POM for %s:%s:%s"

func mavenOrigin(ctx context.Context, groupId, artifactId, version string, repos ...common.RepoConfig) *Pom {
	ctx = context.WithValue(ctx, dependencyModelKey{}, true)
	dep := PomDependency{GroupId: groupId, ArtifactId: artifactId, Version: version}
	if ctx.Err() != nil {
		reportMavenMetadataFailure(ctx, dep, []string{inventory.MetadataFailureCode(ctx.Err())})
		return nil
	}
	if origin, ok := ctx.Value(mavenOriginKey{}).(MavenOrigin); ok {
		p := origin(ctx, groupId, artifactId, version)
		if p == nil {
			reportMavenMetadataFailure(ctx, dep, nil)
		}
		return p
	}
	if !validMavenCoordinates(dep) {
		reportMavenMetadataFailure(ctx, dep, []string{inventory.MetadataInvalid})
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
		codes := failures.Codes()
		if ctx.Err() != nil {
			codes = []string{inventory.MetadataFailureCode(ctx.Err())}
		}
		reportMavenMetadataFailure(ctx, dep, codes)
		return nil
	}
	return accepted
}

// reportMavenMetadataFailure owns terminal source failures. The resolver must
// not add a second generic issue, and recovered repository attempts stay silent.
func reportMavenMetadataFailure(ctx context.Context, dep PomDependency, codes []string) {
	if len(codes) == 0 {
		codes = []string{inventory.MetadataUnavailable}
	}
	for _, code := range codes {
		model.AddStructuredDiagnostic(ctx, inventory.Diagnostic{Code: code, Message: fmt.Sprintf(missingMavenMetadata, dep.GAV()), Category: inventory.DiagnosticCoverage, CoverageImpact: inventory.CoverageIncomplete, POM: dep.GAV()})
	}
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
