package groovy

import (
	"reflect"
	"strings"
	"testing"
)

func TestGradleCustomConfigurations(t *testing.T) {
	for _, test := range []struct {
		name, source string
		dev          []bool
		diagnostic   string
	}{
		{"Groovy consumers", "configurations {\n shared\n tests\n implementation.extendsFrom(shared)\n testImplementation.extendsFrom(tests)\n}\ndependencies {\n shared 'g:a:1'\n tests 'g:b:1'\n}", []bool{false, true}, ""},
		{"Kotlin create and named", "val extra = configurations.create(\"shared\")\nconfigurations {\n named(\"implementation\") { extendsFrom(extra) }\n}\ndependencies { add(\"shared\", \"g:a:1\") }", []bool{false}, ""},
		{"delegated tests", "val tests by configurations.creating\nconfigurations { testImplementation { extendsFrom(tests) } }\ndependencies { \"tests\"(\"g:a:1\") }", []bool{true}, ""},
		{"mixed consumers", "configurations {\n shared {}\n implementation.extendsFrom(shared)\n testImplementation.extendsFrom(shared)\n}\ndependencies { shared('g:a:1') }", []bool{false}, ""},
		{"inheritance direction", "configurations {\n detached\n detached.extendsFrom(testImplementation)\n}\ndependencies { detached('g:a:1') }", []bool{false}, gradleConfigClassificationIssue},
		{"transitive chain", "configurations {\n alpha\n beta\n beta.extendsFrom(alpha)\n testImplementation.extendsFrom(beta)\n}\ndependencies { alpha('g:a:1') }", []bool{true}, ""},
		{"order independent", "dependencies { tests('g:a:1') }\nconfigurations {\n tests\n testImplementation.extendsFrom(tests)\n}", []bool{true}, ""},
		{"unknown creation", "configurations { create(dynamicName) }\ndependencies { mystery('g:a:1') }", nil, gradleConfigIssue},
		{"cycle diagnosed", "configurations {\n a\n b\n a.extendsFrom(b)\n b.extendsFrom(a)\n}\ndependencies { a('g:a:1') }", []bool{false}, gradleConfigCycleIssue},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := &gradleStatic{path: gradleBuild, variables: gradleVariables{}}
			s.parse(test.source)
			var got []bool
			for _, d := range s.declarations {
				got = append(got, d.development)
			}
			if !reflect.DeepEqual(got, test.dev) {
				t.Fatalf("development=%v issues=%v", got, s.issues)
			}
			if test.diagnostic == "" && len(s.issues) > 0 || test.diagnostic != "" && !strings.Contains(strings.Join(s.issues, "\n"), test.diagnostic) {
				t.Fatal(s.issues)
			}
		})
	}
}

func TestGradleBundles(t *testing.T) {
	for _, test := range []struct {
		name, catalog string
		count         int
		valid         bool
	}{
		{"literal and reference", "[versions]\nv='2'\n[libraries]\na='g:a:1'\nb={module='g:b',version.ref='v'}\n[bundles]\nall-libs=['a','b','a']", 2, true},
		{"missing member", "[libraries]\na='g:a:1'\n[bundles]\nall-libs=['a','missing']", 0, true},
		{"accessor collision", "[libraries]\na='g:a:1'\n[bundles]\nall-libs=['a']\nall_libs=['a']", 0, true},
		{"rich member", "[libraries]\na={module='g:a',version={strictly='1'}}\n[bundles]\nall-libs=['a']", 0, true},
		{"malformed bundle", "[bundles]\nall-libs=1", 0, false},
		{"managed library", "[libraries]\na={module='g:a'}\n[bundles]\nall-libs=['a']", 1, true},
		{"invalid version type", "[libraries]\na={module='g:a',version=1}\n[bundles]\nall-libs=['a']", 0, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			libs, bundles, valid := readGradleCatalogEntries(test.catalog)
			if valid != test.valid {
				t.Fatalf("valid=%t", valid)
			}
			s := &gradleStatic{path: gradleBuild, variables: gradleVariables{}, catalog: libs, bundles: bundles}
			s.parse("dependencies { implementation(libs.bundles.all.libs) }")
			if len(s.declarations) != test.count {
				t.Fatalf("declarations=%v issues=%v", s.declarations, s.issues)
			}
			if test.count == 0 && len(s.issues) == 0 {
				t.Fatal("invalid bundle was silently dropped")
			}
		})
	}
}
