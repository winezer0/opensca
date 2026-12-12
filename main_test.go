package main

import (
	"errors"
	"testing"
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
