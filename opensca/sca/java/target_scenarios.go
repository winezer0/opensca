package java

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"

	"github.com/winezer0/opensca/v4/opensca/logs"
	"github.com/winezer0/opensca/v4/opensca/model"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/versionaudit/mavenversion"
)

type targetGraph struct {
	file *model.File
	root *model.DepGraph
}
type targetGraphs struct {
	graphs      []targetGraph
	diagnostics *model.Diagnostics
}

func (sca Sca) targetScenarios(ctx context.Context, parent *model.File, files []*model.File, call model.ResCallback) {
	cfg := ConfigFrom(ctx)
	targets, err := mavenversion.Targets(cfg.JDK, cfg.JDKPolicy)
	if err != nil {
		model.AddDiagnostic(ctx, err.Error())
		return
	}
	results, conditions, err := mavenversion.Explore(mavenversion.WithTargetOS(ctx, cfg.OS), targets, inventory.MavenExplorationLimits{}, func(branch context.Context) (targetGraphs, error) {
		branch, diagnostics := model.WithDiagnostics(branch)
		result := targetGraphs{diagnostics: diagnostics}
		var mu sync.Mutex
		// Raw POMs and resolver caches are rebuilt for each hypothesis.
		sca.scan(branch, parent, files, func(file *model.File, roots ...*model.DepGraph) {
			mu.Lock()
			defer mu.Unlock()
			for _, root := range roots {
				result.graphs = append(result.graphs, targetGraph{file, root})
			}
		})
		if scenario := mavenversion.ScenarioFrom(branch); scenario != nil {
			logs.From(branch).Debugf(mavenversion.ScenarioTraceLog, scenario.PendingCondition(), scenario.Conditions())
		}
		sort.SliceStable(result.graphs, func(i, j int) bool { return result.graphs[i].file.Relpath() < result.graphs[j].file.Relpath() })
		return result, nil
	})
	limited := false
	if err != nil {
		var limit *mavenversion.ScenarioLimitError
		if !errors.As(err, &limit) {
			model.AddStructuredDiagnostic(ctx, inventory.Diagnostic{Code: inventory.DiagnosticProfileActivationUnknown, Message: err.Error(), Category: inventory.DiagnosticCoverage, CoverageImpact: inventory.CoverageIncomplete})
			return
		}
		model.AddStructuredDiagnostic(ctx, limit.Diagnostic())
		if len(results) == 0 {
			return
		}
		limited = true
	}
	presence := map[string]int{}
	for _, result := range results {
		seen := map[string]bool{}
		for _, graph := range result.graphs {
			visitTargetGraph(graph.root, graph.file.Relpath(), func(key string, _ *model.DependencyDeclaration) { seen[key] = true })
		}
		for key := range seen {
			presence[key]++
		}
	}
	for i, result := range results {
		for _, graph := range result.graphs {
			retainUnpropagatedConditions(graph.root, conditions[i])
		}
		for _, issue := range result.diagnostics.List() {
			model.AddDiagnostic(ctx, issue)
		}
		for _, diagnostic := range result.diagnostics.Structured() {
			model.AddStructuredDiagnostic(ctx, diagnostic)
		}
		for _, graph := range result.graphs {
			unconditional := map[*model.DependencyDeclaration]bool{}
			visitTargetGraph(graph.root, graph.file.Relpath(), func(key string, d *model.DependencyDeclaration) {
				unconditional[d] = unconditional[d] || !limited && presence[key] == len(results)
			})
			for d, certain := range unconditional {
				if !certain {
					d.Conditions = []string{strings.Join(conditions[i], " && ")}
				}
			}
			call(graph.file, graph.root)
		}
	}
}

func retainUnpropagatedConditions(root *model.DepGraph, conditions []string) {
	seen := map[*model.DepGraph]bool{}
	queue := []*model.DepGraph{root}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		if n == nil || seen[n] {
			continue
		}
		seen[n] = true
		for i := range n.UnpropagatedDeclarations {
			n.UnpropagatedDeclarations[i].Conditions = append([]string(nil), conditions...)
		}
		queue = append(queue, n.Children...)
	}
}

func visitTargetGraph(root *model.DepGraph, path string, visit func(string, *model.DependencyDeclaration)) {
	// Include ancestors in the identity: an identical downstream edge reached
	// through different conditional parents is not an unconditional path.
	ancestors := map[*model.DepGraph]bool{}
	var walk func(*model.DepGraph, string)
	walk = func(node *model.DepGraph, prefix string) {
		if node == nil || ancestors[node] {
			return
		}
		ancestors[node] = true
		defer delete(ancestors, node)
		for i := range node.Declarations {
			d := &node.Declarations[i]
			if d.Target == nil {
				continue
			}
			identity := func(n *model.DepGraph) string {
				return (PomDependency{GroupId: n.Vendor, ArtifactId: n.Name, Version: n.Version, Type: n.PackageType, Classifier: n.Classifier}).Index3()
			}
			key := prefix + "/" + identity(node) + "/" + identity(d.Target) + ":" + d.Scope + ":" + strings.Join(d.Exclusions, ",")
			visit(key, d)
			walk(d.Target, key)
		}
	}
	walk(root, path)
}
