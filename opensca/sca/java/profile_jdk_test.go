package java

import (
	"context"
	"strings"
	"testing"
)

func TestJDKActivationKnownAndUnknown(t *testing.T) {
	for _, test := range []struct {
		spec, version string
		match, known  bool
	}{
		{"1.8", "1.8.0_402", true, true},
		{"!1.8", "17.0.2", true, true},
		{"zulu64", "zulu64-17", true, true},
		{"[17,22)", "17.0.2", true, true},
		{"[17,22)", "22", false, true},
		{"(,11),[17,22)", "17", true, true},
		{"(,11),[17,22)", "15", false, true},
		{"[1.8,1.9)", "1.8.0_402", true, true},
		{"[17", "17", false, false},
		{"![17", "17", true, false},
		{"[17,22)", "unrecognized-java", false, false},
		{"${jdk.range}", "17", false, false},
		{"[22,17)", "17", false, false},
		{"[garbage,22)", "17", false, false},
		{strings.Repeat("!", 10001) + "[17", "17", true, false},
	} {
		t.Run(test.spec+"/"+test.version, func(t *testing.T) {
			match, known := matchJDK(test.spec, test.version)
			if match != test.match || known != test.known {
				t.Fatalf("got (%t,%t), want (%t,%t)", match, known, test.match, test.known)
			}
		})
	}
}

func TestUnknownJDKIncludesDependenciesAndModulesUnlessDisabled(t *testing.T) {
	for _, profiles := range [][]string{nil, {"!unknown"}} {
		ctx := WithConfig(context.Background(), Config{JDK: "17", Profiles: profiles})
		p := ReadPom(ctx, strings.NewReader(`<project><artifactId>app</artifactId><profiles><profile><id>unknown</id><activation><jdk>[17</jdk></activation><modules><module>child</module></modules><dependencies><dependency><groupId>g</groupId><artifactId>leaf</artifactId><version>1</version></dependency></dependencies></profile></profiles></project>`))
		want := 1
		if len(profiles) > 0 {
			want = 0
		}
		if len(p.Dependencies) != want || len(p.Modules) != want || len(p.Issues) != want {
			t.Fatalf("profiles=%v modules=%v dependencies=%v issues=%v", profiles, p.Modules, p.Dependencies, p.Issues)
		}
	}
}
