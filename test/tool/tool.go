package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"testing"

	"github.com/winezer0/opensca/v3/opensca"
	"github.com/winezer0/opensca/v3/opensca/logs"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/opensca/v3/opensca/sca"
	"github.com/winezer0/opensca/v3/opensca/settings"
)

func Diff(a, b *model.DepGraph) bool {
	// Compare complete node/edge sets. A tree rendering omits shared edges and
	// depends on traversal order; anonymous parser containers carry no identity.
	signature := func(root *model.DepGraph) string {
		set := map[string]bool{}
		key := func(n *model.DepGraph) string {
			if n.Name == "" {
				return "ROOT"
			}
			b, _ := json.Marshal([]any{n.Vendor, n.Name, n.Version, n.Develop})
			return string(b)
		}
		root.ForEachNode(func(_, n *model.DepGraph) bool {
			if n.Name != "" {
				set["node:"+key(n)] = true
			}
			pending := append([]*model.DepGraph(nil), n.Children...)
			seen := map[*model.DepGraph]bool{}
			for len(pending) > 0 {
				c := pending[0]
				pending = pending[1:]
				if seen[c] {
					continue
				}
				seen[c] = true
				if c.Name == "" {
					pending = append(pending, c.Children...)
				} else {
					set["edge:"+key(n)+"->"+key(c)] = true
				}
			}
			return true
		})
		lines := []string{}
		for s := range set {
			lines = append(lines, s)
		}
		sort.Strings(lines)
		b, _ := json.Marshal(lines)
		return string(b)
	}
	actual, expected := signature(a), signature(b)
	if actual != expected {
		var aa, bb []string
		_ = json.Unmarshal([]byte(actual), &aa)
		_ = json.Unmarshal([]byte(expected), &bb)
		am, bm := map[string]bool{}, map[string]bool{}
		for _, s := range aa {
			am[s] = true
		}
		for _, s := range bb {
			bm[s] = true
		}
		for _, s := range aa {
			if !bm[s] {
				logs.Debug("unexpected: ", s)
			}
		}
		for _, s := range bb {
			if !am[s] {
				logs.Debug("missing: ", s)
			}
		}
	}
	return actual != expected
}

func Dep3(vendor, name, version string, children ...*model.DepGraph) *model.DepGraph {
	root := &model.DepGraph{
		Vendor:  vendor,
		Name:    name,
		Version: version,
	}
	for _, c := range children {
		root.AppendChild(c)
	}
	return root
}

func DevDep3(vendor, name, version string, children ...*model.DepGraph) *model.DepGraph {
	root := Dep3(vendor, name, version, children...)
	root.Develop = true
	return root
}

func Dep(name, version string, children ...*model.DepGraph) *model.DepGraph {
	return Dep3("", name, version, children...)
}

func DevDep(name, version string, children ...*model.DepGraph) *model.DepGraph {
	return DevDep3("", name, version, children...)
}

type TaskCase struct {
	Verify           func(*testing.T, opensca.TaskResult)
	Path             string
	Result           *model.DepGraph
	VersionDirectory opensca.VersionDirectory
}

// FixedVersionDirectory supplies test-owned releases without network or disk cache.
// Keys include the ecosystem, for example "NPM:cliui" or "PyPI:elasticsearch".
type FixedVersionDirectory map[string][]string

func (d FixedVersionDirectory) Versions(_ context.Context, ecosystem, name, registry string) ([]string, error) {
	versions, ok := d[ecosystem+":"+name]
	if !ok {
		return nil, fmt.Errorf("no fixture versions for %s:%s", ecosystem, name)
	}
	return append([]string(nil), versions...), nil
}

type checkedDirectory struct {
	t      *testing.T
	source opensca.VersionDirectory
	calls  map[string]bool
}

// Versions rejects unexpected lookups before policy fallback can hide fixture errors.
func (d *checkedDirectory) Versions(ctx context.Context, ecosystem, name, registry string) ([]string, error) {
	d.calls[ecosystem+":"+name] = true
	versions, err := d.source.Versions(ctx, ecosystem, name, registry)
	if err != nil {
		d.t.Errorf("unexpected version lookup: %v", err)
	}
	return versions, err
}

func RunTaskCase(t *testing.T, cfg settings.Config, sca ...sca.Sca) func(cases []TaskCase) {
	return func(cases []TaskCase) {
		for _, c := range cases {
			t.Run(c.Path, func(t *testing.T) {
				source := c.VersionDirectory
				if source == nil {
					source = FixedVersionDirectory{}
				}
				directory := &checkedDirectory{t: t, source: source, calls: map[string]bool{}}
				r := opensca.RunTask(context.Background(), &opensca.TaskArg{
					DataOrigin:       c.Path,
					Config:           cfg,
					Sca:              sca,
					VersionDirectory: directory,
				})
				if fixtures, ok := source.(FixedVersionDirectory); ok {
					for key := range fixtures {
						if !directory.calls[key] {
							t.Errorf("version fixture was not queried: %s", key)
						}
					}
				}
				if r.Error != nil {
					t.Fatal(r.Error)
				}
				result := &model.DepGraph{}
				for _, dep := range r.Deps {
					result.AppendChild(dep)
				}
				if c.Verify != nil {
					c.Verify(t, r)
				}
				if Diff(result, c.Result) {
					logs.Debugf("%s\nres:\n%sstd:\n%s", c.Path, result.Tree(false, true), c.Result.Tree(false, true))
					t.Error("dependency graph differs from fixture")
				}
			})
		}
	}
}
