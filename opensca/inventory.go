package opensca

import (
	"errors"
	nativeinventory "github.com/winezer0/opensca/v3/opensca/inventory"
	"github.com/winezer0/scago/inventory"
)

// Inventory converts native graph evidence without performing version-directory queries.
func (result TaskResult) Inventory(limits inventory.Limits) (inventory.Document, error) {
	return nativeinventory.FromAnalysis(nativeinventory.Analysis{Graphs: result.Deps, Diagnostics: result.Diagnostics, StructuredDiagnostics: result.StructuredDiagnostics}, limits)
}

// InventoryResult publishes native facts with execution and coverage diagnostics.
// Legacy task results do not establish discovery/resolution coverage, so a
// successful task remains partial until the producer reports that boundary.
// Producer failures are retained in the envelope; errors report invalid contracts.
func (result TaskResult) InventoryResult(limits inventory.Limits) (inventory.Result, error) {
	document, err := result.Inventory(limits)
	return inventory.NewResult(document, inventory.Execution{Error: errors.Join(result.Error, err)})
}
