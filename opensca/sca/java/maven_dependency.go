package java

// prepareMavenDependency derives one edge's effective declaration without
// modifying the source POM or another path's exclusions. Scope policy remains
// the existing static-parser policy; this task changes graph construction only.
func prepareMavenDependency(root, owner *Pom, declaration *PomDependency, local, managed map[string]*PomDependency) *PomDependency {
	value := *declaration
	value.Exclusions = append([]*PomDependency(nil), declaration.Exclusions...)
	dep := &value
	if dep.Scope == "provided" || dep.Optional || (owner != root && dep.Scope == "test") {
		return nil
	}
	if owner != root {
		d := local[dep.Index2()]
		if d != nil && (d.Optional || d.Scope == "provided" || d.Scope == "test") {
			return nil
		}
	}
	owner.Update(dep)
	if d := local[dep.Index2()]; d != nil {
		exclusions := append(dep.Exclusions, d.Exclusions...)
		if dep.Version == "" {
			dep = replacePomDependency(dep, d, false)
		}
		dep.Exclusions = exclusions
		owner.Update(dep)
	}
	if owner != root || dep.Version == "" {
		if d := managed[dep.Index2()]; d != nil {
			exclusions := append(dep.Exclusions, d.Exclusions...)
			dep = replacePomDependency(dep, d, true)
			dep.Exclusions = exclusions
			root.Update(dep)
		}
	}
	if owner.NeedExclusion(*dep) {
		return nil
	}
	return dep
}
