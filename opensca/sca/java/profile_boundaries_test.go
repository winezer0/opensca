package java

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestProfileReactorSelectionKeepsIndependentAndSharedModules(t *testing.T) {
	base := t.TempDir()
	data := `<project><groupId>g</groupId><artifactId>root</artifactId><version>1</version><modules><module>shared</module></modules><profiles><profile><id>selected</id><modules><module>child</module><module>shared</module></modules></profile></profiles></project>`
	for _, profiles := range [][]string{nil, {"selected"}, {"selected", "!selected"}} {
		ctx := WithConfig(context.Background(), Config{Profiles: profiles})
		root := ReadPomAt(ctx, strings.NewReader(data), filepath.Join(base, "pom.xml"))
		poms := []*Pom{root}
		for _, module := range []string{"shared", "child", "independent"} {
			poms = append(poms, ReadPomAt(ctx, strings.NewReader(`<project><artifactId>`+module+`</artifactId></project>`), filepath.Join(base, module, "pom.xml")))
		}
		got := selectedReactorPoms(ctx, poms)
		want := 3
		if len(profiles) == 1 {
			want = 4
		}
		if len(got) != want {
			t.Fatalf("profiles=%v selected=%d want=%d", profiles, len(got), want)
		}
	}
}

func TestMavenBuildKeepsNativeProfileSelection(t *testing.T) {
	pom := &Pom{Profiles: []Pom{{ID: "one"}, {ID: "two"}}}
	for _, profiles := range [][]string{nil, {"!one"}, {"two", "!one"}} {
		ctx := WithConfig(context.Background(), Config{Profiles: profiles})
		if got := mavenProfileIDs(ctx, pom); !reflect.DeepEqual(got, profiles) {
			t.Fatalf("profiles=%v got=%v", profiles, got)
		}
	}
}

func TestUnknownProfileActivationIsConservativelyIncluded(t *testing.T) {
	data := `<project><groupId>g</groupId><artifactId>root</artifactId><version>1</version><profiles><profile><id>unknown</id><activation><os><version>unavailable</version></os></activation><modules><module>child</module></modules><dependencies><dependency><groupId>g</groupId><artifactId>leaf</artifactId><version>1</version></dependency></dependencies></profile></profiles></project>`
	for _, disabled := range []bool{false, true} {
		cfg := Config{}
		if disabled {
			cfg.Profiles = []string{"!unknown"}
		}
		pom := ReadPom(WithConfig(context.Background(), cfg), strings.NewReader(data))
		want := 1
		if disabled {
			want = 0
		}
		if len(pom.Modules) != want || len(pom.Dependencies) != want || (!disabled && len(pom.Issues) == 0) {
			t.Fatalf("disabled=%t modules=%v dependencies=%v diagnostics=%v", disabled, pom.Modules, pom.Dependencies, pom.Issues)
		}
	}
}

func TestUnknownProfileConditionDoesNotOverrideKnownFalse(t *testing.T) {
	ctx := WithConfig(context.Background(), Config{})
	pom := &Pom{}
	activation := Activation{}
	activation.OS.Version = "unknown"
	activation.Property.Name = "missing-property-for-profile-test"
	match, known := pom.profileActivation(ctx, activation, true)
	if match || !known || len(pom.Issues) != 0 {
		t.Fatalf("unknown AND false must remain inactive: %+v", pom.Issues)
	}
}

func TestProfileActivationDiagnosticsIdentifyIncludedProfiles(t *testing.T) {
	for _, test := range []struct {
		name, activation string
		want             []string
		included         bool
	}{
		{"unknown included", `<os><version>unknown</version></os>`, []string{`profile "target": profile target OS unknown; activation unknown, conservatively included`}, true},
		{"unknown excluded", `<os><version>unknown</version></os><property><name>absent</name></property>`, nil, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			data := `<project><artifactId>app</artifactId><profiles><profile><id>target</id><activation>` + test.activation + `</activation><modules><module>target</module></modules></profile></profiles></project>`
			pom := ReadPom(WithConfig(context.Background(), Config{}), strings.NewReader(data))
			if !reflect.DeepEqual(pom.Issues, test.want) || (len(pom.Modules) > 0) != test.included {
				t.Fatalf("modules=%v diagnostics=%v", pom.Modules, pom.Issues)
			}
		})
	}
}
