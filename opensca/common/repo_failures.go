package common

import (
	"context"
	"slices"
	"sync"

	"github.com/winezer0/scago/inventory"
)

type repositoryFailuresKey struct{}

// RepositoryFailures retains safe typed failure codes for one metadata lookup.
// The owner publishes them only if every fallback route fails.
type RepositoryFailures struct {
	mu    sync.Mutex
	codes []string
}

// WithRepositoryFailures isolates observations from other concurrent lookups.
func WithRepositoryFailures(ctx context.Context) (context.Context, *RepositoryFailures) {
	failures := &RepositoryFailures{}
	return context.WithValue(ctx, repositoryFailuresKey{}, failures), failures
}

func recordRepositoryFailure(ctx context.Context, err error) {
	if failures, ok := ctx.Value(repositoryFailuresKey{}).(*RepositoryFailures); ok {
		code := inventory.MetadataFailureCode(err)
		failures.mu.Lock()
		defer failures.mu.Unlock()
		if !slices.Contains(failures.codes, code) {
			failures.codes = append(failures.codes, code)
		}
	}
}

// Codes returns an independent snapshot without URLs, credentials or bodies.
func (failures *RepositoryFailures) Codes() []string {
	failures.mu.Lock()
	defer failures.mu.Unlock()
	return slices.Clone(failures.codes)
}
