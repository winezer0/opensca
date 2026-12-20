package sbom

import (
	"encoding/json"
	"encoding/xml"
	"io"
	"strings"

	"github.com/winezer0/opensca/v3/opensca/model"
)

func ParseSpdx(f *model.File) *model.DepGraph {

	depIdMap := map[string]*model.DepGraph{}
	_dep := model.NewDepGraphMap(func(s ...string) string {
		return s[0]
	}, func(s ...string) *model.DepGraph {
		return &model.DepGraph{
			Vendor:   s[1],
			Name:     s[2],
			Version:  s[3],
			Language: model.Language(s[4]),
		}
	}).LoadOrStore

	// 记录spdx中的tag信息
	tags := map[string]string{}
	storePackage := func() {
		dep := _dep(tags["id"], tags["group"], tags["name"], tags["version"], tags["language"])
		dep.SetPackageURL(tags["purl"])
		applyVersionComment(dep, tags["comment"])
		depIdMap[tags["id"]] = dep
	}
	checkAndSet := func(k, v string) {
		if _, ok := tags[k]; ok {
			storePackage()
			tags = map[string]string{}
		}
		tags[k] = strings.TrimSpace(v)
	}
	var relations []model.Relationship

	start := false
	f.ReadLine(func(line string) {
		i := strings.Index(line, ":")
		if strings.HasPrefix(line, "#") || i == -1 {
			return
		}
		if strings.HasPrefix(line, "PackageName:") {
			start = true
		}
		if !start {
			return
		}
		k := strings.TrimSpace(line[:i])
		v := strings.TrimSpace(line[i+1:])
		switch k {
		case "PackageName":
			checkAndSet("name", v)
		case "PackageVersion":
			checkAndSet("version", v)
		case "PackageComment":
			checkAndSet("comment", v)
		case "PackageSupplier":
			checkAndSet("group", strings.TrimPrefix(v, "Organization:"))
		case "SPDXID":
			checkAndSet("id", v)
		case "ExternalRef":
			words := strings.Fields(v)
			if len(words) >= 3 && words[len(words)-2] == "purl" {
				checkAndSet("purl", words[len(words)-1])
			}
		case "Relationship":
			fields := strings.Fields(v)
			if len(fields) == 3 {
				relations = append(relations, model.Relationship{
					SPDXElementID:      fields[0],
					RelationshipType:   fields[1],
					RelatedSPDXElement: fields[2],
				})
			}
		}
	})
	storePackage()

	if len(depIdMap) == 0 {
		return nil
	}

	for _, relation := range relations {
		appendSpdxDependency(depIdMap, relation)
	}

	var roots []*model.DepGraph
	for _, dep := range depIdMap {
		if len(dep.Parents) == 0 && dep.Name != "" {
			roots = append(roots, dep)
		}
	}

	if len(roots) == 1 {
		return roots[0]
	}

	root := &model.DepGraph{Path: f.Relpath()}
	for _, r := range roots {
		root.AppendChild(r)
	}
	return root
}

func ParseSpdxJson(f *model.File) *model.DepGraph {
	doc := &model.SpdxDocument{}
	f.OpenReader(func(reader io.Reader) {
		json.NewDecoder(reader).Decode(&doc)
	})
	return parseSpdxDoc(f, doc)
}

func ParseSpdxXml(f *model.File) *model.DepGraph {
	doc := &model.SpdxDocument{}
	f.OpenReader(func(reader io.Reader) {
		xml.NewDecoder(reader).Decode(&doc)
	})
	return parseSpdxDoc(f, doc)
}

func parseSpdxDoc(f *model.File, doc *model.SpdxDocument) *model.DepGraph {

	if doc == nil || doc.SPDXVersion == "" {
		return nil
	}

	depIdMap := map[string]*model.DepGraph{}
	_dep := model.NewDepGraphMap(func(s ...string) string {
		return s[0]
	}, func(s ...string) *model.DepGraph {
		return &model.DepGraph{
			Vendor:  s[1],
			Name:    s[2],
			Version: s[3],
		}
	})

	if len(doc.Packages) == 0 {
		return nil
	}

	for _, pkg := range doc.Packages {
		vendor := strings.TrimSpace(strings.TrimPrefix(pkg.Supplier, "Organization:"))
		dep := _dep.LoadOrStore(pkg.SPDXID, vendor, pkg.Name, pkg.Version)
		applyVersionComment(dep, pkg.Comment)
		for _, ref := range pkg.ExternalRefs {
			if ref.ReferenceType == "purl" {
				if dep.SetPackageURL(ref.ReferenceLocator) {
					break
				}
			}
		}
		depIdMap[pkg.SPDXID] = dep
	}

	for _, relation := range doc.Relationships {
		appendSpdxDependency(depIdMap, relation)
	}

	root := &model.DepGraph{Path: f.Relpath()}
	for _, dep := range depIdMap {
		if len(dep.Parents) == 0 {
			root.AppendChild(dep)
		}
	}

	return root
}

func applyVersionComment(dep *model.DepGraph, comment string) {
	var evidence struct {
		DeclaredVersion string `json:"declared_version"`
		VersionSource   string `json:"version_source"`
	}
	if json.Unmarshal([]byte(comment), &evidence) == nil {
		dep.DeclaredVersion, dep.VersionSource = evidence.DeclaredVersion, evidence.VersionSource
	}
}

func appendSpdxDependency(depIdMap map[string]*model.DepGraph, relation model.Relationship) {
	parentID, childID := relation.SPDXElementID, relation.RelatedSPDXElement
	switch strings.ToUpper(strings.TrimSpace(relation.RelationshipType)) {
	case "DEPENDS_ON":
	case "DEPENDENCY_OF":
		parentID, childID = childID, parentID
	default:
		return
	}

	parent, child := depIdMap[parentID], depIdMap[childID]
	if parent == nil || child == nil {
		return
	}
	parent.AppendChild(child)
}
