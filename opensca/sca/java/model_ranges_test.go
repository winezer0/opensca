package java

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/model"
)

func TestRangedParentRelativePathAndIndependentVersion(t *testing.T) {
	for _, test := range []struct {
		name, childVersion, relative, localVersion, want string
		invalid                                          bool
	}{
		{"matching relative parent precedes repository", "<version>9</version>", "../parent.xml", "1", "1", false},
		{"out of range relative parent uses repository", "<version>9</version>", "../parent.xml", "3", "2", false},
		{"empty relative path uses repository", "<version>9</version>", "", "1", "2", false},
		{"missing child version stays unknown", "", "", "1", "2", true},
		{"parent-derived child version stays unknown", "<version>${project.parent.version}</version>", "", "1", "2", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := javaConfig(t)
			cfg.Java.LocalRepository = t.TempDir()
			ctx := javaContext(t, cfg)
			base := t.TempDir()
			parent := func(v string) string {
				return fmt.Sprintf(`<project><groupId>fixture</groupId><artifactId>parent</artifactId><version>%s</version><properties><leaf.version>%s</leaf.version></properties></project>`, v, v)
			}
			writePom(t, filepath.Join(base, "parent.xml"), parent(test.localVersion))
			writePom(t, filepath.Join(cfg.Java.LocalRepository, "fixture", "parent", "2", "parent-2.pom"), parent("2"))
			writePom(t, filepath.Join(cfg.Java.LocalRepository, "fixture", "parent", "maven-metadata-local.xml"), `<metadata><versioning><versions><version>2</version></versions></versioning></metadata>`)
			p := ReadPomAt(ctx, strings.NewReader(`<project><parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>[1,3)</version><relativePath>`+test.relative+`</relativePath></parent><artifactId>app</artifactId>`+test.childVersion+`</project>`), filepath.Join(base, "app", "pom.xml"))
			resolver := pomResolver{ctx: ctx}
			inheritPom(p, resolver.resolve)
			if p.Parent.Version != test.want || p.Properties["leaf.version"].Value != test.want {
				t.Fatalf("parent=%v props=%v", p.Parent, p.Properties)
			}
			for _, key := range []string{"project.parent.version", "pom.parent.version", "parent.version"} {
				if value, _ := p.update("${" + key + "}"); value != test.want {
					t.Fatalf("parent alias %s=%q", key, value)
				}
			}
			if test.invalid {
				if p.Version != "" || !strings.Contains(strings.Join(p.Issues, ";"), rangedParentRequiresVersion) {
					t.Fatalf("invalid child version=%q issues=%v", p.Version, p.Issues)
				}
			} else if p.Version != "9" {
				t.Fatal(p.Version)
			}
		})
	}
}

func TestModelReferenceRanges(t *testing.T) {
	for _, test := range []struct {
		name, parent, bom, want string
		missing                 bool
	}{
		{name: "parent and imported BOM highest matching", parent: "[1,3)", bom: "[1,3)", want: "2"},
		{name: "hard fixed models need no catalog", parent: "[1]", bom: "[1]", want: "1"},
		{name: "parent range has no match", parent: "[4,5)", bom: "[1]", missing: true},
		{name: "BOM range has no match", parent: "[1]", bom: "[4,5)", missing: true},
		{name: "invalid parent range", parent: "[bad", bom: "[1]", missing: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := javaConfig(t)
			cfg.Java.LocalRepository = t.TempDir()
			repo := cfg.Java.LocalRepository
			for _, artifact := range []string{"parent", "bom"} {
				writePom(t, filepath.Join(repo, "fixture", artifact, "maven-metadata-local.xml"), `<metadata><groupId>fixture</groupId><artifactId>`+artifact+`</artifactId><versioning><versions><version>1</version><version>2</version><version>3</version></versions></versioning></metadata>`)
				for _, v := range []string{"1", "2", "3"} {
					content := `<project><groupId>fixture</groupId><artifactId>` + artifact + `</artifactId><version>` + v + `</version>`
					if artifact == "parent" {
						content += `<properties><bom.version>` + test.bom + `</bom.version></properties>`
					} else {
						content += `<dependencyManagement><dependencies><dependency><groupId>fixture</groupId><artifactId>leaf</artifactId><version>` + v + `</version></dependency></dependencies></dependencyManagement>`
					}
					writePom(t, filepath.Join(repo, "fixture", artifact, v, artifact+"-"+v+".pom"), content+`</project>`)
				}
			}
			for _, v := range []string{"1", "2", "3"} {
				writePom(t, filepath.Join(repo, "fixture", "leaf", v, "leaf-"+v+".pom"), `<project><groupId>fixture</groupId><artifactId>leaf</artifactId><version>`+v+`</version></project>`)
			}
			ctx, diagnostics := model.WithDiagnostics(javaContext(t, cfg))
			p := ReadPom(ctx, strings.NewReader(`<project><parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>`+test.parent+`</version><relativePath/></parent><artifactId>app</artifactId><version>9</version><dependencyManagement><dependencies><dependency><groupId>fixture</groupId><artifactId>bom</artifactId><version>${bom.version}</version><type>pom</type><scope>import</scope></dependency></dependencies></dependencyManagement><dependencies><dependency><groupId>fixture</groupId><artifactId>leaf</artifactId></dependency></dependencies></project>`))
			var root *model.DepGraph
			ParsePoms(ctx, []*Pom{p}, nil, func(_ *Pom, r *model.DepGraph) { root = r })
			if root == nil || len(root.Children) != 1 {
				t.Fatalf("root=%+v diagnostics=%v", root, diagnostics.List())
			}
			if test.missing {
				if len(diagnostics.List()) == 0 || root.Children[0].Version != "" {
					t.Fatalf("missing model fabricated version: %+v diagnostics=%v", root.Children[0], diagnostics.List())
				}
				return
			}
			if root.Version != "9" || root.Children[0].Version != test.want || len(diagnostics.List()) != 0 {
				t.Fatalf("root version=%q leaf=%+v diagnostics=%v", root.Version, root.Children[0], diagnostics.List())
			}
		})
	}
}
