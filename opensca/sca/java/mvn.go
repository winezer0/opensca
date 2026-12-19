package java

import (
	"bufio"
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/logs"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/opensca/v3/opensca/sca/cache"
)

const snapshotMissingUpdateError = "Maven snapshot metadata has no lastUpdated value"
const snapshotMissingPOMError = "Maven snapshot metadata has no downloadable POM"

const invalidMavenPOMError = "invalid Maven POM for %s:%s:%s"

// ParsePoms 解析一个项目中的pom文件
// poms: 项目中全部的pom文件列表
// exclusion: 不需要解析的pom文件
// call: 每个pom文件会解析成一个依赖图 返回对应的依赖图
func ParsePoms(ctx context.Context, poms []*Pom, exclusion []*Pom, call func(pom *Pom, root *model.DepGraph)) {

	// modules继承属性
	inheritModules(poms)

	// 记录当前项目的pom文件信息
	gavMap := map[string]*model.File{}
	PathMap := map[string]*model.File{}
	for _, pom := range poms {
		gavMap[pom.GAV()] = pom.File
		pom.Update(&pom.PomDependency)
		gavMap[pom.GAV()] = pom.File
		if pom.File.Relpath() != "" {
			PathMap[pom.File.Relpath()] = pom.File
		}
	}

	// 获取dependency对应的pom
	getpom := func(dep PomDependency, repos ...[]string) *Pom {
		// 通过gav查找pom
		f, ok := gavMap[dep.GAV()]
		// 通过relativaPath查找pom
		if !ok && dep.RelativePath != "" && dep.Define != nil && dep.Define.File.Relpath() != "" {
			pompath := filepath.Join(filepath.Dir(dep.Define.File.Relpath()), dep.RelativePath)
			f, ok = PathMap[pompath]
		}
		var p *Pom
		if ok {
			f.OpenReader(func(reader io.Reader) {
				p = ReadPomAt(ctx, reader, f.Abspath())
				if p != nil {
					p.File = f
				}
			})
		}
		if p != nil && matchesParent(p, dep) {
			return p
		}
		if p = relativeParent(ctx, dep); p != nil {
			return p
		}
		// 从组件仓库下载pom
		var rs []common.RepoConfig
		for _, urls := range repos {
			for _, url := range urls {
				rs = append(rs, common.RepoConfig{Url: url})
			}
		}
		p = mavenOrigin(ctx, dep.GroupId, dep.ArtifactId, dep.Version, rs...)

		if p == nil {
			logs.Warnf("not found pom %s", dep.Index3())
			model.AddDiagnostic(ctx, fmt.Sprintf("missing Maven metadata: %s", dep.GAV()))
		}

		return p
	}

	exclusionMap := map[*Pom]bool{}
	for _, pom := range exclusion {
		exclusionMap[pom] = true
	}

	wg := sync.WaitGroup{}
	for _, pom := range poms {

		// 跳过不需要解析的pom
		if exclusionMap[pom] {
			continue
		}

		wg.Add(1)
		go func(pom *Pom) {
			defer wg.Done()
			root := parsePom(ctx, pom, getpom)
			root.ForEachNode(func(_, n *model.DepGraph) bool {
				if _, ok := gavMap[n.Vendor+":"+n.Name+":"+n.Version]; ok {
					n.Project = true
				}
				return true
			})
			call(pom, root)
		}(pom)
	}
	wg.Wait()
}

