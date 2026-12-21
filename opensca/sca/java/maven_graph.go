package java

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/winezer0/opensca/v3/opensca/model"
)

const cyclicMavenDependency = "cyclic Maven dependency: %s"

// Version mediation belongs to the module, while expansion belongs to a path
// context. Equal contexts share nodes; different exclusions/scopes/repositories
// must not suppress each other's descendants. Every incoming edge is retained.
type mavenGraphState struct {
	ctx      context.Context
	root     *model.DepGraph
	versions map[string]string
	forced   map[string]string
	requests map[string][]mavenRequirement
	nodes    map[mavenExpansionKey]*model.DepGraph
}

type mavenExpansionKey struct {
	coordinate, exclusions, repositories string
	scope                                string
	development                          bool
}

func (g *mavenGraphState) mediate(dep *PomDependency, source *Pom) {
	valid := dep.Check() || (dep.GroupId != "" && dep.ArtifactId != "" && strings.ContainsAny(dep.Version, "[("))
	if !valid {
		return
	}
	g.requests[dep.Index2()] = append(g.requests[dep.Index2()], mavenRequirement{declaration: dep.Version, dependency: *dep, repositories: mergeMavenRepositoryPath(source.Repositories, source.Mirrors)})
	if selected, ok := g.forced[dep.Index2()]; ok {
		dep.Version = selected
		return
	}
	if selected, ok := g.versions[dep.Index2()]; ok {
		dep.Version = selected
		return
	}
	g.versions[dep.Index2()] = dep.Version
}

func (g *mavenGraphState) attach(parent *model.DepGraph, source *Pom, dep *PomDependency, declaration string) (*model.DepGraph, bool) {
	key := mavenContextKey(parent, source, dep)
	// Path contexts may differ while their artifact identity is the same.
	// Reject a back edge across contexts before allocating another node.
	for candidate, node := range g.nodes {
		if candidate.coordinate == key.coordinate && mavenReaches(node, parent) {
			model.AddDiagnostic(g.ctx, fmt.Sprintf(cyclicMavenDependency, dep.GAV()))
			return nil, false
		}
	}
	if existing := g.nodes[key]; existing != nil {
		parent.AppendChild(existing)
		return existing, false
	}
	sub := &model.DepGraph{Vendor: dep.GroupId, Name: dep.ArtifactId, Version: dep.Version, DeclaredVersion: declaration, Language: model.Lan_Java, PackageType: dep.Type, Classifier: dep.Classifier, Develop: key.development, Direct: parent == g.root, DirectKnown: true}
	if !dep.Check() {
		sub.Version = ""
		sub.VersionSource = model.VersionSourceUnresolved
	}
	if _, forced := g.forced[dep.Index2()]; forced {
		sub.VersionSource = model.VersionSourceResolved
		if sub.Version == "" {
			sub.VersionSource = model.VersionSourceUnresolved
		}
	}
	g.nodes[key] = sub
	parent.AppendChild(sub)
	return sub, true
}

func mavenContextKey(parent *model.DepGraph, source *Pom, dep *PomDependency) mavenExpansionKey {
	set := make(map[string]bool)
	for _, group := range [][]*PomDependency{source.Exclusions, dep.Exclusions} {
		for _, exclusion := range group {
			set[exclusion.Index3()] = true
		}
	}
	var exclusions []string
	for exclusion := range set {
		exclusions = append(exclusions, exclusion)
	}
	sort.Strings(exclusions)
	return mavenExpansionKey{coordinate: dep.Index3(), exclusions: strings.Join(exclusions, "\x00"), repositories: repositoryPathKey(mergeMavenRepositoryPath(source.Repositories, source.Mirrors)), scope: dep.Scope, development: parent.Develop || dep.Scope == mavenScopeTest}
}

// Reject an invalid cyclic edge before it reaches consumers that assume an
// acyclic dependency graph. Shared descendants alone are not a cycle.
func mavenReaches(start, target *model.DepGraph) bool {
	queue := []*model.DepGraph{start}
	seen := map[*model.DepGraph]bool{}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		if n == target {
			return true
		}
		if seen[n] {
			continue
		}
		seen[n] = true
		queue = append(queue, n.Children...)
	}
	return false
}
