package format

import (
	"encoding/json"
	"errors"
	nativeinventory "github.com/winezer0/opensca/v4/opensca/inventory"
	"github.com/winezer0/scago/inventory"
	"io"
)

const (
	inventorySuffix = ".inventory.json"
	resultSuffix    = ".scago.json"
)

func publishInventory(report Report) (inventory.Result, error) {
	native := nativeinventory.Analysis{Graphs: report.NativeGraphs, Diagnostics: report.TaskInfo.Diagnostics, StructuredDiagnostics: report.TaskInfo.StructuredDiagnostics}
	if report.TaskInfo.ErrorString != "" {
		native.Error = errors.New(report.TaskInfo.ErrorString)
	}
	return nativeinventory.Publish(native, inventory.Limits{})
}

// ResultJSON exports the full execution envelope through the SDK publication path.
func ResultJSON(report Report, path string) error {
	result, err := publishInventory(report)
	if err != nil {
		return err
	}
	data, err := json.Marshal(result)
	if err != nil {
		return err
	}
	return outWrite(path, func(writer io.Writer) error { _, err := writer.Write(data); return err })
}

// InventoryJSON exports native occurrences before detail deduplication can join paths.
func InventoryJSON(report Report, path string) error {
	result, err := publishInventory(report)
	if err != nil {
		return err
	}
	document := result.Document
	document.Diagnostics = result.AllDiagnostics()
	data, err := inventory.Marshal(document)
	if err != nil {
		return err
	}
	return outWrite(path, func(writer io.Writer) error { _, err := writer.Write(data); return err })
}
