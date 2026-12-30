package php

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/Masterminds/semver/v3"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/logs"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/opensca/v3/opensca/sca/cache"
	"github.com/winezer0/scago/inventory"
)

const invalidComposerMetadataError = "invalid Composer metadata for %s@%s"

type ComposerJson struct {
	Version    string            `json:"version"`
	Name       string            `json:"name"`
	License    string            `json:"license"`
	Require    map[string]string `json:"require"`
	RequireDev map[string]string `json:"require-dev"`
	File       *model.File       `json:"-"`
}

type ComposerLock struct {
	File        *model.File        `json:"-"`
	Packages    []*ComposerPackage `json:"packages"`
	PackagesDev []*ComposerPackage `json:"packages-dev"`
}
type ComposerPackage struct {
	File       *model.File       `json:"-"`
	Name       string            `json:"name"`
	Version    string            `json:"version"`
	License    []string          `json:"license"`
	Require    map[string]string `json:"require"`
	requireDev map[string]string
}

type ComposerRepo struct {
	Packages map[string][]*ComposerPackage `json:"packages"`
}

// skip 跳过非第三方组件
func skip(s string) bool {
	return !strings.Contains(s, "/")
}

func ParseComposerJsonWithLock(json *ComposerJson, lock *ComposerLock) *model.DepGraph {

	root := &model.DepGraph{Name: json.Name, Path: json.File.Relpath(), Project: true}
	root.AppendLicense(json.License)

	_dep := model.NewDepGraphMap(nil, func(s ...string) *model.DepGraph { return &model.DepGraph{Name: s[0]} }).LoadOrStore

	// 第一次遍历记录依赖信息
	for _, pkg := range lock.Packages {
		dep := _dep(pkg.Name)
		dep.Version = pkg.Version
		for _, lic := range pkg.License {
			dep.AppendLicense(lic)
		}
	}
	for _, pkg := range lock.PackagesDev {
		dep := _dep(pkg.Name)
		dep.Version = pkg.Version
		dep.Develop = true
		for _, lic := range pkg.License {
			dep.AppendLicense(lic)
		}
	}

	// 第二次遍历记录依赖关系
	for _, pkg := range append(lock.Packages, lock.PackagesDev...) {
		dep := _dep(pkg.Name)
		source := lock.File
		if source == nil {
			source = pkg.File
		}
		if source != nil {
			dep.Evidence = append(dep.Evidence, inventory.Reference{Kind: inventory.EvidenceLockfile, Location: &inventory.Location{Path: source.Relpath(), LineBase: -1, ColumnBase: -1}})
		}
		names := make([]string, 0, len(pkg.Require))
		for name := range pkg.Require {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			if skip(name) {
				continue
			}
			composerDeclaration(dep, _dep(name), pkg.Require[name], source, inventory.EvidenceLockfile)
		}
	}

	// 记录直接依赖
	names := []string{}
	for name := range json.Require {
		names = append(names, name)
	}
	for name := range json.RequireDev {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if skip(name) {
			continue
		}
		dep := _dep(name)
		if declared, ok := json.Require[name]; ok {
			dep.DeclaredVersion = declared
		} else {
			dep.DeclaredVersion = json.RequireDev[name]
			dep.Develop = true
		}
		composerDeclaration(root, dep, dep.DeclaredVersion, json.File, inventory.EvidenceManifest)
	}

	return root
}

// composerDeclaration keeps incoming constraints on edges when resolved nodes are shared.
func composerDeclaration(parent, child *model.DepGraph, version string, source *model.File, kind string) {
	parent.AppendChild(child)
	reference := inventory.Reference{Kind: kind}
	if source != nil {
		reference.Location = &inventory.Location{Path: source.Relpath(), LineBase: -1, ColumnBase: -1}
	}
	parent.Declarations = append(parent.Declarations, model.DependencyDeclaration{Target: child, ConstraintOnly: true, Version: version, Evidence: []inventory.Reference{reference}})
}

