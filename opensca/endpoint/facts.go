package endpoint

import (
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/opensca/v3/opensca/versionaudit"
)

// Facts copies a parser graph without catalog access or candidate substitution.
// Every verified edge is retained, including shared nodes and cycles. The
// parser's graph and its scratch state remain owned by the parser.
func Facts(root *model.DepGraph) *model.DepGraph {
	if root == nil {
		return nil
	}
	copies := map[*model.DepGraph]*model.DepGraph{}
	queue := []*model.DepGraph{root}
	var originals []*model.DepGraph
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		if n == nil || copies[n] != nil {
			continue
		}
		copies[n] = fact(n)
		originals = append(originals, n)
		queue = append(queue, n.Children...)
	}
	for _, n := range originals {
		for _, child := range n.Children {
			copies[n].AppendChild(copies[child])
		}
	}
	return copies[root]
}

func fact(n *model.DepGraph) *model.DepGraph {
	base := clone(n)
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
		} else {
			base.Issues = append(base.Issues, missingConcreteVersionDiagnostic+nameForDiagnostic(n))
		}
	} else if base.VersionSource == "" {
		base.VersionSource = string(versionaudit.Actual)
	}
	return base
}
