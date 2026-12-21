package java

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestResolveDependencyManagement(t *testing.T) {
	for _, test := range []struct {
		name, extra string
		failure     bool
	}{
		{"effective parent and import", "", false},
		{"missing import", "<dependency><groupId>g</groupId><artifactId>missing</artifactId><version>1</version><scope>import</scope><type>pom</type></dependency>", true},
		{"cyclic import", "<dependency><groupId>g</groupId><artifactId>bom</artifactId><version>1</version><scope>import</scope><type>pom</type></dependency>", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := javaConfig(t)
			cfg.Java.LocalRepository = t.TempDir()
			cfg.Java.Settings = filepath.Join(t.TempDir(), "settings.xml")
			cfg.Java.GlobalSettings = cfg.Java.Settings
			writePom(t, cfg.Java.Settings, "<settings/>")
			writePom(t, filepath.Join(cfg.Java.LocalRepository, "g/parent/1/parent-1.pom"), `<project><groupId>g</groupId><artifactId>parent</artifactId><version>1</version><properties><v>2</v></properties><dependencyManagement><dependencies><dependency><groupId>g</groupId><artifactId>a</artifactId><version>${v}</version></dependency></dependencies></dependencyManagement></project>`)
			writePom(t, filepath.Join(cfg.Java.LocalRepository, "g/imported/1/imported-1.pom"), `<project><groupId>g</groupId><artifactId>imported</artifactId><version>1</version><properties><v>3</v></properties><dependencyManagement><dependencies><dependency><groupId>g</groupId><artifactId>b</artifactId><version>${v}</version></dependency></dependencies></dependencyManagement></project>`)
			writePom(t, filepath.Join(cfg.Java.LocalRepository, "g/bom/1/bom-1.pom"), `<project><parent><groupId>g</groupId><artifactId>parent</artifactId><version>1</version><relativePath/></parent><artifactId>bom</artifactId><dependencyManagement><dependencies><dependency><groupId>g</groupId><artifactId>imported</artifactId><version>1</version><scope>import</scope><type>pom</type></dependency>`+test.extra+`</dependencies></dependencyManagement></project>`)
			ctx := javaContext(t, cfg)
			values, err := ResolveDependencyManagement(ctx, PomDependency{GroupId: "g", ArtifactId: "bom", Version: "1"})
			if (err != nil) != test.failure {
				t.Fatalf("values=%v error=%v", values, err)
			}
			if test.failure {
				if len(values) > 0 {
					t.Fatal("incomplete metadata was accepted")
				}
				return
			}
			got := map[string]string{}
			for _, value := range values {
				got[value.ArtifactId] = value.Version
			}
			if got["a"] != "2" || got["b"] != "3" {
				t.Fatal(got)
			}
			values[0].Version = "mutated"
			again, err := ResolveDependencyManagement(ctx, PomDependency{GroupId: "g", ArtifactId: "bom", Version: "1"})
			if err != nil || again[0].Version == "mutated" {
				t.Fatalf("metadata ownership: %v %v", again, err)
			}
			_, err = ResolveDependencyManagement(ctx, PomDependency{GroupId: "g", ArtifactId: "absent", Version: "1"})
			if err == nil {
				t.Fatal("missing root accepted")
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ResolveDependencyManagement(ctx, PomDependency{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := ResolveDependencyManagement(nil, PomDependency{}); err == nil {
		t.Fatal("invalid BOM identity accepted")
	}
}
