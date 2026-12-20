package python

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/logs"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/opensca/v3/opensca/sca/filter"
)

// ParsePythonWithEnv 借助pipenv解析python依赖
func ParsePythonWithEnv(ctx context.Context, file *model.File) *model.DepGraph {
	if !common.Execution(ctx).Optional.Build.Enabled() {
		return nil
	}

	if _, err := exec.LookPath("python"); err != nil {
		model.RecordBuildFailure(ctx, "python", err)
		return nil
	}
	if _, err := exec.LookPath("pipenv"); err != nil {
		model.RecordBuildFailure(ctx, "pipenv", err)
		return nil
	}

	// 复制到临时目录
	tempdir, err := os.MkdirTemp("", "opensca-pipenv-")
	if err != nil {
		model.RecordBuildFailure(ctx, "pipenv", err)
		return nil
	}
	defer func() {
		if err := os.RemoveAll(tempdir); err != nil {
			model.RecordBuildFailure(ctx, "pipenv", err)
		}
	}()
	tempfile := filepath.Join(tempdir, filepath.Base(file.Abspath()))
	if err := copyBuildInput(file.Abspath(), tempfile); err != nil {
		model.RecordBuildFailure(ctx, "pipenv", err)
		return nil
	}

	dir, name := filepath.Split(tempfile)

	if filter.PythonRequirementsTxt(name) {
		runCmd(ctx, dir, "pipenv", "install", "-r", name, "-i", "https://pypi.tuna.tsinghua.edu.cn/simple")
	} else if filter.PythonPipfile(name) {
		runCmd(ctx, dir, "pipenv", "install", "-i", "https://pypi.tuna.tsinghua.edu.cn/simple")
	} else {
		return nil
	}

	defer runCmd(ctx, dir, "pipenv", "--rm")
	root := pipenvGraph(ctx, dir)
	if root != nil {
		root.Path = file.Relpath()
	}
	return root
}

func copyBuildInput(source, target string) error {
	src, err := os.Open(source)
	if err != nil {
		return err
	}
	dst, err := os.Create(target)
	if err != nil {
		return errors.Join(err, src.Close())
	}
	_, err = io.Copy(dst, src)
	return errors.Join(err, src.Close(), dst.Close())
}

func pipenvGraph(ctx context.Context, dir string) *model.DepGraph {

	data, ok := runCmd(ctx, dir, "pipenv", "graph")
	if !ok || len(data) == 0 {
		return nil
	}

	root := &model.DepGraph{}

	s := bufio.NewScanner(bytes.NewReader(data))
	tops := []*model.DepGraph{}

	for s.Scan() {

		line := strings.TrimRight(s.Text(), "\r\n")

		// 当前层级
		level := 0
		// 空格个数
		space := 0
		for i := range line {
			if ('a' <= line[i] && line[i] <= 'z') || ('A' <= line[i] && line[i] <= 'Z') {
				level = (space + 3) / 4
				line = line[i:]
				break
			}
			if line[i] == ' ' {
				space++
			}
		}

		dep := &model.DepGraph{}

		if level == 0 {
			tags := strings.Split(line, "==")
			if len(tags) == 2 {
				dep.Name = tags[0]
				dep.Version = tags[1]
			} else {
				logs.From(ctx).Warnf("parse pipenv graph err in line: %s", line)
				dep.Name = line
			}
			root.AppendChild(dep)
		} else {
			i := strings.Index(line, " ")
			if i == -1 {
				logs.From(ctx).Warnf("parse pipenv graph err in line: %s", line)
				dep.Name = line
			} else {
				dep.Name = line[:i]
			}
			line = strings.Trim(line[i+1:], "[]")
			i = strings.LastIndex(line, "installed: ")
			if i != -1 {
				dep.Version = line[i+len("installed: "):]
			}
		}

		tops = append(tops[:level], dep)
		if level > 0 {
			tops[level-1].AppendChild(dep)
		}

	}

	return root
}

func runCmd(ctx context.Context, dir string, cmd string, args ...string) ([]byte, bool) {
	if !common.Execution(ctx).Optional.Build.Enabled() {
		return nil, false
	}
	c := exec.CommandContext(ctx, cmd, args...)
	c.Dir = dir
	out, err := c.CombinedOutput()
	if err != nil {
		model.RecordBuildFailure(ctx, cmd, err)
	}
	return out, err == nil
}