// inheritModules 继承modules属性
func inheritModules(poms []*Pom) {

	gavMap := map[string]bool{}
	for _, pom := range poms {
		gavMap[pom.GAV()] = true
	}

	// 记录pom继承关系
	_mod := model.NewDepGraphMap(nil, func(s ...string) *model.DepGraph { return &model.DepGraph{Name: s[0]} })
	for _, pom := range poms {
		n := _mod.LoadOrStore(pom.ArtifactId)
		n.Expand = pom
		// 记录modules继承关系
		for _, subMod := range pom.Modules {
			n.AppendChild(_mod.LoadOrStore(subMod))
		}
		// 记录parent继承关系
		if gavMap[pom.Parent.GAV()] {
			_mod.LoadOrStore(pom.Parent.ArtifactId).AppendChild(n)
		}
	}

	// 传递属性
	_mod.Range(func(k string, v *model.DepGraph) bool {

		// 跳过非根pom
		if len(v.Parents) > 0 {
			return true
		}

		// 从每个根pom开始遍历
		v.ForEachPath(func(p, n *model.DepGraph) bool {

			// Expand为空代表当前节点已传递属性
			if n.Expand == nil {
				return true
			}

			// 判断parent.Expand是否为空来判断parent是否已经传递过属性
			for _, p := range n.Parents {
				if p.Expand != nil {
					// 至少一个parent尚未传递属性则不处理当前节点
					return true
				}
			}

			// 获取当前pom
			pom, ok := n.Expand.(*Pom)
			if !ok {
				return true
			}

			// 置空Expand标记该节点已传递属性
			n.Expand = nil

			// 将属性传递给需要继承的pom
			for _, c := range n.Children {
				mod := _mod.LoadOrStore(c.Name)
				if mod.Expand == nil {
					continue
				}
				modpom, ok := mod.Expand.(*Pom)
				if !ok {
					continue
				}
				if modpom.Properties == nil {
					modpom.Properties = PomProperties{}
				}
				for k, v := range pom.Properties {
					if _, ok := modpom.Properties[k]; !ok {
						modpom.Properties[k] = v
					}
				}
			}

			return true
		})

		return true
	})
}

type getPomFunc func(dep PomDependency, repos ...[]string) *Pom

// inheritPom 继承pom所需内容
func inheritPom(pom *Pom, getpom getPomFunc) {
	inheritPomSeen(pom, getpom, map[string]bool{})
}

func inheritPomSeen(pom *Pom, getpom getPomFunc, imports map[string]bool) {
	if imports[pom.GAV()] {
		pom.Issues = append(pom.Issues, "cyclic POM import: "+pom.GAV())
		return
	}
	imports[pom.GAV()] = true
	defer delete(imports, pom.GAV())

	// 记录统计过的parent 避免pom循环引用
	parentSet := map[string]bool{}

	// 继承parent
	parent := pom.Parent
	for parent.ArtifactId != "" {

		pom.Update(&parent)

		if parentSet[parent.Index3()] {
			pom.Issues = append(pom.Issues, "cyclic POM parent: "+parent.GAV())
			break
		} else {
			parentSet[parent.Index3()] = true
		}

		parentPom := getpom(parent, pom.Repositories, pom.Mirrors)
		if parentPom == nil {
			break
		}
		parentPom.PomDependency = parent
		pom.Issues = append(pom.Issues, parentPom.Issues...)
		parent = parentPom.Parent

		// 继承properties
		for k, v := range parentPom.Properties {
			if _, ok := pom.Properties[k]; !ok {
				pom.Properties[k] = v
			}
		}

		// 继承dependencyManagement
		pom.DependencyManagement = append(pom.DependencyManagement, parentPom.DependencyManagement...)

		// 继承dependencies
		pom.Dependencies = append(pom.Dependencies, parentPom.Dependencies...)

		// 继承repo&mirror
		pom.Repositories = append(pom.Repositories, parentPom.Repositories...)
		pom.Mirrors = append(pom.Mirrors, parentPom.Mirrors...)

	}

	// 更新pom坐标
	pom.Update(&pom.PomDependency)
	pom.Update(&pom.Parent)

	// 删除重复依赖项
	depIndex2Set := map[string]bool{}
	for i := len(pom.Dependencies) - 1; i >= 0; i-- {
		dep := pom.Dependencies[i]
		if depIndex2Set[dep.Index2()] {
			pom.Dependencies = append(pom.Dependencies[:i], pom.Dependencies[i+1:]...)
		} else {
			depIndex2Set[dep.Index2()] = true
		}
	}

	// 处理dependencyManagement
	depIndex2Set = map[string]bool{}
	for i := 0; i < len(pom.DependencyManagement); {

		dep := pom.DependencyManagement[i]

		pom.Update(dep)

		// 去重 保留第一个声明
		if depIndex2Set[dep.Index2()] {
			pom.DependencyManagement = append(pom.DependencyManagement[:i], pom.DependencyManagement[i+1:]...)
			continue
		} else {
			i++
			depIndex2Set[dep.Index2()] = true
		}

		if dep.Scope != "import" {
			continue
		}

		// 引入scope为import的pom
		ipom := getpom(*dep, pom.Repositories, pom.Mirrors)
		if ipom == nil {
			continue
		}
		ipom.PomDependency = *dep

		// import引入的pom需要继承parent
		inheritPomSeen(ipom, getpom, imports)
		pom.Issues = append(pom.Issues, ipom.Issues...)

		// 复制dependencyManagement内容
		for _, idep := range ipom.DependencyManagement {
			if depIndex2Set[idep.Index2()] {
				continue
			}
			// import的dependencyManagement使用自身pom属性而非根pom属性
			ipom.Update(idep)
			pom.DependencyManagement = append(pom.DependencyManagement, idep)
		}
	}
}

