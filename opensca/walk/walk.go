package walk

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/winezer0/opensca/v4/opensca/common"
	"github.com/winezer0/opensca/v4/opensca/logs"
	"github.com/winezer0/opensca/v4/opensca/model"
	"github.com/winezer0/opensca/v4/opensca/sca/filter"
	"github.com/winezer0/scago/inventory"
)

type ExtractFileFilter func(relpath string) bool
type WalkFileFunc func(parent *model.File, files []*model.File)

type discoveryIssues struct {
	mu    sync.Mutex
	count int
	first string
}

func (issues *discoveryIssues) record(parent *model.File, path string) {
	rel, err := filepath.Rel(parent.Abspath(), path)
	if err != nil {
		rel = filepath.Base(path)
	}
	name := filepath.ToSlash(filepath.Join(parent.Relpath(), rel))
	issues.mu.Lock()
	defer issues.mu.Unlock()
	issues.count++
	if issues.first == "" || name < issues.first {
		issues.first = name
	}
}

// Walk 遍历文件/目录/压缩包
// name: 检测文件名
// origin: 检测数据源
// filter: 过滤需要提取的文件
// do: 对文件的操作
// size: 检测文件大小
func Walk(ctx context.Context, name, origin string, filter ExtractFileFilter, ignore ExtractFileFilter, do WalkFileFunc) (size int64, err error) {

	delete, file, err := download(ctx, origin)
	if err != nil {
		return
	}

	logs.From(ctx).Debugf("walk %s", file)

	defer func() {
		if delete == "" {
			return
		}
		logs.From(ctx).Debugf("remove %s", delete)
		os.RemoveAll(delete)
	}()

	if f, xerr := os.Stat(file); xerr == nil {
		if !f.IsDir() {
			size = f.Size()
		}
	} else {
		logs.From(ctx).Error(xerr)
		err = xerr
		return
	}

	parent := model.NewFile(file, name)
	wg := &sync.WaitGroup{}
	issues := &discoveryIssues{}
	err = walk(ctx, wg, parent, filter, ignore, do, issues)
	wg.Wait()
	if issues.count > 0 {
		model.AddStructuredDiagnostic(ctx, inventory.Diagnostic{
			Code: "discovery_read_failed", Message: fmt.Sprintf("discovery could not read %d paths (first: %s); dependency data may be incomplete", issues.count, issues.first),
			Category: inventory.DiagnosticCoverage, CoverageImpact: inventory.CoverageIncomplete,
		})
	}
	return
}

func walk(ctx context.Context, wg *sync.WaitGroup, parent *model.File, filterFunc, ignoreFunc ExtractFileFilter, walkFunc WalkFileFunc, issues *discoveryIssues) error {

	var files []*model.File

	err := filepath.Walk(parent.Abspath(), func(path string, info fs.FileInfo, err error) error {

		select {
		case <-ctx.Done():
			return nil
		default:
		}

		if err != nil {
			logs.From(ctx).Warn(err)
			issues.record(parent, path)
			return nil
		}

		rel := filepath.Join(parent.Relpath(), strings.TrimPrefix(path, parent.Abspath()))
		if path != parent.Abspath() && ignoreFunc != nil && ignoreFunc(rel) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		if info.IsDir() {
			if strings.HasSuffix(path, ".git") || strings.HasSuffix(path, ".opensca-cache") || strings.HasSuffix(path, ".temp") {
				return filepath.SkipDir
			}
			return nil
		}

		if filterFunc != nil && !filterFunc(rel) {
			return nil
		}

		if !filter.CompressFile(rel) {
			logs.From(ctx).Debugf("find %s", rel)
			files = append(files, model.NewFile(path, rel))
			return nil
		}

		decompress(ctx, path, filterFunc, func(dir string) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer os.RemoveAll(dir)
				parent := model.NewFile(dir, rel)
				if err := walk(ctx, wg, parent, filterFunc, ignoreFunc, walkFunc, issues); err != nil {
					logs.From(ctx).Warn(err)
				}
			}()
		})

		return nil
	})

	walkFunc(parent, files)
	return err
}

// decompress 解压压缩包
// input: 压缩包绝对路径
// do: 对解压后目录的操作
// do.tmpdir: 临时解压目录绝对路径 需要手动删除目录
func decompress(ctx context.Context, input string, filter ExtractFileFilter, do func(tmpdir string)) {
	tmp := common.MkdirTemp("decompress")
	ok := false ||
		xzip(ctx, filter, input, tmp) ||
		xjar(ctx, filter, input, tmp) ||
		xrar(ctx, filter, input, tmp) ||
		xtar(ctx, filter, input, tmp) ||
		xgz(input, tmp) ||
		xbz2(input, tmp) ||
		false
	if ok {
		do(tmp)
	} else {
		os.RemoveAll(tmp)
	}
}
