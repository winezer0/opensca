package opensca

import (
	nativeinventory "github.com/winezer0/opensca/v3/opensca/inventory"
	"github.com/winezer0/scago/inventory"
)

// InventoryResult publishes native facts with execution and coverage diagnostics.
// Legacy task results do not establish discovery/resolution coverage, so a
// successful task remains partial until the producer reports that boundary.
// Producer failures are retained in the envelope; errors report invalid contracts.
func (result TaskResult) InventoryResult(limits inventory.Limits) (inventory.Result, error) {
	return nativeinventory.Publish(nativeinventory.Analysis{Graphs: result.Deps, Diagnostics: result.Diagnostics, StructuredDiagnostics: result.StructuredDiagnostics, Error: result.Error}, limits)
}
