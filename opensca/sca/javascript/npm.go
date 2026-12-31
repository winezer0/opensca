package javascript

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/Masterminds/semver/v3"

	"github.com/winezer0/opensca/v4/opensca/common"
	"github.com/winezer0/opensca/v4/opensca/model"
	"github.com/winezer0/opensca/v4/opensca/sca/cache"
	"github.com/winezer0/scago/inventory"
)

const invalidNpmMetadataError = "invalid npm metadata for %s@%s"
const npmManifestOnlyDiagnostic = "npm_manifest_only: no lockfile or installed version evidence for some declarations; transitive dependencies may be missing"

type PackageJson struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	// License              string            `json:"license"`
	Develop  bool   `json:"dev"` // lock v3
	Link     bool   `json:"link"`
	Resolved string `json:"resolved"`
	// TODO 只有依赖冲突时才会使用
	Resolutions          map[string]string `json:"resolutions"`
	Dependencies         map[string]string `json:"dependencies"`
	DevDependencies      map[string]string `json:"devDependencies"`
	PeerDependencies     map[string]string `json:"peerDependencies"`
	OptionalDependencies map[string]string `json:"optionalDependencies"`
	Overrides            json.RawMessage   `json:"overrides"`
	Workspaces           json.RawMessage   `json:"workspaces"`
	PeerDependenciesMeta map[string]struct {
		Optional bool `json:"optional"`
	} `json:"peerDependenciesMeta"`
	File *model.File `json:"-"`
}

type NpmJson struct {
	Time     map[string]string       `json:"time"`
	Versions map[string]*PackageJson `json:"versions"`
}

type PackageLock struct {
	Name            string                     `json:"name"`
	LockfileVersion int                        `json:"lockfileVersion"`
	Version         string                     `json:"version"`
	Dependencies    map[string]*PackageLockDep `json:"dependencies"`
	Packages        map[string]*PackageJson    `json:"packages"`
	File            *model.File                `json:"-"`
}
type PackageLockDep struct {
	name         string
	Version      string                     `json:"version"`
	Develop      bool                       `json:"dev"`
	Requires     map[string]string          `json:"requires"`
	Dependencies map[string]*PackageLockDep `json:"dependencies"`
}

func npmkey(name, version string) string {
	return fmt.Sprintf("%s:%s", name, version)
}

func _depSet() *model.DepGraphMap {
	return model.NewDepGraphMap(nil, func(s ...string) *model.DepGraph {
		return &model.DepGraph{
			Name:    s[0],
			Version: s[1],
			Develop: len(s) > 2 && s[2] == "dev",
		}
	})
}

func readJson[T any](reader io.Reader) *T {
	var data T
	err := json.NewDecoder(reader).Decode(&data)
	if err != nil {
		return nil
	}
	return &data
}

func npmOrigin(ctx context.Context, name, version string) *PackageJson {
	if custom, ok := ctx.Value(npmOriginKey{}).(func(context.Context, string, string) *PackageJson); ok {
		return custom(ctx, name, version)
	}

	var origin *PackageJson

	// 读取缓存
	path := cache.Path(ctx, "", name, version, model.Lan_JavaScript)
	cache.Load(path, func(reader io.Reader) {
		origin = ReadNpmJson(reader, version)
	})

	if origin != nil {
		return origin
	}

	// 从npm仓库下载
	common.DownloadUrlFromRepos(ctx, common.Client(ctx), name, func(_ common.RepoConfig, r io.Reader) error {
		data, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		reader := bytes.NewReader(data)
		origin = ReadNpmJson(reader, version)
		if origin == nil {
			return fmt.Errorf(invalidNpmMetadataError, name, version)
		}
		reader.Seek(0, io.SeekStart)
		cache.Save(path, reader)
		return nil
	}, npmOriginRepositories(ctx)...)

	return origin
}

// RegisterNpmOrigin 注册npm数据源
type npmOriginKey struct{}

// RegisterNpmOrigin binds a custom metadata origin to the returned task context.
func RegisterNpmOrigin(ctx context.Context, origin func(context.Context, string, string) *PackageJson) context.Context {
	if origin == nil {
		return ctx
	}
	return context.WithValue(ctx, npmOriginKey{}, origin)
}

