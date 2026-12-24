package java

import "github.com/winezer0/scago/inventory"

// prepareMavenDependency derives one edge's effective declaration without
// modifying the source POM or another path's exclusions. Apply the existing
// scope policy after all declaration and management fields have been merged.
func prepareMavenDependency(root, owner *Pom, declaration *PomDependency, local, managed map[string]*PomDependency) *PomDependency {
	dep := prepareMavenOwnerDeclaration(owner, declaration, local)
	if owner != root && !mavenTransitiveEligible(dep) {
		return nil
	}
	if owner != root || dep.Version == "" {
		if d := managed[dep.Index2()]; d != nil {
			if d.Version != "" && d.Version != dep.Version {
				dep.managementEvidence = append(dep.managementEvidence, mavenSourceReference(d, root))
			}
			dep = manageMavenTransitive(dep, d)
			root.Update(dep)
		}
	}
	dep.applyArtifactDefaults()
	if !mavenDependencyScope(root, owner, dep) || owner.NeedExclusion(*dep) {
		return nil
	}
	return dep
}

func prepareMavenOwnerDeclaration(owner *Pom, declaration *PomDependency, local map[string]*PomDependency) *PomDependency {
	value := *declaration
	value.Exclusions = cloneMavenDependencies(declaration.Exclusions)
	dep := &value
	if !dep.declarationKnown {
		dep.declarationVersion, dep.declarationKnown = declaration.Version, true
	}
	dep.declarationEvidence = []inventory.Reference{mavenSourceReference(declaration, owner)}
	dep.managementEvidence = nil
	owner.Update(dep)
	if d := local[dep.Index2()]; d != nil {
		if dep.Version == "" && d.Version != "" {
			dep.managementEvidence = append(dep.managementEvidence, mavenSourceReference(d, owner))
		}
		dep = injectMavenManagement(dep, d)
		owner.Update(dep)
	}
	dep.declaredScope = dep.Scope
	return dep
}

func mavenSourceReference(dep *PomDependency, fallback *Pom) inventory.Reference {
	owner := dep.Define
	if owner == nil {
		owner = fallback
	}
	location := &inventory.Location{LineBase: -1, ColumnBase: -1}
	if owner != nil {
		location.Path = owner.GAV()
		if owner.File != nil && owner.File.Abspath() != "" {
			location.Path = owner.File.Abspath()
		}
	}
	if dep.Start > 0 {
		line := dep.Start
		location.Line, location.LineBase = &line, 1
	}
	return inventory.Reference{Kind: inventory.EvidenceManifest, Location: location}
}
