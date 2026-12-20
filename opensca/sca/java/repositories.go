package java

import (
	"fmt"
	"strings"

	"github.com/winezer0/opensca/v3/opensca/common"
)

// Repository preserves Maven routing identity and release/snapshot policy.
// Credentials belong to task settings and are resolved only at request time.
type Repository struct {
	ID       string `xml:"id"`
	URL      string `xml:"url"`
	Releases struct {
		Enabled *bool `xml:"enabled"`
	} `xml:"releases"`
	Snapshots struct {
		Enabled *bool `xml:"enabled"`
	} `xml:"snapshots"`
}

func (r Repository) allows(version string) bool {
	enabled := r.Releases.Enabled
	if isMutableSnapshot(version) || mavenBaseVersion(version) != version {
		enabled = r.Snapshots.Enabled
	}
	return enabled == nil || *enabled
}

func repositoryPathKey(repositories []Repository) string {
	var key strings.Builder
	for _, repository := range repositories {
		key.WriteString(fmt.Sprintf("%q:%q:%s:%s;", repository.ID, repository.URL, repositoryPolicyKey(repository.Releases.Enabled), repositoryPolicyKey(repository.Snapshots.Enabled)))
	}
	return key.String()
}

func repositoryPolicyKey(enabled *bool) string {
	if enabled == nil {
		return "default"
	}
	if *enabled {
		return "enabled"
	}
	return "disabled"
}

type mavenRepositoryPathKey struct{}

func mergeMavenRepositoryPath(groups ...[]Repository) []Repository {
	var repositories []Repository
	seen := map[string]bool{}
	for _, group := range groups {
		for _, repository := range group {
			repository.ID = strings.TrimSpace(repository.ID)
			repository.URL = strings.TrimSpace(repository.URL)
			key := repository.ID
			if key == "" {
				key = repository.URL
			}
			if repository.URL != "" && !seen[key] {
				seen[key] = true
				repositories = append(repositories, repository)
			}
		}
	}
	return repositories
}

func repositoryConfigs(version string, repositories []Repository) []common.RepoConfig {
	var configs []common.RepoConfig
	for _, repository := range repositories {
		if repository.allows(version) {
			configs = append(configs, common.RepoConfig{ID: repository.ID, Url: repository.URL})
		}
	}
	return configs
}
