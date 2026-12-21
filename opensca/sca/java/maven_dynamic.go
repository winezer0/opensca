package java

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/logs"
	"github.com/winezer0/opensca/v3/opensca/model"
)

// MvnTree 调用mvn dependency:tree解析依赖
// pom: pom文件信息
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
		model.RecordBuildFailure(ctx, "mvn", err)
		return nil
	}

	args := []string{"dependency:tree"}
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
	profiles := mavenProfileIDs(ctx, pom)
	if len(profiles) > 0 {
		args = append(args, "-P", strings.Join(profiles, ","))
	}
	cmd := exec.CommandContext(ctx, mvn, args...)
	cmd.Dir = filepath.Dir(pom.File.Abspath())
	output, err := cmd.CombinedOutput()
	if err != nil {
		logs.From(ctx).Warnf("Maven dependency tree failed for %s; using static POM parsing: %v", pom.File.Relpath(), err)
		model.RecordBuildFailure(ctx, "mvn", err)
		return nil
	}
	dep := parseMvnOutput(output, pom.ArtifactId, pom.File.Relpath())
	if dep == nil {
		model.RecordBuildFailure(ctx, "mvn", fmt.Errorf("dependency tree output could not be parsed for %s", pom.File.Relpath()))
		return nil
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

func parseMvnOutput(output []byte, artifact, path string) *model.DepGraph {
	ansi := regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

	// 记录当前处理的依赖树数据
	var lines []string
	// 标记是否在依赖范围内树
	tree := false
	// 捕获依赖树起始位置
	title := regexp.MustCompile(`--- [^\n]+:tree[^\n]* ---`)
	flush := func() *model.DepGraph {
		root := parseMvnTree(lines)
		if root != nil && root.Name == artifact {
			root.Path = path
			return root
		}
		return nil
	}

	scan := bufio.NewScanner(bytes.NewBuffer(output))
	for scan.Scan() {
		line := strings.TrimPrefix(ansi.ReplaceAllString(scan.Text(), ""), "[INFO] ")
		if title.MatchString(line) {
			if tree {
				if root := flush(); root != nil {
					return root
				}
			}
			lines = nil
			tree = true
			continue
		}
		if tree && strings.Trim(line, "-") == "" {
			tree = false
			if root := flush(); root != nil {
				return root
			}
			lines = nil
			continue
		}
		if tree {
			lines = append(lines, line)
			continue
		}
	}

	// Some Maven versions omit the trailing dashed separator.
	if tree {
		return flush()
	}
	return nil
}

// parseMvnTree 解析 mvn dependency:tree 的输出
func parseMvnTree(lines []string) *model.DepGraph {

	// 记录当前的顶点节点列表
	var tops = []*model.DepGraph{}
	// 上一层级
	lastLevel := -1

	_dep := model.NewDepGraphMap(nil, func(s ...string) *model.DepGraph {
		return &model.DepGraph{
			Vendor:   s[0],
			Name:     s[1],
			Version:  s[2],
			Language: model.Lan_Java,
		}
	}).LoadOrStore

	for _, line := range lines {

		// 计算层级
		level := 0
		for level*3+2 < len(line) && line[level*3+2] == ' ' {
			level++
		}
		if level*3+2 >= len(line) {
			continue
		}

		if level-lastLevel > 1 {
			// 在某个依赖解析失败的时候 子依赖会出现这种情况
			continue
		}

		tags := strings.Split(line[level*3:], ":")
		if len(tags) < 4 {
			continue
		}

		versionIndex := 3
		if len(tags) >= 6 {
			versionIndex = 4
		}
		classifier := ""
		if versionIndex == 4 {
			classifier = tags[3]
		}
		artifact := PomDependency{Type: tags[2], Classifier: classifier}
		artifact.applyArtifactDefaults()
		scope := tags[len(tags)-1]
		development := scope == mavenScopeTest || (level > 0 && tops[level-1].Develop)
		dep := _dep(tags[0], tags[1], tags[versionIndex], artifact.Type, artifact.Classifier, scope, fmt.Sprint(development))
		dep.PackageType = artifact.Type
		dep.Classifier = artifact.Classifier

		if dep == nil {
			continue
		}

		dep.Develop = development

		if level > 0 {
			tops[level-1].AppendChild(dep)
		}

		tops = append(tops[:level], dep)

		lastLevel = level
	}

	if len(tops) > 0 {
		tops[0].Project = true
		return tops[0]
	} else {
		return nil
	}
}
