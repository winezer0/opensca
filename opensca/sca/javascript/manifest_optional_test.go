package javascript

import (
	"encoding/json"
	"github.com/winezer0/opensca/v4/opensca/model"
	"github.com/winezer0/scago/inventory"
	"testing"
)

func TestManifestOptionalPrecedenceAndSharedDevelopment(t *testing.T) {
	var pkg PackageJson
	if err := json.Unmarshal([]byte(`{"name":"app","dependencies":{"shared":"1.0.0","opt":"0.1.0"},"optionalDependencies":{"opt":"2.0.0"},"devDependencies":{"shared":"^1","dev":"3"}}`), &pkg); err != nil {
		t.Fatal(err)
	}
	pkg.File = model.NewFile("", "app/package.json")
	root := ParsePackageJsonWithNode(&pkg, nil, nil)
	if len(root.Children) != 3 || len(root.UnpropagatedDeclarations) != 1 || len(root.Declarations) != 4 {
		t.Fatalf("root=%+v", root)
	}
	for _, d := range root.Children {
		if d.Version != "" || d.DeclaredVersion == "" {
			t.Fatalf("invented version: %+v", d)
		}
		if d.Name == "opt" && (d.DeclaredVersion != "2.0.0" || d.Develop) {
			t.Fatalf("optional=%+v", d)
		}
		if d.Name == "shared" && d.Develop {
			t.Fatalf("shared=%+v", d)
		}
	}
	if d := root.UnpropagatedDeclarations[0]; d.Reason != inventory.ReasonNPMOptionalPrecedence || d.Version != "0.1.0" {
		t.Fatalf("shadowed=%+v", d)
	}
}

func TestMissingOptionalLockRetainsOnlyDeclaration(t *testing.T) {
	pkg := &PackageJson{Name: "app", OptionalDependencies: map[string]string{"absent": "^1"}, File: model.NewFile("", "package.json")}
	root := ParsePackageJsonWithLockV3(pkg, &PackageLock{LockfileVersion: 3, Packages: map[string]*PackageJson{}})
	if len(root.Children) != 0 || len(root.UnpropagatedDeclarations) != 1 {
		t.Fatalf("root=%+v", root)
	}
	d := root.UnpropagatedDeclarations[0]
	if d.Reason != inventory.ReasonNPMOptionalNotLocked || d.Version != "^1" || !*d.Optional {
		t.Fatalf("declaration=%+v", d)
	}
}

func TestWorkspaceOverridesAreNotRootRules(t *testing.T) {
	for _, raw := range []string{`["packages/*"]`, `{"packages":["packages/*"]}`} {
		manifests := map[string]*PackageJson{".": {Workspaces: json.RawMessage(raw)}, "packages/app": {}, "independent": {}}
		if !npmProjectRoot(".", manifests) || npmProjectRoot("packages/app", manifests) || !npmProjectRoot("independent", manifests) {
			t.Fatalf("incorrect roots: %s", raw)
		}
	}
}

func TestNestedOptionalEvidenceUsesLockSource(t *testing.T) {
	pkg := &PackageJson{Name: "app", Dependencies: map[string]string{"parent": "1"}, File: model.NewFile("", "app/package.json")}
	lock := &PackageLock{LockfileVersion: 3, File: model.NewFile("", "app/package-lock.json"), Packages: map[string]*PackageJson{"node_modules/parent": {Name: "parent", Version: "1", OptionalDependencies: map[string]string{"absent": "^1"}}}}
	root := ParsePackageJsonWithLockV3(pkg, lock)
	if len(root.Children) != 1 || len(root.Children[0].UnpropagatedDeclarations) != 1 {
		t.Fatalf("graph=%+v", root)
	}
	d := root.Children[0].UnpropagatedDeclarations[0]
	if d.Evidence[0].Location.Path != "app/package-lock.json" || d.Context[npmLockImporter] != "node_modules/parent" {
		t.Fatalf("wrong syntax source: %+v", d)
	}
}
