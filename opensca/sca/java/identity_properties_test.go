package java

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/winezer0/opensca/v3/opensca/model"
)

func TestMavenDependencyIdentityInterpolation(t *testing.T) {
	p := ReadPom(context.Background(), strings.NewReader(`<project><groupId>g</groupId><artifactId>root</artifactId><version>1</version><properties><artifact>native</artifact><extension/><platform>linux${extension}</platform><v>2</v><kind>jar</kind><scope>runtime</scope><excluded>unused</excluded></properties><dependencies><dependency><groupId>g</groupId><artifactId>${artifact}</artifactId><version>${v}</version><type>${kind}</type><classifier>${platform}</classifier><scope>${scope}</scope><exclusions><exclusion><groupId>g</groupId><artifactId>${excluded}</artifactId></exclusion></exclusions></dependency></dependencies></project>`))
	source := p.Dependencies[0]
	got := prepareMavenDependency(p, p, source, nil, nil)
	if got == nil || got.ArtifactId != "native" || got.Classifier != "linux" || got.Type != "jar" || got.Scope != "runtime" || got.Exclusions[0].ArtifactId != "unused" {
		t.Fatalf("effective identity not interpolated: %+v", got)
	}
	if got.RefProperty == nil || got.RefProperty.Key != "v" || got.declarationVersion != "${v}" || source.ArtifactId != "${artifact}" || source.Exclusions[0].ArtifactId != "${excluded}" {
		t.Fatal("original declaration, version property or exclusion isolation lost")
	}
}

func TestMavenCloneExclusionsDoesNotMutateSource(t *testing.T) {
	source := &Pom{Dependencies: []*PomDependency{{Exclusions: []*PomDependency{{ArtifactId: "${artifact}"}}}}}
	copy := cloneMavenModel(source)
	copy.Dependencies[0].Exclusions[0].ArtifactId = "changed"
	if source.Dependencies[0].Exclusions[0].ArtifactId != "${artifact}" {
		t.Fatal("cached source exclusion mutated")
	}
}

func TestTargetGraphKeysKeepQualifiedAncestors(t *testing.T) {
	keys := func(classifier, typ string) []string {
		leaf := &model.DepGraph{Vendor: "g", Name: "leaf", Version: "1"}
		native := &model.DepGraph{Vendor: "g", Name: "native", Version: "1", Classifier: classifier, PackageType: typ, Declarations: []model.DependencyDeclaration{{Target: leaf}}}
		root := &model.DepGraph{Vendor: "g", Name: "root", Version: "1", Declarations: []model.DependencyDeclaration{{Target: native}}}
		var result []string
		visitTargetGraph(root, "pom.xml", func(key string, _ *model.DependencyDeclaration) { result = append(result, key) })
		return result
	}
	linux, windows, tests := keys("linux", "jar"), keys("windows", "jar"), keys("linux", "test-jar")
	for i := range linux {
		if linux[i] == windows[i] || linux[i] == tests[i] {
			t.Fatalf("conditional qualified path collapsed at edge %d", i)
		}
	}
}

func TestTargetQualifiedPathsRetainConditions(t *testing.T) {
	cfg := javaConfig(t)
	cfg.Java.JDK = "8,17"
	cfg.Java.LocalRepository = t.TempDir()
	cfg.Java.Settings = filepath.Join(t.TempDir(), "settings.xml")
	cfg.Java.GlobalSettings = cfg.Java.Settings
	writePom(t, cfg.Java.Settings, `<settings/>`)
	writePom(t, filepath.Join(cfg.Java.LocalRepository, "g/native/1/native-1.pom"), `<project><groupId>g</groupId><artifactId>native</artifactId><version>1</version><dependencies><dependency><groupId>g</groupId><artifactId>leaf</artifactId><version>1</version></dependency></dependencies></project>`)
	writePom(t, filepath.Join(cfg.Java.LocalRepository, "g/leaf/1/leaf-1.pom"), `<project><groupId>g</groupId><artifactId>leaf</artifactId><version>1</version></project>`)
	dir := t.TempDir()
	pom := filepath.Join(dir, "pom.xml")
	writePom(t, pom, `<project><groupId>g</groupId><artifactId>root</artifactId><version>1</version><profiles><profile><id>old</id><activation><jdk>1.8</jdk></activation><dependencies><dependency><groupId>g</groupId><artifactId>native</artifactId><version>1</version><classifier>linux</classifier></dependency></dependencies></profile><profile><id>new</id><activation><jdk>17</jdk></activation><dependencies><dependency><groupId>g</groupId><artifactId>native</artifactId><version>1</version><classifier>windows</classifier></dependency></dependencies></profile></profiles></project>`)
	seen := map[string]bool{}
	(Sca{NotUseMvn: true}).Sca(javaContext(t, cfg), model.NewFile(dir, "project"), []*model.File{model.NewFile(pom, "project/pom.xml")}, func(_ *model.File, roots ...*model.DepGraph) {
		for _, root := range roots {
			visitTargetGraph(root, "pom.xml", func(_ string, d *model.DependencyDeclaration) {
				if len(d.Conditions) == 0 {
					t.Fatalf("qualified conditional path marked unconditional: %+v", d)
				}
				seen[d.Target.Name+":"+d.Target.Classifier] = true
			})
		}
	})
	if !seen["native:linux"] || !seen["native:windows"] || !seen["leaf:"] {
		t.Fatalf("qualified path or descendant missing: %v", seen)
	}
}
