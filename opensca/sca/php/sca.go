package php

import (
	"context"
	"encoding/json"
	"io"
	"path"
	"strings"

	"github.com/winezer0/opensca/v4/opensca/common"
	"github.com/winezer0/opensca/v4/opensca/model"
	"github.com/winezer0/opensca/v4/opensca/sca/filter"
)

type Sca struct{}

func (sca Sca) Language() model.Language {
	return model.Lan_Php
}

func (sca Sca) Filter(relpath string) bool {
	return filter.PhpComposer(relpath) || filter.PhpComposerLock(relpath) || composerInstalledPath(relpath)
}

func (sca Sca) Sca(ctx context.Context, parent *model.File, files []*model.File, call model.ResCallback) {

	jsonMap := map[string]*ComposerJson{}
	lockMap := map[string]*ComposerLock{}
	installedMap := map[string]*ComposerLock{}
	vendorMap := map[string]*ComposerLock{}

	path2dir := func(relpath string) string { return path.Dir(strings.ReplaceAll(relpath, `\`, `/`)) }

	for _, f := range files {
		if composerInstalledPath(f.Relpath()) {
			if installed, err := readInstalled(f); err == nil {
				installedMap[path.Dir(path.Dir(path2dir(f.Relpath())))] = installed
			}
			continue
		}
		if filter.PhpComposer(f.Relpath()) {
			f.OpenReader(func(reader io.Reader) {
				var js ComposerJson
				json.NewDecoder(reader).Decode(&js)
				js.File = f
				jsonMap[path2dir(f.Relpath())] = &js
			})
		} else if filter.PhpComposerLock(f.Relpath()) {
			f.OpenReader(func(reader io.Reader) {
				var lock ComposerLock
				json.NewDecoder(reader).Decode(&lock)
				lock.File = f
				lockMap[path2dir(f.Relpath())] = &lock
			})
		}
	}
	for dir, manifest := range jsonMap {
		if owner, pkg := vendorPackage(dir, manifest); pkg != nil {
			if vendorMap[owner] == nil {
				vendorMap[owner] = &ComposerLock{}
			}
			vendorMap[owner].Packages = append(vendorMap[owner].Packages, pkg)
		}
	}

loop:
	for dir, json := range jsonMap {

		// 通过lock文件补全
		if lock, ok := lockMap[dir]; ok {
			call(json.File, ParseComposerJsonWithLock(json, lock))
			continue
		}
		if installed, ok := installedMap[dir]; ok {
			call(json.File, ParseComposerJsonWithLock(json, installed))
			continue
		}
		if vendor, ok := vendorMap[dir]; ok {
			call(json.File, ParseComposerJsonWithLock(json, vendor))
			continue
		}

		// vendor中的composer.json没有对应lock则不做处理
		for dir := range strings.SplitSeq(dir, "/") {
			if strings.EqualFold(dir, "vendor") {
				continue loop
			}
		}

		select {
		case <-ctx.Done():
			return
		default:
		}

		// 从数据源下载
		call(json.File, ParseComposerJsonWithOrigin(json))
	}
}

var defaultComposerRepo = []common.RepoConfig{
	{Url: "https://mirrors.aliyun.com/composer/p2"},
}

// DefaultRepositories returns a copy of the built-in metadata repository order.
func DefaultRepositories() []common.RepoConfig {
	return append([]common.RepoConfig(nil), defaultComposerRepo...)
}
