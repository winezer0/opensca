package javascript

import (
	"context"
	"errors"
	"fmt"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npmsource"
	"path/filepath"
	"strings"
)

type pnpmSourceResolver struct {
	file     *model.File
	resolver *npmsource.Resolver
}

func newPnpmSourceResolver(parent, file *model.File) *pnpmSourceResolver {
	root := filepath.Dir(file.Abspath())
	if parent != nil && parent.Abspath() != "" {
		root = parent.Abspath()
	}
	base, err := filepath.Rel(root, filepath.Dir(file.Abspath()))
	if err != nil {
		base = ".."
	}
	return &pnpmSourceResolver{file: file, resolver: npmsource.NewResolver(root, filepath.ToSlash(base))}
}

// node preserves unknown identities without rejecting unrelated packages.
func (r *pnpmSourceResolver) node(ctx context.Context, name, source string, meta *pnpmPackage) *model.DepGraph {
	file := r.file
	n := &model.DepGraph{Name: name, Develop: true, Path: file.Relpath() + "/" + source, SourcePath: file.Relpath(), DeclaredVersion: source, VersionSource: model.VersionSourceUnresolved, Context: map[string]string{npmsource.ContextSource: source}}
	id, err := r.resolver.Resolve(ctx, name, source, npmsource.Metadata{Name: meta.Name, Version: meta.Version})
	if err == nil {
		n.Name, n.Version, n.VersionSource = id.Name, id.Version, id.VersionSource
		return n
	}
	code := npmsource.DiagnosticUnresolved
	if errors.Is(err, npmsource.ErrIdentityConflict) {
		code = npmsource.DiagnosticConflict
	}
	n.Diagnostics = append(n.Diagnostics, pnpmDiagnostic(file, code, fmt.Sprintf("package source %q metadata unavailable: %v", source, err)))
	return n
}

func pnpmDiagnostic(file *model.File, code, message string) inventory.Diagnostic {
	return inventory.Diagnostic{Code: code, Message: message, Ecosystem: "npm", Category: inventory.DiagnosticCoverage, CoverageImpact: inventory.CoverageIncomplete, Evidence: []inventory.Reference{{Location: &inventory.Location{Path: strings.ReplaceAll(file.Relpath(), "\\", "/"), LineBase: -1, ColumnBase: -1}}}}
}
