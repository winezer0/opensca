package opensca

import (
	"github.com/winezer0/opensca/v3/opensca/endpoint"
	"github.com/winezer0/opensca/v3/opensca/model"
)

// DependencyScope determines which dependency facts and node issues are exported.
type DependencyScope struct{ ExcludeDev bool }

// ForScope projects facts and diagnostics together. Task-level diagnostics and
// execution errors always survive. The original result remains reusable.
func (r TaskResult) ForScope(scope DependencyScope) TaskResult {
	result := r
	result.Deps = nil
	for _, root := range r.Deps {
		if projected := endpoint.Project(root, scope.ExcludeDev); projected != nil {
			result.Deps = append(result.Deps, projected)
		}
	}
	taskIssues := r.TaskDiagnostics
	if taskIssues == nil {
		// Callers constructing TaskResult directly may supply only Diagnostics.
		// Treat unassociated values as task issues, never guess by package name.
		_, all := model.WithDiagnostics(nil)
		all.AddGraphs(r.Deps...)
		attached := map[string]bool{}
		for _, issue := range all.List() {
			attached[issue] = true
		}
		for _, issue := range r.Diagnostics {
			if !attached[issue] {
				taskIssues = append(taskIssues, issue)
			}
		}
	}
	ctx, effective := model.WithDiagnostics(nil)
	for _, issue := range taskIssues {
		model.AddDiagnostic(ctx, issue)
	}
	effective.AddGraphs(result.Deps...)
	result.TaskDiagnostics = append([]string{}, taskIssues...)
	result.Diagnostics = effective.List()
	return result
}
