package common

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/winezer0/opensca/v3/opensca/logs"
)

type RepoConfig struct {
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

func DownloadUrlFromRepos(ctx context.Context, client *http.Client, route string, do func(repo RepoConfig, r io.Reader) error, repos ...RepoConfig) bool {
	if ctx == nil {
		ctx = context.Background()
	}
	if client == nil {
		client = HttpDownloadClient
	}

	repoSet := map[string]bool{}

	for _, repo := range repos {

		if repo.Url == "" {
			continue
		}
		if repoSet[repo.Url] {
			continue
		}
		repoSet[repo.Url] = true

		url := fmt.Sprintf("%s/%s", strings.TrimRight(repo.Url, "/"), strings.TrimLeft(route, "/"))
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			logs.Warn(err)
			return false
		}

		if repo.Username+repo.Password != "" {
			req.SetBasicAuth(repo.Username, repo.Password)
		}

		resp, err := client.Do(req)
		if err != nil {
			if resp != nil && resp.Body != nil {
				resp.Body.Close()
			}
			logs.Warn(err)
			if ctx.Err() != nil {
				return false
			}
			continue
		}

		if resp.StatusCode != http.StatusOK {
			logs.Warnf("%d %s", resp.StatusCode, url)
			resp.Body.Close()
			if ctx.Err() != nil {
				return false
			}
			continue
		}

		logs.Debugf("%d %s", resp.StatusCode, url)
		var consumeErr error
		if do != nil {
			consumeErr = do(repo, resp.Body)
		}
		resp.Body.Close()
		if consumeErr != nil {
			logs.Warn(consumeErr)
			if ctx.Err() != nil {
				return false
			}
			continue
		}
		return true

	}
	return false
}
