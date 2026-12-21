package golang

import (
	"bufio"
	"bytes"
	"context"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/scago/inventory"
)

// GomodModuleName 读取 go.mod 的 module 声明。
//
// 用 vendor/modules.txt 建图时，项目自身的名字只能从 go.mod 拿。
func GomodModuleName(file *model.File) string {
	var name string
	file.ReadLineNoComment(&model.CommentType{
		Simple: "//",
	}, func(line string) {
		if name != "" {
			return
		}
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module") {
			name = strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "module")), `'"`)
		}
	})
	return name
}

// ParseGomod 解析go.mod文件
func ParseGomod(file *model.File) *model.DepGraph {

	root := &model.DepGraph{Path: file.Relpath(), Project: true}

	var inRequire, inReplace bool

	parseDepLine := func(line string) (name, version string) {
		line = strings.TrimSpace(line)
		words := strings.Fields(line)
		if len(words) >= 2 {
			name = strings.Trim(words[0], `'"`)
			// +incompatible 是版本号的一部分：v6.15.9+incompatible 表示这个
			// 主版本还没有 go.mod。剥掉它版本就和 vendor/modules.txt 对不上，
			// OSV 也匹配不到对应公告（go.sum 里的记录同样是这个形态）。
			version = strings.Trim(words[1], `'"`)
		}
		return
	}

	type dependency struct {
		version         string
		declaredVersion string
		direct          bool
	}
	deps := map[string]dependency{}

	// addRequire 记录一条 require。
	addRequire := func(line string, indirect bool) {
		name, version := parseDepLine(line)
		// version 里出现 "=>" 说明这行其实是 replace 被分错了流，
		// 记进去会得到一个版本号叫 "=>" 的假组件。
		if name == "" || version == "" || strings.Contains(version, "=>") {
			return
		}
		deps[name] = dependency{version: version, declaredVersion: version, direct: !indirect}
	}

	// applyReplace 应用一条 replace（不含字面量 "replace" 的部分）。
	applyReplace := func(line string) {
		line = strings.TrimSpace(line)
		i := strings.Index(line, "=>")
		if i == -1 {
			return
		}
		// 左边可能是 "A" 也可能是 "A v1.0.0"，组件键始终是模块路径。
		old := strings.Fields(strings.TrimSpace(line[:i]))
		if len(old) == 0 {
			return
		}
		oldPath := strings.Trim(old[0], `'"`)
		oldDep, ok := deps[oldPath]
		if !ok {
			// replace 一个没被 require 的模块不会影响构建结果。
			return
		}
		right := strings.Fields(strings.TrimSpace(line[i+2:]))
		root.Decisions = append(root.Decisions, inventory.Decision{Kind: inventory.DecisionReplacement, Original: strings.Join(old, " "), Effective: strings.Join(right, " "), Context: map[string]string{"module": file.Relpath()}})
		if len(right) < 2 {
			// `=> ./local`：源码换成本地目录，模块路径与版本都不变。
			// 原来的代码在这里把 deps 删了又不补回去，等于让这个组件消失。
			return
		}
		newPath := strings.Trim(right[0], `'"`)
		newVersion := strings.Trim(right[1], `'"`)
		delete(deps, oldPath)
		deps[newPath] = dependency{version: newVersion, declaredVersion: oldDep.declaredVersion, direct: oldDep.direct}
	}

	file.ReadLine(func(raw string) {

		line := strings.TrimSpace(raw)
		indirect := false
		if i := strings.Index(line, "//"); i >= 0 {
			comment := strings.Fields(strings.TrimSpace(line[i+2:]))
			indirect = len(comment) > 0 && comment[0] == "indirect"
			line = strings.TrimSpace(line[:i])
		}

		switch {
		case line == "":
			return

		case strings.HasPrefix(line, "module"):
			root.Name = strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "module")), `'"`)

		case strings.HasPrefix(line, ")"):
			inRequire, inReplace = false, false

		case strings.HasPrefix(line, "require"):
			rest := strings.TrimSpace(strings.TrimPrefix(line, "require"))
			if rest == "(" || rest == "" {
				inRequire, inReplace = true, false
				return
			}
			// 单行写法 `require A v1`：处理完这一行就结束。
			//
			// 原实现把 require 置为 true 后只在遇到 ")" 时才清除，于是单行
			// require 之后的每一行（包括后面的 replace）都被当成 require，
			// `replace A => B v1` 会被解析成名为 A、版本为 "=>" 的组件。
			addRequire(rest, indirect)

		case strings.HasPrefix(line, "replace"):
			rest := strings.TrimSpace(strings.TrimPrefix(line, "replace"))
			if rest == "(" || rest == "" {
				inReplace, inRequire = true, false
				return
			}
			applyReplace(rest)

		case inRequire:
			addRequire(line, indirect)

		case inReplace:
			applyReplace(line)
		}

	})

	for name, dep := range deps {
		root.AppendChild(&model.DepGraph{
			Name:            name,
			Version:         dep.version,
			DeclaredVersion: dep.declaredVersion,
			Direct:          dep.direct,
			DirectKnown:     true,
		})
	}

	return root
}

