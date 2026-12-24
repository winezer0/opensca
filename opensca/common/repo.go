package common

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/winezer0/opensca/v3/opensca/logs"
	"github.com/winezer0/scago/dependencycache"
	"github.com/winezer0/scago/inventory"
)

// RepositoryClient executes a checked HTTP request and owns redirect behavior.
type RepositoryClient interface {
	Do(*http.Request) (*http.Response, error)
}

type RepoConfig struct {
	ID       string `json:"id,omitempty"`
	Url      string `json:"url"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// ErrRepositoryHostUnavailable means task routing skipped a previously failed host.
// It is distinct from artifact, HTTP and document failures and is not retried.
var ErrRepositoryHostUnavailable = errors.New("repository host unavailable for this scan")

func TrimRepo(repos ...RepoConfig) []RepoConfig {
	var newRepos []RepoConfig
	for _, repo := range repos {
		if repo.Url != "" {
			newRepos = append(newRepos, repo)
		}
	}
	return newRepos
}

// DownloadUrlFromRepos tries repositories in order until consume accepts a response.
// HTTP, URL, transport and consumer errors permit fallback. Cancellation stops
// further attempts. The response body is closed before the next repository is tried.
// Each repository has a shared 30-second budget including at most one retry,
// backoff, headers and body consumption. Parent cancellation stops the sequence.
// Nil ctx uses Background; nil client uses HttpDownloadClient. No client is mutated.
func DownloadUrlFromRepos(ctx context.Context, client RepositoryClient, route string, consume func(RepoConfig, io.Reader) error, repos ...RepoConfig) bool {
	if ctx == nil {
		ctx = context.Background()
	}
	if client == nil {
		client = HttpDownloadClient
	}
	seen := make(map[string]bool)
	for _, repo := range repos {
		if ctx.Err() != nil {
			return false
		}
		if repo.Url == "" || seen[repo.Url] {
			continue
		}
		seen[repo.Url] = true
		if err := consumeRepository(ctx, client, route, consume, repo); err != nil {
			recordRepositoryFailure(ctx, err)
			if errors.Is(err, ErrRepositoryHostUnavailable) {
				continue
			}
			logs.From(ctx).Warnf(repositoryFailureLog, repositoryEndpoint(repo.Url, route), repositoryErrorKind(err))
			continue
		}
		return ctx.Err() == nil
	}
	return false
}

const (
	repositoryAttemptTimeout  = 30 * time.Second
	repositoryErrorDrainBytes = 64 * 1024
)

func consumeRepository(ctx context.Context, client RepositoryClient, route string, consume func(RepoConfig, io.Reader) error, repo RepoConfig) error {
	ctx, cancel := context.WithTimeout(ctx, repositoryAttemptTimeout)
	defer cancel()

	return retryRepository(ctx, client, route, consume, repo)
}

func requestRepository(ctx context.Context, client RepositoryClient, route string, consume func(RepoConfig, io.Reader) error, repo RepoConfig) repositoryAttempt {
	address := repositoryAddress(repo.Url, route)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return repositoryAttempt{err: err}
	}
	if repo.Username != "" || repo.Password != "" {
		request.SetBasicAuth(repo.Username, repo.Password)
	}
	trace := newRepositoryTrace()
	request = request.WithContext(trace.context(request.Context()))
	result := repositoryAttempt{}
	defer func() { trace.log(ctx, request.URL, &result) }()
	response, err := client.Do(request)
	if response != nil && response.Body != nil {
		defer closeRepositoryResponse(ctx, response)
	}
	if err != nil {
		result.err, result.retry = err, retryableRepositoryError(err) && !errors.Is(err, dependencycache.ErrCooldown)
		return result
	}
	if outcome := response.Header.Get(dependencycache.OutcomeHeader); outcome != "" {
		logs.From(ctx).Debugf(dependencycache.OutcomeLog, repositoryEndpoint(repo.Url, route), outcome)
	}
	result.status = response.StatusCode
	if response.StatusCode != http.StatusOK {
		result.err = inventory.MetadataHTTPError{Status: response.StatusCode}
		result.retry = retryableRepositoryStatus(response.StatusCode) && response.Header.Get(dependencycache.OutcomeHeader) != dependencycache.OutcomeCooldown
		result.delay = repositoryRetryAfter(response.Header.Get("Retry-After"), time.Now())
		return result
	}
	if err := ctx.Err(); err != nil {
		result.err = err
		return result
	}
	if consume != nil {
		reader := &repositoryReader{Reader: response.Body}
		err := consume(repo, reader)
		result.read = reader.duration
		if err != nil {
			result.err = err
			result.retry = reader.err != nil && retryableRepositoryError(reader.err)
			return result
		}
	}
	result.err = ctx.Err()
	return result
}

func closeRepositoryResponse(ctx context.Context, response *http.Response) {
	// Small HTTP error pages must reach EOF before closing to reuse the connection.
	// Bound cleanup by both size and the existing request deadline; large bodies
	// are closed directly and never postpone fallback merely to preserve a socket.
	if response.StatusCode != http.StatusOK && response.ContentLength <= repositoryErrorDrainBytes {
		if _, err := io.Copy(io.Discard, io.LimitReader(response.Body, repositoryErrorDrainBytes)); err != nil && ctx.Err() == nil {
			logs.From(ctx).Warn(err)
		}
	}
	if err := response.Body.Close(); err != nil {
		logs.From(ctx).Warn(err)
	}
}
