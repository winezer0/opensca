package java

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/winezer0/opensca/v3/opensca/common"
)

// DownloadPomFromRepo downloads and consumes the first accepted Maven POM.
// Mutable snapshots try the base filename, then metadata and its POM from the
// same repository. Errors permit the next repository; cancellation stops work.
// Consume must be nonnil and reject invalid data. True means it accepted a POM.
// Native routes retain settings policy. Explicit public audit fallback follows
// those routes for releases only; offline mode makes no network requests.
func DownloadPomFromRepo(ctx context.Context, dep PomDependency, consume func(io.Reader) error, repos ...common.RepoConfig) bool {
	if ctx == nil {
		ctx = context.Background()
	}
	if consume == nil || !validMavenCoordinates(dep) || mavenOffline(ctx) {
		return false
	}
	repos = effectiveMavenRepositories(ctx, dep, repos)
	if !isMutableSnapshot(dep.Version) {
		return downloadMavenPOM(ctx, dep, dep.Version, consume, repos...)
	}
	// A SNAPSHOT is a multi-file repository transaction. Complete one repository
	// before the next; never use one repository's metadata to address another.
	seen := make(map[string]bool)
	for _, repo := range repos {
		if ctx.Err() != nil {
			return false
		}
		if repo.Url == "" || seen[repo.Url] {
			continue
		}
		seen[repo.Url] = true
		if downloadSnapshotRepository(ctx, dep, consume, repo) {
			return true
		}
	}
	return false
}

func mavenOffline(ctx context.Context) bool {
	if common.Execution(ctx).Offline {
		return true
	}
	state := settingsState(ctx)
	return state != nil && state.model.Offline != nil && *state.model.Offline
}

func downloadSnapshotRepository(ctx context.Context, dep PomDependency, consume func(io.Reader) error, repo common.RepoConfig) bool {
	if downloadMavenPOM(ctx, dep, dep.Version, consume, repo) {
		return true
	}
	var selected string
	ok := common.DownloadUrlFromRepos(ctx, mavenRepositoryClient(ctx), mavenArtifactDirectory(dep)+"/maven-metadata.xml", func(_ common.RepoConfig, reader io.Reader) error {
		var err error
		selected, err = snapshotPOMVersion(reader, dep)
		return err
	}, repo)
	if !ok {
		return false
	}
	// Metadata is fully consumed and closed before the selected POM is requested.
	return downloadMavenPOM(ctx, dep, selected, consume, repo)
}

func downloadMavenPOM(ctx context.Context, dep PomDependency, version string, consume func(io.Reader) error, repos ...common.RepoConfig) bool {
	route := mavenArtifactDirectory(dep) + "/" + url.PathEscape(fmt.Sprintf("%s-%s.pom", dep.ArtifactId, version))
	return common.DownloadUrlFromRepos(ctx, mavenRepositoryClient(ctx), route, func(_ common.RepoConfig, reader io.Reader) error { return consume(reader) }, repos...)
}

func mavenArtifactDirectory(dep PomDependency) string {
	groups := strings.Split(dep.GroupId, ".")
	for i, group := range groups {
		groups[i] = url.PathEscape(group)
	}
	return fmt.Sprintf("%s/%s/%s", strings.Join(groups, "/"), url.PathEscape(dep.ArtifactId), url.PathEscape(mavenBaseVersion(dep.Version)))
}
