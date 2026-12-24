package java

import (
	packageurl "github.com/package-url/packageurl-go"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/scago/inventory"
)

func retainUnpropagatedOptional(root, owner *Pom, declaration *PomDependency, local map[string]*PomDependency, node *model.DepGraph) {
	if owner == root {
		return
	}
	observed := prepareMavenOwnerDeclaration(owner, declaration, local)
	if observed.Optional {
		node.UnpropagatedDeclarations = append(node.UnpropagatedDeclarations, unpropagatedOptional(owner, observed))
	}
}

func unpropagatedOptional(owner *Pom, dep *PomDependency) inventory.Declaration {
	optional := true
	qualifiers := packageurl.Qualifiers{}
	if dep.Type != "" {
		qualifiers = append(qualifiers, packageurl.Qualifier{Key: "type", Value: dep.Type})
	}
	if dep.Classifier != "" {
		qualifiers = append(qualifiers, packageurl.Qualifier{Key: "classifier", Value: dep.Classifier})
	}
	subject := packageurl.PackageURL{Type: packageurl.TypeMaven, Namespace: dep.GroupId, Name: dep.ArtifactId, Version: dep.Version, Qualifiers: qualifiers}
	ownerPURL := packageurl.PackageURL{Type: packageurl.TypeMaven, Namespace: owner.GroupId, Name: owner.ArtifactId, Version: owner.Version}
	d := inventory.Declaration{
		SubjectPURL: subject.ToString(),
		OwnerPURL:   ownerPURL.ToString(),
		Version:     dep.declarationVersion, Scope: dep.Scope, DeclaredScope: dep.Scope, Optional: &optional,
		Disposition: inventory.DeclarationNotPropagated, Reason: inventory.ReasonExternalOptional,
		Evidence: dep.declarationEvidence,
		Context:  map[string]string{"dependency_path": owner.ImportPathStack()},
	}
	for _, e := range dep.Exclusions {
		d.Exclusions = append(d.Exclusions, e.GroupId+":"+e.ArtifactId)
	}
	return d
}
