package cache

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/logs"
	"github.com/winezer0/opensca/v3/opensca/model"
)

func Save(path string, reader io.Reader) bool {
	if err := os.MkdirAll(filepath.Dir(path), 0777); err != nil {
		return false
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".opensca-cache-*")
	if err != nil {
		return false
	}
	name := file.Name()
	defer func() {
		if err := os.Remove(name); err != nil && !os.IsNotExist(err) {
			logs.Warn(err)
		}
	}()
	_, copyErr := io.Copy(file, reader)
	closeErr := file.Close()
	if copyErr != nil || closeErr != nil {
		return false
	}
	return os.Rename(name, path) == nil
}

func Load(path string, do func(reader io.Reader)) bool {
	if f, err := os.Open(path); err == nil {
		defer f.Close()
		do(f)
		return true
	}
	return false
}

func Path(ctx context.Context, vendor, name, version string, language model.Language) string {
	base := common.Execution(ctx).CacheDir
	if base == "" {
		base = DefaultDirectory()
	}
	var path string
	switch language {
	case model.Lan_Java:
		path = filepath.Join(base, "maven", vendor, name, version, fmt.Sprintf("%s-%s.pom", name, version))
	case model.Lan_JavaScript:
		path = filepath.Join(base, "npm", fmt.Sprintf("%s.json", name))
	case model.Lan_Php:
		path = filepath.Join(base, "composer", fmt.Sprintf("%s.json", name))
	default:
		path = filepath.Join(base, "none", fmt.Sprintf("%s-%s-%s", vendor, name, version))
	}
	return path
}

// DefaultDirectory resolves the metadata cache environment and platform default.
func DefaultDirectory() string {
	if base := os.Getenv("OPENSCA_CACHE_DIR"); base != "" {
		return base
	}
	if base, err := os.UserCacheDir(); err == nil {
		return filepath.Join(base, "opensca")
	}
	return filepath.Join(os.TempDir(), "opensca")
}
