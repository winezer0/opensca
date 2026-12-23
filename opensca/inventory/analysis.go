package inventory

import (
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/scago/inventory"
)

// Analysis contains the native graph and task diagnostics shared by SDK and CLI.
type Analysis struct {
	Graphs                []*model.DepGraph
	Diagnostics           []string
	StructuredDiagnostics []inventory.Diagnostic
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
