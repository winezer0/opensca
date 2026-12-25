package java

import (
	"context"
	"encoding/xml"
	"fmt"
	"github.com/winezer0/scago/versionaudit/mavenversion"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/winezer0/opensca/v3/opensca/common"
)

const (
	maxMavenCatalogBytes    = 16 << 20
	invalidMavenCatalogSize = "invalid Maven version metadata size"
	invalidMavenCatalog     = "invalid Maven version metadata"
)

type mavenCatalogResult struct {
	versions  []string
	available bool
}
type mavenVersionCatalog struct {
	ctx     context.Context
	entries map[string]mavenCatalogResult
}

func (catalog *mavenVersionCatalog) versions(request mavenRequirement) ([]string, bool) {
	dep := request.dependency
	probe := dep
	probe.Version = "0"
	if !validMavenCoordinates(probe) {
		return nil, false
	}
	key := dep.GroupId + ":" + dep.ArtifactId + ";" + repositoryPathKey(request.repositories)
	if cached, ok := catalog.entries[key]; ok {
		return cached.versions, cached.available
	}
	ctx := context.WithValue(catalog.ctx, mavenRepositoryPathKey{}, request.repositories)
	result := mavenCatalogResult{}
	if path, err := localRepository(ctx); err == nil {
		files, err := filepath.Glob(filepath.Join(path, filepath.FromSlash(strings.ReplaceAll(dep.GroupId, ".", "/")), dep.ArtifactId, "maven-metadata*.xml"))
		if err == nil {
			for _, file := range files {
				catalog.readLocal(file, dep, &result)
			}
		}
	}
	// Repository clients enforce offline after checking the download cache.
	// Skipping them here would discard metadata already available locally.
	if ctx.Err() == nil {
		catalog.readRepositories(ctx, request, &result)
	}
	catalog.entries[key] = result
	return result.versions, result.available
}

func (catalog *mavenVersionCatalog) readLocal(path string, dep PomDependency, result *mavenCatalogResult) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()
	versions, err := readMavenCatalog(file, dep)
	if err == nil {
		result.versions = append(result.versions, versions...)
		result.available = true
	}
}

func (catalog *mavenVersionCatalog) readRepositories(ctx context.Context, request mavenRequirement, result *mavenCatalogResult) {
	dep := request.dependency
	// Query each final repository once while retaining its release/snapshot
	// policy. Metadata requests use exactly the same mirror/auth/client path.
	allowed := map[string]map[bool]bool{}
	var repositories []common.RepoConfig
	for _, snapshot := range []bool{false, true} {
		version := "0"
		if snapshot {
			version = "0-SNAPSHOT"
		}
		probe := dep
		probe.Version = version
		for _, repository := range effectiveMavenRepositories(ctx, probe, repositoryConfigs(version, request.repositories)) {
			if allowed[repository.Url] == nil {
				allowed[repository.Url] = map[bool]bool{}
				repositories = append(repositories, repository)
			}
			allowed[repository.Url][snapshot] = true
		}
	}
	// Snapshot-only native routes must also precede audit release fallbacks.
	var nativeRepositories, auditRepositories []common.RepoConfig
	for _, repository := range repositories {
		if repository.ID == auditPublicRepositoryID {
			auditRepositories = append(auditRepositories, repository)
		} else {
			nativeRepositories = append(nativeRepositories, repository)
		}
	}
	route := strings.ReplaceAll(dep.GroupId, ".", "/") + "/" + dep.ArtifactId + "/maven-metadata.xml"
	for _, repository := range append(nativeRepositories, auditRepositories...) {
		if repository.ID == auditPublicRepositoryID && result.available {
			continue
		}
		if ctx.Err() != nil {
			return
		}
		common.DownloadUrlFromRepos(ctx, mavenRepositoryClient(ctx), route, func(_ common.RepoConfig, reader io.Reader) error {
			versions, err := readMavenCatalog(reader, dep)
			if err != nil {
				return err
			}
			result.available = true
			for _, version := range versions {
				if allowed[repository.Url][isMutableSnapshot(version)] {
					result.versions = append(result.versions, version)
				}
			}
			return nil
		}, repository)
	}
}

func readMavenCatalog(reader io.Reader, dep PomDependency) ([]string, error) {
	data, err := io.ReadAll(io.LimitReader(reader, maxMavenCatalogBytes+1))
	if err != nil || len(data) > maxMavenCatalogBytes {
		return nil, fmt.Errorf(invalidMavenCatalogSize)
	}
	var metadata struct {
		XMLName  xml.Name `xml:"metadata"`
		Group    string   `xml:"groupId"`
		Artifact string   `xml:"artifactId"`
		Versions []string `xml:"versioning>versions>version"`
	}
	if xml.Unmarshal(data, &metadata) != nil || metadata.Group != "" && metadata.Group != dep.GroupId || metadata.Artifact != "" && metadata.Artifact != dep.ArtifactId {
		return nil, fmt.Errorf(invalidMavenCatalog)
	}
	var valid []string
	for _, version := range metadata.Versions {
		if (mavenversion.Constraints{}).Matches(version) {
			valid = append(valid, version)
		}
	}
	return valid, nil
}
