package java

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/model"
)

func TestStaticProfilesIgnoreAuditHostEnvironment(t *testing.T) {
	const data = "<project><artifactId>app</artifactId><profiles>" +
		"<profile><id>jdk</id><activation><jdk>99</jdk></activation><modules><module>jdk-module</module></modules></profile>" +
		"<profile><id>os</id><activation><os><family>windows</family><arch>impossible-arch</arch></os></activation><modules><module>os-module</module></modules></profile>" +
		"<profile><id>env</id><activation><property><name>env.OPENSCA_PROFILE_TARGET</name><value>target</value></property></activation><modules><module>env-module</module></modules></profile>" +
		"<profile><id>file</id><activation><file><exists>marker</exists></file></activation><modules><module>file-module</module></modules></profile>" +
		"<profile><id>default</id><activation><activeByDefault>true</activeByDefault></activation><modules><module>default-module</module></modules></profile>" +
		"</profiles></project>"
	base := t.TempDir()
	marker := filepath.Join(base, "marker")
	var baselineIssues []string
	for _, present := range []bool{false, true} {
		t.Run(map[bool]string{false: "host differs", true: "host matches"}[present], func(t *testing.T) {
			version, value := "17", "host"
			if present {
				version, value = "99", "target"
				if err := os.WriteFile(marker, []byte("host file"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("JAVA_VERSION", version)
			t.Setenv("OPENSCA_PROFILE_TARGET", value)
			ctx := WithConfig(context.Background(), Config{})
			if got := configuredJavaVersion(ctx); got != "" {
				t.Fatalf("host JDK leaked: %s", got)
			}
			pom := ReadPomAt(ctx, strings.NewReader(data), filepath.Join(base, "pom.xml"))
			want := []string{"jdk-module", "os-module", "env-module", "file-module", "default-module"}
			if !reflect.DeepEqual(pom.Modules, want) || len(pom.Issues) != 4 {
				t.Fatalf("modules=%v issues=%v", pom.Modules, pom.Issues)
			}
			if baselineIssues == nil {
				baselineIssues = append([]string(nil), pom.Issues...)
			}
			if !reflect.DeepEqual(pom.Issues, baselineIssues) {
				t.Fatalf("host changed diagnostics: %v", pom.Issues)
			}
		})
	}
}

func TestExplicitTargetInputsAndUnknownConditions(t *testing.T) {
	const data = "<project><artifactId>app</artifactId><profiles><profile><id>target</id><activation><jdk>21</jdk><property><name>env.OPENSCA_PROFILE_TARGET</name><value>yes</value></property></activation><modules><module>target-module</module></modules></profile><profile><id>default</id><activation><activeByDefault>true</activeByDefault></activation><modules><module>default-module</module></modules></profile></profiles></project>"
	for _, test := range []struct {
		name    string
		cfg     Config
		modules []string
		issues  int
	}{
		{"unknown", Config{}, []string{"target-module", "default-module"}, 2},
		{"explicit target", Config{JDK: "21", Properties: map[string]string{"env.OPENSCA_PROFILE_TARGET": "yes"}}, []string{"target-module"}, 0},
		{"known false vetoes unknown", Config{JDK: "17"}, []string{"default-module"}, 0},
		{"explicit enable", Config{Profiles: []string{"target"}}, []string{"target-module"}, 0},
		{"explicit disable", Config{Profiles: []string{"!target"}}, []string{"default-module"}, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			pom := ReadPom(WithConfig(context.Background(), test.cfg), strings.NewReader(data))
			if !reflect.DeepEqual(pom.Modules, test.modules) || len(pom.Issues) != test.issues {
				t.Fatalf("modules=%v issues=%v", pom.Modules, pom.Issues)
			}
		})
	}
}

func TestSettingsAndProjectUseExplicitTargetOnly(t *testing.T) {
	for _, jdk := range []string{"", "17", "21"} {
		t.Run("target="+jdk, func(t *testing.T) {
			t.Setenv("JAVA_VERSION", "99")
			ctx := preparedSettings(t, "<settings><profiles><profile><id>jdk</id><activation><jdk>21</jdk></activation><properties><jdk.selected>yes</jdk.selected></properties></profile></profiles></settings>", "<settings/>", Config{JDK: jdk})
			pom := ReadPom(ctx, strings.NewReader("<project><artifactId>app</artifactId><profiles><profile><id>jdk</id><activation><jdk>21</jdk></activation><modules><module>child</module></modules></profile></profiles></project>"))
			want := 1
			if jdk == "17" {
				want = 0
			}
			if len(pom.Modules) != want || (ConfigFrom(ctx).Properties["jdk.selected"] == "yes") != (want == 1) {
				t.Fatalf("settings/project disagree: config=%v modules=%v", ConfigFrom(ctx), pom.Modules)
			}
			wantIssues := 0
			if jdk == "" {
				wantIssues = 1
			}
			if len(settingsState(ctx).diagnostics) != wantIssues || len(pom.Issues) != wantIssues {
				t.Fatalf("diagnostics settings=%v project=%v", settingsState(ctx).diagnostics, pom.Issues)
			}
		})
	}
}

func TestStaticTargetConfigurationIsTaskOwned(t *testing.T) {
	first := WithConfig(context.Background(), Config{JDK: "21"})
	second := WithConfig(first, Config{})
	if configuredJavaVersion(first) != "21" || configuredJavaVersion(second) != "" {
		t.Fatal("explicit target leaked between tasks")
	}
}

func TestUnknownDefaultProfileIsIncludedOnce(t *testing.T) {
	// An unknown condition can itself belong to activeByDefault; it must appear once.
	const data = "<project><artifactId>app</artifactId><profiles><profile><id>default</id><activation><activeByDefault>true</activeByDefault><jdk>21</jdk></activation><modules><module>child</module></modules></profile></profiles></project>"
	p := ReadPom(WithConfig(context.Background(), Config{}), strings.NewReader(data))
	if !reflect.DeepEqual(p.Modules, []string{"child"}) || len(p.Issues) != 1 {
		t.Fatalf("modules=%v issues=%v", p.Modules, p.Issues)
	}
}

func TestConservativeProfilesRetainDependencyGraph(t *testing.T) {
	const data = `<project><groupId>g</groupId><artifactId>app</artifactId><version>1</version><profiles><profile><id>target</id><activation><os><family>windows</family><arch>impossible-target</arch></os></activation><dependencies><dependency><groupId>g</groupId><artifactId>candidate</artifactId><version>1</version></dependency></dependencies></profile><profile><id>default</id><activation><activeByDefault>true</activeByDefault></activation><dependencies><dependency><groupId>g</groupId><artifactId>baseline</artifactId><version>1</version></dependency></dependencies></profile></profiles></project>`
	for _, disabled := range []bool{false, true} {
		t.Run(map[bool]string{false: "unknown target", true: "explicit disable"}[disabled], func(t *testing.T) {
			cfg := javaConfig(t)
			cfg.Java.LocalRepository = t.TempDir()
			if disabled {
				cfg.Java.Profiles = []string{"!target"}
			}
			for _, name := range []string{"candidate", "baseline"} {
				writePom(t, filepath.Join(cfg.Java.LocalRepository, "g", name, "1", name+"-1.pom"), `<project><groupId>g</groupId><artifactId>`+name+`</artifactId><version>1</version></project>`)
			}
			ctx, diagnostics := model.WithDiagnostics(javaContext(t, cfg))
			pom := ReadPom(ctx, strings.NewReader(data))
			var root *model.DepGraph
			ParsePoms(ctx, []*Pom{pom}, nil, func(_ *Pom, graph *model.DepGraph) { root = graph })
			want := []string{"candidate", "baseline"}
			wantIssues := 1
			if disabled {
				want, wantIssues = []string{"baseline"}, 0
			}
			if root == nil {
				t.Fatal("missing project graph")
			}
			// RunTask collects node issues during finalization, after parser callbacks.
			diagnostics.AddGraphs(root)
			var names []string
			for _, child := range root.Children {
				if child.Version != "1" || !child.Direct {
					t.Fatalf("lost direct dependency evidence: %+v", child)
				}
				names = append(names, child.Name)
			}
			if !reflect.DeepEqual(names, want) || len(diagnostics.List()) != wantIssues {
				t.Fatalf("dependencies=%v diagnostics=%v", names, diagnostics.List())
			}
		})
	}
}
