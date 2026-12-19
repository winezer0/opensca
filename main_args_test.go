package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"context"
	"github.com/winezer0/opensca/v3/cmd/config"
	"github.com/winezer0/opensca/v3/opensca/settings"
)

func TestDynamicArgumentOverridesNativeConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name, mode string
		invalid    bool
		offline    bool
	}{
		{name: "off overrides configured build", mode: "off"},
		{name: "on", mode: "on"},
		{name: "auto", mode: "auto"},
		{name: "invalid rejected", mode: "unsupported", invalid: true},
		{name: "offline build off", mode: "off", offline: true},
		{name: "offline build on", mode: "on", offline: true},
		{name: "offline explicit auto", mode: "auto", offline: true},
		{name: "default builds off"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "config.json")
			native := `{"offline":false,"optional":{"dynamic":"on"}}`
			if tc.mode == "" {
				native = `{}`
			}
			if err := os.WriteFile(path, []byte(native), 0600); err != nil {
				t.Fatal(err)
			}
			arguments := []string{"-test.run=^TestCLIArgumentHelper$", "--", "-config", path, fmt.Sprintf("-offline=%t", tc.offline), "-log", filepath.Join(root, "cli.log")}
			if tc.mode != "" {
				arguments = append(arguments, "-dynamic", tc.mode)
			}
			command := exec.Command(os.Args[0], arguments...)
			command.Env = append(os.Environ(), "OPENSCA_TEST_CLI_ARGS=true")
			output, err := command.CombinedOutput()
			if tc.invalid {
				if err == nil || !strings.Contains(string(output), "invalid dynamic mode") {
					t.Fatalf("invalid mode was not rejected: %v %s", err, output)
				}
				return
			}
			mode := tc.mode
			if mode == "" {
				mode = "off"
			}
			want := fmt.Sprintf("effective dynamic=%s offline=%t", mode, tc.offline)
			if err != nil || !strings.Contains(string(output), want) {
				t.Fatalf("CLI configuration: %v %s; want %q", err, output, want)
			}
		})
	}
}

func TestCLIArgumentHelper(t *testing.T) {
	if os.Getenv("OPENSCA_TEST_CLI_ARGS") != "true" {
		return
	}
	separator := -1
	for index, value := range os.Args {
		if value == "--" {
			separator = index
			break
		}
	}
	if separator < 0 {
		t.Fatal("missing argument separator")
	}
	os.Args = append([]string{os.Args[0]}, os.Args[separator+1:]...)
	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)
	if err := args(); err != nil {
		t.Fatal(err)
	}
	ctx, closeResources, err := settings.Assemble(context.Background(), config.Conf().ScanConfig())
	if err != nil {
		t.Fatal(err)
	}
	defer closeResources()
	cfg := settings.From(ctx)
	fmt.Printf("effective dynamic=%s offline=%t\n", cfg.Optional.Dynamic, cfg.Offline)
}
