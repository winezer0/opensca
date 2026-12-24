package java

import (
	"context"
	"fmt"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/versionaudit/mavenversion"
	"strings"
)

type Activation struct {
	ActiveByDefault bool   `xml:"activeByDefault"`
	JDK             string `xml:"jdk"`
	OS              struct {
		Name    string `xml:"name"`
		Family  string `xml:"family"`
		Arch    string `xml:"arch"`
		Version string `xml:"version"`
	} `xml:"os"`
	Property struct {
		Name  string `xml:"name"`
		Value string `xml:"value"`
	} `xml:"property"`
	File struct {
		Exists  string `xml:"exists"`
		Missing string `xml:"missing"`
	} `xml:"file"`
}

// Dependency models contribute inherited dependencies and properties, but their
// reactor modules are never built as modules of the consuming project.
type dependencyModelKey struct{}

const (
	unknownJDKActivation          = "unsupported or unresolved profile JDK activation"
	conservativeProfileDiagnostic = "; activation unknown, conservatively included"
	unknownTargetJDK              = "profile target JDK unknown; configure java.jdk or select profiles explicitly"
	unknownTargetOS               = "profile target OS unknown"
	unknownTargetEnvironment      = "profile target environment property unknown: "
	unknownTargetFile             = "profile target file state unknown: "
	profileActivationDiagnostic   = "profile %q: %s"
)

func (p *Pom) unknownActivation(reason string) {
	p.Issues = append(p.Issues, reason+conservativeProfileDiagnostic)
	pom := p.profileOwner()
	p.Diagnostics = append(p.Diagnostics, inventory.Diagnostic{Code: inventory.DiagnosticProfileActivationUnknown, Message: reason + conservativeProfileDiagnostic, Category: inventory.DiagnosticCoverage, CoverageImpact: inventory.CoverageIncomplete, POM: pom, UnknownConditions: []string{reason}})
}

func (p *Pom) applyProfiles(ctx context.Context) {
	cfg := ConfigFrom(ctx)
	explicit, disabled := map[string]bool{}, map[string]bool{}
	for _, id := range cfg.Profiles {
		id = strings.TrimSpace(id)
		if strings.HasPrefix(id, "!") || strings.HasPrefix(id, "-") {
			disabled[id[1:]] = true
		} else {
			explicit[id] = true
		}
	}
	active := []Pom{}
	defaults := []Pom{}
	definiteActive := false
	graphDefault := false
	for _, profile := range p.Profiles {
		graphDefault = graphDefault || profile.Activation.ActiveByDefault && profileAffectsDependencyGraph(ctx, profile)
	}
	for _, profile := range p.Profiles {
		if disabled[profile.ID] {
			continue
		}
		if explicit[profile.ID] {
			active = append(active, profile)
			definiteActive = true
			continue
		}
		issueStart := len(p.Issues)
		diagnosticStart := len(p.Diagnostics)
		match, known := p.profileActivation(ctx, profile.Activation, graphDefault || profileAffectsDependencyGraph(ctx, profile))
		if scenario := mavenversion.ScenarioFrom(ctx); scenario != nil && profile.Activation.JDK != "" {
			// Recording evidence must not create another branch. Graph-neutral
			// unknown JDK activations retain the coverage diagnostic below.
			if matched, certain := scenario.EvaluateActivation(mavenversion.JDKActivation(profile.Activation.JDK)); certain {
				p.Diagnostics = append(p.Diagnostics, scenario.ProfileDecision(p.profileOwner(), profile.ID, profile.Activation.JDK, matched))
			}
		}
		for i := issueStart; i < len(p.Issues); i++ {
			p.Issues[i] = fmt.Sprintf(profileActivationDiagnostic, profile.ID, p.Issues[i])
		}
		for i := diagnosticStart; i < len(p.Diagnostics); i++ {
			p.Diagnostics[i].Profile = profile.ID
			p.Diagnostics[i].Message = fmt.Sprintf(profileActivationDiagnostic, profile.ID, p.Diagnostics[i].Message)
		}
		if match {
			active = append(active, profile)
			definiteActive = definiteActive || known
		} else if profile.Activation.ActiveByDefault {
			defaults = append(defaults, profile)
		}
	}
	if !definiteActive {
		active = append(active, defaults...)
	}
	if p.Properties == nil {
		p.Properties = PomProperties{}
	}
	for _, profile := range active {
		if p.activeProfileIDs == nil {
			p.activeProfileIDs = map[string]bool{}
		}
		p.activeProfileIDs[profile.ID] = true
		for k, v := range profile.Properties {
			p.Properties[k] = v
		}
		p.Dependencies = append(p.Dependencies, profile.Dependencies...)
		p.DependencyManagement = append(profile.DependencyManagement, p.DependencyManagement...)
		p.Modules = append(p.Modules, profile.Modules...)
		p.Repositories = mergeMavenRepositoryPath(profile.Repositories, p.Repositories)
	}
	for k, v := range cfg.Properties {
		p.Properties[k] = &Property{Key: k, Value: v}
	}
}