func replacePomDependency(old, new *PomDependency, indirect bool) (replaced *PomDependency) {
	originVersion := old.Version
	originScope := old.Scope
	dep := *new
	replaced = &dep
	// 间接依赖优先使用新的version
	if indirect && replaced.Version == "" {
		replaced.Version = originVersion
	}
	// 直接依赖优先保留原始scope
	if !indirect && originScope != "" {
		replaced.Scope = originScope
	}
	return
}

// parsePom 解析单个pom 返回该pom的依赖图
func parsePom(ctx context.Context, pom *Pom, getpom getPomFunc) *model.DepGraph {

	// 补全nil值
	if pom.Properties == nil {
		pom.Properties = PomProperties{}
	}

	pom.Update(&pom.PomDependency)

	// 继承pom
	inheritPom(pom, getpom)

	// 记录在根pom的dependencyManagement中非import组件信息
	rootPomManagement := map[string]*PomDependency{}
	for _, dep := range pom.DependencyManagement {
		if dep.Scope != "import" {
			rootPomManagement[dep.Index2()] = dep
		}
	}

	root := &model.DepGraph{Vendor: pom.GroupId, Name: pom.ArtifactId, Version: pom.Version, Path: pom.File.Relpath(), Language: model.Lan_Java, Project: true, Issues: append([]string(nil), pom.Issues...)}
	root.Expand = pom

	// 解析子依赖构建依赖关系
	depIndex2Set := map[string]bool{}
	root.ForEachNode(func(p, n *model.DepGraph) bool {

		select {
		case <-ctx.Done():
			return false
		default:
		}

		if n.Expand == nil {
			return true
		}

		np := n.Expand.(*Pom)

		for _, lic := range np.Licenses {
			n.AppendLicense(lic)
		}

		// 记录在当前pom的dependencyManagement中非import组件信息
		depManagement := map[string]*PomDependency{}
		for _, dep := range np.DependencyManagement {
			if dep.Scope != "import" {
				depManagement[dep.Index2()] = dep
			}
		}

		for _, dep := range np.Dependencies {

			// 丢弃provided或optional=true的组件
			if dep.Scope == "provided" || dep.Optional {
				continue
			}
			// 丢弃scope为test的间接依赖
			if np != pom && dep.Scope == "test" {
				continue
			}

			// 非根pom直接引入的依赖先用自身pom的dependencyManament检查是否需要排除
			if np != pom {
				if d, ok := depManagement[dep.Index2()]; ok {
					if d.Optional ||
						d.Scope == "provided" ||
						d.Scope == "test" {
						continue
					}
				}
			}

			np.Update(dep)

			// 使用当前pom的dependencyManagement补全
			if d, ok := depManagement[dep.Index2()]; ok {
				exclusion := append(dep.Exclusions, d.Exclusions...)
				if dep.Version == "" {
					dep = replacePomDependency(dep, d, false)
				}
				dep.Exclusions = exclusion
				np.Update(dep)
			}

			// 非根pom直接引入的依赖 或者组件版本号为空 需要再次使用根pom的dependencyManagement补全
			if np != pom || dep.Version == "" {
				d, ok := rootPomManagement[dep.Index2()]
				if ok {
					exclusion := append(dep.Exclusions, d.Exclusions...)
					dep = replacePomDependency(dep, d, true)
					dep.Exclusions = exclusion
					pom.Update(dep)
				}
			}

			// 查看是否在Exclusion列表中
			if np.NeedExclusion(*dep) {
				continue
			}

			// 保留先声明的组件
			if depIndex2Set[dep.Index2()] {
				continue
			}
			depIndex2Set[dep.Index2()] = true

			if dep.Check() {
				logs.Debugf("find %s", dep.ImportPathStack())
			} else {
				logs.Warnf("find invalid %s", dep.ImportPathStack())
				if dep.GroupId != "" && dep.ArtifactId != "" && strings.ContainsAny(dep.Version, "[(") {
					n.AppendChild(&model.DepGraph{Vendor: dep.GroupId, Name: dep.ArtifactId, DeclaredVersion: dep.Version, Language: model.Lan_Java})
				} else {
					model.AddDiagnostic(ctx, "unresolved Maven dependency: "+dep.GAV())
				}
				continue
			}

			sub := &model.DepGraph{Vendor: dep.GroupId, Name: dep.ArtifactId, Version: dep.Version, DeclaredVersion: dep.Version, Language: model.Lan_Java, PackageType: dep.Type, Classifier: dep.Classifier}
			sub.Develop = dep.Scope == "test"

			if strings.ContainsAny(dep.Version, "[(") {
				n.AppendChild(sub)
				continue
			}
			if subpom := getpom(*dep, np.Repositories, np.Mirrors); subpom != nil {
				subpom.PomDependency = *dep
				// 继承根pom的exclusion
				subpom.Exclusions = append(subpom.Exclusions, np.Exclusions...)
				// 依赖继承parent
				inheritPom(subpom, getpom)
				sub.Issues = append(sub.Issues, subpom.Issues...)
				sub.Expand = subpom
			}

			n.AppendChild(sub)
		}

		return true
	})

	return root
}

