package agent

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agentferry/agentferry/engine/internal/appdir"
	"github.com/agentferry/agentferry/engine/internal/edit"
	"github.com/agentferry/agentferry/engine/internal/provider"
	"gopkg.in/yaml.v3"
)

// Hermes's side tasks (`hermes model` › Configure auxiliary models: an
// auxiliary.<task> block each, and delegation) are each picked on the
// Agents page, as its chat model is (kawa_tsura on X: only the chat model
// could be set). One of agentferry's models puts the block on agentferry's entry
// with no address or key of its own; unset and Disconnect put back the
// user's own block, and a block nobody picks for is never written.
func TestHermesSideTaskModels(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("HERMES_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	if err := provider.Save(provider.Provider{ID: "deepseek", Name: "DeepSeek", Chat: "https://api.deepseek.com/v1", Key: "k", Models: []string{"pro", "flash"}}); err != nil {
		t.Fatal(err)
	}
	dir := appdir.HermesHomeIn(home)
	path := filepath.Join(dir, "config.yaml")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(path, []byte(`model:
  default: anthropic/claude-opus-5
  provider: openrouter
auxiliary:
  vision:
    provider: openrouter
    model: google/gemini-3-flash
    base_url: https://openrouter.ai/api/v1
    api_key: ${OPENROUTER_API_KEY}
    timeout: 120
    download_timeout: 30
  compression:
    provider: auto
    model: ''
    timeout: 120
  approval:
    provider: nous
    model: hermes-5-mini # mine
  review:
    provider: auto
    api_mode: chat_completions
delegation:
  max_iterations: 50
`), 0o644)
	block := func(blk string) map[string]any {
		t.Helper()
		var c map[string]any
		b, _ := os.ReadFile(path)
		if err := yaml.Unmarshal(b, &c); err != nil {
			t.Fatalf("config: %v\n%s", err, b)
		}
		var m any = c
		for _, k := range strings.Split(blk, ".") {
			m, _ = m.(map[string]any)[k]
		}
		out, _ := m.(map[string]any)
		return out
	}
	raw := func() string { b, _ := os.ReadFile(path); return string(b) }

	a := hermes(home)
	// Hermes's own picker's tasks, by its own names; none it no longer has
	var keys, labels []string
	for _, f := range a.Fields {
		if strings.HasPrefix(f.Key, hermesAuxKey) {
			keys, labels = append(keys, f.Key), append(labels, f.Label)
			if !f.Quiet {
				t.Fatalf("%s is listed while empty", f.Key)
			}
		}
	}
	want := []string{"aux:vision", "aux:compression", "aux:approval", "aux:mcp", "aux:title_generation", "aux:review", "aux:memory_query_rewrite",
		"aux:tts_audio_tags", "aux:voice_chat", "aux:triage_specifier", "aux:kanban_decomposer", "aux:profile_describer", "aux:curator", "aux:group_router", "aux:delegation"}
	if !slices.Equal(keys, want) || labels[0] != "Vision" || labels[14] != "Delegation" {
		t.Fatalf("side tasks: %v %v", keys, labels)
	}
	vals := a.Values()
	if vals["aux:vision"] != "google/gemini-3-flash" || vals["aux:compression"] != "" || vals["aux:approval"] != "hermes-5-mini" || vals["aux:delegation"] != "" {
		t.Fatalf("values: %v", vals)
	}
	if opts := a.Field("aux:vision").Options(vals); !slices.ContainsFunc(opts, func(o Option) bool { return o.Value == "agentferry/deepseek/pro" && o.Ref == "deepseek/pro" }) {
		t.Fatalf("vision offers: %+v", opts)
	}

	// picked while Hermes isn't on agentferry: connected, as any model of
	// agentferry's picked on it is
	if err := a.Pick("aux:vision", "agentferry/deepseek/pro"); err != nil {
		t.Fatal(err)
	}
	v := block("auxiliary.vision")
	if v["provider"] != "agentferry" || v["model"] != "deepseek/pro" || v["base_url"] != nil || v["api_key"] != nil ||
		v["timeout"] != 120 || v["download_timeout"] != 30 || block("providers.agentferry") == nil || !a.Wired() {
		t.Fatalf("vision on agentferry:\n%s", raw())
	}
	if got := a.Field("aux:vision").Get(); got != "agentferry/deepseek/pro" {
		t.Fatalf("vision reads %q", got)
	}
	// delegation is its own top-level block; its other settings stay
	if err := a.Pick("aux:delegation", "agentferry/deepseek/flash"); err != nil {
		t.Fatal(err)
	}
	if d := block("delegation"); d["provider"] != "agentferry" || d["model"] != "deepseek/flash" || d["max_iterations"] != 50 || block("auxiliary.delegation") != nil {
		t.Fatalf("delegation:\n%s", raw())
	}
	// the review block's own API mode is the old route's, so it goes
	if err := a.Pick("aux:review", "agentferry/deepseek/pro"); err != nil {
		t.Fatal(err)
	}
	if r := block("auxiliary.review"); r["provider"] != "agentferry" || r["api_mode"] != nil {
		t.Fatalf("review:\n%s", raw())
	}
	if err := a.Pick("aux:compression", "agentferry/deepseek/pro"); err != nil {
		t.Fatal(err)
	}
	// unset: the block as it was
	if err := a.Pick("aux:compression", ""); err != nil {
		t.Fatal(err)
	}
	if c := block("auxiliary.compression"); c["provider"] != "auto" || c["model"] != "" || c["timeout"] != 120 {
		t.Fatalf("compression unset:\n%s", raw())
	}

	// a side task under agentferry's Anthropic entry whose model it no longer
	// serves goes back under "agentferry" on the next sync
	edit.SetYAML(path, edit.KV{Path: "auxiliary.vision.provider", Value: hermesAnthropicID})
	if err := a.Sync(); err != nil {
		t.Fatal(err)
	}
	if p, _ := edit.GetYAML(path, "auxiliary.vision.provider"); p != agentferryID {
		t.Fatalf("vision after sync on %q:\n%s", p, raw())
	}

	if err := a.Disconnect(); err != nil {
		t.Fatal(err)
	}
	v = block("auxiliary.vision")
	if v["provider"] != "openrouter" || v["model"] != "google/gemini-3-flash" || v["base_url"] != "https://openrouter.ai/api/v1" ||
		v["api_key"] != "${OPENROUTER_API_KEY}" || v["timeout"] != 120 {
		t.Fatalf("vision after Disconnect:\n%s", raw())
	}
	if d := block("delegation"); d["provider"] != nil || d["model"] != nil || d["max_iterations"] != 50 {
		t.Fatalf("delegation after Disconnect:\n%s", raw())
	}
	if r := block("auxiliary.review"); r["provider"] != "auto" || r["api_mode"] != "chat_completions" {
		t.Fatalf("review after Disconnect:\n%s", raw())
	}
	// never picked here: as the user wrote it, comment and all
	if !strings.Contains(raw(), "model: hermes-5-mini # mine") || block("auxiliary.approval")["provider"] != "nous" || block("providers.agentferry") != nil {
		t.Fatalf("after Disconnect:\n%s", raw())
	}
	if m := hermesModelOf(path); m.Provider != "openrouter" || m.Default != "anthropic/claude-opus-5" {
		t.Fatalf("model after Disconnect: %+v", m)
	}
}
