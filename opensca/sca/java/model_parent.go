package java

import "strings"

const rangedParentRequiresVersion = "Maven parent version range requires an independent project version"

// A ranged parent supplies management and properties, but Maven requires the
// child to declare its own version rather than inheriting the selected version.
func (p *Pom) adoptRangedParent(version string) {
	p.Parent.Version = version
	for _, key := range []string{"project.parent.version", "pom.parent.version", "parent.version"} {
		p.Properties[key] = &Property{Key: key, Value: version}
	}

}

func (p *Pom) checkRangedParentVersion() {
	dependent := p.rawVersion == ""
	for _, key := range []string{"pom.version", "project.version", "pom.parent.version", "project.parent.version", "parent.version"} {
		dependent = dependent || strings.Contains(p.rawVersion, "${"+key+"}")
	}
	if !dependent {
		return
	}
	p.Version = ""
	p.Issues = append(p.Issues, rangedParentRequiresVersion)
	for _, key := range []string{"project.version", "version", "pom.version"} {
		p.Properties[key] = &Property{Key: key}
	}
}
