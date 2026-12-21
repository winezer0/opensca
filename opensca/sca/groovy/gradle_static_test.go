package groovy

import (
	"reflect"
	"strings"
	"testing"
)

func TestGradleStaticDeclarations(t *testing.T) {
	for _, test := range []struct {
		name, source string
		want         []string
		issues       []string
	}{
		{name: "literal control and development", source: "dependencies {\n implementation(\"fixture:literal:1\")\n testImplementation('fixture:test:2')\n}", want: []string{"implementation:fixture:literal:1::", "testImplementation:fixture:test:2::"}},
		{name: "multiline Kotlin named arguments", source: "dependencies {\n implementation(\n version = \"1\",\n name = \"multi\",\n group = \"fixture\",\n )\n}", want: []string{"implementation:fixture:multi:1::"}},
		{name: "Groovy map and classifier", source: "dependencies {\n api group: 'fixture',\n module: 'multi', version: '1'\n runtimeOnly([group:'fixture', name:'binary', version:'2', classifier:'linux', ext:'zip'])\n}", want: []string{"api:fixture:multi:1::", "runtimeOnly:fixture:binary:2:linux:zip"}},
		{name: "outside dependency block", source: "println(\"fixture:false-positive:1\")", want: nil},
		{name: "comments and literal block text", source: "// dependencies { implementation(\"fixture:fake:1\") }\n/* dependencies { api('fixture:no:1') } */\nval x = \"dependencies { }\"\ndependencies {\n implementation(\"fixture:real:1\") // end\n}", want: []string{"implementation:fixture:real:1::"}},
		{name: "unresolved variable", source: "dependencies {\n implementation(\"fixture:unknown:$missing\")\n}", issues: []string{"Gradle static build.gradle.kts:2: unresolved or unsupported dependency expression"}},
		{name: "variable references and ext", source: "val base = \"1\"\next {\n depVersion = base\n}\ndependencies {\n implementation(\"fixture:literal:${depVersion}\")\n}", want: []string{"implementation:fixture:literal:1::"}},
		{name: "cyclic variables", source: "val a = b\nval b = a\ndependencies {\n implementation(\"fixture:cycle:$a\")\n}", issues: []string{"Gradle static build.gradle.kts:4: unresolved or unsupported dependency expression"}},
		{name: "host provider", source: "dependencies {\n implementation(providers.environmentVariable(\"DEP\").get())\n}", issues: []string{"Gradle static build.gradle.kts:2: unresolved or unsupported dependency expression"}},
		{name: "dynamic version", source: "dependencies {\n implementation('fixture:dynamic:1.+')\n}", issues: []string{"Gradle static build.gradle.kts:2: missing, dynamic or unsupported dependency version"}},
		{name: "missing version", source: "dependencies {\n implementation('fixture:managed')\n}", issues: []string{"Gradle static build.gradle.kts:2: missing, dynamic or unsupported dependency version"}},
		{name: "unknown configuration", source: "dependencies {\n customImplementation('fixture:custom:1')\n}", issues: []string{"Gradle static build.gradle.kts:2: unsupported dependency configuration: customImplementation"}},
		{name: "project dependency", source: "dependencies {\n implementation(project(\":core\"))\n}", issues: []string{"Gradle static build.gradle.kts:2: unresolved or unsupported dependency expression"}},
		{name: "platform boundary", source: "dependencies {\n implementation(platform(\"fixture:bom:1\"))\n}", issues: []string{"Gradle static build.gradle.kts:2: unresolved or unsupported dependency expression"}},
		{name: "conditional context", source: "if (true) {\n dependencies {\n implementation('fixture:conditional:1')\n}\n}", issues: []string{"Gradle static build.gradle.kts:1: unsupported dependency context"}},
		{name: "modifiers preserve candidate", source: "dependencies {\n implementation('fixture:modified:1') { exclude(group = \"other\") }\n}", want: []string{"implementation:fixture:modified:1::"}, issues: []string{"Gradle static build.gradle.kts:2: dependency modifiers are not evaluated"}},
		{name: "classifier notation", source: "dependencies {\n implementation(\"fixture:binary:1:linux@zip\")\n}", want: []string{"implementation:fixture:binary:1:linux:zip"}},
		{name: "plugin and applied script", source: "plugins { id(\"example\") version \"1\" }\napply from: \"extra.gradle\"", issues: []string{"Gradle static build.gradle.kts:1: plugin dependencies are not evaluated", "Gradle static build.gradle.kts:2: applied scripts are not evaluated"}},
		{name: "malformed input", source: "dependencies {\n implementation(\"fixture:bad:1\")", issues: []string{"Gradle static build.gradle.kts:1: unsupported or malformed syntax"}},
		{name: "escaped quotation", source: "println(\"escaped \\\" fixture:fake:1\")\ndependencies {\n implementation('fixture:real:1')\n}", want: []string{"implementation:fixture:real:1::"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := &gradleStatic{path: "build.gradle.kts", variables: gradleVariables{}}
			s.parse(test.source)
			var got []string
			for _, d := range s.declarations {
				got = append(got, d.configuration+":"+d.group+":"+d.name+":"+d.version+":"+d.classifier+":"+d.packaging)
				if d.development != gradleConfigurations[d.configuration] {
					t.Fatalf("development flag: %+v", d)
				}
			}
			if !reflect.DeepEqual(got, test.want) || !reflect.DeepEqual(s.issues, test.issues) {
				t.Fatalf("declarations=%v want=%v; issues=%v want=%v", got, test.want, s.issues, test.issues)
			}
		})
	}
}

