package model

import (
	"context"
	"sort"
	"strings"
	"sync"
)

type diagnosticsKey struct{}
type Diagnostics struct {
	mu     sync.Mutex
	issues map[string]bool
}

func WithDiagnostics(ctx context.Context) (context.Context, *Diagnostics) {
	if ctx == nil {
		ctx = context.Background()
	}
	d := &Diagnostics{issues: map[string]bool{}}
	return context.WithValue(ctx, diagnosticsKey{}, d), d
}
func AddDiagnostic(ctx context.Context, issue string) {
	if d, ok := ctx.Value(diagnosticsKey{}).(*Diagnostics); ok {
		d.add(issue)
	}
}

// AddGraphs includes node issues in the task diagnostics without changing graphs.
// Shared nodes and cycles are visited once; List returns sorted, unique issues.
// Call after graph producers have stopped mutating the supplied graphs.
func (d *Diagnostics) AddGraphs(roots ...*DepGraph) {
	visited := make(map[*DepGraph]bool)
	for _, root := range roots {
		root.ForEachNode(func(_, node *DepGraph) bool {
			if node == nil || visited[node] {
				return false
			}
			visited[node] = true
			d.add(node.Issues...)
			return true
		})
	}
}

func (d *Diagnostics) add(issues ...string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, issue := range issues {
		if strings.TrimSpace(issue) != "" {
			d.issues[issue] = true
		}
	}
}

// List returns an independent, sorted snapshot of the nonempty task diagnostics.
func (d *Diagnostics) List() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := []string{}
	for issue := range d.issues {
		out = append(out, issue)
	}
	sort.Strings(out)
	return out
}
