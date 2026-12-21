package groovy

import (
	"strings"
	"testing"
)

func TestGradleAssignmentsCaptureValues(t *testing.T) {
	for _, source := range []string{
		"var v = \"1\"\nval saved = \"fixture:library:$v\"\nv = \"2\"\ndependencies { implementation(saved) }",
		"def v = '1'\ndef old = v\nv = '2'\ndependencies { implementation(\"fixture:library:$old\") }",
		"val v = v\nval v = \"1\"\nval saved = \"fixture:library:$v\"\nv = \"2\"\ndependencies { implementation(saved) }",
	} {
		t.Run(source, func(t *testing.T) {
			s := &gradleStatic{path: gradleKotlinBuild, variables: gradleVariables{}}
			s.parse(source)
			if len(s.declarations) != 1 || s.declarations[0].version != "1" || len(s.issues) != 0 {
				t.Fatalf("declarations=%v issues=%v", s.declarations, s.issues)
			}
		})
	}
}

func TestGradleStringDialectAndEvidence(t *testing.T) {
	for _, test := range []struct {
		name, filename, source string
		count                  int
		version                string
	}{
		{"Groovy escaped triple terminator", gradleBuild, "def note = '''text\\'''\ndependencies { implementation('g:fake:9') }\n'''\ndependencies { implementation('g:real:1') }", 1, "1"},
		{"Kotlin raw backslash", gradleKotlinBuild, "val note = \"\"\"raw\\\"\"\"\ndependencies { implementation(\"g:real:1\") }", 1, "1"},
		{"Groovy triple coordinate", gradleBuild, "dependencies { implementation('''g:real:1''') }", 1, "1"},
		{"Kotlin raw coordinate", gradleKotlinBuild, "dependencies { implementation(\"\"\"g:real:1\"\"\") }", 1, "1"},
		{"Unicode coordinate", gradleKotlinBuild, "dependencies { implementation(\"g:real:\\u0031\") }", 1, "1"},
		{"escaped dollar is opaque", gradleKotlinBuild, "val v = \"1\"\ndependencies { implementation(\"g:real:\\u0024v\") }", 0, ""},
		{"control characters rejected", gradleBuild, "dependencies { implementation(\"g:real:1\\b\") }", 0, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := &gradleStatic{path: test.filename, variables: gradleVariables{}}
			s.parse(test.source)
			if len(s.declarations) != test.count || test.count > 0 && s.declarations[0].version != test.version {
				t.Fatalf("declarations=%v issues=%v", s.declarations, s.issues)
			}
			if test.count == 0 && len(s.issues) == 0 {
				t.Fatal("unsupported value has no diagnostic")
			}
		})
	}
}

func TestGradleUnrelatedStringsDoNotHideDependencies(t *testing.T) {
	for _, literal := range []string{"\"hello\\nworld\"", "\"hello\\tworld\"", "\"hello\\u4e2d\"", "\"hello\\qworld\"", "\"\"\"hello\nworld\"\"\"", "'''hello\nworld'''"} {
		t.Run(literal, func(t *testing.T) {
			s := &gradleStatic{path: gradleKotlinBuild, variables: gradleVariables{}}
			s.parse("val note = " + literal + "\ndependencies { implementation(\"fixture:library:1\") }")
			if len(s.declarations) != 1 || s.declarations[0].version != "1" || len(s.issues) != 0 {
				t.Fatalf("declarations=%v issues=%v", s.declarations, s.issues)
			}
		})
	}
	s := &gradleStatic{path: gradleKotlinBuild, variables: gradleVariables{}}
	s.parse("val note = \"\"\"dependencies { implementation('fixture:fake:1') }\"\"\"\ndependencies { implementation(\"fixture:real:1\") }")
	if len(s.declarations) != 1 || s.declarations[0].name != "real" {
		t.Fatal(s.declarations)
	}
	if strings.Contains(strings.Join(s.issues, "\n"), "fake") {
		t.Fatal(s.issues)
	}
}