func TestGradleUnsupportedSyntaxRemainsDiagnosed(t *testing.T) {
	for _, source := range []string{
		"dependencies { implementation('fixture:dynamic:latest.release') }",
		"dependencies { implementation(group:'fixture', name:'x', module:'y', version:'1') }",
		"dependencies { implementation(group:'fixture', group:'other', name:'x', version:'1') }",
		"dependencies { implementation(group:'fixture', name:'x', version:compute()) }",
		"dependencies { implementation(group:'fixture', name:'x', unknown:'1') }",
		"dependencies { implementation('fixture:bad:1:classifier:extra') }",
		"dependencies { implementation('fixture:bad version:1') }",
		"dependencies { implementation(\"fixture:escaped:\\$v\") }",
		"dependencies { implementation(\"\"\"fixture:triple:1\"\"\") }",
		"/* unfinished comment",
		"dependencies { implementation(\"unterminated) }",
		"dependencies { implementation(\"fixture:escape:1\\q\") }",
		"dependencies { implementation('fixture:bad:1'] }",
		"dependencies { implementation(" + strings.Repeat("(", 65) + "'fixture:deep:1') }",
		"val version by extra(\"2\")\ndependencies { implementation(\"fixture:shadow:$version\") }",
		"val libs = arbitrary()\ndependencies { implementation(libs.fixture) }",
		"val implementation = arbitrary()\ndependencies { implementation('fixture:shadow:1') }",
	} {
		t.Run(source[:min(len(source), 75)], func(t *testing.T) {
			s := &gradleStatic{path: "build.gradle.kts", variables: gradleVariables{"version": {{text: "1", quote: '\''}}}}
			s.parse(source)
			if len(s.declarations) != 0 || len(s.issues) == 0 {
				t.Fatalf("declarations=%v issues=%v", s.declarations, s.issues)
			}
		})
	}
}

func TestGradleSupplementalInputBoundaries(t *testing.T) {
	for _, test := range []struct {
		name   string
		inputs gradleInputs
		source string
		want   int
	}{
		{"custom catalog", gradleInputs{"repo/settings.gradle.kts": "dependencyResolutionManagement { versionCatalogs { create(\"libs\") {} } }", "repo/gradle/libs.versions.toml": "[libraries]\na='fixture:lib:1'"}, "dependencies { implementation(libs.a) }", 0},
		{"malformed catalog", gradleInputs{"repo/gradle/libs.versions.toml": "[libraries"}, "dependencies { implementation(libs.a) }", 0},
		{"unsupported properties", gradleInputs{"repo/gradle.properties": "#comment\n!comment\ninvalid\nversion=1\\\n"}, "dependencies { implementation(\"fixture:lib:$version\") }", 0},
		{"properties literals", gradleInputs{"repo/gradle.properties": "version : 1\nsystemProp.hidden=2\n"}, "dependencies { implementation(\"fixture:lib:$version\") }", 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			test.inputs["repo/build.gradle.kts"] = test.source
			s := &gradleStatic{path: "repo/build.gradle.kts", variables: gradleVariables{}}
			test.inputs.configure(s)
			s.parse(test.source)
			if len(s.declarations) != test.want {
				t.Fatalf("%+v", s)
			}
			if test.want == 0 && len(s.issues) == 0 {
				t.Fatal("missing boundary diagnostic")
			}
			if _, ok := s.variables["systemProp.hidden"]; ok {
				t.Fatal("system property treated as project variable")
			}
		})
	}
}

