package java

// mergeMavenFields preserves the dominant declaration and fills only absent
// fields. Optional presence is distinct from its boolean value.
func mergeMavenFields(dominant, fallback *PomDependency) *PomDependency {
	merged := *dominant
	if merged.Version == "" {
		merged.Version = fallback.Version
		merged.RefProperty = fallback.RefProperty
	}
	if merged.Scope == "" {
		merged.Scope = fallback.Scope
	}
	if !merged.optionalDeclared && !merged.Optional {
		merged.Optional = fallback.Optional
		merged.optionalDeclared = fallback.optionalDeclared
	}
	merged.Exclusions = nil
	seen := map[string]bool{}
	for _, list := range [][]*PomDependency{dominant.Exclusions, fallback.Exclusions} {
		for _, exclusion := range list {
			if !seen[exclusion.Index3()] {
				seen[exclusion.Index3()] = true
				copy := *exclusion
				merged.Exclusions = append(merged.Exclusions, &copy)
			}
		}
	}
	return &merged
}

func inheritMavenDependencies(child, parent []*PomDependency) []*PomDependency {
	result := cloneMavenDependencies(child)
	positions := map[string]int{}
	for i, dep := range result {
		positions[dep.Index2()] = i
	}
	for _, dep := range parent {
		if i, exists := positions[dep.Index2()]; exists {
			result[i] = mergeMavenFields(result[i], dep)
			continue
		}
		positions[dep.Index2()] = len(result)
		result = append(result, cloneMavenDependencies([]*PomDependency{dep})[0])
	}
	return result
}

// This mirrors only declaration presence; the position-aware XML decoder keeps
// responsibility for actual values and source locations.
type mavenFieldPresence struct {
	Dependencies []struct {
		Optional *bool `xml:"optional"`
	} `xml:"dependencies>dependency"`
	Management []struct {
		Optional *bool `xml:"optional"`
	} `xml:"dependencyManagement>dependencies>dependency"`
	Profiles []mavenFieldPresence `xml:"profiles>profile"`
}

func (presence mavenFieldPresence) apply(pom *Pom) {
	for i, dep := range presence.Dependencies {
		if i < len(pom.Dependencies) {
			pom.Dependencies[i].optionalDeclared = dep.Optional != nil
		}
	}
	for i, dep := range presence.Management {
		if i < len(pom.DependencyManagement) {
			pom.DependencyManagement[i].optionalDeclared = dep.Optional != nil
		}
	}
	for i, profile := range presence.Profiles {
		if i < len(pom.Profiles) {
			profile.apply(&pom.Profiles[i])
		}
	}
}

// injectMavenManagement fills allowed fields in the owner's declaration.
// Unlike model inheritance, managed optional is not injected.
func injectMavenManagement(declaration, management *PomDependency) *PomDependency {
	result := mergeMavenFields(declaration, management)
	result.Optional, result.optionalDeclared = declaration.Optional, declaration.optionalDeclared
	return result
}

// manageMavenTransitive applies the consumer's management to an eligible edge.
// The owner's transitive eligibility has already been checked by the caller.
func manageMavenTransitive(declaration, management *PomDependency) *PomDependency {
	result := injectMavenManagement(declaration, management)
	if management.Version != "" {
		result.Version, result.RefProperty = management.Version, management.RefProperty
	}
	if management.Scope != "" {
		result.Scope = management.Scope
	}
	return result
}
