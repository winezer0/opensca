package java

const (
	mavenScopeCompile      = "compile"
	mavenScopeRuntime      = "runtime"
	mavenScopeProvided     = "provided"
	mavenScopeTest         = "test"
	mavenScopeSystem       = "system"
	mavenScopeImport       = "import"
	mavenTypeJar           = "jar"
	mavenTypeTestJar       = "test-jar"
	mavenTypeJavaSource    = "java-source"
	mavenTypeJavadoc       = "javadoc"
	mavenTypeEJBClient     = "ejb-client"
	mavenClassifierTests   = "tests"
	mavenClassifierSources = "sources"
	mavenClassifierJavadoc = "javadoc"
	mavenClassifierClient  = "client"
)

func (dep *PomDependency) applyArtifactDefaults() {
	if dep.Type == "" {
		dep.Type = mavenTypeJar
	}
	if dep.Classifier != "" {
		return
	}
	switch dep.Type {
	case mavenTypeTestJar:
		dep.Classifier = mavenClassifierTests
	case mavenTypeJavaSource:
		dep.Classifier = mavenClassifierSources
	case mavenTypeJavadoc:
		dep.Classifier = mavenClassifierJavadoc
	case mavenTypeEJBClient:
		dep.Classifier = mavenClassifierClient
	}
}

// Effective scope belongs to a dependency path, not just its coordinates.
// The project's own optional/provided declarations remain audit facts.
func mavenDependencyScope(root, owner *Pom, dep *PomDependency) bool {
	if dep.Scope == "" {
		dep.Scope = mavenScopeCompile
	}
	if owner == root {
		return true
	}
	if !mavenTransitiveEligible(dep) {
		return false
	}
	dep.Scope = deriveMavenScope(owner.Scope, dep.Scope)
	return dep.Scope != ""
}

func deriveMavenScope(parent, declaration string) string {
	if declaration == "" {
		declaration = mavenScopeCompile
	}
	switch parent {
	case mavenScopeSystem:
		return ""
	case mavenScopeRuntime, mavenScopeProvided, mavenScopeTest:
		return parent
	}
	return declaration
}

// mavenTransitiveEligible checks the owner's declaration before root management.
func mavenTransitiveEligible(dep *PomDependency) bool {
	if dep.Optional {
		return false
	}
	switch dep.Scope {
	case mavenScopeProvided, mavenScopeTest, mavenScopeSystem, mavenScopeImport:
		return false
	}
	return true
}