func TestGradleNestedCommentsAndNewlineBlocks(t *testing.T) {
	s := &gradleStatic{path: "build.gradle.kts", variables: gradleVariables{}}
	s.parse("/* outer /* nested */ dependencies { api('fixture:fake:1') } */\ndependencies\n{\n implementation('fixture:real:1')\n}")
	if len(s.declarations) != 1 || s.declarations[0].name != "real" || len(s.issues) != 0 {
		t.Fatalf("%+v", s)
	}
}

func TestGradleVariableExpansionLimits(t *testing.T) {
	variables := gradleVariables{"large": {{text: strings.Repeat("1", gradleValueLimit/2), quote: '\''}}}
	for _, expression := range []string{"$large$large$large", strings.Repeat("x", gradleValueLimit+1)} {
		if _, known := variables.value([]gradleToken{{text: expression, quote: '"'}}); known {
			t.Fatal("oversized expression accepted")
		}
	}
	chain := strings.Repeat("x", gradleExpressionLimit+1)
	for i := 0; i < len(chain)-1; i++ {
		variables[chain[:i+1]] = []gradleToken{{text: chain[:i+2]}}
	}
	variables[chain] = []gradleToken{{text: "1", quote: '\''}}
	if _, known := variables.reference("x", map[string]bool{}); known {
		t.Fatal("unbounded reference chain accepted")
	}
}

func TestGradleInputScopesAndCatalogs(t *testing.T) {
	in := gradleInputs{
		"repo/settings.gradle": "", "repo/gradle.properties": "version=1\n",
		"repo/a/build.gradle":            "ext { version='2' }\ndependencies { implementation(\"fixture:a:$version\") }",
		"repo/b/build.gradle.kts":        "dependencies { implementation(\"fixture:b:$version\") }",
		"repo/gradle/libs.versions.toml": "[versions]\nv='3'\n[libraries]\nfixture-lib={ module='fixture:catalog', version.ref='v' }\nrich={ module='fixture:rich', version={ strictly='4' } }\n",
		"repo/nested/settings.gradle":    "", "repo/nested/build.gradle": "dependencies { implementation(libs.fixture.lib) }",
	}
	for _, test := range []struct {
		file, version string
		issue         string
	}{
		{"repo/a/build.gradle", "2", ""}, {"repo/b/build.gradle.kts", "1", ""},
		{"repo/nested/build.gradle", "", "Gradle static repo/nested/build.gradle:1: unresolved or unsupported version catalog alias: fixture.lib"},
	} {
		t.Run(test.file, func(t *testing.T) {
			s := &gradleStatic{path: test.file, variables: gradleVariables{}}
			in.configure(s)
			s.parse(in[test.file])
			if test.issue != "" {
				if !reflect.DeepEqual(s.issues, []string{test.issue}) {
					t.Fatal(s.issues)
				}
				return
			}
			if len(s.declarations) != 1 || s.declarations[0].version != test.version || len(s.issues) != 0 {
				t.Fatalf("declarations=%v issues=%v", s.declarations, s.issues)
			}
		})
	}
	for _, test := range []struct{ alias, version string }{{"fixture.lib", "3"}, {"rich", ""}, {"missing", ""}} {
		t.Run(test.alias, func(t *testing.T) {
			s := &gradleStatic{path: "repo/b/build.gradle.kts", variables: gradleVariables{}}
			in.configure(s)
			s.parse("dependencies { implementation(libs." + test.alias + ") }")
			if test.version == "" {
				if len(s.declarations) != 0 || len(s.issues) != 1 {
					t.Fatalf("%+v", s)
				}
				return
			}
			if len(s.declarations) != 1 || s.declarations[0].version != test.version {
				t.Fatalf("%+v", s)
			}
		})
	}
}

func TestGradleCatalogBoundaries(t *testing.T) {
	for _, test := range []struct {
		name, source string
		want         int
		valid        bool
	}{
		{"short literal", "[libraries]\na='fixture:short:1'", 1, true},
		{"group name", "[libraries]\na={group='fixture',name='long',version='1'}", 1, true},
		{"missing version ref", "[libraries]\na={module='fixture:missing',version.ref='missing'}", 0, true},
		{"dynamic", "[libraries]\na='fixture:dynamic:1.+'", 0, true},
		{"alias collision", "[libraries]\na-b='fixture:one:1'\na_b='fixture:two:1'", 0, true},
		{"invalid TOML", "[libraries", 0, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, valid := readGradleCatalog(test.source)
			if valid != test.valid || len(got) != test.want {
				t.Fatalf("%v valid=%v", got, valid)
			}
		})
	}
}
