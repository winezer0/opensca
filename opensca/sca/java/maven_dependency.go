package java

// prepareMavenDependency derives one edge's effective declaration without
// modifying the source POM or another path's exclusions. Apply the existing
// scope policy after all declaration and management fields have been merged.
func prepareMavenDependency(root, owner *Pom, declaration *PomDependency, local, managed map[string]*PomDependency) *PomDependency {
	value := *declaration
	value.Exclusions = append([]*PomDependency(nil), declaration.Exclusions...)
	dep := &value
	owner.Update(dep)
	if d := local[dep.Index2()]; d != nil {
		dep = replacePomDependency(dep, d, false)
		owner.Update(dep)
	}
	if owner != root || dep.Version == "" {
		if d := managed[dep.Index2()]; d != nil {
			dep = replacePomDependency(dep, d, true)
			root.Update(dep)
		}
	}
	dep.applyArtifactDefaults()
	dep.declaredScope = dep.Scope
	if !mavenDependencyScope(root, owner, dep) {
		return nil
	}
	if owner.NeedExclusion(*dep) {
		return nil
	}
	return dep
}
