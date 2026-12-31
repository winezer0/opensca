package main

import (
	"errors"
	"testing"

	"github.com/winezer0/opensca/v4/opensca"
	"github.com/winezer0/opensca/v4/opensca/model"
	"github.com/winezer0/scago/inventory"
)

func TestScanExitCode(t *testing.T) {
	tests := []struct {
		name           string
		err            error
		diagnostics    int
		hasComponents  bool
		wantExitStatus int
	}{
		{name: "complete inventory", hasComponents: true, wantExitStatus: scanExitComplete},
		{name: "successful empty inventory", wantExitStatus: scanExitEmpty},
		{name: "partial usable inventory", diagnostics: 1, hasComponents: true, wantExitStatus: scanExitPartial},
		{name: "diagnostic without a usable inventory", diagnostics: 1, wantExitStatus: scanExitFailure},
		{name: "fatal scan error without inventory", err: errors.New("fixture failure"), wantExitStatus: scanExitFailure},
		{name: "scan error with usable inventory is partial", err: errors.New("fixture failure"), hasComponents: true, wantExitStatus: scanExitPartial},
		{name: "error and diagnostics with inventory are partial", err: errors.New("fixture failure"), diagnostics: 1, hasComponents: true, wantExitStatus: scanExitPartial},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := scanExitCode(test.err, test.diagnostics, test.hasComponents); got != test.wantExitStatus {
				t.Fatalf("scanExitCode() = %d, want %d", got, test.wantExitStatus)
			}
		})
	}
}

func TestStructuredDiagnosticExitAfterScope(t *testing.T) {
	for _, test := range []struct {
		name       string
		develop    bool
		excludeDev bool
		impact     string
		want       int
	}{
		{"production unresolved", false, true, inventory.CoverageIncomplete, scanExitPartial},
		{"excluded development unresolved", true, true, inventory.CoverageIncomplete, scanExitComplete},
		{"included development unresolved", true, false, inventory.CoverageIncomplete, scanExitPartial},
		{"informational", false, true, inventory.CoverageNone, scanExitComplete},
	} {
		t.Run(test.name, func(t *testing.T) {
			dependency := &model.DepGraph{Name: "example/library", Develop: test.develop, Diagnostics: []inventory.Diagnostic{{Code: inventory.DiagnosticDependencyVersionUnresolved, Message: "unresolved version", CoverageImpact: test.impact}}}
			root := &model.DepGraph{Project: true, Children: []*model.DepGraph{dependency}}
			result := opensca.TaskResult{Deps: []*model.DepGraph{root}, TaskDiagnostics: []string{}}
			projected := result.ForScope(opensca.DependencyScope{ExcludeDev: test.excludeDev})
			if got := scanExitCode(projected.Error, len(projected.Diagnostics), true); got != test.want {
				t.Fatalf("exit=%d want=%d diagnostics=%v", got, test.want, projected.Diagnostics)
			}
			if len(root.Children) != 1 || len(dependency.Diagnostics) != 1 {
				t.Fatal("scope collection changed original diagnostic evidence")
			}
		})
	}
}
