package inventory

import (
	"errors"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/scago/inventory"
)

// Analysis contains the native graph and task diagnostics shared by SDK and CLI.
type Analysis struct {
	Error                 error
	Graphs                []*model.DepGraph
	Diagnostics           []string
	StructuredDiagnostics []inventory.Diagnostic
}

// Publish maps native evidence once and publishes the SDK and CLI result contract.
// Producer failures remain in the envelope; returned errors reject invalid contracts.
func Publish(analysis Analysis, limits inventory.Limits) (inventory.Result, error) {
	document, err := FromAnalysis(analysis, limits)
	// Safety-limit failures intentionally return no mapped facts. They reject
	// publication; they are not a successful empty scan or a producer outcome.
	if err != nil && len(document.Components)+len(document.ProjectComponents)+len(document.Nodes)+len(document.Declarations)+len(document.Decisions)+len(document.Graphs) == 0 {
		return inventory.Result{}, err
	}
	return inventory.NewResult(document, inventory.Execution{Error: errors.Join(analysis.Error, err)})
}

// FromAnalysis preserves native diagnostics and avoids adding their legacy text twice.
func FromAnalysis(analysis Analysis, limits inventory.Limits) (inventory.Document, error) {
	document, err := FromGraphs(analysis.Graphs, limits)
	document.Diagnostics = append(document.Diagnostics, analysis.StructuredDiagnostics...)
	structured := make(map[string]bool, len(document.Diagnostics))
	for _, diagnostic := range document.Diagnostics {
		structured[diagnostic.Message] = true
	}
	for _, message := range analysis.Diagnostics {
		if !structured[message] {
			document.Diagnostics = append(document.Diagnostics, inventory.Diagnostic{Code: inventory.DiagnosticLegacy, Message: message, Category: inventory.DiagnosticCoverage, CoverageImpact: inventory.CoverageIncomplete})
		}
	}
	document.Diagnostics = inventory.AggregateDiagnostics(document.Diagnostics)
	return document, err
}
