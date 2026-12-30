package php

import (
	"encoding/json"
	native "github.com/winezer0/opensca/v3/opensca/inventory"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/scago/inventory"
	"testing"
)

func TestComposerSharedNodeKeepsPerParentConstraints(t *testing.T) {
	manifest := &ComposerJson{Name: "app", File: model.NewFile("", "composer.json"), Require: map[string]string{"vendor/left": "^1", "vendor/right": "^2"}}
	lock := &ComposerLock{File: model.NewFile("", "composer.lock"), Packages: []*ComposerPackage{
		{Name: "vendor/left", Version: "1.0.0", Require: map[string]string{"vendor/shared": "^1"}},
		{Name: "vendor/right", Version: "2.0.0", Require: map[string]string{"vendor/shared": ">=1"}},
		{Name: "vendor/shared", Version: "1.5.0"},
	}}
	root := ParseComposerJsonWithLock(manifest, lock)
	root.Build(false, model.Lan_Php)
	doc, err := native.FromAnalysis(native.Analysis{Graphs: []*model.DepGraph{root}}, inventory.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if err := inventory.ValidateReferences(doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Decisions) != 0 {
		t.Fatalf("constraints incorrectly became mediation: %+v", doc.Decisions)
	}
	published, err := inventory.NewResult(doc, inventory.Execution{})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(published)
	if err != nil {
		t.Fatal(err)
	}
	var read inventory.Result
	if err := json.Unmarshal(encoded, &read); err != nil {
		t.Fatal(err)
	}
	if len(inventory.ForMatching(read.Document).Components) != 3 || read.Status != inventory.StatusPartial {
		t.Fatalf("lost candidates or invented complete coverage: %+v", read)
	}
	for _, declaration := range root.Declarations {
		if declaration.Evidence[0].NodeID != "" || declaration.Evidence[0].EdgeID != "" {
			t.Fatal("publication mutated native declaration evidence")
		}
	}
	doc = read.Document
	for _, c := range doc.Components {
		if c.Name != "vendor/shared" {
			continue
		}
		if len(c.Declarations) != 2 {
			t.Fatalf("declarations=%+v", c.Declarations)
		}
		versions := map[string]bool{}
		for _, d := range c.Declarations {
			versions[d.Version] = true
			if len(d.Evidence) != 1 || d.Evidence[0].Kind != inventory.EvidenceLockfile || d.Evidence[0].Location.Path != "composer.lock" || d.Evidence[0].EdgeID == "" {
				t.Fatalf("wrong binding: %+v", d)
			}
		}
		if !versions["^1"] || !versions[">=1"] {
			t.Fatalf("versions=%v", versions)
		}
		return
	}
	t.Fatal("shared component missing")
}
