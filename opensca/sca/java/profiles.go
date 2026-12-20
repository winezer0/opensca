package java

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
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

const conservativeProfileDiagnostic = "; activation unknown, conservatively included"

func (p *Pom) unknownActivation(reason string) bool {
	p.Issues = append(p.Issues, reason+conservativeProfileDiagnostic)
	return true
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
	for _, profile := range p.Profiles {
		if disabled[profile.ID] {
			continue
		}
		if explicit[profile.ID] || p.matchesActivation(ctx, profile.Activation) {
			active = append(active, profile)
		} else if profile.Activation.ActiveByDefault {
			defaults = append(defaults, profile)
		}
	}
	if len(active) == 0 {
		active = defaults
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

func (p *Pom) matchesActivation(ctx context.Context, a Activation) bool {
	conditions := []bool{}
	if a.JDK != "" {
		v := configuredJavaVersion(ctx)
		if v == "" {
			conditions = append(conditions, p.unknownActivation("profile JDK activation requires java.jdk or a local JDK"))
		} else {
			match, known := matchJDK(a.JDK, v)
			if !known {
				match = p.unknownActivation(unknownJDKActivation)
			}
			conditions = append(conditions, match)
		}
	}
	if a.OS.Name != "" || a.OS.Version != "" {
		conditions = append(conditions, p.unknownActivation("unsupported profile activation: exact OS name/version"))
	}
	if a.OS.Family != "" {
		family := strings.ToLower(a.OS.Family)
		neg := strings.HasPrefix(family, "!")
		family = strings.TrimPrefix(family, "!")
		match := (family == "windows" && runtime.GOOS == "windows") || (family == "unix" && runtime.GOOS != "windows") || (family == "mac" && runtime.GOOS == "darwin")
		if family != "windows" && family != "unix" && family != "mac" {
			conditions = append(conditions, p.unknownActivation("unsupported profile OS family: "+family))
		} else {
			conditions = append(conditions, match != neg)
		}
	}
	if a.OS.Arch != "" {
		arch := runtime.GOARCH
		if arch == "386" {
			arch = "x86"
		}
		if arch == "arm64" {
			arch = "aarch64"
		}
		want := strings.ToLower(a.OS.Arch)
		neg := strings.HasPrefix(want, "!")
		conditions = append(conditions, (arch == strings.TrimPrefix(want, "!")) != neg)
	}
	if name := a.Property.Name; name != "" {
		neg := strings.HasPrefix(name, "!")
		name = strings.TrimPrefix(name, "!")
		value, exists := ConfigFrom(ctx).Properties[name]
		if strings.HasPrefix(name, "env.") {
			value, exists = os.LookupEnv(strings.TrimPrefix(name, "env."))
		}
		if neg {
			conditions = append(conditions, !exists)
		} else if a.Property.Value == "" {
			conditions = append(conditions, exists)
		} else {
			want := a.Property.Value
			negValue := strings.HasPrefix(want, "!")
			conditions = append(conditions, (value == strings.TrimPrefix(want, "!")) != negValue && (exists || negValue))
		}
	}
	for _, f := range []struct {
		path    string
		missing bool
	}{{a.File.Exists, false}, {a.File.Missing, true}} {
		if f.path == "" {
			continue
		}
		base := filepath.Dir(p.File.Abspath())
		if p.File.Abspath() == "" {
			conditions = append(conditions, p.unknownActivation("profile file activation requires a POM path"))
			continue
		}
		path := strings.ReplaceAll(f.path, "${basedir}", base)
		unresolved := false
		path = os.Expand(path, func(k string) string {
			if k == "user.home" {
				h, _ := os.UserHomeDir()
				return h
			}
			if strings.HasPrefix(k, "env.") {
				if v, ok := os.LookupEnv(strings.TrimPrefix(k, "env.")); ok {
					return v
				}
			}
			unresolved = true
			return ""
		})
		if unresolved {
			conditions = append(conditions, p.unknownActivation("unsupported or unresolved profile file activation: "+f.path))
			continue
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(base, path)
		}
		_, err := os.Stat(path)
		if err != nil && !os.IsNotExist(err) {
			conditions = append(conditions, p.unknownActivation("cannot inspect profile activation file: "+f.path))
			continue
		}
		conditions = append(conditions, (err == nil && !f.missing) || (os.IsNotExist(err) && f.missing))
	}
	if len(conditions) == 0 {
		return false
	}
	for _, c := range conditions {
		if !c {
			return false
		}
	}
	return true
}
