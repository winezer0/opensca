package opensca

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/winezer0/opensca/v3/opensca/logs"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/opensca/v3/opensca/sca"
	"github.com/winezer0/opensca/v3/opensca/settings"
)

type isolationProbe struct {
	id      string
	started chan<- struct{}
	release <-chan struct{}
}

func (*isolationProbe) Language() model.Language { return model.Lan_Java }
func (*isolationProbe) Filter(path string) bool  { return filepath.Base(path) == "isolation.probe" }
func (p *isolationProbe) Sca(ctx context.Context, _ *model.File, files []*model.File, callback model.ResCallback) {
	p.started <- struct{}{}
	select {
	case <-p.release:
	case <-ctx.Done():
		return
	}
	logs.From(ctx).Info("owner=" + p.id)
	model.AddDiagnostic(ctx, "owner="+p.id)
	callback(files[0], &model.DepGraph{Name: p.id, Version: "1"})
}

func TestRunTasksExecuteConcurrentlyWithOwnedLogsAndDiagnostics(t *testing.T) {
	started, release := make(chan struct{}, 2), make(chan struct{})
	var wg sync.WaitGroup
	results := make([]TaskResult, 2)
	args := make([]*TaskArg, 2)
	for i := range results {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "isolation.probe"), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
		id := fmt.Sprint(i)
		arg := &TaskArg{DataOrigin: root, Sca: []sca.Sca{&isolationProbe{id: id, started: started, release: release}}, Config: settings.Config{Offline: true, CacheDir: t.TempDir()}}
		arg.Log = func(_ logs.Level, f string, v ...any) {
			message := fmt.Sprintf(f, v...)
			if strings.HasPrefix(message, "owner=") && message != "owner="+id {
				t.Errorf("foreign task log: %s", message)
			}
		}
		args[i] = arg
		wg.Add(1)
		go func(i int) { defer wg.Done(); results[i] = RunTask(context.Background(), args[i]) }(i)
	}
	concurrent := true
	for range results {
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			concurrent = false
		}
	}
	close(release)
	wg.Wait()
	if !concurrent {
		t.Fatal("tasks serialized before parser execution")
	}
	for i, result := range results {
		want := "owner=" + fmt.Sprint(i)
		if result.Error != nil || len(result.Diagnostics) != 1 || result.Diagnostics[0] != want || result.Arg == args[i] {
			t.Fatalf("task %d lost ownership: error=%v diagnostics=%v", i, result.Error, result.Diagnostics)
		}
	}
}
