package endpoint

import (
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/scago/localpackage"
	"github.com/winezer0/scago/versionaudit"
)

// Facts copies a parser graph without catalog access or candidate substitution.
// Every verified edge is retained, including shared nodes and cycles. The
// parser's graph and its scratch state remain owned by the parser.
func Facts(root *model.DepGraph) *model.DepGraph {
	return copyGraph(root, false, fact)
}

func fact(n *model.DepGraph) *model.DepGraph {
	base := n.CloneMetadata()
	if n.Project {
		base.DeclaredVersion = ""
		return base
	}
	if n.Name == "" {
		return base
	}
	if base.Version != "" && (!model.IsConcreteVersion(base.Version) || versionaudit.IsConstraint(base.Version)) {
		if base.DeclaredVersion == "" {
			base.DeclaredVersion = base.Version
		}
		base.Version, base.PackageURL = "", ""
	}
	if base.Version == "" {
		base.VersionSource = model.VersionSourceUnresolved
		declaration, err := versionaudit.ParseDeclaration(versionaudit.Declaration{Ecosystem: string(base.Language), Name: base.Name, Constraint: base.DeclaredVersion})
		if err == nil && declaration.Exact != "" {
			base.VersionSource = string(versionaudit.DeclaredExact)
		} else if !hasLocalIdentityDiagnostic(base) {
			base.Issues = append(base.Issues, missingConcreteVersionDiagnostic+nameForDiagnostic(n))
		}
	} else if base.VersionSource == "" {
		base.VersionSource = string(versionaudit.Actual)
	}
	return base
}

// hasLocalIdentityDiagnostic prevents an attributed parser diagnosis from also
// becoming an unlinked legacy "version undetermined" warning.
func hasLocalIdentityDiagnostic(node *model.DepGraph) bool {
	for _, d := range node.Diagnostics {
		if d.Code == localpackage.DiagnosticUnresolved || d.Code == localpackage.DiagnosticConflict {
			return true
		}
	}
	return false
}