func mavenOrigin(ctx context.Context, groupId, artifactId, version string, repos ...common.RepoConfig) *Pom {
	if origin, ok := ctx.Value(mavenOriginKey{}).(MavenOrigin); ok {
		return origin(ctx, groupId, artifactId, version)
	}

	var p *Pom
	if p = loadFromM2(ctx, groupId, artifactId, version); p != nil {
		return p
	}

	path := cache.Path(ctx, groupId, artifactId, version, model.Lan_Java)
	cache.Load(path, func(reader io.Reader) {
		p = ReadPom(ctx, reader)
	})

	if p != nil {
		return p
	}
	if common.Execution(ctx).Offline {
		return nil
	}

	DownloadPomFromRepo(ctx, PomDependency{GroupId: groupId, ArtifactId: artifactId, Version: version}, func(r io.Reader) error {
		data, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		reader := bytes.NewReader(data)
		p = ReadPom(ctx, reader)
		if p == nil {
			return fmt.Errorf(invalidMavenPOMError, groupId, artifactId, version)
		}
		reader.Seek(0, io.SeekStart)
		cache.Save(path, reader)
		return nil
	}, repos...)

	return p
}

// MavenOrigin supplies task-local Maven metadata and observes task cancellation.
type MavenOrigin func(context.Context, string, string, string) *Pom
type mavenOriginKey struct{}

// RegisterMavenOrigin binds a custom origin to the returned task context.
func RegisterMavenOrigin(ctx context.Context, origin MavenOrigin) context.Context {
	if origin == nil {
		return ctx
	}
	return context.WithValue(ctx, mavenOriginKey{}, origin)
}

// DownloadPomFromRepo 从maven仓库下载pom
// dep: pom的dependency内容
// do: 对http.Response.Body的操作
// repos: 额外使用的maven仓库
func DownloadPomFromRepo(ctx context.Context, dep PomDependency, do func(r io.Reader) error, repos ...common.RepoConfig) {

	if !dep.Check() {
		return
	}

	// 正式版本
	pom := fmt.Sprintf("%s/%s/%s/%s-%s.pom", strings.ReplaceAll(dep.GroupId, ".", "/"), dep.ArtifactId, dep.Version, dep.ArtifactId, dep.Version)
	common.DownloadUrlFromRepos(ctx, common.Client(ctx), pom, func(_ common.RepoConfig, r io.Reader) error { return do(r) }, append(append([]common.RepoConfig(nil), mavenRepositories(ctx)...), repos...)...)

	// 快照版本
	if !strings.HasSuffix(strings.ToLower(dep.Version), "-snapshot") {
		return
	}
	snap := fmt.Sprintf("%s/%s/%s/maven-metadata.xml", strings.ReplaceAll(dep.GroupId, ".", "/"), dep.ArtifactId, dep.Version)
	common.DownloadUrlFromRepos(ctx, common.Client(ctx), snap, func(repo common.RepoConfig, r io.Reader) error {

		metadata := struct {
			LastTime     string `xml:"versioning>lastUpdated"`
			SnapVersions []struct {
				Version string `xml:"value"`
				Time    string `xml:"updated"`
			} `xml:"versioning>snapshotVersions>snapshotVersion"`
		}{}

		err := xml.NewDecoder(r).Decode(&metadata)
		if err != nil {
			return err
		}

		if metadata.LastTime == "" {
			return fmt.Errorf("%s", snapshotMissingUpdateError)
		}

		for _, snap := range metadata.SnapVersions {
			if snap.Time == metadata.LastTime {
				snapom := fmt.Sprintf("%s/%s/%s/%s-%s.pom", strings.ReplaceAll(dep.GroupId, ".", "/"), dep.ArtifactId, snap.Version, dep.ArtifactId, snap.Version)
				if common.DownloadUrlFromRepos(ctx, common.Client(ctx), snapom, func(_ common.RepoConfig, r io.Reader) error { return do(r) }, repo) {
					return nil
				}
			}
		}
		return fmt.Errorf("%s", snapshotMissingPOMError)

	}, append(append([]common.RepoConfig(nil), mavenRepositories(ctx)...), repos...)...)

}

