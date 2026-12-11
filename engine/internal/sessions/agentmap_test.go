package sessions

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/agentferry/agentferry/engine/internal/agentdocs"
)

func TestStoreSpecsMatchTheAgentMap(t *testing.T) {
	all, err := agentdocs.Agents()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) == 0 {
		t.Fatal("the agent map is empty")
	}
	by := map[string]agentdocs.Agent{}
	for _, a := range all {
		if a.ID == "" || a.Format == "" || a.NativeID == "" {
			t.Errorf("map entry missing id, format or native id: %+v", a)
		}
		if _, ok := by[a.ID]; ok {
			t.Errorf("duplicate map id %s", a.ID)
		}
		by[a.ID] = a
	}
	for _, s := range storeSpecs() {
		a, ok := by[s.agent]
		if !ok {
			t.Errorf("storeSpecs has %s and the agent map does not", s.agent)
			continue
		}
		if !reflect.DeepEqual(varsOrNil(a.Vars), varsOrNil(s.vars)) {
			t.Errorf("%s vars: map %v, storeSpecs %v", s.agent, a.Vars, s.vars)
		}
	}
}

func varsOrNil(s []string) []string {
	if len(s) == 0 {
		return nil
	}
	return s
}

func TestStoreLocationNamesTheMapVariable(t *testing.T) {
	setup(t)
	a, ok := agentdocs.ByID("claude")
	if !ok || len(a.Vars) == 0 {
		t.Fatal(a)
	}
	dir := t.TempDir()
	t.Setenv(a.Vars[0], dir)
	for _, loc := range StoreLocations() {
		if loc.Agent != "claude" {
			continue
		}
		for _, s := range loc.Sources {
			if s.Var == a.Vars[0] && s.Path == dir && s.Confidence == ConfidenceConfig {
				return
			}
		}
	}
	t.Fatalf("claude's location did not name %s from the agent map", a.Vars[0])
}

func TestInferredStoreWhenTheDefaultIsMissing(t *testing.T) {
	setup(t)
	dir := t.TempDir()
	old := inferredExisting
	inferredExisting = func(id string) []string {
		if id == "claude" {
			return []string{dir}
		}
		return nil
	}
	t.Cleanup(func() { inferredExisting = old })
	missing := filepath.Join(t.TempDir(), "absent")
	roots := storeRoots("claude", []string{missing})
	if len(roots) != 1 || roots[0] != dir {
		t.Fatalf("storeRoots = %v, want the inferred folder", roots)
	}
	present := t.TempDir()
	if got := storeRoots("claude", []string{present}); len(got) != 1 || got[0] != present {
		t.Fatalf("an existing default was replaced: %v", got)
	}
}
