package model

import (
	"context"
	"errors"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/common"
)

func TestBuildFailureDiagnostic(t *testing.T) {
	for _, tc := range []struct {
		mode common.BuildMode
		want string
	}{
		{common.BuildAuto, "external dependency resolution failed for fixture: unavailable; using available static data; coverage may be incomplete"},
		{common.BuildOn, "build=on requirement not met for fixture: unavailable; retaining available dependency data"},
	} {
		t.Run(string(tc.mode), func(t *testing.T) {
			ctx := common.WithRuntime(context.Background(), common.TaskRuntime{Optional: common.ExecutionOptions{Build: tc.mode}})
			ctx, issues := WithDiagnostics(ctx)
			RecordBuildFailure(ctx, "fixture", errors.New("unavailable"))
			RecordBuildFailure(ctx, "fixture", errors.New("unavailable"))
			got := issues.List()
			if len(got) != 1 || got[0] != tc.want {
				t.Fatalf("diagnostics=%v", got)
			}
		})
	}
}
