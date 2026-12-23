package inventory

import (
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/scago/inventory"
	"testing"
)

func TestDiagnosticsKeepIndependentOwnersAndSharedScopes(t *testing.T) {
	for _, shared := range []bool{false, true} {
		t.Run(map[bool]string{false: "development", true: "shared production"}[shared], func(t *testing.T) {
			d := inventory.Diagnostic{Code: inventory.DiagnosticProfileActivationUnknown, Message: "unknown target", POM: "g:parent:1", Profile: "jdk", CoverageImpact: inventory.CoverageIncomplete}
			root := &model.DepGraph{Name: "app", Project: true}
			dev := &model.DepGraph{Name: "dependency", PackageURL: "pkg:maven/g/dependency@1", Version: "1", Develop: true, Diagnostics: []inventory.Diagnostic{d}, Path: "test/pom.xml"}
			root.Children = []*model.DepGraph{dev}
			if shared {
				prod := *dev
				prod.Develop = false
				prod.Path = "production/pom.xml"
				root.Children = append(root.Children, &prod)
			}
			doc, err := FromAnalysis(Analysis{Graphs: []*model.DepGraph{root}}, inventory.Limits{})
			if err != nil {
				t.Fatal(err)
			}
			if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].IncompleteForScope(true) != shared {
				t.Fatalf("wrong coverage: %+v", doc.Diagnostics)
			}
			bound := inventory.WithOrigin(doc, inventory.Origin{AnalyzerID: "opensca-local", RunID: "actual-run"})
			if err := inventory.ValidateReferences(bound); err != nil {
				t.Fatal(err)
			}
			data, err := inventory.Marshal(bound)
			if err != nil {
				t.Fatal(err)
			}
			read, err := inventory.Unmarshal(data)
			if err != nil {
				t.Fatal(err)
			}
			if read.Diagnostics[0].Occurrences[0].Evidence[0].RunID != "actual-run" {
				t.Fatal("origin lost")
			}
		})
	}
}
