package php

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/winezer0/opensca/v4/opensca/model"
	"github.com/winezer0/scago/versionaudit"
)

const installedSuffix = "/vendor/composer/installed.json"
const installedSizeLimit = 4 * 1024 * 1024
const installedSizeError = "Composer installed metadata exceeds size limit"

// vendorPackage only accepts a named package's explicit concrete version.
// Registry versions and archive filenames are never installed-package evidence.
func vendorPackage(dir string, manifest *ComposerJson) (string, *ComposerPackage) {
	index := strings.LastIndex("/"+dir, "/vendor/")
	if index < 0 || skip(manifest.Name) || !versionaudit.IsConcreteVersion("composer", manifest.Version) {
		return "", nil
	}
	if ("/" + dir)[index+len("/vendor/"):] != manifest.Name {
		return "", nil
	}
	owner := strings.TrimPrefix(("/" + dir)[:index], "/")
	if owner == "" {
		owner = "."
	}
	return owner, &ComposerPackage{File: manifest.File, Name: manifest.Name, Version: manifest.Version, Require: manifest.Require}
}

func composerInstalledPath(name string) bool {
	return strings.HasSuffix("/"+strings.ReplaceAll(name, `\`, "/"), installedSuffix)
}

// readInstalled accepts Composer 1 arrays and Composer 2 package envelopes.
// Only the owning project's vendor metadata is eligible; filenames and registry
// candidates never provide installed versions.
func readInstalled(file *model.File) (*ComposerLock, error) {
	var data []byte
	var readErr error
	err := file.OpenReader(func(r io.Reader) { data, readErr = io.ReadAll(io.LimitReader(r, installedSizeLimit+1)) })
	if err != nil {
		return nil, err
	}
	if readErr != nil {
		return nil, readErr
	}
	if len(data) > installedSizeLimit {
		return nil, fmt.Errorf(installedSizeError)
	}
	var envelope struct {
		Packages []*ComposerPackage `json:"packages"`
		DevNames []string           `json:"dev-package-names"`
	}
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("[")) {
		err = json.Unmarshal(data, &envelope.Packages)
	} else {
		err = json.Unmarshal(data, &envelope)
	}
	if err != nil {
		return nil, err
	}
	dev := make(map[string]bool)
	for _, name := range envelope.DevNames {
		dev[name] = true
	}
	result := &ComposerLock{File: file}
	for _, pkg := range envelope.Packages {
		if pkg == nil || pkg.Name == "" || pkg.Version == "" {
			continue
		}
		if dev[pkg.Name] {
			result.PackagesDev = append(result.PackagesDev, pkg)
		} else {
			result.Packages = append(result.Packages, pkg)
		}
	}
	return result, nil
}
