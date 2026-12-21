package opensca

import (
	nativeinventory "github.com/winezer0/opensca/v3/opensca/inventory"
	"github.com/winezer0/scago/inventory"
)

// Inventory converts native graph evidence without performing version-directory queries.
func (result TaskResult) Inventory(limits inventory.Limits) (inventory.Document, error) {
	return nativeinventory.FromGraphs(result.Deps, limits)
}
