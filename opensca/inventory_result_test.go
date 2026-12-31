package opensca

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/winezer0/opensca/v4/opensca/model"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/sbom"
)

func TestInventoryResultPreservesCandidatesAndProducerFailures(t *testing.T) {
	for _, test := range []struct {
		name          string
		facts, failed bool
		status        string
	}{
		{"success with unknown coverage", true, false, inventory.StatusPartial},
		{"partial failure", true, true, inventory.StatusPartial},
		{"failed empty", false, true, inventory.StatusFailed},
	} {
		t.Run(test.name, func(t *testing.T) {
			native := TaskResult{}
			if test.failed {
				native.Error = errors.New("metadata unavailable")
			}
			if test.facts {
				root := &model.DepGraph{Name: "app", Project: true, Path: "pom.xml"}
				root.AppendChild(&model.DepGraph{Name: "library", PackageURL: "pkg:maven/g/library@1", Version: "1", Develop: true})
				root.AppendChild(&model.DepGraph{Name: "unresolved", PackageURL: "pkg:maven/g/unresolved"})
				native.Deps = []*model.DepGraph{root}
			}
			result, err := native.InventoryResult(inventory.Limits{})
			if err != nil || result.Status != test.status {
				t.Fatalf("publication: %+v %v", result, err)
			}
			data, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			var read inventory.Result
			if err := json.Unmarshal(data, &read); err != nil {
				t.Fatal(err)
			}
			if read.Document.Resolution != nil || read.Document.Analysis != nil {
				t.Fatal("invented native resolver metadata")
			}
			if test.facts {
				parsed, err := sbom.Validate(read.Document)
				if err != nil || parsed.Scannable != 1 || len(parsed.Unscannable) != 1 || len(inventory.ForMatching(parsed.Document).Components) != 1 {
					t.Fatalf("lost default development candidate or unresolved identity: %+v %v", parsed, err)
				}
			}
		})
	}
}
