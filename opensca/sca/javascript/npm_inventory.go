package javascript

import "github.com/winezer0/opensca/v3/opensca/model"

const (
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
	parent.Declarations = append(parent.Declarations, model.DependencyDeclaration{Target: target, Version: version, Scope: scope, Optional: &optional})
}
