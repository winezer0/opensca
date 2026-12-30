package java

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/logs"
	"github.com/winezer0/opensca/v3/opensca/model"
)

// MvnTree collects selected dependencies and verified detailed paths for one POM.
// Failures preserve selected facts and report incomplete path coverage.
func MvnTree(ctx context.Context, pom *Pom) *model.DepGraph {
	if ctx == nil {
		ctx = context.Background()
	}
	if pom == nil {
		return nil
	}

	mode := common.Execution(ctx).Optional.Build
	if mode == common.BuildOff {
		return nil
	}
	if mode != "" && mode != common.BuildAuto && mode != common.BuildOn {
		model.AddDiagnostic(ctx, fmt.Sprintf("invalid build mode %q; using static Maven parsing", mode))
		return nil
	}

	var err error
	mvn := strings.TrimSpace(ConfigFrom(ctx).MavenCommand)
	if mvn == "" {
		mvn, err = exec.LookPath("mvn")
	}
	if err != nil {
		logs.From(ctx).Warn("Maven not found; using static POM parsing")
		model.RecordBuildFailure(ctx, mavenCommandName, err)
		return nil
	}

	workspace, err := os.MkdirTemp("", mavenWorkspacePrefix)
	if err != nil {
		model.RecordBuildFailure(ctx, mavenCommandName, err)
		return nil
	}
	defer func() {
		if err := os.RemoveAll(workspace); err != nil {
			model.AddDiagnostic(ctx, fmt.Sprintf(mavenCleanupFailure, err))
		}
	}()
	selected, err := observeMavenTree(ctx, pom, mvn, filepath.Join(workspace, mavenSelectedFile), false)
	if selected == nil {
		model.RecordBuildFailure(ctx, mavenCommandName, err)
		return nil
	}
	var detailed *nativeMavenTree
	if err == nil {
		detailed, err = observeMavenTree(ctx, pom, mvn, filepath.Join(workspace, mavenDetailedFile), true)
	}
	dep := reconcileMavenTrees(selected, detailed, pom.File.Relpath())
	if err != nil {
		markMavenPathsIncomplete(dep)
		model.RecordBuildFailure(ctx, mavenCommandName, err)
	}
	profileSummary := "native profile activation"
	if len(ConfigFrom(ctx).Profiles) > 0 {
		profileSummary = "configured profiles"
	}
	logs.From(ctx).Infof("Maven build resolution used %s for %s", profileSummary, pom.File.Relpath())
	return dep
}

func sortedMavenProperties(properties map[string]string) []string {
	var entries []string
	for name, value := range properties {
		entries = append(entries, name+"="+value)
	}
	sort.Strings(entries)
	return entries
}

// mavenProfileIDs passes explicit requests without enabling undeclared choices.
func mavenProfileIDs(ctx context.Context, _ *Pom) []string {
	configured := ConfigFrom(ctx).Profiles
	var selected []string
	for _, raw := range configured {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		selected = append(selected, id)
	}
	return selected
}

// observeMavenTree runs the pinned inspection goal independently for each
// selected source POM. -N prevents reactor siblings overwriting its JSON file.
func observeMavenTree(ctx context.Context, pom *Pom, mvn, output string, detailed bool) (*nativeMavenTree, error) {
	args := []string{mavenNonRecursiveArgument, mavenDependencyTreeGoal}
	cfg := ConfigFrom(ctx)
	if cfg.Settings != "" {
		args = append(args, "--settings", cfg.Settings)
	}
	if cfg.GlobalSettings != "" {
		args = append(args, "--global-settings", cfg.GlobalSettings)
	}
	if cfg.LocalRepository != "" {
		args = append(args, "-Dmaven.repo.local="+cfg.LocalRepository)
	}
	for _, property := range sortedMavenProperties(cfg.Properties) {
		args = append(args, "-D"+property)
	}
	if profiles := mavenProfileIDs(ctx, pom); len(profiles) > 0 {
		args = append(args, "-P", strings.Join(profiles, ","))
	}
	// Empty includes/excludes are real filters in the plugin, not a request
	// for defaults; passing them can silently produce a project-only tree.
	args = append(args, mavenJSONArgument, mavenOutputArgument+output,
		mavenVerboseArgument+fmt.Sprint(detailed), mavenNoAppendArgument,
		mavenNoSkipArgument)
	cmd := exec.CommandContext(ctx, mvn, args...)
	cmd.Dir = filepath.Dir(pom.File.Abspath())
	commandErr := cmd.Run()
	tree, readErr := readMavenTreeFile(output)
	if tree != nil && tree.Name != pom.ArtifactId {
		return nil, fmt.Errorf(mavenTreeInvalid)
	}
	if commandErr != nil {
		return tree, commandErr
	}
	return tree, readErr
}