// MvnTree 调用mvn dependency:tree解析依赖
// pom: pom文件信息
func MvnTree(ctx context.Context, pom *Pom) *model.DepGraph {
	if ctx == nil {
		ctx = context.Background()
	}
	if pom == nil || common.Execution(ctx).Offline {
		return nil
	}

	mode := common.Execution(ctx).Optional.Dynamic
	if mode == common.DynamicOff {
		return nil
	}
	if mode != "" && mode != common.DynamicAuto && mode != common.DynamicOn {
		model.AddDiagnostic(ctx, fmt.Sprintf("invalid dynamic mode %q; using static Maven parsing", mode))
		return nil
	}

	var err error
	mvn := strings.TrimSpace(ConfigFrom(ctx).MavenCommand)
	if mvn == "" {
		mvn, err = exec.LookPath("mvn")
	}
	if err != nil {
		logs.Warn("Maven not found; using static POM parsing")
		model.AddDiagnostic(ctx, "Maven dynamic resolution unavailable (mvn not found); using static POM parsing")
		return nil
	}

	args := []string{"dependency:tree"}
	profiles := mavenProfileIDs(ctx, pom)
	if len(profiles) > 0 {
		args = append(args, "-P", strings.Join(profiles, ","))
	}
	cmd := exec.CommandContext(ctx, mvn, args...)
	cmd.Dir = filepath.Dir(pom.File.Abspath())
	output, err := cmd.CombinedOutput()
	if err != nil {
		logs.Warnf("Maven dependency tree failed for %s; using static POM parsing: %v", pom.File.Relpath(), err)
		model.AddDiagnostic(ctx, fmt.Sprintf("Maven dynamic resolution failed for %s; using static POM parsing: %v", pom.File.Relpath(), err))
		return nil
	}
	dep := parseMvnOutput(output, pom.ArtifactId, pom.File.Relpath())
	if dep == nil {
		model.AddDiagnostic(ctx, fmt.Sprintf("Maven dependency tree output could not be parsed for %s; using static POM parsing", pom.File.Relpath()))
		return nil
	}
	profileSummary := "all declared profiles"
	if len(ConfigFrom(ctx).Profiles) > 0 {
		profileSummary = "configured profiles"
	} else if len(profiles) == 0 {
		profileSummary = "no project profiles"
	}
	logs.Infof("Maven dynamic resolution used %s for %s", profileSummary, pom.File.Relpath())
	return dep
}

func mavenProfileIDs(ctx context.Context, pom *Pom) []string {
	all := make([]string, 0, len(pom.Profiles))
	seen := map[string]bool{}
	for _, profile := range pom.Profiles {
		id := strings.TrimSpace(profile.ID)
		if id != "" && !seen[id] {
			all = append(all, id)
			seen[id] = true
		}
	}

	configured := ConfigFrom(ctx).Profiles
	if len(configured) == 0 {
		return all
	}
	selected := make([]string, 0, len(configured))
	hasPositive := false
	disabled := map[string]bool{}
	for _, raw := range configured {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if strings.HasPrefix(id, "!") || strings.HasPrefix(id, "-") {
			disabled[id[1:]] = true
			selected = append(selected, id)
		} else {
			hasPositive = true
			selected = append(selected, id)
		}
	}
	if hasPositive {
		return selected
	}
	selected = selected[:0]
	for _, id := range all {
		if !disabled[id] {
			selected = append(selected, id)
		}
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
		dep := _dep(tags[0], tags[1], tags[versionIndex], tags[2], classifier)
		dep.PackageType = tags[2]
		if versionIndex == 4 {
			dep.Classifier = tags[3]
		}

		if dep == nil {
			continue
		}

		scope := tags[len(tags)-1]
		if scope == "test" || scope == "provided" {
			dep.Develop = true
		}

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
