package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

// ompBlock is the providers.agentferry block of an omp models.yml, as a
// sync's value gives it.
func ompBlock(t testing.TB, doc string) any {
	t.Helper()
	var v struct {
		Providers map[string]any `yaml:"providers"`
	}
	if err := yaml.Unmarshal([]byte(doc), &v); err != nil {
		t.Fatal(err)
	}
	return v.Providers["agentferry"]
}

// A round that finds models.yml as agentferry would write it writes nothing,
// and goes on finding so without parsing the file again; a change to the
// file by another program, or to what agentferry would write, is still
// written over, and one back to what agentferry wrote is seen too.
func TestSyncYAMLKeptCompare(t *testing.T) {
	path := filepath.Join(t.TempDir(), "models.yml")
	doc := ompModelsYAML(40, "  openrouter:\n    models:\n      - id: z/one\n")
	if err := os.WriteFile(path, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	os.Chtimes(path, past, past)
	want := ompBlock(t, doc)
	value := func() any { return want }
	for range 3 {
		if err := syncYAML(place{}, path, "providers.agentferry", value); err != nil {
			t.Fatal(err)
		}
		info, _ := os.Stat(path)
		if !info.ModTime().Equal(past) {
			t.Fatal("an unchanged file was written")
		}
	}
	// the file isn't parsed again: a round is the value's marshal, less
	// than a parse of the file alone
	parse := testing.AllocsPerRun(5, func() {
		var v any
		yaml.Unmarshal([]byte(doc), &v)
	})
	round := testing.AllocsPerRun(5, func() { syncYAML(place{}, path, "providers.agentferry", value) })
	if round > parse/2 {
		t.Fatalf("an unchanged round allocated %.0f times, a parse of the file %.0f", round, parse)
	}
	read := func() string {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	// another program changes a model of agentferry's: written back
	changed := strings.Replace(doc, "name: Model 7\n", "name: Theirs\n", 1)
	os.WriteFile(path, []byte(changed), 0o644)
	if err := syncYAML(place{}, path, "providers.agentferry", value); err != nil {
		t.Fatal(err)
	}
	if got := read(); strings.Contains(got, "Theirs") || !strings.Contains(got, "z/one") {
		t.Fatalf("another program's change not written over, or theirs lost:\n%s", got)
	}
	if b := ompBlock(t, read()); !yamlSameValue(b, want) {
		t.Fatal("not agentferry's block after the write")
	}

	// what agentferry would write changes: written
	var next any
	yaml.Unmarshal([]byte(ompModelsYAML(41, "")), &next)
	want = next.(map[string]any)["providers"].(map[string]any)["agentferry"]
	if err := syncYAML(place{}, path, "providers.agentferry", value); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(), "vendor/model-40") {
		t.Fatal("a new model not written")
	}
	// and a round after it writes nothing
	info, _ := os.Stat(path)
	if err := syncYAML(place{}, path, "providers.agentferry", value); err != nil {
		t.Fatal(err)
	}
	again, _ := os.Stat(path)
	if !again.ModTime().Equal(info.ModTime()) {
		t.Fatal("written again unchanged")
	}

	// a file with no agentferry block is left alone
	os.WriteFile(path, []byte("providers:\n  openrouter: {}\n"), 0o644)
	if err := syncYAML(place{}, path, "providers.agentferry", value); err != nil {
		t.Fatal(err)
	}
	if read() != "providers:\n  openrouter: {}\n" {
		t.Fatal("a file without agentferry's provider was written")
	}
}

func yamlSameValue(a, b any) bool {
	x, _ := yaml.Marshal(a)
	y, _ := yaml.Marshal(b)
	return string(x) == string(y)
}

// A round that finds omp's models.yml unchanged. 435 models is about the
// size of a real one with every model a agentferry with many accounts serves
// (165 KB).
func BenchmarkSyncYAMLUnchanged(b *testing.B) {
	dir := b.TempDir()
	path := filepath.Join(dir, "models.yml")
	doc := ompModelsYAML(435, "  openrouter:\n    models:\n      - id: z/one\n")
	os.WriteFile(path, []byte(doc), 0o644)
	past := time.Now().Add(-time.Hour)
	os.Chtimes(path, past, past)
	want := ompBlock(b, doc)
	b.SetBytes(int64(len(doc)))
	b.Run("syncYAML", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			syncYAML(place{}, path, "providers.agentferry", func() any { return want })
		}
	})
	b.Run("ompScopeSynced", func(b *testing.B) {
		b.ReportAllocs()
		cfg, mem := filepath.Join(dir, "config.yml"), filepath.Join(dir, "gone.json")
		for b.Loop() {
			ompScopeSynced(cfg, path, mem)
		}
	})
}
