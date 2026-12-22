package opensca

import (
	nativeinventory "github.com/winezer0/opensca/v3/opensca/inventory"
	"github.com/winezer0/scago/inventory"
)

// Inventory converts native graph evidence without performing version-directory queries.
func (result TaskResult) Inventory(limits inventory.Limits) (inventory.Document, error) {
	return nativeinventory.FromAnalysis(nativeinventory.Analysis{Graphs: result.Deps, Diagnostics: result.Diagnostics, StructuredDiagnostics: result.StructuredDiagnostics}, limits)
}
