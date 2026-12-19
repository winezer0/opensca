package format

import (
	"crypto/sha256"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/CycloneDX/cyclonedx-go"
	"github.com/winezer0/opensca/v3/cmd/detail"
	"github.com/winezer0/opensca/v3/opensca/model"
)

// ComponentRef is stable across scans, including components without a PURL.
func ComponentRef(n *detail.DepDetailGraph) string {
	if p := n.Purl(); p != "" {
		return p
	}
	return fmt.Sprintf("urn:opensca:component:%x", sha256.Sum256([]byte(n.Key())))
}

// CycloneDXBOM preserves the graph and stable package identities.
func CycloneDXBOM(dep *detail.DepDetailGraph) *cyclonedx.BOM {
	bom := cyclonedx.NewBOM()
	components := []cyclonedx.Component{}
	edges := map[string]map[string]bool{}
	seen := map[string]bool{}
	if dep == nil {
		bom.Components = &components
		return bom
	}
	rootRef := ComponentRef(dep)
	direct, directKnown := map[string]bool{}, map[string]bool{}
	projects := map[string]bool{}
	for _, n := range dependencyGraphNodes(dep) {
		ref := ComponentRef(n)
		direct[ref] = direct[ref] || n.Direct
		directKnown[ref] = directKnown[ref] || n.DirectKnown
		projects[ref] = projects[ref] || n.Project
	}
	if dep.Name != "" && dep.Project {
		root := cycloneDXComponent(dep, direct, directKnown, true)
		bom.Metadata = &cyclonedx.Metadata{Component: &root}
	}
	visited := map[*detail.DepDetailGraph]bool{}
	dep.ForEach(func(n *detail.DepDetailGraph) bool {
		if visited[n] {
			return false
		}
		visited[n] = true
		ref := ComponentRef(n)
		if (n == dep || n.Name != "") && edges[ref] == nil {
			edges[ref] = map[string]bool{}
		}
		isMetadata := bom.Metadata != nil && ref == rootRef
		if !isMetadata && !seen[ref] && n.Name != "" {
			seen[ref] = true
			components = append(components, cycloneDXComponent(n, direct, directKnown, projects[ref]))
		}
		return true
	})
	for _, edge := range dependencyGraphEdges(dep) {
		parentRef, childRef := ComponentRef(edge.Parent), ComponentRef(edge.Child)
		if parentRef == childRef {
			continue
		}
		if edges[parentRef] == nil {
			edges[parentRef] = map[string]bool{}
		}
		edges[parentRef][childRef] = true
	}
	valid := map[string]bool{}
	if bom.Metadata != nil {
		valid[rootRef] = true
	}
	for _, c := range components {
		valid[c.BOMRef] = true
	}
	refs := []string{}
	for ref := range edges {
		if valid[ref] {
			refs = append(refs, ref)
		}
	}
	sort.Strings(refs)
	dependencies := []cyclonedx.Dependency{}
	for _, ref := range refs {
		children := []string{}
		for child := range edges[ref] {
			if valid[child] {
				children = append(children, child)
			}
		}
		sort.Strings(children)
		dependencies = append(dependencies, cyclonedx.Dependency{Ref: ref, Dependencies: &children})
	}
	sort.Slice(components, func(i, j int) bool { return components[i].BOMRef < components[j].BOMRef })
	bom.Components, bom.Dependencies = &components, &dependencies
	return bom
}

func cycloneDXComponent(n *detail.DepDetailGraph, direct, known map[string]bool, project bool) cyclonedx.Component {
	typ := cyclonedx.ComponentTypeLibrary
	if project {
		typ = cyclonedx.ComponentTypeApplication
	}
	purl := n.Purl()
	if purl == "" && n.Version == "" {
		purl = model.VersionlessPurl(n.Vendor, n.Name, model.Language(n.Language))
	}
	properties := []cyclonedx.Property{
		{Name: model.CycloneDXVersionSourceProperty, Value: n.VersionSource},
		{Name: model.CycloneDXDeclaredVersionProperty, Value: n.DeclaredVersion},
	}
	if project {
		properties = append(properties, cyclonedx.Property{Name: model.CycloneDXProjectProperty, Value: strconv.FormatBool(true)})
	}
	ref := ComponentRef(n)
	if known[ref] {
		properties = append(properties, cyclonedx.Property{Name: model.CycloneDXDirectProperty, Value: strconv.FormatBool(direct[ref])})
	}
	return cyclonedx.Component{BOMRef: ref, Type: typ, Group: n.Vendor, Name: n.Name[strings.LastIndex(n.Name, "/")+1:], Version: n.Version, PackageURL: purl, Properties: &properties}
}

func cyclonedxbom(dep *detail.DepDetailGraph) *cyclonedx.BOM { return CycloneDXBOM(dep) }

func reportBOM(report Report) *cyclonedx.BOM {
	bom := CycloneDXBOM(report.DepDetailGraph)
	props := []cyclonedx.Property{}
	missingPURL := map[string]bool{}
	if report.DepDetailGraph != nil {
		report.DepDetailGraph.ForEach(func(n *detail.DepDetailGraph) bool {
			if n != report.DepDetailGraph && !n.Project && n.Name != "" && n.Purl() == "" {
				identity := n.Name + "@" + n.Version
				if !missingPURL[identity] {
					missingPURL[identity] = true
					props = append(props, cyclonedx.Property{
						Name:  "opensca:diagnostic",
						Value: "dependency has no valid PURL; OSV matching may be incomplete: " + identity,
					})
				}
			}
			return true
		})
	}
	for _, issue := range report.TaskInfo.Diagnostics {
		props = append(props, cyclonedx.Property{Name: "opensca:diagnostic", Value: issue})
	}
	if report.TaskInfo.ErrorString != "" {
		props = append(props, cyclonedx.Property{Name: "opensca:error", Value: report.TaskInfo.ErrorString})
	}
	if len(props) > 0 {
		bom.Properties = &props
	}
	return bom
}

func CycloneDXJson(report Report, out string) error {
	bom := reportBOM(report)
	return outWrite(out, func(w io.Writer) error {
		return cyclonedx.NewBOMEncoder(w, cyclonedx.BOMFileFormatJSON).SetPretty(true).Encode(bom)
	})
}

func CycloneDXXml(report Report, out string) error {
	bom := reportBOM(report)
	return outWrite(out, func(w io.Writer) error {
		return cyclonedx.NewBOMEncoder(w, cyclonedx.BOMFileFormatXML).SetPretty(true).Encode(bom)
	})
}
