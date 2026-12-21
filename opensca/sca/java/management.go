package java

import (
	"context"
	"errors"
	"fmt"

	"github.com/winezer0/opensca/v3/opensca/model"
)

const (
	unresolvedMavenManagement = "unresolved Maven dependency management: %s"
	mavenTypePom              = "pom"
)

// ResolveDependencyManagement loads an effective Maven BOM using the task's
// configured repositories, cache and offline policy, including parents/imports.
// Returned declarations are caller-owned; this does not apply Gradle selection
// rules. Missing imported metadata remains in task diagnostics. A missing root
// model or cancelled context returns an error without inventing managed values.
func ResolveDependencyManagement(ctx context.Context, dependency PomDependency) ([]PomDependency, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if dependency.GroupId == "" || dependency.ArtifactId == "" || !model.IsConcreteVersion(dependency.Version) {
		return nil, fmt.Errorf(unresolvedMavenManagement, dependency.GAV())
	}
	dependency.Type = mavenTypePom
	resolver := pomResolver{ctx: ctx, models: &mavenModelRequests{}}
	pom := resolver.resolve(dependency)
	if pom == nil {
		return nil, fmt.Errorf(unresolvedMavenManagement, dependency.GAV())
	}
	var failures []error
	inheritPom(pom, func(dep PomDependency, repositories ...[]Repository) *Pom {
		resolved := resolver.resolve(dep, repositories...)
		if resolved == nil {
			failures = append(failures, fmt.Errorf(unresolvedMavenManagement, dep.GAV()))
		}
		return resolved
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for _, issue := range pom.Issues {
		model.AddDiagnostic(ctx, issue)
	}
	if len(pom.Issues) > 0 {
		failures = append(failures, fmt.Errorf(unresolvedMavenManagement, dependency.GAV()))
	}
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	var declarations []PomDependency
	for _, dependency := range cloneMavenDependencies(pom.DependencyManagement) {
		pom.Update(dependency)
		dependency.Define, dependency.RefProperty = nil, nil
		declarations = append(declarations, *dependency)
	}
	return declarations, nil
}