// profileActivation never uses the audit host as evidence of the target environment.
// known is false only when the final decision depends on unknown target conditions.
func (p *Pom) profileActivation(ctx context.Context, a Activation, exploreUnknown bool) (match, known bool) {
	if scenario := mavenversion.ScenarioFrom(ctx); scenario != nil {
		return p.scenarioProfileActivation(ctx, scenario, a, exploreUnknown)
	}
	conditions := []bool{}
	var reasons []string
	known = true
	unknown := func(reason string) bool {
		known = false
		reasons = append(reasons, reason)
		return true
	}
	if a.JDK != "" {
		v := configuredJavaVersion(ctx)
		if v == "" {
			conditions = append(conditions, unknown(unknownTargetJDK))
		} else {
			matched, resolved := mavenversion.MatchJDK(a.JDK, v)
			if !resolved {
				matched = unknown(unknownJDKActivation)
			}
			conditions = append(conditions, matched)
		}
	}
	if a.OS.Name != "" || a.OS.Version != "" || a.OS.Family != "" || a.OS.Arch != "" {
		conditions = append(conditions, unknown(unknownTargetOS))
	}
	if name := a.Property.Name; name != "" {
		neg := strings.HasPrefix(name, "!")
		name = strings.TrimPrefix(name, "!")
		value, exists := ConfigFrom(ctx).Properties[name]
		switch {
		case strings.HasPrefix(name, "env.") && !exists:
			conditions = append(conditions, unknown(unknownTargetEnvironment+name))
		case neg:
			conditions = append(conditions, !exists)
		case a.Property.Value == "":
			conditions = append(conditions, exists)
		default:
			want := a.Property.Value
			negValue := strings.HasPrefix(want, "!")
			conditions = append(conditions, (value == strings.TrimPrefix(want, "!")) != negValue && (exists || negValue))
		}
	}
	// A source/cache path does not establish the target build filesystem, including
	// generated files and absolute paths. Explicit profile selection resolves this.
	for _, path := range []string{a.File.Exists, a.File.Missing} {
		if path != "" {
			conditions = append(conditions, unknown(unknownTargetFile+path))
		}
	}
	if len(conditions) == 0 {
		return false, true
	}
	for _, condition := range conditions {
		if !condition {
			return false, true
		}
	}
	for _, reason := range reasons {
		p.unknownActivation(reason)
	}
	return true, known
}

func (p *Pom) profileOwner() string {
	if path := p.File.Relpath(); path != "" {
		return path
	}
	owner := p.PomDependency
	if owner.GroupId == "" {
		owner.GroupId = p.Parent.GroupId
	}
	if owner.Version == "" {
		owner.Version = p.Parent.Version
	}
	return owner.GAV()
}

func (p *Pom) scenarioProfileActivation(ctx context.Context, scenario *mavenversion.Scenario, a Activation, explore bool) (bool, bool) {
	var conditions []mavenversion.ActivationCondition
	var reasons []string
	if a.JDK != "" {
		condition := mavenversion.JDKActivation(a.JDK)
		conditions = append(conditions, condition)
		if _, known := scenario.EvaluateActivation(condition); !known {
			reasons = append(reasons, unknownJDKActivation)
		}
	}
	for _, field := range []struct{ name, value string }{{mavenversion.OSName, a.OS.Name}, {mavenversion.OSFamily, a.OS.Family}, {mavenversion.OSArch, a.OS.Arch}, {mavenversion.OSVersion, a.OS.Version}} {
		if field.value != "" {
			conditions = append(conditions, mavenversion.OSActivation(field.name, field.value))
		}
	}
	if a.OS.Name != "" || a.OS.Family != "" || a.OS.Arch != "" || a.OS.Version != "" {
		reasons = append(reasons, unknownTargetOS)
	}
	if name := a.Property.Name; name != "" {
		neg := strings.HasPrefix(name, "!")
		name = strings.TrimPrefix(name, "!")
		value, exists := ConfigFrom(ctx).Properties[name]
		if strings.HasPrefix(name, "env.") && !exists {
			conditions = append(conditions, mavenversion.PropertyActivation(a.Property.Name, a.Property.Value))
			reasons = append(reasons, unknownTargetEnvironment+name)
		} else {
			matched := exists
			switch {
			case neg:
				matched = !exists
			case a.Property.Value != "":
				want := a.Property.Value
				negValue := strings.HasPrefix(want, "!")
				matched = (value == strings.TrimPrefix(want, "!")) != negValue && (exists || negValue)
			}
			if !matched {
				return false, true
			}
		}
	}
	for _, file := range []struct {
		path    string
		missing bool
	}{{a.File.Exists, false}, {a.File.Missing, true}} {
		if file.path != "" {
			conditions = append(conditions, mavenversion.FileActivation(p.profileOwner(), file.path, file.missing))
			reasons = append(reasons, unknownTargetFile+file.path)
		}
	}
	if len(conditions) == 0 && a.Property.Name == "" {
		return false, true
	}
	possible, certain := scenario.EvaluateActivation(conditions...)
	if !possible || certain {
		return possible, true
	}
	if explore {
		return scenario.Activate(conditions...), true
	}
	for _, reason := range reasons {
		p.unknownActivation(reason)
	}
	return true, false
}

// Even a build-only activation must be explored when it can suppress a
// dependency-bearing activeByDefault profile in the same POM.
func profileAffectsDependencyGraph(ctx context.Context, profile Pom) bool {
	external, _ := ctx.Value(dependencyModelKey{}).(bool)
	return len(profile.Dependencies) > 0 || len(profile.DependencyManagement) > 0 ||
		len(profile.Properties) > 0 || !external && len(profile.Modules) > 0 || len(profile.Repositories) > 0
}