// ParseGosum 解析go.sum文件
//
// 只在没有 go.mod 可读时作为兜底使用。go.sum 记录的是历史上解析过的所有
// module@version（本工程 1177 行），不是最终选中并参与构建的集合。
func ParseGosum(file *model.File) *model.DepGraph {

	depMap := map[string]string{}
	file.ReadLine(func(line string) {
		line = strings.TrimSpace(line)
		words := strings.Fields(line)
		if len(words) >= 2 {
			name := strings.Trim(words[0], `'"`)
			// go.sum 会同时记录 module 与 module/go.mod 两种条目，去掉后者；
			// 但 +incompatible 属于版本号，必须保留。
			version := strings.TrimSuffix(words[1], "/go.mod")
			depMap[name] = version
		}
	})

	root := &model.DepGraph{Path: file.Relpath()}
	for name, version := range depMap {
		root.AppendChild(&model.DepGraph{
			Name:    name,
			Version: version,
		})
	}

	sort.Slice(root.Children, func(i, j int) bool {
		return root.Children[i].Name < root.Children[j].Name
	})

	return root
}

// GoModGraph 调用 go mod graph 解析依赖
func GoModGraph(ctx context.Context, modfile *model.File) *model.DepGraph {

	if !common.Execution(ctx).Optional.Build.Enabled() {
		return nil
	}

	_, err := exec.LookPath("go")
	if err != nil {
		model.RecordBuildFailure(ctx, "go", err)
		return nil
	}

	cmd := exec.CommandContext(ctx, "go", "mod", "graph")
	cmd.Dir = filepath.Dir(modfile.Abspath())
	output, err := cmd.CombinedOutput()
	if err != nil {
		model.RecordBuildFailure(ctx, "go", err)
		return nil
	}

	_dep := model.NewDepGraphMap(nil, func(s ...string) *model.DepGraph {
		return &model.DepGraph{
			Name:    s[0],
			Version: s[1],
		}
	})

	parse := func(s string) *model.DepGraph {
		words := strings.Split(s, "@")
		if len(words) == 2 {
			return _dep.LoadOrStore(words...)
		}
		return _dep.LoadOrStore(s, "")
	}

	scanner := bufio.NewScanner(bytes.NewReader(output))
	for scanner.Scan() {
		words := strings.Fields(strings.TrimSpace(scanner.Text()))
		if len(words) == 2 {
			parent := parse(words[0])
			child := parse(words[1])
			parent.AppendChild(child)
		}
	}

	root := &model.DepGraph{Path: modfile.Relpath()}
	_dep.Range(func(k string, v *model.DepGraph) bool {
		if len(v.Parents) == 0 {
			root.AppendChild(v)
		}
		return true
	})
	declarations := ParseGomod(modfile)
	declaredVersions := make(map[string]string, len(declarations.Children))
	for _, dependency := range declarations.Children {
		declaredVersions[dependency.Name] = dependency.DeclaredVersion
	}
	_dep.Range(func(_ string, dependency *model.DepGraph) bool {
		dependency.DeclaredVersion = declaredVersions[dependency.Name]
		return true
	})

	return root
}