func npmOriginRepositories(ctx context.Context) []common.RepoConfig {
	if repos := common.Execution(ctx).Repo.Npm; len(repos) > 0 {
		return repos
	}
	return DefaultRepositories()
}

// ParsePackageJsonWithNode 借助node_modules解析package.json
// pkgjson: 需要解析的package.json
// nodeMap: node_modules信息 key:node_modules下的package.json路径
// pkgMap: 项目中存在的package.json信息 key:package.json的name
func ParsePackageJsonWithNode(pkgjson *PackageJson, nodeMap map[string]*PackageJson, pkgMap map[string]*PackageJson) *model.DepGraph {

	_dep := _depSet().LoadOrStore

	findDep := func(dev bool, name, version, basedir string) *model.DepGraph {
		var subjs *PackageJson
		declared := false
		if subjs == nil && len(nodeMap) > 0 {
			// 从node_modules中查找
			_, subjs = findFromNodeModules(name, basedir, nodeMap)
		}
		if subjs == nil && len(pkgMap) > 0 {
			// 从项目中查找
			if c, err := semver.NewConstraint(version); err == nil {
				if pkg, ok := pkgMap[name]; ok {
					if v, err := semver.NewVersion(pkg.Version); err == nil {
						if c.Check(v) {
							subjs = pkg
						}
					}
				}
			}
		}
		if subjs == nil {
			// 从外部数据源下载
			declared = true
			subjs = &PackageJson{Name: name, Version: version}
		}
		if subjs == nil {
			// 部分投毒组件会从官方库下架 这种构造一个虚拟的PacakgeJson保证检出
			subjs = &PackageJson{
				Name:    name,
				Version: version,
			}
		}
		var dep *model.DepGraph
		if dev {
			dep = _dep(subjs.Name, subjs.Version, "dev")
		} else {
			dep = _dep(subjs.Name, subjs.Version)
		}
		if declared {
			dep.Version = ""
			dep.DeclaredVersion = version
		}
		if dep.Expand == nil {
			// dep.AppendLicense(subjs.License)
			dep.Expand = subjs
		}
		return dep
	}

	root := &model.DepGraph{Name: pkgjson.Name, Version: pkgjson.Version, Path: pkgjson.File.Relpath(), Project: true}
	// root.AppendLicense(pkgjson.License)
	root.Expand = pkgjson

	// 根节点需要添加开发组件 (需要在构建依赖图之前先添加开发组件 否则不会构建开发组件的子依赖)
	for name, version := range pkgjson.DevDependencies {
		if production, ok := pkgjson.OptionalDependencies[name]; ok {
			appendNpmDeclaration(root, findDep(false, name, production, pkgjson.File.Relpath()), version, npmDevDependencies, false)
			continue
		}
		if production, ok := pkgjson.Dependencies[name]; ok {
			appendNpmDeclaration(root, findDep(false, name, production, pkgjson.File.Relpath()), version, npmDevDependencies, false)
			continue
		}
		appendNpmDeclaration(root, findDep(true, name, version, pkgjson.File.Relpath()), version, npmDevDependencies, false)
	}

	// 遍历*路径*构建依赖图
	root.ForEachPath(func(p, n *model.DepGraph) bool {
		js := n.Expand.(*PackageJson)
		for name, version := range js.Dependencies {
			if _, overridden := js.OptionalDependencies[name]; overridden {
				n.UnpropagatedDeclarations = append(n.UnpropagatedDeclarations, shadowedNpmDeclaration(js, name, version))
				continue
			}
			appendNpmDeclaration(n, findDep(n.Develop, name, version, js.File.Relpath()), version, npmDependencies, false)
		}
		for name, version := range js.OptionalDependencies {
			appendNpmDeclaration(n, findDep(n.Develop, name, version, js.File.Relpath()), version, npmOptionalDependencies, true)
		}
		return true
	})

	manifestOnly := false
	root.ForEachNode(func(p, n *model.DepGraph) bool {
		n.Expand = nil
		manifestOnly = manifestOnly || n.DeclaredVersion != ""
		return true
	})
	if manifestOnly {
		root.Issues = append(root.Issues, npmManifestOnlyDiagnostic)
	}

	return root
}

