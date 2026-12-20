package common

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/winezer0/opensca/v3/opensca/logs"
)

type RepoConfig struct {
	ID       string `json:"id,omitempty"`
	Url      string `json:"url"`
	Username string `json:"username"`
	Password string `json:"password"`
}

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
// Each attempt has a 30-second deadline covering headers and body consumption;
// attempt expiry permits fallback, while parent cancellation stops the sequence.
// Nil ctx uses Background; nil client uses HttpDownloadClient. No client is mutated.
func DownloadUrlFromRepos(ctx context.Context, client *http.Client, route string, consume func(RepoConfig, io.Reader) error, repos ...RepoConfig) bool {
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
			logs.Warn(err)
			continue
		}
		return ctx.Err() == nil
	}
	return false
}

const repositoryStatusError = "repository returned HTTP %d: %s"
const repositoryAttemptTimeout = 30 * time.Second

func consumeRepository(ctx context.Context, client *http.Client, route string, consume func(RepoConfig, io.Reader) error, repo RepoConfig) error {
	ctx, cancel := context.WithTimeout(ctx, repositoryAttemptTimeout)
	defer cancel()

	address := fmt.Sprintf("%s/%s", strings.TrimRight(repo.Url, "/"), strings.TrimLeft(route, "/"))
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	if repo.Username != "" || repo.Password != "" {
		request.SetBasicAuth(repo.Username, repo.Password)
	}
	response, err := client.Do(request)
	if response != nil && response.Body != nil {
		defer func() {
			if err := response.Body.Close(); err != nil {
				logs.Warn(err)
			}
		}()
	}
	if err != nil {
		return err
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf(repositoryStatusError, response.StatusCode, request.URL.Redacted())
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if consume != nil {
		if err := consume(repo, response.Body); err != nil {
			return err
		}
	}
	return ctx.Err()
}
