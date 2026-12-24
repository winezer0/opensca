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
	pom := p.File.Relpath()
	if pom == "" {
		owner := p.PomDependency
		if owner.GroupId == "" {
			owner.GroupId = p.Parent.GroupId
		}
		if owner.Version == "" {
			owner.Version = p.Parent.Version
		}
		pom = owner.GAV()
	}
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
		graphDefault = graphDefault || profile.Activation.ActiveByDefault && profileAffectsDependencyGraph(profile)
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
		match, known := p.profileActivation(ctx, profile.Activation, graphDefault || profileAffectsDependencyGraph(profile))
		if scenario := mavenversion.ScenarioFrom(ctx); scenario != nil && profile.Activation.JDK != "" {
			pom := p.File.Relpath()
			if pom == "" {
				pom = p.GAV()
			}
			p.Diagnostics = append(p.Diagnostics, scenario.ProfileDecision(pom, profile.ID, profile.Activation.JDK, scenario.JDK(profile.Activation.JDK)))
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
	conditions := []bool{}
	var reasons []string
	known = true
	unknown := func(reason string) bool {
		known = false
		reasons = append(reasons, reason)
		return true
	}
	if a.JDK != "" {
		if scenario := mavenversion.ScenarioFrom(ctx); scenario != nil {
			conditions = append(conditions, scenario.JDK(a.JDK))
		} else {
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
		if scenario := mavenversion.ScenarioFrom(ctx); scenario != nil && exploreUnknown {
			if !scenario.Choose(fmt.Sprintf("profile:%s:%s", p.GAV(), reason)) {
				return false, true
			}
			continue
		}
		p.unknownActivation(reason)
	}
	if mavenversion.ScenarioFrom(ctx) != nil && exploreUnknown {
		return true, true
	}
	return true, known
}

// Even a build-only activation must be explored when it can suppress a
// dependency-bearing activeByDefault profile in the same POM.
func profileAffectsDependencyGraph(profile Pom) bool {
	return len(profile.Dependencies) > 0 || len(profile.DependencyManagement) > 0 ||
		len(profile.Properties) > 0 || len(profile.Modules) > 0 || len(profile.Repositories) > 0
}
