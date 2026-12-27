package javascript

import (
	"github.com/package-url/packageurl-go"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/scago/inventory"
	"strings"
)

const (
	npmLockImporter         = "npm_lock_importer"
	npmDependencies         = "dependencies"
	npmDevDependencies      = "devDependencies"
	npmOptionalDependencies = "optionalDependencies"
	npmPeerDependencies     = "peerDependencies"
)

// appendNpmDeclaration exposes lockfile syntax without changing package selection.
func appendNpmDeclaration(parent, target *model.DepGraph, version, scope string, optional bool) {
	if target == nil {
		return
	}
	parent.AppendChild(target)
	effectiveScope := ""
	if scope == npmDevDependencies || parent.Develop {
		effectiveScope = inventory.ScopeDevelopment
	}
	parent.Declarations = append(parent.Declarations, model.DependencyDeclaration{Target: target, Version: version, Scope: scope, EffectiveScope: effectiveScope, Optional: &optional})
}

func shadowedNpmDeclaration(js *PackageJson, name, version string) inventory.Declaration {
	namespace, base := "", name
	if i := strings.LastIndex(name, "/"); i >= 0 {
		namespace, base = name[:i], name[i+1:]
	}
	return inventory.Declaration{SubjectPURL: packageurl.NewPackageURL("npm", namespace, base, "", nil, "").ToString(), Version: version, DeclaredScope: npmDependencies, Disposition: inventory.DeclarationNotPropagated, Reason: inventory.ReasonNPMOptionalPrecedence, Evidence: []inventory.Reference{{Kind: inventory.EvidenceManifest, Location: &inventory.Location{Path: js.File.Relpath(), LineBase: -1, ColumnBase: -1}}}}
}
