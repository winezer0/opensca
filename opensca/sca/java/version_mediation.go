package java

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"deps.dev/util/semver"
	"github.com/winezer0/opensca/v3/opensca/model"
)

const (
	maxMavenMediationPasses = 32
	mavenRangeFailure       = "unresolved Maven version requirements: %s (%s)"
	mavenMediationUnstable  = "Maven version mediation did not converge; unstable components remain unresolved"
	mavenMediationCanceled  = "Maven version mediation canceled"
	mavenInvalidRange       = "invalid range"
	mavenHardConflict       = "conflicting hard requirements"
	mavenCatalogUnavailable = "version metadata unavailable"
	mavenNoMatchingVersion  = "no published version satisfies hard requirements"
)

type mavenRequirement struct {
	declaration  string
	dependency   PomDependency
	repositories []Repository
}

// parsePom rebuilds from source models after version changes. Only constraints
// reachable in the newly selected graph participate in the next decision.
func parsePom(ctx context.Context, pom *Pom, getpom getPomFunc) *model.DepGraph {
	models := map[string]*Pom{}
	load := func(dep PomDependency, repos ...[]Repository) *Pom {
		key := dep.GAV() + ";" + repositoryPathKey(mergeMavenRepositoryPath(repos...))
		if cached, ok := models[key]; ok {
			return cloneMavenModel(cached)
		}
		model := cloneMavenModel(getpom(dep, repos...))
		models[key] = model
		return cloneMavenModel(model)
	}
	forced := map[string]string{}
	seen := map[string]int{}
	catalogs := mavenVersionCatalog{ctx: ctx, entries: map[string]mavenCatalogResult{}}
	var root *model.DepGraph
	var requests map[string][]mavenRequirement
	var history []map[string]string
	cycleStart := 0
	for pass := 0; pass < maxMavenMediationPasses && ctx.Err() == nil; pass++ {
		passCtx, diagnostics := model.WithDiagnostics(ctx)
		root, requests = buildMavenGraph(passCtx, cloneMavenModel(pom), load, forced)
		next, issues := chooseMavenVersions(requests, &catalogs)
		if reflect.DeepEqual(next, forced) {
			for _, issue := range append(diagnostics.List(), issues...) {
				model.AddDiagnostic(ctx, issue)
			}
			return root
		}
		key := mavenSelectionKey(next)
		history = append(history, next)
		if previous, repeated := seen[key]; repeated {
			cycleStart = previous
			break
		}
		seen[key] = len(history) - 1
		forced = next
	}
	if ctx.Err() != nil {
		if root == nil {
			root, _ = buildMavenGraph(ctx, cloneMavenModel(pom), load, forced)
		}
		model.AddDiagnostic(ctx, mavenMediationCanceled)
		return root
	}
	// Repeated selections imply a graph-dependent cycle. Do not publish a
	// transient winner, nor let its descendants survive as established facts.
	blocked := map[string]string{}
	for _, selection := range history[cycleStart:] {
		for identity, value := range selection {
			blocked[identity] = value
		}
	}
	for identity, value := range blocked {
		for _, selection := range history[cycleStart:] {
			if selected, exists := selection[identity]; !exists || selected != value {
				blocked[identity] = ""
				break
			}
		}
	}
	root, _ = buildMavenGraph(ctx, cloneMavenModel(pom), load, blocked)
	model.AddDiagnostic(ctx, mavenMediationUnstable)
	root.Issues = append(root.Issues, mavenMediationUnstable)
	return root
}

func chooseMavenVersions(requests map[string][]mavenRequirement, catalogs *mavenVersionCatalog) (map[string]string, []string) {
	selected := map[string]string{}
	var issues []string
	for identity, requirements := range requests {
		var hard []string
		for _, requirement := range requirements {
			if strings.ContainsAny(requirement.declaration, "[](),") {
				hard = append(hard, requirement.declaration)
			}
		}
		if len(hard) == 0 {
			continue
		}
		version, err := selectMavenVersion(hard, requirements, catalogs)
		selected[identity] = version
		if err != nil {
			issues = append(issues, fmt.Sprintf(mavenRangeFailure, identity, err))
		}
	}
	sort.Strings(issues)
	return selected, issues
}

func selectMavenVersion(hard []string, requests []mavenRequirement, catalogs *mavenVersionCatalog) (string, error) {
	var constraints []*semver.Constraint
	var pin string
	for _, raw := range hard {
		constraint, err := semver.Maven.ParseConstraint(raw)
		if err != nil {
			return "", fmt.Errorf(mavenInvalidRange)
		}
		constraints = append(constraints, constraint)
		if strings.HasPrefix(raw, "[") && strings.HasSuffix(raw, "]") && !strings.Contains(raw, ",") {
			pin = strings.TrimSuffix(strings.TrimPrefix(raw, "["), "]")
		}
	}
	if pin != "" {
		if mavenSatisfies(pin, constraints) {
			return pin, nil
		}
		return "", fmt.Errorf(mavenHardConflict)
	}
	var candidates []string
	available := false
	for _, request := range requests {
		versions, ok := catalogs.versions(request)
		available = available || ok
		candidates = append(candidates, versions...)
	}
	if !available {
		return "", fmt.Errorf(mavenCatalogUnavailable)
	}
	sort.Slice(candidates, func(i, j int) bool { return semver.Maven.Compare(candidates[i], candidates[j]) > 0 })
	for _, version := range candidates {
		if mavenSatisfies(version, constraints) {
			return version, nil
		}
	}
	return "", fmt.Errorf(mavenNoMatchingVersion)
}

func mavenSatisfies(raw string, constraints []*semver.Constraint) bool {
	if !model.IsConcreteVersion(raw) || strings.ContainsAny(raw, "/\\:$") || strings.HasPrefix(raw, "latest.") || strings.HasSuffix(raw, "+") {
		return false
	}
	version, err := semver.Maven.Parse(raw)
	if err != nil {
		return false
	}
	for _, constraint := range constraints {
		if !constraint.MatchVersion(version) {
			return false
		}
	}
	return true
}

func mavenSelectionKey(selection map[string]string) string {
	var keys []string
	for key, value := range selection {
		keys = append(keys, fmt.Sprintf("%q=%q", key, value))
	}
	sort.Strings(keys)
	return strings.Join(keys, ";")
}

// cloneMavenModel isolates inheritance/management mutation between passes and
// callers. Definition references carry source positions and are read-only.
func cloneMavenModel(p *Pom) *Pom {
	if p == nil {
		return nil
	}
	copy := *p
	copy.Dependencies = cloneMavenDependencies(p.Dependencies)
	copy.DependencyManagement = cloneMavenDependencies(p.DependencyManagement)
	copy.Exclusions = cloneMavenDependencies(p.Exclusions)
	copy.Properties = PomProperties{}
	for key, value := range p.Properties {
		if value != nil {
			item := *value
			copy.Properties[key] = &item
		}
	}
	copy.Repositories = append([]Repository(nil), p.Repositories...)
	copy.Mirrors = append([]Repository(nil), p.Mirrors...)
	copy.Issues = append([]string(nil), p.Issues...)
	copy.Licenses = append([]string(nil), p.Licenses...)
	return &copy
}

func cloneMavenDependencies(dependencies []*PomDependency) []*PomDependency {
	var copies []*PomDependency
	for _, dependency := range dependencies {
		if dependency == nil {
			continue
		}
		copy := *dependency
		copy.Exclusions = append([]*PomDependency(nil), dependency.Exclusions...)
		copies = append(copies, &copy)
	}
	return copies
}
