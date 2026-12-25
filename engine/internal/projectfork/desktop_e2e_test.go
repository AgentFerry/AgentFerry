package projectfork

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agentferry/agentferry/engine/internal/desktopdir"
	"github.com/agentferry/agentferry/engine/internal/sessions"
)

// A project in Codex ferried to Claude Desktop, as the Projects page does it:
// the page finds the Codex conversation, the switch plan carries it with
// sessions.CarryOver, and Apply writes it. The conversation's own words are
// read back through Desktop's listing, and the Desktop record is the one
// its Code tab takes — so a realistic ferry is one restart away from the
// native app showing it.
func TestCodexProjectFerriedToClaudeDesktopIsReadBack(t *testing.T) {
	home := emptyHome(t)
	old := desktopdir.OS
	t.Cleanup(func() { desktopdir.OS = old })
	desktopdir.OS = "linux"
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	seedDesktopAccount(t, home, "linux")
	dir := filepath.Join(t.TempDir(), "招聘分析")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("# rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	const codexID = "019b1001-aaaa-7bbb-8ccc-000000000042"
	day := filepath.Join(home, ".codex", "sessions", "2026", "09", "22")
	if err := os.MkdirAll(day, 0o700); err != nil {
		t.Fatal(err)
	}
	jsonLine := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b) + "\n"
	}
	var codex strings.Builder
	codex.WriteString(jsonLine(map[string]any{
		"timestamp": "2026-09-22T12:00:00.000Z", "type": "session_meta",
		"payload": map[string]any{
			"id": codexID, "timestamp": "2026-09-22T12:00:00.000Z", "cwd": dir,
			"originator": "codex_cli_rs", "cli_version": "0.99.0", "source": "cli",
		},
	}))
	codex.WriteString(jsonLine(map[string]any{
		"timestamp": "2026-09-22T12:00:01.000Z", "type": "response_item",
		"payload": map[string]any{"type": "message", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": "分析招聘信息与技能需求"}}},
	}))
	codex.WriteString(jsonLine(map[string]any{
		"timestamp": "2026-09-22T12:00:01.100Z", "type": "event_msg",
		"payload": map[string]any{"type": "user_message", "message": "分析招聘信息与技能需求"},
	}))
	codex.WriteString(jsonLine(map[string]any{
		"timestamp": "2026-09-22T12:00:02.000Z", "type": "response_item",
		"payload": map[string]any{"type": "message", "role": "assistant", "content": []any{map[string]any{"type": "output_text", "text": "我会先拆解岗位描述。"}}},
	}))
	rollout := filepath.Join(day, "rollout-2026-09-22T12-00-00-"+codexID+".jsonl")
	if err := os.WriteFile(rollout, []byte(codex.String()), 0o600); err != nil {
		t.Fatal(err)
	}

	sessions.Reset()
	t.Cleanup(sessions.Reset)
	src, ok := sessions.Find("codex", codexID)
	if !ok {
		t.Fatal("the Codex session is not listed")
	}
	if src.Cwd != dir {
		t.Fatalf("Codex cwd %q, want %q", src.Cwd, dir)
	}

	applied, err := Apply(Request{
		Dir: dir, From: "codex", To: "claude-desktop", Home: home, Project: true, Full: true,
		Sessions: []FerrySession{{Agent: "codex", ID: codexID, Title: "招聘分析", At: src.Last}},
	}, func(rel Relay) (Session, error) {
		s, ok := sessions.Find(rel.Agent, rel.ID)
		if !ok {
			return Session{}, fmt.Errorf("the conversation %s is no longer there", rel.ID)
		}
		c, err := sessions.CarryOver(s, "claude-desktop")
		if err != nil {
			return Session{}, err
		}
		return Session{Agent: c.Agent, ID: c.ID, Path: c.Path, Command: c.Command}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !applied.Project || applied.Official == nil {
		t.Fatalf("official %+v", applied.Official)
	}
	if !applied.Restart {
		t.Fatal("Desktop lists sessions only as it starts, so the answer must ask for a restart")
	}
	if len(applied.Sessions) != 1 {
		t.Fatalf("carried %+v, want the one conversation", applied.Sessions)
	}
	carried := applied.Sessions[0]
	// The copy is a Claude Code jsonl: Desktop's Code tab reads it as its
	// own through the record written beside it, so the file names "claude".
	if carried.Agent != "claude" || carried.ID == "" {
		t.Fatalf("carried %+v", carried)
	}

	// Desktop's own listing reads the copy back, with its words.
	sessions.Reset()
	got, ok := sessions.Find("claude-desktop", carried.ID)
	if !ok {
		t.Fatalf("Desktop does not list %s", carried.ID)
	}
	tr, err := sessions.TranscriptOf(got)
	if err != nil {
		t.Fatal(err)
	}
	var text []string
	for _, p := range tr.Parts {
		text = append(text, p.Text)
	}
	all := strings.Join(text, "\n")
	if !strings.Contains(all, "分析招聘信息与技能需求") || !strings.Contains(all, "我会先拆解岗位描述。") {
		t.Fatalf("transcript %q", all)
	}

	// The record is the Code tab's: its kind, the folder, the cli session,
	// and a title from the ferry.
	recordPath := filepath.Join(desktopAccountFor(t, home, "linux"), "local_"+carried.ID+".json")
	b, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatalf("Desktop record %s: %v", recordPath, err)
	}
	var rec map[string]any
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatal(err)
	}
	if rec["recordKind"] != "ccd" || rec["cliSessionId"] != carried.ID {
		t.Fatalf("record %v", rec)
	}
	if cwd, _ := rec["cwd"].(string); filepath.Clean(cwd) != filepath.Clean(dir) {
		t.Fatalf("record cwd %v, want %s", rec["cwd"], dir)
	}
	if title, _ := rec["title"].(string); !strings.HasPrefix(title, "From ") {
		t.Fatalf("record title %q", title)
	}
	if _, ok := rec["titleSetAtMs"]; !ok {
		t.Fatal("record has no titleSetAtMs, which Desktop's own writer sets")
	}
	if _, ok := rec["indexedAt"]; !ok {
		t.Fatal("record has no indexedAt, which Desktop's own writer sets")
	}

	// The folder is in Desktop's project list, so a project ferry shows too.
	listed, err := ReadOfficial(home, "claude-desktop")
	if err != nil || !officialHas(listed, dir) {
		t.Fatalf("Desktop list %+v %v", listed, err)
	}
	// Desktop's Projects sidebar reads the account's spaces.json: the
	// folder must be a project there, with its folder and Code folder set,
	// or the app shows no project even though the Code tab loaded the
	// session record.
	spaceID, spaceFile := sessions.DesktopSpaceOf(dir)
	if spaceID == "" || spaceFile == "" {
		t.Fatalf("Desktop's Projects list has no project for %s", dir)
	}
	sb, err := os.ReadFile(spaceFile)
	if err != nil {
		t.Fatal(err)
	}
	var spaces struct {
		Spaces []struct {
			ID        string `json:"id"`
			Name      string `json:"name"`
			CCD       string `json:"ccdFolderPath"`
			IsStarred bool   `json:"isStarred"`
			CreatedAt any    `json:"createdAt"`
			UpdatedAt any    `json:"updatedAt"`
			Folders   []struct {
				Path string `json:"path"`
			} `json:"folders"`
		} `json:"spaces"`
	}
	if err := json.Unmarshal(sb, &spaces); err != nil {
		t.Fatalf("spaces.json %s: %v", sb, err)
	}
	foundSpace := false
	for _, sp := range spaces.Spaces {
		if sp.ID != spaceID {
			continue
		}
		foundSpace = true
		if sp.Name != filepath.Base(dir) || filepath.Clean(sp.CCD) != filepath.Clean(dir) {
			t.Fatalf("project %+v; want name %q and Code folder %q", sp, filepath.Base(dir), dir)
		}
		if len(sp.Folders) != 1 || filepath.Clean(sp.Folders[0].Path) != filepath.Clean(dir) {
			t.Fatalf("project folders %+v; want %q", sp.Folders, dir)
		}
		if sp.CreatedAt == nil || sp.UpdatedAt == nil {
			t.Fatalf("project timestamps missing: %+v", sp)
		}
		if !sp.IsStarred {
			// Desktop's sidebar shows starred projects under Pinned;
			// without isStarred the project appears only in Projects.
			t.Fatalf("project is not starred, so Desktop's sidebar will not pin it: %+v", sp)
		}
	}
	if !foundSpace {
		t.Fatalf("spaces.json %s has no project %s", sb, spaceID)
	}
	if _, err := os.Stat(carried.Path); err != nil {
		t.Fatalf("carried jsonl %s: %v", carried.Path, err)
	}

	// Undo takes back the project and the session record this ferry made,
	// leaving other projects and records alone.
	if _, err := Undo(dir, ""); err != nil {
		t.Fatal(err)
	}
	if sessions.DesktopSpaceID(dir) != "" {
		t.Fatal("undo left the Desktop project behind")
	}
	if _, err := os.Stat(recordPath); !os.IsNotExist(err) {
		t.Fatalf("undo left the Desktop session record %s: %v", recordPath, err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(recordPath), "local_existing.json")); err != nil {
		t.Fatal("undo removed a Desktop record this ferry did not create")
	}
}

