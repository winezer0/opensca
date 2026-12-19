package java

import (
	"strings"
	"testing"
)

func TestSnapshotMetadataSelectsPOMVersion(t *testing.T) {
	dep := PomDependency{GroupId: "fixture", ArtifactId: "library", Version: "1.0-SNAPSHOT"}
	for _, test := range []struct{ name, data, want string }{
		{name: "POM independent of lastUpdated", data: snapshotFixtureMetadata, want: "1.0-20261219.110000-2"},
		{name: "lastUpdated absent", data: strings.Replace(snapshotFixtureMetadata, "<lastUpdated>20261219120000</lastUpdated>", "", 1), want: "1.0-20261219.110000-2"},
		{name: "legacy timestamp", data: `<metadata><versioning><snapshot><timestamp>20261219.110000</timestamp><buildNumber>2</buildNumber></snapshot></versioning></metadata>`, want: "1.0-20261219.110000-2"},
		{name: "metadata whitespace", data: strings.NewReplacer("<groupId>fixture</groupId>", "<groupId> fixture </groupId>", "<extension>pom</extension>", "<extension> pom </extension>").Replace(snapshotFixtureMetadata), want: "1.0-20261219.110000-2"},
		{name: "invalid XML", data: `<metadata><versioning>`},
		{name: "wrong root", data: `<project><versioning/></project>`},
		{name: "wrong group", data: strings.Replace(snapshotFixtureMetadata, "<groupId>fixture</groupId>", "<groupId>other</groupId>", 1)},
		{name: "wrong artifact", data: strings.Replace(snapshotFixtureMetadata, "<artifactId>library</artifactId>", "<artifactId>other</artifactId>", 1)},
		{name: "wrong base version", data: strings.Replace(snapshotFixtureMetadata, "<version>1.0-SNAPSHOT</version>", "<version>2.0-SNAPSHOT</version>", 1)},
		{name: "only JAR", data: `<metadata><versioning><snapshotVersions><snapshotVersion><extension>jar</extension><value>1.0-20261219.110000-2</value></snapshotVersion></snapshotVersions></versioning></metadata>`},
		{name: "only classified POM", data: `<metadata><versioning><snapshotVersions><snapshotVersion><extension>pom</extension><classifier>sources</classifier><value>1.0-20261219.110000-2</value></snapshotVersion></snapshotVersions></versioning></metadata>`},
		{name: "missing legacy build number", data: `<metadata><versioning><snapshot><timestamp>20261219.110000</timestamp></snapshot></versioning></metadata>`},
		{name: "wrong version prefix", data: strings.ReplaceAll(snapshotFixtureMetadata, "1.0-20261219.110000-2", "2.0-20261219.110000-2")},
		{name: "path traversal", data: strings.ReplaceAll(snapshotFixtureMetadata, "1.0-20261219.110000-2", "../../other")},
		{name: "invalid timestamp", data: strings.ReplaceAll(snapshotFixtureMetadata, "1.0-20261219.110000-2", "1.0-20260230.110000-2")},
		{name: "encoded path", data: strings.ReplaceAll(snapshotFixtureMetadata, "1.0-20261219.110000-2", "1.0-%2f20261219.110000-2")},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := snapshotPOMVersion(strings.NewReader(test.data), dep)
			if got != test.want || (err != nil) != (test.want == "") {
				t.Fatalf("version=%q err=%v; want %q", got, err, test.want)
			}
		})
	}
	if _, err := snapshotPOMVersion(strings.NewReader(snapshotFixtureMetadata), PomDependency{Version: "1"}); err == nil {
		t.Fatal("non-snapshot accepted as snapshot metadata")
	}
}

func TestMavenBaseVersion(t *testing.T) {
	for _, test := range []struct{ version, want string }{
		{"1.0", "1.0"}, {"1.0-SNAPSHOT", "1.0-SNAPSHOT"}, {"1.0-20261219.110000-2", "1.0-SNAPSHOT"}, {"1.0-RC-20261219.110000-12", "1.0-RC-SNAPSHOT"}, {"1.0-20260230.110000-2", "1.0-20260230.110000-2"},
	} {
		t.Run(test.version, func(t *testing.T) {
			if got := mavenBaseVersion(test.version); got != test.want {
				t.Fatalf("base=%q want=%q", got, test.want)
			}
		})
	}
}
