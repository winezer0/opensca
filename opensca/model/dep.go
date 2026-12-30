package model

import (
	"fmt"
	"github.com/winezer0/scago/inventory"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// VersionSourceResolved identifies a version selected by a native dependency
// resolver with its corresponding graph; it must not be expanded as a range.
const VersionSourceResolved = "resolved"

// VersionSourceUnresolved identifies a declaration without a selected version.
const VersionSourceUnresolved = "unresolved"

// VersionSourceGradleBOM is an unambiguous version declared by applicable Maven
// BOM metadata. It is static declaration evidence, not Gradle conflict selection.
const VersionSourceGradleBOM = "gradle_bom_declaration"

// DepGraph 依赖关系图
type DepGraph struct {
	UnpropagatedDeclarations []inventory.Declaration
	Diagnostics              []inventory.Diagnostic
	Context                  map[string]string
	Decisions                []inventory.Decision

	// Declarations retain dependency syntax on its original parent edge.
	Declarations []DependencyDeclaration
	// Evidence retains parser-reported source syntax before package normalization.
	Evidence []inventory.Reference

	// SourcePath preserves the input location before Build appends graph labels.
	SourcePath string
	// DeclaredVersion preserves manifest syntax until endpoint selection.
	DeclaredVersion string
	// VersionSource records version evidence, including static BOM declarations;
	// it does not by itself claim a native build selected this version.
	VersionSource string
	PackageURL    string
	PackageType   string
	Classifier    string
	Project       bool
	// ProjectDependency identifies a consumed reactor artifact, rather than a source module occurrence.
	ProjectDependency bool
	Issues            []string
	// 厂商
	Vendor string
	// 名称
	Name string
	// 版本号
	Version string
	// 语言
	Language Language
	// 检出路径
	Path string
	// 许可证
	Licenses   []string
	licenseMap map[string]bool
	// 仅用于开发环境
	Develop bool
	// 直接依赖
	Direct bool
	// DirectKnown indicates that the parser explicitly classified Direct.
	DirectKnown bool
	// 父节点
	Parents []*DepGraph
	pset    map[*DepGraph]bool
	// 子节点
	Children []*DepGraph
	cset     map[*DepGraph]bool
	// 附加信息
	Expand any
}

// CloneMetadata copies node metadata with independent maps and slices, omitting
// graph links, edge declarations and traversal state. Graph transformations must
// reconnect children and remap declaration targets to their own copied nodes.
func (dep *DepGraph) CloneMetadata() *DepGraph {
	copy := *dep
	copy.Parents, copy.Children, copy.Declarations = nil, nil, nil
	copy.Evidence = slices.Clone(dep.Evidence)
	copy.pset, copy.cset, copy.licenseMap, copy.Expand = nil, nil, nil, nil
	copy.Context = maps.Clone(dep.Context)
	copy.Licenses, copy.Issues = slices.Clone(dep.Licenses), slices.Clone(dep.Issues)
	copy.Diagnostics = slices.Clone(dep.Diagnostics)
	copy.UnpropagatedDeclarations = slices.Clone(dep.UnpropagatedDeclarations)
	copy.Decisions = slices.Clone(dep.Decisions)
	for i := range copy.Decisions {
		decision := &copy.Decisions[i]
		decision.Context = maps.Clone(decision.Context)
		decision.Native = slices.Clone(decision.Native)
		decision.Evidence = slices.Clone(decision.Evidence)
	}
	return &copy
}

// AppendChild 添加子依赖
func (dep *DepGraph) AppendChild(child *DepGraph) {
	if dep == nil || child == nil {
		return
	}
	if dep.cset == nil {
		dep.cset = map[*DepGraph]bool{}
	}
	if child.pset == nil {
		child.pset = map[*DepGraph]bool{}
	}
	if !dep.cset[child] {
		dep.Children = append(dep.Children, child)
		dep.cset[child] = true
	}
	if !child.pset[dep] {
		child.Parents = append(child.Parents, dep)
		child.pset[dep] = true
	}
}

// RemoveChild 移除子依赖
func (dep *DepGraph) RemoveChild(child *DepGraph) {
	for i, c := range dep.Children {
		if c == child {
			dep.Children = append(dep.Children[:i], dep.Children[i+1:]...)
			break
		}
	}
	for i, p := range child.Parents {
		if p == dep {
			child.Parents = append(child.Parents[:i], child.Parents[i+1:]...)
			break
		}
	}
	delete(dep.cset, child)
	delete(child.pset, dep)
}

func (dep *DepGraph) AppendLicense(lic string) {
	if dep.licenseMap == nil {
		dep.licenseMap = map[string]bool{}
	}
	if lic == "" {
		return
	}
	if dep.licenseMap[lic] {
		return
	}
	dep.licenseMap[lic] = true
	dep.Licenses = append(dep.Licenses, lic)
}

func (dep *DepGraph) Index() string {
	if dep.Vendor == "" {
		return fmt.Sprintf("[%s:%s]", dep.Name, dep.Version)
	}
	return fmt.Sprintf("[%s:%s:%s]", dep.Vendor, dep.Name, dep.Version)
}

func (dep *DepGraph) String() string {
	dev := ""
	if dep.Develop {
		dev = "<dev>"
	}
	return fmt.Sprintf("%s%s<%s>(%s)", dev, dep.Index(), dep.Language, dep.Path)
}

// Flush 更新依赖图依赖关系
func (dep *DepGraph) Flush() {

	// 删除不在dep依赖图的节点
	parentMap := map[*DepGraph]bool{}
	trueParentMap := map[*DepGraph]bool{}
	dep.ForEachPath(func(p, n *DepGraph) bool {
		// 记录所有节点的父节点
		for _, p := range n.Parents {
			parentMap[p] = true
		}
		// 记录在依赖图可遍历路径中的父节点
		if p != nil {
			trueParentMap[p] = true
		}
		return true
	})
	for p := range parentMap {
		if trueParentMap[p] {
			continue
		}
		// 删除遍历不到的父节点
		for _, c := range p.Children {
			p.RemoveChild(c)
		}
	}

	// 锁定起始组件dev
	dep.ForEachNode(func(p, n *DepGraph) bool { n.Expand = nil; return true })
	dep.ForEachNode(func(p, n *DepGraph) bool {
		// 起始开发组件状态锁定为开发组件
		if len(n.Parents) == 0 || n.Develop {
			n.Expand = struct{}{}
		}
		return true
	})

	// 传递develop
	dep.ForEachPath(func(p, n *DepGraph) bool {
		// 组件dev已锁定则跳过
		if n.Expand != nil {
			return true
		}
		// 传递父组件dev
		n.Develop = p.Develop
		// 存在任一父组件为实际引入则锁定组件dev
		if !p.Develop {
			n.Expand = struct{}{}
		}
		return true
	})

	// 共享组件被生产路径引用，不会使开发路径上的原始声明失效。
	// 保留完整事实图；按作用域过滤由端点投影负责。
}

// Build 构建依赖图路径
// deep: 依赖路径构建顺序 true=>深度优先 false=>广度优先
// 广度优先的路径更短 如果不清楚该用什么推荐false
// lan: 更新依赖语言
func (dep *DepGraph) Build(deep bool, lan Language) {
	dep.Flush()
	dep.ForEach(deep, false, false, func(p, n *DepGraph) bool {
		// Preserve source evidence separately from the constructed dependency path.
		if n.SourcePath == "" {
			if n.Path != "" {
				n.SourcePath = n.Path
			} else if p != nil {
				n.SourcePath = p.SourcePath
			}
		}
		// 补全路径
		if p != nil && n.Path == "" {
			n.Path = p.Path
		}
		if n.Name != "" {
			n.Path = filepath.Join(n.Path, n.Index())
		}
		// 补全语言
		if n.Language == Lan_None {
			n.Language = lan
		}
		// 直接依赖
		if !n.DirectKnown && (len(n.Parents) == 0 || len(p.Parents) == 0) {
			n.Direct = true
		}
		return true
	})
}

// RemoveDevelop 移除develop组件
func (dep *DepGraph) RemoveDevelop() {
	dep.ForEachNode(func(p, n *DepGraph) bool {
		if n.Develop {
			for _, c := range n.Children {
				n.RemoveChild(c)
			}
			for _, p := range n.Parents {
				p.RemoveChild(n)
			}
			n = nil
			return false
		}
		return true
	})
}

// Tree 依赖树
// path: true=>记录全部路径 false=>记录全部节点
// name: true=>名称升序排序 false=>添加顺序排列
func (dep *DepGraph) Tree(path, name bool) string {

	if dep == nil {
		return ""
	}

	sb := strings.Builder{}

	dep.ForEach(true, path, name, func(p, n *DepGraph) bool {

		if p == nil {
			n.Expand = 0
		} else {
			n.Expand = p.Expand.(int) + 1
		}

		sb.WriteString(strings.Repeat("  ", n.Expand.(int)))
		sb.WriteString(n.String())
		sb.WriteString("\n")

		return true
	})

	return sb.String()
}

// ForEach 遍历依赖图
// deep: true=>深度优先 false=>广度优先
// path: true=>遍历所有路径 false=>遍历所有节点
// name: true=>按名称顺序迭代子节点 false=>按添加顺序迭代子节点
// do: 对当前节点的操作 返回true代表继续迭代子节点
// do.p: 路径父节点
// do.n: 路径子节点
func (dep *DepGraph) ForEach(deep, path, name bool, do func(p, n *DepGraph) bool) {

	if dep == nil {
		return
	}

	var set func(p, n *DepGraph) bool
	if path {
		pathSet := map[*DepGraph]map[*DepGraph]bool{}
		set = func(p, n *DepGraph) bool {
			if _, ok := pathSet[p]; !ok {
				pathSet[p] = map[*DepGraph]bool{}
			}
			if pathSet[p][n] {
				return true
			}
			pathSet[p][n] = true
			return false
		}
	} else {
		nodeSet := map[*DepGraph]bool{}
		set = func(p, n *DepGraph) bool {
			if nodeSet[n] {
				return true
			}
			nodeSet[n] = true
			return false
		}
	}

	type pn struct {
		p *DepGraph
		n *DepGraph
	}

	q := []*pn{{nil, dep}}
	for len(q) > 0 {

		var n *pn
		if deep {
			n = q[len(q)-1]
			q = q[:len(q)-1]
		} else {
			n = q[0]
			q = q[1:]
		}

		if set(n.p, n.n) || !do(n.p, n.n) {
			continue
		}

		next := make([]*DepGraph, len(n.n.Children))
		copy(next, n.n.Children)

		if name {
			sort.Slice(next, func(i, j int) bool { return next[i].Name < next[j].Name })
		}

		if deep {
			for i, j := 0, len(next)-1; i < j; i, j = i+1, j-1 {
				next[i], next[j] = next[j], next[i]
			}
		}

		for _, c := range next {
			q = append(q, &pn{n.n, c})
		}

	}
}

// ForEachPath 遍历依赖图路径
func (dep *DepGraph) ForEachPath(do func(p, n *DepGraph) bool) {
	dep.ForEach(false, true, false, do)
}

// ForEachNode 遍历依赖图节点
func (dep *DepGraph) ForEachNode(do func(p, n *DepGraph) bool) {
	dep.ForEach(false, false, false, do)
}

type DepGraphMap struct {
	m     map[string]*DepGraph
	key   func(...string) string
	store func(...string) *DepGraph
}

func NewDepGraphMap(key func(...string) string, store func(...string) *DepGraph) *DepGraphMap {
	if key == nil {
		key = func(s ...string) string { return strings.Join(s, ":") }
	}
	return &DepGraphMap{key: key, store: store, m: map[string]*DepGraph{}}
}

func (s *DepGraphMap) Range(do func(k string, v *DepGraph) bool) {
	for k, v := range s.m {
		if !do(k, v) {
			break
		}
	}
}

func (s *DepGraphMap) LoadOrStore(words ...string) *DepGraph {

	if s == nil || s.key == nil || s.store == nil {
		return nil
	}

	key := s.key(words...)
	dep, ok := s.m[key]
	if !ok {
		dep = s.store(words...)
		s.m[key] = dep
	}
	return dep
}

// DependencyDeclaration preserves native per-edge evidence before winner nodes are shared.
type DependencyDeclaration struct {
	// ConstraintOnly preserves a requirement; inequality with a selected version is not mediation.
	ConstraintOnly bool
	// EffectiveScope is the declaring edge's normalized usage, independently of
	// a shared target node's aggregate Develop flag. Empty means unreported.
	EffectiveScope   string
	Conditions       []string
	Evidence         []inventory.Reference
	DecisionEvidence []inventory.Reference
	Target           *DepGraph
	Version          string
	Scope            string
	Optional         *bool
	Exclusions       []string
}