// ParsePackageJsonWithLock 借助package.lock解析package.json
func ParsePackageJsonWithLock(pkgjson *PackageJson, pkglock *PackageLock) *model.DepGraph {

	if pkglock.LockfileVersion == 2 || pkglock.LockfileVersion == 3 {
		return ParsePackageJsonWithLockV3(pkgjson, pkglock)
	}

	// map[key]
	depNameMap := map[string]*model.DepGraph{}
	devDepNameMap := map[string]*model.DepGraph{}
	_dep := _depSet().LoadOrStore

	// 记录依赖
	for name, lockDep := range pkglock.Dependencies {
		if lockDep.Develop {
			devDepNameMap[name] = _dep(name, lockDep.Version, "dev")
		} else {
			depNameMap[name] = _dep(name, lockDep.Version)
		}
	}

	// 构建依赖关系
	for name, lockDep := range pkglock.Dependencies {
		lockDep.name = name
		q := []*PackageLockDep{lockDep}
		for len(q) > 0 {
			n := q[0]
			q = q[1:]

			var dep *model.DepGraph
			if n.Develop {
				dep = _dep(n.name, n.Version, "dev")
			} else {
				dep = _dep(n.name, n.Version)
			}

			dup := map[string]bool{}
			for name, sub := range n.Dependencies {
				dup[name] = true
				sub.name = name
				q = append(q, sub)
				if sub.Develop || n.Develop {
					dep.AppendChild(_dep(name, sub.Version, "dev"))
				} else {
					dep.AppendChild(_dep(name, sub.Version))
				}
			}

			for name := range n.Requires {
				if dup[name] {
					continue
				}
				if n.Develop {
					dep.AppendChild(devDepNameMap[name])
				} else {
					dep.AppendChild(depNameMap[name])
				}
			}

		}
	}

	root := &model.DepGraph{Name: pkgjson.Name, Version: pkgjson.Version, Path: pkgjson.File.Relpath(), Project: true}
	// root.AppendLicense(pkgjson.License)

	for name := range pkgjson.Dependencies {
		root.AppendChild(depNameMap[name])
	}

	for name := range pkgjson.DevDependencies {
		root.AppendChild(devDepNameMap[name])
	}

	return root
}

