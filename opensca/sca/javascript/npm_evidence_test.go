package javascript

import (
	"github.com/winezer0/opensca/v3/opensca/model"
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
