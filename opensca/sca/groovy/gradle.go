package groovy

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/logs"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/opensca/v3/opensca/sca/filter"
	"github.com/winezer0/opensca/v3/opensca/sca/java"
)

// ParseGradle extracts a bounded inventory without executing Gradle.
// Maven metadata expansion is approximate and always carries a diagnostic.
func ParseGradle(ctx context.Context, files []*model.File) []*model.DepGraph {
	if ctx == nil {
		ctx = context.Background()
	}
	inputs := gradleInputs{}
	var readIssues []string
	for _, f := range files {
		name := filepath.ToSlash(f.Relpath())
		data, err := os.ReadFile(f.Abspath())
		if err != nil {
			readIssues = append(readIssues, staticGradleIssue(name, 1, gradleReadIssue))
		}
		inputs[name] = string(data)
	}
	inventory := gradleInventory{ctx: ctx, inputs: inputs, documents: map[string]*gradleDocument{}}
	for _, f := range files {
		if !filter.GroovyGradle(f.Relpath()) {
			continue
		}
		name := filepath.ToSlash(f.Relpath())
		parser := &gradleStatic{path: name, variables: gradleVariables{}}
		inputs.configure(parser)
		parser.parse(inputs[name])
		parser.resolvePlatforms(ctx)
		parser.issues = append(parser.issues, readIssues...)
		inventory.documents[name] = &gradleDocument{file: f, parser: parser, layout: inputs.projectLayout(name)}
	}
	var roots []*model.DepGraph
	for _, f := range files {
		name := filepath.ToSlash(f.Relpath())
		if inventory.documents[name] != nil {
			roots = append(roots, inventory.graph(name, gradleGraphContext{traversal: &gradleProjectTraversal{seen: map[string]bool{}}}))
		}
	}
	return roots
}

func staticGradleIssue(filename string, line int, reason string) string {
	return fmt.Sprintf(gradleIssue, filename, line, reason)
}

// Separate expansion contexts preserve Gradle versions and development flags
// across configurations instead of applying Maven mediation between them.
func expandGradleDeclaration(ctx context.Context, file *model.File, root *model.DepGraph, d gradleDeclaration) {
	dependency := &java.PomDependency{GroupId: d.group, ArtifactId: d.name, Version: d.version, Classifier: d.classifier, Type: d.packaging, Start: d.line, End: d.line}
	pom := &java.Pom{File: file, Dependencies: []*java.PomDependency{dependency}}
	java.ParsePoms(ctx, []*java.Pom{pom}, nil, func(_ *java.Pom, expanded *model.DepGraph) {
		root.Issues = append(root.Issues, expanded.Issues...)
		children := append([]*model.DepGraph(nil), expanded.Children...)
		for _, child := range children {
			expanded.RemoveChild(child)
			child.Path = file.Relpath()
			child.DeclaredVersion = d.version
			if d.versionSource != "" {
				child.DeclaredVersion = ""
				child.VersionSource = d.versionSource
			}
			// Development is Gradle declaration evidence, not a Maven scope.
			if d.development {
				child.ForEachNode(func(_, n *model.DepGraph) bool { n.Develop = true; return true })
			}
			root.AppendChild(child)
		}
	})
}

//go:embed opensca.gradle
var openscaGradle []byte

// gradle 脚本输出的依赖结构
type gradleDep struct {
	GroupId    string       `json:"groupId"`
	ArtifactId string       `json:"artifactId"`
	Version    string       `json:"version"`
	Children   []*gradleDep `json:"children"`
}

func GradleTree(ctx context.Context, dir *model.File) []*model.DepGraph {

	if !common.Execution(ctx).Optional.Build.Enabled() {
		return nil
	}

	if dir == nil {
		return nil
	}

	if _, err := exec.LookPath("gradle"); err != nil {
		model.RecordBuildFailure(ctx, "gradle", err)
		return nil
	}

	// Keep generated scripts outside the source tree, including existing files.
	script, err := os.CreateTemp("", "opensca-*.gradle")
	if err != nil {
		model.RecordBuildFailure(ctx, "gradle", err)
		return nil
	}
	defer func() {
		if err := os.Remove(script.Name()); err != nil {
			logs.From(ctx).Warn(err)
		}
	}()
	_, writeErr := script.Write(openscaGradle)
	if err := errors.Join(writeErr, script.Close()); err != nil {
		model.RecordBuildFailure(ctx, "gradle", err)
		return nil
	}

	cmd := exec.CommandContext(ctx, "gradle", "--init-script", script.Name(), "opensca")
	cmd.Dir = dir.Abspath()
	out, err := cmd.CombinedOutput()
	if err != nil {
		model.RecordBuildFailure(ctx, "gradle", err)
		return nil
	}

	_dep := model.NewDepGraphMap(nil, func(s ...string) *model.DepGraph {
		return &model.DepGraph{
			Vendor:  s[0],
			Name:    s[1],
			Version: s[2],
		}
	}).LoadOrStore

	var roots []*model.DepGraph
	// 获取 gradle 解析内容
	startTag := `openscaDepStart`
	endTag := `openscaDepEnd`
	for {

		startIndex, endIndex := bytes.Index(out, []byte(startTag)), bytes.Index(out, []byte(endTag))
		if startIndex < 0 || endIndex < 0 {
			break
		}

		data := out[startIndex+len(startTag) : endIndex]
		out = out[endIndex+1:]

		gdep := &gradleDep{}
		err := json.Unmarshal(data, &gdep.Children)
		if err != nil {
			logs.From(ctx).Warn(err)
		}

		root := &model.DepGraph{Vendor: gdep.GroupId, Name: gdep.ArtifactId, Version: gdep.Version, Expand: gdep, Path: dir.Relpath()}
		root.ForEachNode(func(p, n *model.DepGraph) bool {
			g := n.Expand.(*gradleDep)
			for _, c := range g.Children {
				dep := _dep(c.GroupId, c.ArtifactId, c.Version)
				if dep == nil {
					continue
				}
				if dep.Expand == nil {
					dep.Expand = c
				}
				n.AppendChild(dep)
			}
			return true
		})

		roots = append(roots, root)
	}

	return roots
}
