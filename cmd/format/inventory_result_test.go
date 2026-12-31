package format_test

import (
	"encoding/json"
	"errors"
	"github.com/winezer0/opensca/v4/cmd/format"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/winezer0/opensca/v4/opensca"
	"github.com/winezer0/opensca/v4/opensca/model"
	"github.com/winezer0/scago/inventory"
)

func TestResultOutputMatchesSDK(t *testing.T) {
	for _, failed := range []bool{false, true} {
		t.Run(map[bool]string{false: "unknown coverage", true: "partial failure"}[failed], func(t *testing.T) {
			root := &model.DepGraph{Name: "app", Project: true, Path: "pom.xml"}
			root.AppendChild(&model.DepGraph{Name: "library", PackageURL: "pkg:maven/example/library@1", Version: "1"})
			native := opensca.TaskResult{Deps: []*model.DepGraph{root}}
			report := format.Report{NativeGraphs: native.Deps}
			if failed {
				report.TaskInfo.ErrorString = "metadata unavailable"
				native.Error = errors.New(report.TaskInfo.ErrorString)
			}
			want, err := native.InventoryResult(inventory.Limits{})
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "result.scago.json")
			if err := format.Save(report, path); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var got inventory.Result
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("CLI differs from SDK: got %+v want %+v", got, want)
			}
			if got.Status != inventory.StatusPartial || len(got.Document.Components) != 1 {
				t.Fatalf("lost outcome: %+v", got)
			}
		})
	}
}
