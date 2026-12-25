package projectfork

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agentferry/agentferry/engine/internal/desktopdir"
	"github.com/agentferry/agentferry/engine/internal/library"
	"github.com/agentferry/agentferry/engine/internal/sessions"
)

func emptyHome(t *testing.T) string {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(h, ".claude"))
	t.Setenv("CODEX_HOME", filepath.Join(h, ".codex"))
	t.Setenv("QWEN_HOME", filepath.Join(h, ".qwen"))
	// Claude Desktop's folders too: a test that ferries to it must not
	// write into the computer's own Desktop data.
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("APPDATA", filepath.Join(h, "AppData", "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(h, "AppData", "Local"))
	return h
}

func TestOfficialListIsReadBack(t *testing.T) {
	home := emptyHome(t)
	for _, agent := range []string{"claude", "gemini", "codex", "qwen"} {
		t.Run(agent, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "app")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			src := filepath.Join(dir, "CLAUDE.md")
			if err := os.WriteFile(src, []byte("# rules\n\nUse pnpm.\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if agent == "codex" {
				if err := os.MkdirAll(filepath.Join(home, ".codex"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(home, ".codex", "config.toml"), []byte("model = \"keep\"\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			when := time.Date(2024, 3, 2, 4, 5, 6, 0, time.UTC)
			req := Request{
				Dir: dir, From: "opencode", To: agent, Home: home,
				Sessions: []FerrySession{
					{Agent: "claude", ID: "s-1", Title: "Rename foo", At: when},
					{Agent: "claude", ID: "s-2", Title: "Run tests", At: when.Add(time.Minute)},
				},
			}
			got, err := Apply(req, func(Relay) (Session, error) {
				t.Fatal("default delivery must not copy sessions")
				return Session{}, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(src); err != nil {
				t.Fatal("the source instructions were removed")
			}
			if got.Delivery != "L1+L2+L4" {
				t.Fatalf("delivery %q", got.Delivery)
			}
			if err := got.Tally.Balanced(); err != nil {
				t.Fatal(err)
			}
			if got.Tally.Source != 2 || got.Tally.Written != 0 || got.Tally.Skipped != 2 || got.Tally.Failed != 0 || len(got.Tally.Reasons) == 0 {
				t.Fatalf("tally %+v", got.Tally)
			}
			if len(got.Steps) != 6 || !got.Steps[5].Done {
				t.Fatalf("steps %+v", got.Steps)
			}
			listed, err := ReadOfficial(home, agent)
			if err != nil {
				t.Fatal(err)
			}
			if !officialHas(listed, dir) {
				t.Fatalf("official list = %+v, want %s", listed, dir)
			}
			names := []string{"QWEN.md", "AGENTS.md", "GEMINI.md", "CLAUDE.md"}
			var body []byte
			for _, n := range names {
				b, err := os.ReadFile(filepath.Join(dir, n))
				if err == nil {
					body = b
					break
				}
			}
			if !Marked(string(body)) || !strings.Contains(string(body), "Use pnpm.") || !strings.Contains(string(body), "Recall stays read-only") {
				t.Fatalf("target file %q", body)
			}
			listPath, _ := officialPath(home, agent)
			lb, _ := os.ReadFile(listPath)
			if !Marked(string(lb)) {
				t.Fatalf("list %s", lb)
			}
			if agent == "codex" && !strings.Contains(string(lb), "model = \"keep\"") {
				t.Fatalf("codex config lost its own key: %s", lb)
			}
			if _, err := Undo(dir, ""); err != nil {
				t.Fatal(err)
			}
			after, err := ReadOfficial(home, agent)
			if err != nil {
				t.Fatal(err)
			}
			if officialHas(after, dir) {
				t.Fatalf("undo left %s in the official list", dir)
			}
		})
	}
}

func TestFullImportResumesAndKeepsTheSource(t *testing.T) {
	home := emptyHome(t)
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "CLAUDE.md")
	if err := os.WriteFile(src, []byte("rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2024, 3, 2, 4, 5, 6, 0, time.UTC)
	req := Request{
		Dir: dir, From: "claude", To: "gemini", Home: home, Full: true,
		Sessions: []FerrySession{
			{Agent: "claude", ID: "s-1", Title: "Rename foo", At: when},
			{Agent: "claude", ID: "s-2", Title: "Run tests", At: when.Add(time.Minute)},
		},
	}
	calls := 0
	write := func(s Relay) (Session, error) {
		calls++
		p := filepath.Join(dir, s.ID+".txt")
		if err := os.WriteFile(p, []byte(s.Title+"\n"+s.Last.UTC().Format(time.RFC3339)+"\n"), 0o644); err != nil {
			return Session{}, err
		}
		return Session{Agent: "gemini", ID: s.ID, Path: p, Original: s.Last}, nil
	}
	got, err := Apply(req, write)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || got.Tally.Written != 2 || got.Delivery != "full" {
		t.Fatalf("calls %d tally %+v delivery %s", calls, got.Tally, got.Delivery)
	}
	if !got.Sessions[0].Original.Equal(when) || got.Sessions[0].Imported.Year() < 2024 {
		t.Fatalf("times %+v", got.Sessions[0])
	}
	if _, err := os.Stat(src); err != nil {
		t.Fatal("full import removed the source")
	}
	again, err := Apply(req, write)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || again.Tally.Written != 0 || again.Tally.Skipped != 2 {
		t.Fatalf("resume calls %d tally %+v", calls, again.Tally)
	}
	if err := again.Tally.Balanced(); err != nil {
		t.Fatal(err)
	}
}

func TestFullImportToASecondAgentIsNotAResume(t *testing.T) {
	home := emptyHome(t)
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2024, 3, 2, 4, 5, 6, 0, time.UTC)
	req := Request{
		Dir: dir, From: "claude", To: "gemini", Home: home, Full: true,
		Sessions: []FerrySession{
			{Agent: "claude", ID: "s-1", Title: "One", At: when},
			{Agent: "claude", ID: "s-2", Title: "Two", At: when.Add(time.Minute)},
		},
	}
	var to []string
	write := func(rel Relay) (Session, error) {
		to = append(to, rel.ID)
		return Session{Agent: "x", ID: "new-" + rel.ID}, nil
	}
	if _, err := Apply(req, write); err != nil {
		t.Fatal(err)
	}
	req.To = "codex"
	if _, err := Apply(req, write); err != nil {
		t.Fatal(err)
	}
	if len(to) != 4 {
		t.Fatalf("carried %v, want both sessions for each target", to)
	}
}

func TestUndoCarriesTheConversationsAgain(t *testing.T) {
	home := emptyHome(t)
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	req := Request{
		Dir: dir, From: "claude", To: "gemini", Home: home, Full: true,
		Sessions: []FerrySession{{Agent: "claude", ID: "s-1", Title: "One"}},
	}
	calls := 0
	write := func(rel Relay) (Session, error) {
		calls++
		return Session{Agent: "gemini", ID: "new-" + rel.ID}, nil
	}
	if _, err := Apply(req, write); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("calls %d, want 1", calls)
	}
	if _, err := Undo(dir, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(req, write); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("calls %d after undo, want the conversation carried again", calls)
	}
}

// A batch file from before the state was kept by target belongs to the
// newest ferry's target. A Claude Desktop ferry of that age is not believed:
// it wrote the store the Code tab does not read.
func TestABareBatchFileBelongsToTheNewestFerrysTarget(t *testing.T) {
	for _, lastTo := range []string{"gemini", "claude-desktop"} {
		t.Run(lastTo, func(t *testing.T) {
			home := emptyHome(t)
			// a Desktop ferry writes into Desktop's data folder, which this
			// test must keep in the temporary home
			old := desktopdir.OS
			t.Cleanup(func() { desktopdir.OS = old })
			desktopdir.OS = "linux"
			t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
			if lastTo == "claude-desktop" {
				seedDesktopAccount(t, home, "linux")
			}
			dir := filepath.Join(t.TempDir(), "app")
			forks := filepath.Join(dir, ".agentferry", "forks")
			if err := os.MkdirAll(forks, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("rules\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			manifest := `{"id":"20240101-000000","at":"2024-01-01T00:00:00Z","dir":` + strconvQuote(dir) + `,"from":"claude","to":"` + lastTo + `"}`
			if err := os.WriteFile(filepath.Join(forks, "20240101-000000.json"), []byte(manifest), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, ".agentferry", "ferry-batch.json"), []byte("[\"s-1\"]\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			calls := 0
			_, err := Apply(Request{
				Dir: dir, From: "claude", To: lastTo, Home: home, Full: true,
				Sessions: []FerrySession{{Agent: "claude", ID: "s-1", Title: "One"}},
			}, func(rel Relay) (Session, error) {
				calls++
				return Session{Agent: lastTo, ID: "new-" + rel.ID}, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			want := 0
			if lastTo == "claude-desktop" {
				want = 1
			}
			if calls != want {
				t.Fatalf("carried %d sessions, want %d", calls, want)
			}
		})
	}
}

// The batch file keeps one list per target, so an undo takes back only the
// target it undid.
func TestBatchFileKeepsOneListPerTarget(t *testing.T) {
	home := emptyHome(t)
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	req := Request{
		Dir: dir, From: "claude", To: "gemini", Home: home, Full: true,
		Sessions: []FerrySession{{Agent: "claude", ID: "s-1", Title: "One"}},
	}
	write := func(rel Relay) (Session, error) { return Session{Agent: rel.ID, ID: "new-" + rel.ID}, nil }
	if _, err := Apply(req, write); err != nil {
		t.Fatal(err)
	}
	req.To = "codex"
	if _, err := Apply(req, write); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, ".agentferry", "ferry-batch.json"))
	if err != nil {
		t.Fatal(err)
	}
	var state map[string][]string
	if err := json.Unmarshal(b, &state); err != nil {
		t.Fatal(err)
	}
	if len(state["gemini"]) != 1 || len(state["codex"]) != 1 {
		t.Fatalf("batch %s, want one list for each target", b)
	}
	if _, err := Undo(dir, ""); err != nil {
		t.Fatal(err)
	}
	b, err = os.ReadFile(filepath.Join(dir, ".agentferry", "ferry-batch.json"))
	if err != nil {
		t.Fatal(err)
	}
	state = nil
	if err := json.Unmarshal(b, &state); err != nil {
		t.Fatal(err)
	}
	if len(state["codex"]) != 0 || len(state["gemini"]) != 1 {
		t.Fatalf("after undo %s, want only the other target's list", b)
	}
}

func TestSkillsFolderIsTheProjectDshOpens(t *testing.T) {
	home := emptyHome(t)
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("# rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Apply(Request{Dir: dir, From: "claude", To: "dsh", Home: home, Project: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Official == nil || got.Official.How != "folder" {
		t.Fatalf("official %+v", got.Official)
	}
	st, err := os.Stat(filepath.Join(dir, ".agents", "skills"))
	if err != nil || !st.IsDir() {
		t.Fatal(err)
	}
}

func TestAntigravityFerryWithoutMCP(t *testing.T) {
	home := emptyHome(t)
	for _, agent := range []string{"antigravity", "agy", "omp", "trae-cn"} {
		t.Run(agent, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "Work App")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("# rules\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			got, err := Apply(Request{Dir: dir, From: "claude-desktop", To: agent, Home: home, Project: true}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got.Official == nil || got.Official.How != "folder" {
				t.Fatalf("official %+v note %q", got.Official, ferryNote(got.Items))
			}
			skills := projectRelPath(dir, skillsRel(agent))
			st, err := os.Stat(skills)
			if err != nil || !st.IsDir() {
				t.Fatalf("skills %s: %v", skills, err)
			}
			if skills != filepath.Join(dir, filepath.FromSlash(skillsRel(agent))) {
				t.Fatalf("skills path %s", skills)
			}
			mcp := projectRelPath(dir, mcpRel(agent))
			if _, err := os.Stat(mcp); !os.IsNotExist(err) {
				t.Fatalf("mcp file was written with no servers: %v", err)
			}
		})
	}
}

func TestAntigravityFerryDoesNotCopySessions(t *testing.T) {
	home := emptyHome(t)
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	calls := 0
	got, err := Apply(Request{
		Dir: dir, From: "claude-desktop", To: "antigravity", Home: home, Project: true,
		Sessions: []FerrySession{{Agent: "claude-desktop", ID: "s-1", Title: "Hello"}},
	}, func(Relay) (Session, error) {
		calls++
		return Session{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 0 || got.Tally.Written != 0 || got.Official == nil {
		t.Fatalf("calls %d tally %+v official %+v", calls, got.Tally, got.Official)
	}
}

func TestExistingMCPFileIsNotRewritten(t *testing.T) {
	home := emptyHome(t)
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(filepath.Join(dir, ".agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "{\n  \"mcpServers\": {\"team\": {\"serverUrl\": \"https://mcp.example/mcp\"}}\n}\n"
	mcp := projectRelPath(dir, ".agents/mcp_config.json")
	if err := os.WriteFile(mcp, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Apply(Request{Dir: dir, From: "claude-desktop", To: "antigravity", Home: home, Project: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Official == nil || got.Official.How != "folder" {
		t.Fatalf("official %+v", got.Official)
	}
	b, err := os.ReadFile(mcp)
	if err != nil || string(b) != body {
		t.Fatalf("mcp file changed: %q", b)
	}
}

func TestZCodeFerryWritesAnEmptyServerList(t *testing.T) {
	home := emptyHome(t)
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := Apply(Request{Dir: dir, From: "claude", To: "zcode", Home: home, Project: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Official == nil || got.Official.How != "folder" {
		t.Fatalf("official %+v note %q", got.Official, ferryNote(got.Items))
	}
	path := projectRelPath(dir, ".zcode/config.json")
	if !emptyMCPReads(path, "zcode") {
		b, _ := os.ReadFile(path)
		t.Fatalf("zcode config %s", b)
	}
	kept := "{\n  \"model\": \"glm-5.3\"\n}\n"
	if err := os.WriteFile(path, []byte(kept), 0o644); err != nil {
		t.Fatal(err)
	}
	dir2 := filepath.Join(t.TempDir(), "kept")
	if err := os.MkdirAll(filepath.Join(dir2, ".zcode"), 0o755); err != nil {
		t.Fatal(err)
	}
	keptPath := projectRelPath(dir2, ".zcode/config.json")
	if err := os.WriteFile(keptPath, []byte(kept), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(Request{Dir: dir2, From: "claude", To: "zcode", Home: home, Project: true}, nil); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(keptPath)
	if err != nil || string(b) != kept {
		t.Fatalf("existing config changed: %q", b)
	}
}

func skillsRel(agent string) string {
	switch agent {
	case "omp":
		return ".omp/skills"
	case "trae-cn":
		return ".trae/skills"
	default:
		return ".agents/skills"
	}
}

func mcpRel(agent string) string {
	switch agent {
	case "omp":
		return ".omp/mcp.json"
	case "trae-cn":
		return ".trae/mcp.json"
	default:
		return ".agents/mcp_config.json"
	}
}

func ferryNote(items []Item) string {
	for _, it := range items {
		if it.Note != "" {
			return it.Note
		}
	}
	return ""
}

func TestFerryNoteShowsTheSourceOnce(t *testing.T) {
	home := emptyHome(t)
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("# rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	req := Request{Dir: dir, From: "claude-desktop", To: "kimi", Home: home, Project: true}
	if _, err := Apply(req, nil); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "AGENTS.md")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(b), "Ferried from Claude Desktop.") != 1 || !strings.Contains(string(b), "agentferry-ferry") {
		t.Fatalf("note:\n%s", b)
	}
	if _, err := Apply(req, nil); err != nil {
		t.Fatal(err)
	}
	b, err = os.ReadFile(path)
	if err != nil || strings.Count(string(b), "Ferried from Claude Desktop.") != 1 {
		t.Fatalf("second ferry:\n%s %v", b, err)
	}
	if filepath.Base(dir) != "app" {
		t.Fatal(dir)
	}
}

func TestFerryNoteUsesTheOverrideTheAgentReads(t *testing.T) {
	home := emptyHome(t)
	for _, to := range []string{"codex", "pi"} {
		t.Run(to, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "app")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("# rules\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			agents := filepath.Join(dir, "AGENTS.md")
			over := filepath.Join(dir, "AGENTS.override.md")
			if err := os.WriteFile(agents, []byte("# shared\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(over, []byte("# override\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := Apply(Request{Dir: dir, From: "claude", To: to, Home: home, Project: true, Mode: "share"}, nil); err != nil {
				t.Fatal(err)
			}
			note := sessions.FerryNote("claude")
			b, err := os.ReadFile(over)
			if err != nil || strings.Count(string(b), note) != 1 || !strings.Contains(string(b), "# override") {
				t.Fatalf("override %q %v", b, err)
			}
			shared, err := os.ReadFile(agents)
			if err != nil || strings.Contains(string(shared), note) {
				t.Fatalf("note landed in the file %s does not open:\n%s %v", to, shared, err)
			}
			if filepath.Base(dir) != "app" {
				t.Fatal(dir)
			}
		})
	}
}

func TestEveryOfferedProjectFerryReadsBack(t *testing.T) {
	home := emptyHome(t)
	old := desktopdir.OS
	t.Cleanup(func() { desktopdir.OS = old })
	desktopdir.OS = "linux"
	seedDesktopAccount(t, home, "linux")
	// Every agent the project page can offer. A receiver must read back.
	// An agent left out of CanReceiveProject is not offered a project ferry.
	ids := []string{
		"claude", "claude-desktop", "codex", "pi", "opencode", "gemini", "qwen",
		"qoder", "qoder-cn", "codebuddy", "cursor", "copilot", "kimi", "droid",
		"crush", "grok", "cline", "commandcode", "goose", "dim", "bub",
		"omp", "agy", "antigravity", "dsh", "ds-bot", "trae-cn", "zcode",
		"hermes", "devin", "alma", "minimax-code", "openmausbot", "catpaw",
		"liveagent", "workbuddy", "zed", "raft", "cindy",
	}
	// Agents with no instruction file cannot show a source line in a shared
	// folder. Copy mode still names the new folder from-<source>.
	noMark := map[string]bool{}
	for _, id := range ids {
		if CanReceiveProject(id) && library.ProjectInstrFile(id) == "" {
			noMark[id] = true
		}
	}
	for _, from := range ids {
		for _, to := range ids {
			if from == to || !CanReceiveProject(to) {
				continue
			}
			for _, mode := range []string{"share", "copy", "unbound"} {
				t.Run(from+"-"+to+"-"+mode, func(t *testing.T) {
					dir := filepath.Join(t.TempDir(), "Work App")
					if err := os.MkdirAll(dir, 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("# rules\n"), 0o644); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("# shared\n"), 0o644); err != nil {
						t.Fatal(err)
					}
					got, err := Apply(Request{Dir: dir, From: from, To: to, Home: home, Project: true, Mode: mode}, nil)
					if err != nil {
						t.Fatal(err)
					}
					if got.Official == nil {
						t.Fatalf("no read-back: %s", ferryNote(got.Items))
					}
					landed := got.Dir
					if landed == "" {
						landed = dir
					}
					if mode == "copy" || mode == "unbound" {
						if !strings.Contains(filepath.Base(landed), "from-"+from) {
							t.Fatalf("copy folder %s", landed)
						}
						if filepath.Base(dir) != "Work App" {
							t.Fatal("source folder renamed")
						}
						return
					}
					if noMark[to] {
						if filepath.Base(landed) != "Work App" {
							t.Fatal("share renamed the folder")
						}
						note := sessions.FerryNote(from)
						skillDir := library.ProjectSkillsDir(to)
						if skillDir == "" {
							// ZCode lists no project skill folder. Its project
							// file is an MCP config, and a server entry would
							// be something it tries to run.
							if _, err := os.Stat(filepath.Join(landed, "ferried-from-"+from)); err == nil {
								t.Fatal("wrote a skill ZCode does not list")
							}
							return
						}
						shown, desc, ok := library.SkillShown(filepath.Join(landed, filepath.FromSlash(skillDir), "ferried-from-"+from))
						if !ok || shown != "ferried-from-"+from || desc != note {
							t.Fatalf("%s skill %q %q %v", to, shown, desc, ok)
						}
						return
					}
					note := sessions.FerryNote(from)
					rel := library.ProjectInstrShown(landed, to)
					b, err := os.ReadFile(filepath.Join(landed, filepath.FromSlash(rel)))
					if err != nil || !strings.Contains(string(b), note) {
						t.Fatalf("share mark in %s: %v\n%s", rel, err, b)
					}
				})
			}
		}
	}
	win := projectRelPath(`C:\work\app`, ".agents/skills")
	if win != filepath.Join(`C:\work\app`, ".agents", "skills") {
		t.Fatalf("windows-style join %s", win)
	}
}

func TestFolderAgentProjectIsTheFileItOpens(t *testing.T) {
	home := emptyHome(t)
	for _, agent := range []string{"opencode", "kimi", "cursor", "grok", "pi", "codebuddy", "qoder"} {
		t.Run(agent, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "app")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("# rules\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			got, err := Apply(Request{Dir: dir, From: "claude", To: agent, Home: home, Project: true}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got.Official == nil || got.Official.How != "folder" {
				t.Fatalf("official %+v", got.Official)
			}
			name := "AGENTS.md"
			if agent == "codebuddy" {
				name = "CODEBUDDY.md"
			}
			rel := filepath.Join(dir, name)
			b, err := os.ReadFile(rel)
			if err != nil || len(strings.TrimSpace(string(b))) == 0 {
				t.Fatalf("opened file %s: %v %q", rel, err, b)
			}
			if body, err := os.ReadFile(filepath.Join(dir, "CLAUDE.md")); err != nil || !strings.Contains(string(body), "# rules") {
				t.Fatal("source instructions changed")
			}
		})
	}
}

func TestClaudeDesktopProjectIsReadBack(t *testing.T) {
	home := emptyHome(t)
	old := desktopdir.OS
	t.Cleanup(func() { desktopdir.OS = old })
	for _, goos := range []string{"linux", "darwin", "windows"} {
		t.Run(goos, func(t *testing.T) {
			desktopdir.OS = goos
			if goos == "windows" {
				t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
				t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
			}
			if goos == "linux" {
				t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
			}
			seedDesktopAccount(t, home, goos)
			dir := filepath.Join(t.TempDir(), "app")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			src := filepath.Join(dir, "CLAUDE.md")
			if err := os.WriteFile(src, []byte("# rules\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			got, err := Apply(Request{
				Dir: dir, From: "claude", To: "claude-desktop", Home: home, Project: true,
				Sessions: []FerrySession{{Agent: "claude", ID: "s-1", Title: "One", At: time.Date(2024, 3, 2, 0, 0, 0, 0, time.UTC)}},
			}, func(rel Relay) (Session, error) {
				return Session{Agent: "claude-desktop", ID: "new-" + rel.ID}, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if !got.Project || got.Official == nil {
				t.Fatalf("official %+v", got.Official)
			}
			if !got.Restart {
				t.Fatal("Desktop reads its list at start, so the answer must ask for a restart")
			}
			listed, err := ReadOfficial(home, "claude-desktop")
			if err != nil || !officialHas(listed, dir) {
				t.Fatalf("desktop list %+v %v", listed, err)
			}
			if body, err := os.ReadFile(src); err != nil || !strings.Contains(string(body), "# rules\n") || !strings.Contains(string(body), "Ferried from Claude Code.") {
				t.Fatalf("source note %q %v", body, err)
			}
			written := filepath.Join(desktopAccountFor(t, home, goos), "local_")
			matches, _ := filepath.Glob(written + "*.json")
			var ferry string
			for _, p := range matches {
				if !strings.Contains(filepath.Base(p), "existing") {
					ferry = p
				}
			}
			b, err := os.ReadFile(ferry)
			if err != nil || strings.Contains(string(b), "userSelectedFolders") || !strings.Contains(string(b), `"cwd"`) {
				t.Fatalf("code record %s %v", b, err)
			}
			if strings.Contains(string(b), "cliSessionId") {
				t.Fatal("cliSessionId without a conversation jsonl")
			}
		})
	}
}

func TestClaudeDesktopFerryKeepsEachConversation(t *testing.T) {
	home := emptyHome(t)
	old := desktopdir.OS
	t.Cleanup(func() { desktopdir.OS = old })
	ids := []string{
		"11111111-1111-4111-8111-111111111111",
		"22222222-2222-4222-8222-222222222222",
	}
	places := []struct {
		name, goos string
		msix       bool
	}{
		{"linux", "linux", false},
		{"darwin", "darwin", false},
		{"windows", "windows", false},
		{"windows-msix", "windows", true},
	}
	for _, place := range places {
		t.Run(place.name, func(t *testing.T) {
			desktopdir.OS = place.goos
			if place.goos == "linux" {
				t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
			}
			if place.goos == "windows" {
				t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
				t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
			}
			seedDesktopAccount(t, home, place.goos)
			account := desktopAccountFor(t, home, place.goos)
			if place.msix {
				oldAt := time.Unix(1_700_000_000, 0)
				if err := os.Chtimes(filepath.Join(account, "local_existing.json"), oldAt, oldAt); err != nil {
					t.Fatal(err)
				}
				account = filepath.Join(home, "AppData", "Local", "Packages", "Claude_pzs8sxrjxfjjc", "LocalCache", "Roaming", "Claude", "claude-code-sessions", "acct", "org")
				if err := os.MkdirAll(account, 0o755); err != nil {
					t.Fatal(err)
				}
				body := []byte(`{"sessionId":"local_existing","cliSessionId":"existing","cwd":"/tmp/old","originCwd":"/tmp/old","createdAt":1700000000000,"lastActivityAt":1700000000000,"isArchived":false,"title":"Old"}`)
				kept := filepath.Join(account, "local_existing.json")
				if err := os.WriteFile(kept, body, 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.Chtimes(kept, time.Unix(1_800_000_000, 0), time.Unix(1_800_000_000, 0)); err != nil {
					t.Fatal(err)
				}
				state := filepath.Join(home, "AppData", "Local", "Packages", "Claude_pzs8sxrjxfjjc", "LocalCache", "Roaming", "Claude", "Local State")
				if err := os.MkdirAll(filepath.Dir(state), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(state, []byte("{}"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			dir := filepath.Join(t.TempDir(), "app")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("# rules\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			var sessionsIn []FerrySession
			for _, id := range ids {
				sessionsIn = append(sessionsIn, FerrySession{Agent: "claude", ID: id, Title: "Chat " + id[:8], At: time.Date(2024, 3, 2, 0, 0, 0, 0, time.UTC)})
			}
			_, err := Apply(Request{
				Dir: dir, From: "claude", To: "claude-desktop", Home: home, Project: true,
				Sessions: sessionsIn,
			}, func(rel Relay) (Session, error) {
				jsonl := filepath.Join(home, ".claude", "projects", "app", rel.ID+".jsonl")
				if err := os.MkdirAll(filepath.Dir(jsonl), 0o755); err != nil {
					return Session{}, err
				}
				if err := os.WriteFile(jsonl, []byte("{}\n"), 0o644); err != nil {
					return Session{}, err
				}
				if _, err := sessions.WriteDesktopProject(dir, rel.Title, rel.ID); err != nil {
					return Session{}, err
				}
				return Session{Agent: "claude-desktop", ID: rel.ID, Path: jsonl}, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, id := range ids {
				b, err := os.ReadFile(filepath.Join(account, "local_"+id+".json"))
				if err != nil {
					t.Fatal(err)
				}
				text := string(b)
				for _, want := range []string{`"cliSessionId": "` + id + `"`, `"cwd"`, `"originCwd"`, `"title": "Chat ` + id[:8] + `"`, `"createdAt"`, `"lastActivityAt"`} {
					if !strings.Contains(text, want) {
						t.Fatalf("%s missing %s in %s", id, want, text)
					}
				}
			}
			ents, err := os.ReadDir(account)
			if err != nil {
				t.Fatal(err)
			}
			n := 0
			for _, e := range ents {
				if !strings.HasPrefix(e.Name(), "local_") || !strings.HasSuffix(e.Name(), ".json") {
					continue
				}
				n++
				if e.Name() == "local_existing.json" {
					continue
				}
				b, err := os.ReadFile(filepath.Join(account, e.Name()))
				if err != nil || !strings.Contains(string(b), `"cliSessionId"`) {
					t.Fatalf("a folder record replaced a conversation: %s %s", e.Name(), b)
				}
			}
			if n != 3 {
				t.Fatalf("%d desktop records, want the two conversations and the one already there", n)
			}
			if _, err := Undo(dir, ""); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(account, "local_existing.json")); err != nil {
				t.Fatal("undo removed a record this ferry did not create")
			}
			for _, id := range ids {
				if _, err := os.Stat(filepath.Join(account, "local_"+id+".json")); !os.IsNotExist(err) {
					t.Fatalf("undo left %s: %v", id, err)
				}
			}
		})
	}
}

func seedDesktopAccount(t *testing.T, home, goos string) {
	t.Helper()
	dir := desktopAccountFor(t, home, goos)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"sessionId":"local_existing","cliSessionId":"existing","cwd":"/tmp/old","originCwd":"/tmp/old","createdAt":1700000000000,"lastActivityAt":1700000000000,"isArchived":false,"title":"Old"}`)
	if err := os.WriteFile(filepath.Join(dir, "local_existing.json"), body, 0o644); err != nil {
		t.Fatal(err)
	}
}

func desktopAccountFor(t *testing.T, home, goos string) string {
	t.Helper()
	var data string
	switch goos {
	case "darwin":
		data = filepath.Join(home, "Library", "Application Support", "Claude")
	case "windows":
		t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
		t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
		data = filepath.Join(home, "AppData", "Roaming", "Claude")
	default:
		t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
		data = filepath.Join(home, ".config", "Claude")
	}
	return filepath.Join(data, "claude-code-sessions", "acct", "org")
}

func TestProjectLevelFerryCopiesSessions(t *testing.T) {
	home := emptyHome(t)
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "CLAUDE.md")
	if err := os.WriteFile(src, []byte("# rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2024, 3, 2, 4, 5, 6, 0, time.UTC)
	var ids []string
	req := Request{
		Dir: dir, From: "claude", To: "codex", Home: home, Project: true,
		Sessions: []FerrySession{
			{Agent: "claude", ID: "s-1", Title: "One", At: when},
			{Agent: "claude", ID: "s-2", Title: "Two", At: when.Add(time.Minute)},
		},
	}
	got, err := Apply(req, func(rel Relay) (Session, error) {
		ids = append(ids, rel.ID)
		return Session{Agent: "codex", ID: "new-" + rel.ID, Original: rel.Last}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Project || got.Delivery != "project" || got.Official == nil {
		t.Fatalf("project ferry %+v official %+v", got.Delivery, got.Official)
	}
	if got.Tally.Written != 2 || got.Tally.Source != 2 || len(ids) != 2 {
		t.Fatalf("tally %+v ids %v", got.Tally, ids)
	}
	if err := got.Tally.Balanced(); err != nil {
		t.Fatal(err)
	}
	listed, err := ReadOfficial(home, "codex")
	if err != nil || !officialHas(listed, dir) {
		t.Fatalf("list %+v %v", listed, err)
	}
	if body, err := os.ReadFile(src); err != nil || !strings.Contains(string(body), "# rules") {
		t.Fatal("source instructions changed")
	}
	req.Incremental = true
	calls := 0
	again, err := Apply(req, func(Relay) (Session, error) {
		calls++
		return Session{}, nil
	})
	if err != nil || calls != 0 || again.Tally.Skipped != 2 || !again.Steps[2].Done {
		t.Fatalf("second click calls %d tally %+v steps %+v err %v", calls, again.Tally, again.Steps, err)
	}
}

func TestProjectLevelFerryStopsWithoutAList(t *testing.T) {
	home := emptyHome(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "CLAUDE.md")
	if err := os.WriteFile(src, []byte("rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Apply(Request{
		Dir: dir, From: "claude", To: "hermes", Home: home, Project: true,
		Sessions: []FerrySession{{Agent: "claude", ID: "s-1", Title: "One"}},
	}, func(Relay) (Session, error) {
		t.Fatal("a project ferry wrote a session for an agent with no project list")
		return Session{}, nil
	})
	if err == nil {
		t.Fatal("expected a refusal")
	}
	if body, err := os.ReadFile(src); err != nil || string(body) != "rules\n" {
		t.Fatalf("source %q %v", body, err)
	}
}

func TestProjectPathsMatchOnWindowsAndMac(t *testing.T) {
	a := filepath.Join("D:", "Work", "App")
	b := filepath.Join("D:", "work", "app")
	if projectPathsEqual("linux", a, b) && a != b {
		t.Fatal("linux folded case")
	}
	if !projectPathsEqual("windows", a, b) || !projectPathsEqual("darwin", a, b) {
		t.Fatal("windows or macOS kept two cases of one folder apart")
	}
	if !projectPathsEqual("linux", a, a) {
		t.Fatal("the same path did not match")
	}
}

func TestProjectFerryRefusesAnAgentWithoutAList(t *testing.T) {
	home := emptyHome(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Apply(Request{Dir: dir, From: "claude", To: "hermes", Home: home}, nil)
	if err == nil && got.Official != nil {
		t.Fatalf("a project was recorded for an agent that opens none: %+v", got.Official)
	}
	if _, err := os.Stat(filepath.Join(home, ".gemini", "projects.json")); !os.IsNotExist(err) {
		t.Fatal("a list was written for an agent that has none")
	}
}

// Claude Desktop's Code tab lists the folders a Cowork session was given,
// by the names Desktop shows them by, even when the signed-in account's
// own claude-code-sessions folder has no records yet.
func TestDesktopOfficialListsCoworkFolders(t *testing.T) {
	home := emptyHome(t)
	old := desktopdir.OS
	t.Cleanup(func() { desktopdir.OS = old; sessions.Reset() })
	desktopdir.OS = "linux"
	seedDesktopAccount(t, home, "linux") // config.json names acct/org in the Code store
	code := desktopAccountFor(t, home, "linux")
	if err := os.Remove(filepath.Join(code, "local_existing.json")); err != nil {
		t.Fatal(err)
	}
	data := filepath.Dir(filepath.Dir(filepath.Dir(code)))
	oldStore := filepath.Join(data, "local-agent-mode-sessions", "acct", "org")
	picked := filepath.Join(home, "Work", "ferry-app")
	sandbox := filepath.Join(oldStore, "abcd1234", "outputs")
	rec := map[string]any{
		"sessionId":           "local_1cb3d6c7",
		"cwd":                 sandbox,
		"userSelectedFolders": []string{picked},
		"folderMountNames":    map[string]string{picked: "My Ferry"},
	}
	b, _ := json.Marshal(rec)
	if err := os.MkdirAll(oldStore, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldStore, "local_1cb3d6c7.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "config.json"),
		[]byte(`{"lastKnownAccountUuid":"acct","lastActiveOrgUuid":"org"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	sessions.Reset()

	got, err := ReadOfficial(home, "claude-desktop")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || filepath.Clean(got[0].Path) != filepath.Clean(picked) || got[0].Name != "My Ferry" || got[0].How != "list" {
		t.Fatalf("official list = %+v; want %s named My Ferry, not %s", got, picked, sandbox)
	}
	// A Cowork session naming the folder lists it in the Code tab's
	// projects, but Desktop's own Projects sidebar reads spaces.json: the
	// independent read says partial until the project is registered there.
	if n, err := nativeVisible(home, "claude-desktop", picked, nil); err != nil || n.verdict != nativePartial {
		t.Fatalf("native visibility without a project = %+v, %v; want partial", n, err)
	}
	if _, created, err := sessions.EnsureDesktopSpace(picked, "My Ferry"); err != nil || !created {
		t.Fatalf("EnsureDesktopSpace = %v, %v", created, err)
	}
	if n, err := nativeVisible(home, "claude-desktop", picked, nil); err != nil || n.verdict != nativeConfirmed {
		t.Fatalf("native visibility = %+v, %v; want confirmed", n, err)
	}
}
