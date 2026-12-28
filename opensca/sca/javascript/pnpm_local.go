package javascript

import (
	"context"
	"errors"
	"fmt"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/localpackage"
	"path/filepath"
	"strings"
)

type pnpmLocalResolver struct {
	file     *model.File
	resolver *localpackage.Resolver
}

func newPnpmLocalResolver(parent, file *model.File) *pnpmLocalResolver {
	root := filepath.Dir(file.Abspath())
	if parent != nil && parent.Abspath() != "" {
		root = parent.Abspath()
	}
	base, err := filepath.Rel(root, filepath.Dir(file.Abspath()))
	if err != nil {
		base = ".."
	}
	return &pnpmLocalResolver{file: file, resolver: localpackage.NewResolver(root, filepath.ToSlash(base))}
}

// node preserves unknown identities without rejecting unrelated packages.
func (r *pnpmLocalResolver) node(ctx context.Context, name, source string, meta *pnpmPackage) *model.DepGraph {
	file := r.file
	n := &model.DepGraph{Name: name, Develop: true, Path: file.Relpath() + "/" + source, SourcePath: file.Relpath(), DeclaredVersion: source, VersionSource: model.VersionSourceUnresolved, Context: map[string]string{localpackage.ContextSource: source}}
	id, err := r.resolver.Resolve(ctx, name, source, localpackage.Metadata{Name: meta.Name, Version: meta.Version})
	if err == nil {
		n.Name, n.Version, n.VersionSource = id.Name, id.Version, id.VersionSource
		return n
	}
	code := localpackage.DiagnosticUnresolved
	if errors.Is(err, localpackage.ErrIdentityConflict) {
		code = localpackage.DiagnosticConflict
	}
	n.Diagnostics = append(n.Diagnostics, pnpmDiagnostic(file, code, fmt.Sprintf("local package %q metadata unavailable: %v", source, err)))
	return n
}

func pnpmDiagnostic(file *model.File, code, message string) inventory.Diagnostic {
	return inventory.Diagnostic{Code: code, Message: message, Ecosystem: "npm", Category: inventory.DiagnosticCoverage, CoverageImpact: inventory.CoverageIncomplete, Evidence: []inventory.Reference{{Location: &inventory.Location{Path: strings.ReplaceAll(file.Relpath(), "\\", "/"), LineBase: -1, ColumnBase: -1}}}}
}