// ParsePackageJsonWithLockV3 借助package.lock(v3)解析package.json
func ParsePackageJsonWithLockV3(pkgjson *PackageJson, pkglock *PackageLock) *model.DepGraph {

	if pkglock.LockfileVersion != 2 && pkglock.LockfileVersion != 3 {
		return nil
	}

	for jspath, js := range pkglock.Packages {
		if js.File == nil {
			js.File = model.NewFile("", jspath)
		}
	}

	root := &model.DepGraph{Name: pkgjson.Name, Version: pkgjson.Version, Path: pkgjson.File.Relpath(), Project: true}
	// root.AppendLicense(pkgjson.License)

	type expand struct {
		js   *PackageJson
		path string
	}
	root.Expand = expand{js: pkgjson, path: ""}

	_dep := model.NewDepGraphMap(nil, func(s ...string) *model.DepGraph { return &model.DepGraph{Name: s[0], Version: s[1]} }).LoadOrStore

	findDep := func(name, basedir string) *model.DepGraph {
		jspath, subjs := findFromNodeModules(name, basedir, pkglock.Packages)
		if subjs == nil {
			return nil
		}
		if subjs.Link {
			jspath = subjs.Resolved
			subjs = pkglock.Packages[jspath]
			if subjs == nil {
				return nil
			}
		}
		pkgName := name
		if subjs.Name != "" {
			pkgName = subjs.Name
		}
		dep := _dep(pkgName, subjs.Version, jspath)
		// dep.AppendLicense(subjs.License)
		if dep.Expand == nil {
			dep.Develop = subjs.Develop
			dep.Expand = expand{
				path: jspath,
				js:   subjs,
			}
		} else {
			if !subjs.Develop {
				dep.Develop = false
			}
		}
		return dep
	}

	// Importers have their own resolution base, even without member manifests.
	workspacePaths := []string{}
	for p := range pkglock.Packages {
		if p != "" && !strings.Contains("/"+p+"/", "/node_modules/") {
			workspacePaths = append(workspacePaths, p)
		}
	}
	sort.Strings(workspacePaths)
	for _, p := range workspacePaths {
		js := pkglock.Packages[p]
		name := js.Name
		if name == "" {
			name = p[strings.LastIndex(p, "/")+1:]
		}
		dep := _dep(name, js.Version, p)
		dep.Project = true
		dep.Expand = expand{js: js, path: p}
		root.AppendChild(dep)
	}

	root.ForEachPath(func(p, n *model.DepGraph) bool {

		njs := n.Expand.(expand)
		if njs.js == nil {
			return false
		}

		for name, version := range njs.js.Dependencies {
			appendNpmDeclaration(n, findDep(name, njs.path), version, npmDependencies, false)
		}

		for name, version := range njs.js.PeerDependencies {
			appendNpmDeclaration(n, findDep(name, njs.path), version, npmPeerDependencies, njs.js.PeerDependenciesMeta[name].Optional)
		}

		for name, version := range njs.js.OptionalDependencies {
			target := findDep(name, njs.path)
			if target == nil {
				d := shadowedNpmDeclaration(pkgjson, name, version)
				d.DeclaredScope, d.Reason = npmOptionalDependencies, inventory.ReasonNPMOptionalNotLocked
				optional := true
				d.Optional = &optional
				d.Context = map[string]string{npmLockImporter: njs.path}
				if njs.path != "" && pkglock.File != nil {
					d.Evidence[0].Location.Path = pkglock.File.Relpath()
				}
				n.UnpropagatedDeclarations = append(n.UnpropagatedDeclarations, d)
			}
			appendNpmDeclaration(n, target, version, npmOptionalDependencies, true)
		}

		for name, version := range njs.js.DevDependencies {
			dep := findDep(name, njs.path)
			if dep != nil {
				appendNpmDeclaration(n, dep, version, npmDevDependencies, false)
			}
		}

		return true
	})

	return root
}

func ReadNpmJson(reader io.Reader, version string) *PackageJson {
	npm := readJson[NpmJson](reader)
	if npm == nil {
		return nil
	}
	vers := []string{}
	for v := range npm.Versions {
		vers = append(vers, v)
	}
	return npm.Versions[FindMaxVersion(version, vers)]
}

// FindMaxVersion 从一组版本中查找符合版本约束的最大版本
// version: 范围约束
// versions: 待查找的版本列表
// return: 符合要求的最大版本
func FindMaxVersion(version string, versions []string) string {
	c, err := semver.NewConstraint(version)
	if err != nil {
		return version
	}
	vers := []*semver.Version{}
	for _, v := range versions {
		ver, err := semver.NewVersion(v)
		if err != nil {
			continue
		}
		if c.Check(ver) {
			vers = append(vers, ver)
		}
	}
	sort.Slice(vers, func(i, j int) bool {
		return vers[i].Compare(vers[j]) > 0
	})
	if len(vers) > 0 {
		return vers[0].String()
	}
	return version
}

// findFromNodeModules 从node_modules中查找使用的package.json
// name: 查找的组件名
// basedir: 当前package.json所在路径
// nodePathMap: node_modules中package.json文件的目录映射 例/node_modules/demo
// jspath: 查找到的package.json所在目录
// js: 查找到的package.json
func findFromNodeModules(name, basedir string, nodePathMap map[string]*PackageJson) (jspath string, js *PackageJson) {
	const node_modules = "node_modules"
	paths := strings.Split(strings.ReplaceAll(basedir, `\`, `/`), "/")
	for tail := len(paths); tail >= 0; tail-- {
		dirs := append([]string(nil), paths[:tail]...)
		if tail == 0 || paths[tail-1] != node_modules {
			dirs = append(dirs, node_modules)
		}
		dirs = append(dirs, name)
		jspath = strings.TrimLeft(strings.Join(dirs, "/"), "/")
		if js, ok := nodePathMap[jspath]; ok {
			return jspath, js
		}
	}
	return
}
