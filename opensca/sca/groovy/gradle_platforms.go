package groovy

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/opensca/v3/opensca/sca/java"
)

const (
	gradleBOMIssue              = "unresolved platform metadata: "
	gradleManagedConflictIssue  = "conflicting managed versions for %s:%s: %s"
	gradleManagedUncertainIssue = "managed version is uncertain because applicable platform metadata is incomplete: "
)

type gradlePlatformMetadata struct {
	declaration gradleDeclaration
	managed     []java.PomDependency
	complete    bool
}

// Platform declarations are read before versionless dependencies so source
// ordering cannot accidentally control Gradle's declarative BOM semantics.
func (s *gradleStatic) resolvePlatforms(ctx context.Context) {
	var platforms []gradlePlatformMetadata
	for _, d := range s.declarations {
		if d.platform == "" {
			continue
		}
		managed, err := java.ResolveDependencyManagement(ctx, java.PomDependency{GroupId: d.group, ArtifactId: d.name, Version: d.version})
		item := gradlePlatformMetadata{declaration: d, managed: managed, complete: err == nil}
		if err != nil {
			s.issue(d.line, gradleBOMIssue+d.group+":"+d.name+":"+d.version)
		}
		platforms = append(platforms, item)
	}
	for i, d := range s.declarations {
		if d.version != "" || d.project != "" || d.platform != "" {
			continue
		}
		versions, incomplete := s.managedVersions(d, platforms)
		if incomplete {
			s.issue(d.line, gradleManagedUncertainIssue+d.group+":"+d.name)
			continue
		}
		if len(versions) == 0 {
			s.issue(d.line, gradleVersionIssue)
			continue
		}
		if len(versions) > 1 {
			s.issue(d.line, fmt.Sprintf(gradleManagedConflictIssue, d.group, d.name, strings.Join(versions, ", ")))
			continue
		}
		s.declarations[i].version = versions[0]
		s.declarations[i].versionSource = model.VersionSourceGradleBOM
	}
}

func (s *gradleStatic) managedVersions(d gradleDeclaration, platforms []gradlePlatformMetadata) ([]string, bool) {
	seen := map[string]bool{}
	incomplete := s.configurations.incomplete
	for _, platform := range platforms {
		if !s.configurations.inherits(d.configuration, platform.declaration.configuration) {
			continue
		}
		incomplete = incomplete || !platform.complete
		for _, managed := range platform.managed {
			if !gradleManagedIdentity(d, managed) {
				continue
			}
			candidate := d
			candidate.version = managed.Version
			if _, reason := validateGradleDeclaration(candidate); reason != "" || managed.Version == "" {
				incomplete = true
				continue
			}
			seen[managed.Version] = true
		}
	}
	var versions []string
	for version := range seen {
		versions = append(versions, version)
	}
	sort.Strings(versions)
	return versions, incomplete
}

func gradleManagedIdentity(d gradleDeclaration, managed java.PomDependency) bool {
	packaging := d.packaging
	if packaging == "" {
		packaging = gradleJar
	}
	managedType := managed.Type
	if managedType == "" {
		managedType = gradleJar
	}
	return managed.GroupId == d.group && managed.ArtifactId == d.name && managed.Classifier == d.classifier && managedType == packaging
}

const gradleJar = "jar"
