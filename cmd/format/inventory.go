package format

import (
	nativeinventory "github.com/winezer0/opensca/v3/opensca/inventory"
	"github.com/winezer0/scago/inventory"
	"io"
)

const inventorySuffix = ".inventory.json"

// InventoryJSON exports native occurrences before detail deduplication can join paths.
func InventoryJSON(report Report, path string) error {
	document, err := nativeinventory.FromGraphs(report.NativeGraphs, inventory.Limits{})
	if err != nil {
		if len(document.Nodes) == 0 {
			return err
		}
		document.Diagnostics = append(document.Diagnostics, inventory.Diagnostic{Code: inventory.StatusPartial, Message: err.Error()})
	}
	document.Origin.AnalyzerVersion = inventory.ModuleVersion("github.com/winezer0/opensca/v3")
	if report.TaskInfo.ErrorString != "" {
		document.Diagnostics = append(document.Diagnostics, inventory.Diagnostic{Code: inventory.StatusFailed, Message: report.TaskInfo.ErrorString})
	}
	for _, message := range report.TaskInfo.Diagnostics {
		document.Diagnostics = append(document.Diagnostics, inventory.Diagnostic{Code: inventory.StatusPartial, Message: message})
	}
	data, err := inventory.Marshal(document)
	if err != nil {
		return err
	}
	return outWrite(path, func(writer io.Writer) error { _, err := writer.Write(data); return err })
}