func ParseComposerJsonWithOrigin(json *ComposerJson) *model.DepGraph {

	root := &model.DepGraph{Name: json.Name, Path: json.File.Relpath(), Project: true}
	root.AppendLicense(json.License)

	_dep := model.NewDepGraphMap(nil, func(s ...string) *model.DepGraph { return &model.DepGraph{Name: s[0], Version: s[1]} }).LoadOrStore

	parseRequire := func(n *model.DepGraph, req map[string]string, dev bool) {

		names := []string{}
		for name := range req {
			names = append(names, name)
		}
		sort.Strings(names)

		for _, name := range names {

			if skip(name) {
				continue
			}

			version := req[name]
			dep := _dep(name, version)
			dep.DeclaredVersion = version
			dep.Develop = dev
			composerDeclaration(n, dep, version, json.File, inventory.EvidenceManifest)
		}
	}

	root.Expand = &ComposerPackage{
		Name:       json.Name,
		Require:    json.Require,
		requireDev: json.RequireDev,
	}

	root.ForEachNode(func(p, n *model.DepGraph) bool {

		if n.Expand == nil {
			return true
		}

		pkg := n.Expand.(*ComposerPackage)
		for _, lic := range pkg.License {
			n.AppendLicense(lic)
		}

		parseRequire(n, pkg.Require, false)
		parseRequire(n, pkg.requireDev, true)

		return true
	})

	root.ForEachNode(func(p, n *model.DepGraph) bool { n.Expand = nil; return true })

	return root
}

func composerOrigin(ctx context.Context, name, version string) *ComposerPackage {
	if custom, ok := ctx.Value(composerOriginKey{}).(func(context.Context, string, string) *ComposerPackage); ok {
		return custom(ctx, name, version)
	}

	// 读取缓存
	var origin *ComposerPackage
	path := cache.Path(ctx, "", name, version, model.Lan_Php)
	cache.Load(path, func(reader io.Reader) {
		origin = ReadComposerRepoJson(reader, name, version)
	})

	if origin != nil {
		return origin
	}

	// 从composer仓库下载
	common.DownloadUrlFromRepos(ctx, common.Client(ctx), fmt.Sprintf("%s.json", name), func(_ common.RepoConfig, r io.Reader) error {
		data, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		reader := bytes.NewReader(data)
		origin = ReadComposerRepoJson(reader, name, version)
		if origin == nil {
			return fmt.Errorf(invalidComposerMetadataError, name, version)
		}
		reader.Seek(0, io.SeekStart)
		cache.Save(path, reader)
		return nil
	}, composerOriginRepositories(ctx)...)

	return origin
}

type composerOriginKey struct{}

// RegisterComposerOrigin binds a custom metadata origin to the returned task context.
func RegisterComposerOrigin(ctx context.Context, origin func(context.Context, string, string) *ComposerPackage) context.Context {
	if origin == nil {
		return ctx
	}
	return context.WithValue(ctx, composerOriginKey{}, origin)
}

func composerOriginRepositories(ctx context.Context) []common.RepoConfig {
	if repos := common.Execution(ctx).Repo.Composer; len(repos) > 0 {
		return repos
	}
	return DefaultRepositories()
}

func ReadComposerRepoJson(reader io.Reader, name, version string) *ComposerPackage {
	var repo ComposerRepo
	if err := json.NewDecoder(reader).Decode(&repo); err != nil {
		logs.Warnf("unmarshal %s err: %s", name, err)
	}
	vers := []string{}
	for _, packages := range repo.Packages {
		for _, pkg := range packages {
			vers = append(vers, pkg.Version)
		}
	}
	maxv := FindMaxVersion(version, vers)
	for _, packages := range repo.Packages {
		for _, pkg := range packages {
			if strings.EqualFold(pkg.Version, maxv) {
				pkg.Name = name
				return pkg
			}
		}
	}
	return nil
}

func FindMaxVersion(version string, versions []string) string {
	fix := func(s string) string {
		if i := strings.Index(s, "@"); i != -1 {
			s = s[:i]
		}
		s = strings.TrimLeft(strings.TrimSpace(s), "vV")
		// 将 ~x[.x](php范围约束) 替换为 ^x[.x](semver范围约束)
		var fix []string
		for sub := range strings.SplitSeq(s, ",") {
			if strings.Contains(sub, "~") && strings.Count(sub, ".") < 2 {
				sub = strings.ReplaceAll(sub, "~", "^")
			}
			fix = append(fix, sub)
		}
		return strings.Join(fix, ",")
	}
	var cs []*semver.Constraints
	for v := range strings.SplitSeq(version, "|") {
		c, err := semver.NewConstraint(fix(v))
		if err == nil {
			cs = append(cs, c)
		}
	}
	var vers []string
	for _, v := range versions {
		ver, err := semver.NewVersion(fix(v))
		if err != nil {
			continue
		}
		for _, c := range cs {
			if c.Check(ver) {
				vers = append(vers, v)
				break
			}
		}
	}
	sort.Slice(vers, func(i, j int) bool {
		v1, _ := semver.NewVersion(fix(vers[i]))
		v2, _ := semver.NewVersion(fix(vers[j]))
		return v1.Compare(v2) > 0
	})
	if len(vers) > 0 {
		return vers[0]
	}
	return version
}
