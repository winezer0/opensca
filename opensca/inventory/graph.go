package inventory

import (
	"errors"
	"fmt"
	packageurl "github.com/package-url/packageurl-go"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/sbom"
	"sort"
	"strings"
)

const (
	mavenTypeQualifier       = "type"
	mavenClassifierQualifier = "classifier"
	mavenDefaultPackageType  = "jar"
)

// FromGraphs maps native graph evidence into the common contract without network requests.
func FromGraphs(deps []*model.DepGraph, limits inventory.Limits) (sbom.Document, error) {
	limits = limits.Defaults()
	nodeLimit, componentLimit, edgeLimit := limits.Nodes, limits.Components, limits.Edges
	document := sbom.Document{Format: sbom.FormatCycloneDXJSON, Source: sbom.SourceGenerated}
	var identityIssues []string
	components := make(map[string]int)
	projects := make(map[string]bool)
	edges := make(map[sbom.Edge]struct{})
	visited := make(map[*model.DepGraph]struct{})
	stack := make([]*model.DepGraph, 0, len(deps))
	for index := len(deps) - 1; index >= 0; index-- {
		root := deps[index]
		if root != nil {
			stack = append(stack, root)
		}
	}
	for len(stack) > 0 {
		last := len(stack) - 1
		current := stack[last]
		stack = stack[:last]
		if current == nil {
			continue
		}
		if _, exists := visited[current]; exists {
			continue
		}
		visited[current] = struct{}{}
		if len(visited) > nodeLimit {
			return sbom.Document{}, fmt.Errorf("opensca-local dependency graph exceeds %d nodes", nodeLimit)
		}
		// Keep native development declarations in the independent inventory.

		purl := graphPURL(current)
		project := current.Project && !current.ProjectDependency
		if project && purl != "" && !projects[purl] {
			document.ProjectComponents = append(document.ProjectComponents, graphComponent(purl, current))
			projects[purl] = true
		}
		if !project && purl != "" {
			addGraphComponent(&document, components, purl, current)
		} else if !project && strings.TrimSpace(current.Name) != "" {
			identityIssues = append(identityIssues, fmt.Sprintf("component has no complete package URL: %s@%s", current.Name, current.Version))
		}
		// The shared SBOM limit includes real project roots as well as libraries.
		if len(document.Components)+len(document.ProjectComponents) > componentLimit {
			return sbom.Document{}, sbom.ErrTooManyComponents
		}
		for index := len(current.Children) - 1; index >= 0; index-- {
			child := current.Children[index]
			if child == nil {
				continue
			}
			childPURL := graphPURL(child)
			if purl != "" && childPURL != "" && verifiedDependencyEdge(current, child) {
				edge := sbom.Edge{From: purl, To: childPURL, Relationship: "depends_on"}
				if _, exists := edges[edge]; !exists {
					if len(edges) >= edgeLimit {
						return sbom.Document{}, fmt.Errorf("opensca-local dependency graph exceeds %d edges", edgeLimit)
					}
					edges[edge] = struct{}{}
				}
			}
			stack = append(stack, child)
		}
	}
	for edge := range edges {
		document.Edges = append(document.Edges, edge)
	}
	sort.Slice(document.Edges, func(i, j int) bool {
		if document.Edges[i].From == document.Edges[j].From {
			return document.Edges[i].To < document.Edges[j].To
		}
		return document.Edges[i].From < document.Edges[j].From
	})
	if err := retainOccurrences(&document, deps, nodeLimit); err != nil {
		return sbom.Document{}, err
	}
	if len(document.Components)+len(document.ProjectComponents) > componentLimit {
		return sbom.Document{}, sbom.ErrTooManyComponents
	}
	if len(document.Relations) > edgeLimit {
		return sbom.Document{}, fmt.Errorf("native inventory exceeds %d edges", edgeLimit)
	}
	document = sbom.NormalizeProjectRoots(document)
	if len(identityIssues) > 0 {
		return document, errors.New(strings.Join(identityIssues, "; "))
	}
	return inventory.Normalize(document), nil
}

func graphPURL(node *model.DepGraph) string {
	if node == nil {
		return ""
	}
	purl := model.CanonicalPurl(strings.TrimSpace(node.PackageURL))
	if purl != "" {
		return purl
	}
	if explicit, err := packageurl.FromString(strings.TrimSpace(node.PackageURL)); err == nil && explicit.Version == "" && explicit.Name != "" && explicit.Type != "" {
		if explicit.Type != packageurl.TypeMaven || explicit.Namespace != "" {
			return explicit.ToString()
		}
	}
	purl = model.QualifiedPurl(strings.TrimSpace(node.Vendor), strings.TrimSpace(node.Name), strings.TrimSpace(node.Version), node.Language, node.PackageType, node.Classifier)
	if purl == "" && strings.TrimSpace(node.Version) == "" {
		purl = model.VersionlessPurl(node.Vendor, node.Name, node.Language)
		return qualifiedVersionlessPURL(purl, node)
	}
	return purl
}

func addGraphComponent(document *sbom.Document, indexes map[string]int, purl string, node *model.DepGraph) {
	component := graphComponent(purl, node)
	key := inventory.ComponentID(component, document.Origin)
	if index, exists := indexes[key]; exists {
		sbom.MergeVersionEvidence(&document.Components[index], component)
		document.Components[index].Direct = document.Components[index].Direct || component.Direct
		return
	}
	indexes[key] = len(document.Components)
	document.Components = append(document.Components, component)
}

func qualifiedVersionlessPURL(purl string, node *model.DepGraph) string {
	if purl == "" || node.Language != model.Lan_Java {
		return purl
	}
	identity, err := packageurl.FromString(purl)
	if err != nil {
		return ""
	}
	qualifiers := make(map[string]string)
	if node.PackageType != "" && node.PackageType != mavenDefaultPackageType {
		qualifiers[mavenTypeQualifier] = node.PackageType
	}
	if node.Classifier != "" {
		qualifiers[mavenClassifierQualifier] = node.Classifier
	}
	identity.Qualifiers = packageurl.QualifiersFromMap(qualifiers)
	return identity.ToString()
}

func graphComponent(purl string, node *model.DepGraph) sbom.Component {
	return sbom.Component{
		Context: node.Context, DeclaredVersion: node.DeclaredVersion,
		VersionSource: node.VersionSource,
		BOMRef:        node.PackageURL,
		Evidence:      []inventory.Reference{{NodeID: node.PackageURL, Location: &inventory.Location{Path: node.Path}}},
		Declarations:  []inventory.Declaration{{Version: node.DeclaredVersion, Scope: dependencyScope(node)}},
		PURL:          purl,
		Name:          node.Name,
		Namespace:     node.Vendor,
		Version:       node.Version,
		Ecosystem:     sbom.EcosystemForPURL(purl),
		Direct:        node.Direct,
	}
}

func dependencyScope(node *model.DepGraph) string {
	if node.Develop {
		return inventory.ScopeDevelopment
	}
	return ""
}

// verifiedDependencyEdge distinguishes a root's unattached transitive facts from
// its declared dependencies. Resolvers retain these facts after path collection
// fails, without asserting that the project depends on them directly.
func verifiedDependencyEdge(parent, child *model.DepGraph) bool {
	return !parent.Project || parent.ProjectDependency || !child.DirectKnown || child.Direct
}
