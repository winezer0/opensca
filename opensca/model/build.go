package model

import (
	"context"
	"fmt"

	"github.com/winezer0/opensca/v3/opensca/common"
)

const (
	buildFallback = "external dependency resolution failed for %s: %v; using available static data; coverage may be incomplete"
	buildRequired = "build=on requirement not met for %s: %v; retaining available dependency data"
)

// RecordBuildFailure reports an external resolution failure without discarding data.
func RecordBuildFailure(ctx context.Context, tool string, err error) {
	format := buildFallback
	if common.Execution(ctx).Optional.Build == common.BuildOn {
		format = buildRequired
	}
	AddDiagnostic(ctx, fmt.Sprintf(format, tool, err))
}
