package model

import (
	"context"
	"errors"
	"fmt"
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

func TestBuildRetainsDevelopmentIncomingReferences(t *testing.T) {
	for _, developmentFirst := range []bool{true, false} {
		t.Run(fmt.Sprint(developmentFirst), func(t *testing.T) {
			root := &DepGraph{Name: "app"}
			development := &DepGraph{Name: "tests", Develop: true}
			production := &DepGraph{Name: "production"}
			shared := &DepGraph{Name: "shared"}
			leaf := &DepGraph{Name: "leaf"}
			if developmentFirst {
				root.AppendChild(development)
				root.AppendChild(production)
			} else {
				root.AppendChild(production)
				root.AppendChild(development)
			}
			development.AppendChild(shared)
			production.AppendChild(shared)
			shared.AppendChild(leaf)
			development.Declarations = []DependencyDeclaration{{Target: shared, Version: "1", Scope: "test"}}
			root.Build(false, Lan_Java)
			if !development.Develop || production.Develop || shared.Develop || leaf.Develop {
				t.Fatal("shared production reachability changed development classification")
			}
			if len(development.Children) != 1 || development.Children[0] != shared || len(shared.Parents) != 2 {
				t.Fatal("Build discarded a real development incoming reference")
			}
			if development.Declarations[0].Target != development.Children[0] {
				t.Fatal("Build orphaned the original declaration")
			}
			root.Build(false, Lan_Java)
			if len(development.Children) != 1 || len(shared.Parents) != 2 {
				t.Fatal("rebuilding changed dependency references")
			}
		})
	}
}
