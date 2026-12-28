package endpoint

import (
	"github.com/winezer0/opensca/v3/opensca/model"
	"testing"
)

func TestFactsVersionEvidence(t *testing.T) {
	for _, test := range []struct {
		name, actual, declared, source string
		warned                         bool
	}{
		{"fixed declaration", "", "2.6.14", "declared_exact", false},
		{"range declaration", "", "^2.6.14", "unresolved", true},
		{"missing", "", "", "unresolved", true},
		{"installed", "2.6.14", "^2.6.0", "actual", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			n := &model.DepGraph{Name: "vue", Version: test.actual, DeclaredVersion: test.declared, Develop: true, Language: model.Lan_JavaScript}
			got := Facts(n)
			if got.Version != test.actual || got.DeclaredVersion != test.declared || got.VersionSource != test.source || (len(got.Diagnostics) > 0) != test.warned {
				t.Fatalf("facts=%+v", got)
			}
			if n.VersionSource != "" || len(n.Issues) > 0 {
				t.Fatal("parser evidence mutated")
			}
		})
	}
}