// A project an earlier ferry made was written without isStarred, which
// keeps it out of Desktop's Pinned sidebar. A later incremental ferry adds
// the pin and asks for a restart so Desktop loads it.
func TestIncrementalFerryPinsAnOldDesktopProject(t *testing.T) {
	home := emptyHome(t)
	old := desktopdir.OS
	t.Cleanup(func() { desktopdir.OS = old })
	desktopdir.OS = "linux"
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	seedDesktopAccount(t, home, "linux")
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("# rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sessions.Reset()
	t.Cleanup(sessions.Reset)
	req := Request{
		Dir: dir, From: "claude", To: "claude-desktop", Home: home, Project: true,
		Sessions: []FerrySession{{Agent: "claude", ID: "s-1", Title: "One"}},
	}
	carry := func(rel Relay) (Session, error) {
		return Session{Agent: "claude", ID: "carried-" + rel.ID}, nil
	}
	if _, err := Apply(req, carry); err != nil {
		t.Fatal(err)
	}
	id, file := sessions.DesktopSpaceOf(dir)
	if id == "" || file == "" {
		t.Fatal("the ferry made no Desktop project")
	}
	// Put the list back the way the earlier ferry wrote it: no isStarred.
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Spaces []map[string]any `json:"spaces"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	stripped := false
	for _, sp := range doc.Spaces {
		if sp["id"] == id {
			delete(sp, "isStarred")
			stripped = true
		}
	}
	if !stripped {
		t.Fatalf("project %s is not in %s", id, b)
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, append(raw, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	req.Incremental = true
	again, err := Apply(req, carry)
	if err != nil {
		t.Fatal(err)
	}
	if !again.Restart {
		t.Fatal("pinning an existing project must ask for a Desktop restart")
	}
	b, err = os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	doc.Spaces = nil
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	starred := false
	for _, sp := range doc.Spaces {
		if sp["id"] == id {
			starred, _ = sp["isStarred"].(bool)
		}
	}
	if !starred {
		t.Fatalf("incremental ferry left the project unpinned: %s", b)
	}
}
