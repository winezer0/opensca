package java

import (
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
)

const (
	snapshotSuffix          = "-SNAPSHOT"
	snapshotMissingPOMError = "Maven snapshot metadata has no downloadable POM"
	snapshotIdentityError   = "Maven snapshot metadata does not match %s"
	snapshotPOMExtension    = "pom"
	snapshotTimestampLayout = "20060102.150405"
)

var timestampedSnapshot = regexp.MustCompile(`^(.+)-([0-9]{8}\.[0-9]{6})-([0-9]+)$`)

func isMutableSnapshot(version string) bool {
	return strings.HasSuffix(strings.ToUpper(version), snapshotSuffix)
}

// mavenBaseVersion leaves pinned timestamps in filenames, not directory names.
func mavenBaseVersion(version string) string {
	parts := timestampedSnapshot.FindStringSubmatch(version)
	if len(parts) == 0 {
		return version
	}
	if _, err := time.Parse(snapshotTimestampLayout, parts[2]); err != nil {
		return version
	}
	return parts[1] + snapshotSuffix
}

func snapshotPOMVersion(reader io.Reader, dep PomDependency) (string, error) {
	if !isMutableSnapshot(dep.Version) {
		return "", fmt.Errorf("%s", snapshotMissingPOMError)
	}
	var metadata struct {
		XMLName  xml.Name `xml:"metadata"`
		Group    string   `xml:"groupId"`
		Artifact string   `xml:"artifactId"`
		Version  string   `xml:"version"`
		Versions []struct {
			Extension  string `xml:"extension"`
			Classifier string `xml:"classifier"`
			Value      string `xml:"value"`
			Updated    string `xml:"updated"`
		} `xml:"versioning>snapshotVersions>snapshotVersion"`
		Timestamp   string `xml:"versioning>snapshot>timestamp"`
		BuildNumber string `xml:"versioning>snapshot>buildNumber"`
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		return "", err
	}
	if err := xml.Unmarshal(data, &metadata); err != nil {
		return "", err
	}
	if (strings.TrimSpace(metadata.Group) != "" && strings.TrimSpace(metadata.Group) != dep.GroupId) || (strings.TrimSpace(metadata.Artifact) != "" && strings.TrimSpace(metadata.Artifact) != dep.ArtifactId) || (strings.TrimSpace(metadata.Version) != "" && strings.TrimSpace(metadata.Version) != dep.Version) {
		return "", fmt.Errorf(snapshotIdentityError, dep.GAV())
	}
	var version, updated string
	for _, item := range metadata.Versions {
		item.Extension, item.Value, item.Updated = strings.TrimSpace(item.Extension), strings.TrimSpace(item.Value), strings.TrimSpace(item.Updated)
		if item.Extension != snapshotPOMExtension || strings.TrimSpace(item.Classifier) != "" || !validSnapshotCandidate(item.Value, dep.Version) {
			continue
		}
		if version == "" || item.Updated > updated {
			version, updated = item.Value, item.Updated
		}
	}
	if version != "" {
		return version, nil
	}
	// Legacy metadata has no per-extension entry; derive its timestamped filename.
	version = dep.Version[:len(dep.Version)-len(snapshotSuffix)] + "-" + strings.TrimSpace(metadata.Timestamp) + "-" + strings.TrimSpace(metadata.BuildNumber)
	if validSnapshotCandidate(version, dep.Version) {
		return version, nil
	}
	return "", fmt.Errorf("%s", snapshotMissingPOMError)
}

func validSnapshotCandidate(version, base string) bool {
	if !isMutableSnapshot(base) || strings.ContainsAny(version, `/\:$?#%`) {
		return false
	}
	canonical := base[:len(base)-len(snapshotSuffix)] + snapshotSuffix
	return version != canonical && mavenBaseVersion(version) == canonical
}
