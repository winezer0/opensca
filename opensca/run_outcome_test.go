package opensca

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/winezer0/opensca/v4/opensca/model"
	"github.com/winezer0/opensca/v4/opensca/sca"
	"github.com/winezer0/opensca/v4/opensca/settings"
	"github.com/winezer0/scago/inventory"
)

type outcomeProbe struct {
	wait bool
	stop context.CancelFunc
}

func (*outcomeProbe) Language() model.Language { return model.Lan_Java }
func (*outcomeProbe) Filter(path string) bool  { return filepath.Base(path) == "outcome.txt" }
func (p *outcomeProbe) Sca(ctx context.Context, _ *model.File, files []*model.File, callback model.ResCallback) {
	model.AddDiagnostic(ctx, "shared issue")
	root := &model.DepGraph{Vendor: "fixture", Name: "app", Version: "1", Project: true, Issues: []string{"root issue", "shared issue"}}
	leaf := &model.DepGraph{Vendor: "fixture", Name: "leaf", Version: "1", Issues: []string{"leaf issue", "shared issue"}}
	root.AppendChild(leaf)
	callback(files[0], root)
	if p.stop != nil {
		p.stop()
	}
	if p.wait {
		<-ctx.Done()
	}
}

func TestRunTaskFinalizesOutcomesBeforeCleanup(t *testing.T) {
	for _, test := range []struct {
		name   string
		wait   bool
		cancel bool
		want   error
	}{
		{name: "successful task with configured timeout"},
		{name: "deadline retains partial graph and diagnostics", wait: true, want: context.DeadlineExceeded},
		{name: "parent cancellation retains partial graph and diagnostics", wait: true, cancel: true, want: context.Canceled},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "outcome.txt"), []byte("fixture"), 0600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			probe := &outcomeProbe{wait: test.wait}
			if test.cancel {
				probe.stop = cancel
			}
			arg := &TaskArg{DataOrigin: root, Timeout: 1, Sca: []sca.Sca{probe}, Config: settings.Config{Offline: true, CacheDir: t.TempDir()}}
			result := RunTask(ctx, arg)
			if !errors.Is(result.Error, test.want) || result.Arg == nil || result.Arg.DataOrigin != arg.DataOrigin || result.End.Before(result.Start) {
				t.Fatalf("error=%v want=%v arg=%p end=%v start=%v", result.Error, test.want, result.Arg, result.End, result.Start)
			}
			want := []string{"leaf issue", "root issue", "shared issue"}
			if len(result.Deps) != 1 || !reflect.DeepEqual(result.Diagnostics, want) {
				t.Fatalf("graphs=%d diagnostics=%v, want %v", len(result.Deps), result.Diagnostics, want)
			}
			published, err := result.InventoryResult(inventory.Limits{})
			if err != nil || published.Status != inventory.StatusPartial || len(published.Document.Nodes) != 2 {
				t.Fatalf("SDK publication lost native outcome: %+v %v", published, err)
			}
			failed := false
			for _, diagnostic := range published.AllDiagnostics() {
				failed = failed || diagnostic.Code == inventory.DiagnosticExecutionFailed
			}
			if failed != (test.want != nil) {
				t.Fatal("producer cancellation and publication disagree")
			}
		})
	}
}

func TestRunTaskDoesNotInitializeAuditCatalog(t *testing.T) {
	t.Setenv("SCA_VERSION_DIRECTORY_OFFLINE", "not-a-boolean")
	arg := &TaskArg{DataOrigin: t.TempDir(), Config: settings.Config{Offline: true, CacheDir: t.TempDir()}}
	result := RunTask(context.Background(), arg)
	if result.Error != nil || result.Arg == nil || result.Arg.DataOrigin != arg.DataOrigin || result.End.IsZero() || result.End.Before(result.Start) || result.End.After(time.Now()) {
		t.Fatalf("incomplete scan result: %+v", result)
	}
	if _, err := AuditCandidates(context.Background(), arg); err == nil {
		t.Fatal("explicit audit did not validate catalog configuration")
	}
}
