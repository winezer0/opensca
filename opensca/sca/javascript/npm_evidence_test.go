package javascript

import (
	nativeinventory "github.com/winezer0/opensca/v3/opensca/inventory"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/scago/inventory"
	"testing"
)

func TestManifestDeclarationsDoNotBecomeInstalledVersions(t *testing.T) {
	for _, test := range []struct {
		name      string
		installed bool
	}{
		{"manifest", false}, {"installed", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			pkg := &PackageJson{Name: "app", Version: "1.0.0", Dependencies: map[string]string{"vue": "2.6.14"}, DevDependencies: map[string]string{"test-tool": "1.2.3"}, File: model.NewFile("", "package.json")}
			nodes := map[string]*PackageJson{}
			if test.installed {
				for name, version := range map[string]string{"vue": "2.6.14", "test-tool": "1.2.3"} {
					nodes["node_modules/"+name] = &PackageJson{Name: name, Version: version, File: model.NewFile("", "node_modules/"+name+"/package.json")}
				}
			}
			root := ParsePackageJsonWithNode(pkg, nodes, nil)
			if len(root.Children) != 2 || (len(root.Issues) > 0) == test.installed {
				t.Fatalf("root=%+v", root)
			}
			for _, child := range root.Children {
				if !test.installed && (child.Version != "" || child.DeclaredVersion == "") {
					t.Fatalf("declaration mislabeled actual: %+v", child)
				}
				if test.installed && child.Version == "" {
					t.Fatalf("installed version lost: %+v", child)
				}
			}
		})
	}
}

func TestLockOptionalDeclarationSurvivesInventory(t *testing.T) {
	pkg := &PackageJson{Name: "app", Version: "1", OptionalDependencies: map[string]string{"opt": "^1"}, DevDependencies: map[string]string{"tool": "~2"}, File: model.NewFile("", "package.json")}
	lock := &PackageLock{LockfileVersion: 3, Packages: map[string]*PackageJson{
		"node_modules/opt":  {Name: "opt", Version: "1.2.0"},
		"node_modules/tool": {Name: "tool", Version: "2.1.0", Develop: true},
	}}
	root := ParsePackageJsonWithLockV3(pkg, lock)
	root.Build(false, model.Lan_JavaScript)
	doc, err := nativeinventory.FromGraphs([]*model.DepGraph{root}, inventory.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Components) != 2 {
		t.Fatalf("components=%+v", doc.Components)
	}
	for _, component := range doc.Components {
		if len(component.Declarations) != 1 || component.Declarations[0].Optional == nil {
			t.Fatalf("declaration lost: %+v", component)
		}
		if component.Name == "opt" && (!*component.Declarations[0].Optional || inventory.DevelopmentOnly(component) || component.Declarations[0].Version != "^1") {
			t.Fatalf("optional declaration conflated: %+v", component)
		}
		if component.Name == "tool" && !inventory.DevelopmentOnly(component) {
			t.Fatalf("development declaration lost: %+v", component)
		}
	}
}
