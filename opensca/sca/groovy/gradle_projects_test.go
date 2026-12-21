package groovy

import (
	"reflect"
	"testing"
)

func TestGradleProjectLayout(t *testing.T) {
	for _, test := range []struct {
		name, source string
		dirs         map[string]string
		issues       int
	}{
		{"Groovy nested", "include ':api', ':shared:core'", map[string]string{":": "repo", ":api": "repo/api", ":shared": "repo/shared", ":shared:core": "repo/shared/core"}, 0},
		{"Kotlin remapping", "include(\":core\")\nproject(\":core\").projectDir = file(\"modules/core\")", map[string]string{":": "repo", ":core": "repo/modules/core"}, 0},
		{"traversal rejected", "include(':core')\nproject(':core').projectDir = file('../outside')", map[string]string{":": "repo"}, 1},
		{"dynamic include", "include(target)", map[string]string{":": "repo"}, 1},
		{"dynamic directory", "include(':core')\nproject(':core').projectDir = file(target)", map[string]string{":": "repo"}, 1},
		{"not a path", "include(':../outside')", map[string]string{":": "repo"}, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			in := gradleInputs{"repo/settings.gradle.kts": test.source}
			layout := in.projectLayout("repo/app/build.gradle.kts")
			if !reflect.DeepEqual(layout.directories, test.dirs) || len(layout.issues) != test.issues {
				t.Fatalf("layout=%+v", layout)
			}
		})
	}
}
