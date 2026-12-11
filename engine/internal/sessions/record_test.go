package sessions

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agentferry/agentferry/engine/internal/lazyre"
	"github.com/agentferry/agentferry/engine/internal/settings"
)

func TestAllCompile(t *testing.T) {
	if n := lazyre.MustAll(); n < 1 {
		t.Fatal("no pattern")
	}
}

func TestConversationIsAppendOnly(t *testing.T) {
	var c Conversation
	if err := c.Append(Message{UUID: "a", Seq: 1, Role: "user", RawInput: "hi", Sent: "hi"}); err != nil {
		t.Fatal(err)
	}
	if err := c.Append(Message{UUID: "a", Seq: 2}); err == nil {
		t.Fatal("a second message reused a uuid")
	}
	if err := c.Append(Message{UUID: "b", Seq: 1}); err == nil {
		t.Fatal("seq went backwards")
	}
	if err := c.Append(Message{UUID: "b", Seq: 2, ParentID: "a"}); err != nil {
		t.Fatal(err)
	}
	if c.Origin != OriginNative || c.Level != LevelFull {
		t.Fatalf("origin %s level %d", c.Origin, c.Level)
	}
	f1 := FingerprintOf(c)
	f2 := FingerprintOf(c)
	if f1 != f2 || f1.MessageCount != 2 || f1.LastUUID != "b" {
		t.Fatalf("fingerprint %+v", f1)
	}
	if f1.ContentHash == "" {
		t.Fatal("no hash")
	}
}

func TestBranchAndReport(t *testing.T) {
	ms := []Message{
		{UUID: "a", Seq: 1},
		{UUID: "b", Seq: 2, ParentID: "a"},
		{UUID: "c", Seq: 4, ParentID: "a"},
	}
	main := MainBranch(ms)
	if len(main) != 2 || main[1].UUID != "b" {
		t.Fatalf("main line: %+v", main)
	}
	c := Conversation{Messages: []Message{{
		UUID: "a", Seq: 1,
		Parts: []Part{
			{Kind: "text", Text: "hi"},
			{Kind: "tool_use", Name: "bash"},
			{Kind: "image"},
			{Kind: "unknown", Extra: "{}"},
			{Kind: "text", SourceCut: 3, CutBy: "source"},
		},
	}}}
	r := Report(c, []FileCite{{Raw: "a.go"}})
	if r.Messages != 1 || r.Events != 5 || r.ToolCalls != 1 || r.Images != 1 || r.Unknown != 1 || r.SourceCuts != 1 || r.FileRefs != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestForgetProbesDropsTheCache(t *testing.T) {
	setup(t)
	_ = rememberProbes()
	path := filepath.Join(settings.Dir(), "scan-probes.json")
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	ForgetProbes()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("the probe cache stayed")
	}
}

func TestProjectFidelityHidesTools(t *testing.T) {
	setup(t)
	dir := t.TempDir()
	if err := SetProjectFidelity(dir, LevelText); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".agentferry")); !os.IsNotExist(err) {
		t.Fatal("the level was written into the project")
	}
	if n, ok := ProjectFidelity(`C:/Work/App`); ok {
		t.Fatalf("unexpected %d", n)
	}
	if err := SetProjectFidelity(`C:\Work\App`, LevelSummary); err != nil {
		t.Fatal(err)
	}
	if n, ok := ProjectFidelity(`C:/Work/App`); !ok || n != LevelSummary {
		t.Fatalf("canonical key %d %v", n, ok)
	}
	tr := Transcript{Parts: []Part{{Kind: "text", Text: "hi"}, {Kind: "tool_use", Name: "bash", Text: "ls"}}, project: dir}
	tr.finish()
	if len(tr.Parts) != 1 || tr.Parts[0].Kind != "text" {
		t.Fatalf("%+v", tr.Parts)
	}
	if EstimateBytes(1000, LevelText) >= EstimateBytes(1000, LevelFull) {
		t.Fatal("L0 was not smaller")
	}
}

func TestFidelityDropsWhatTheLevelDoesNotKeep(t *testing.T) {
	parts := []Part{
		{Kind: "text", Text: "hi"},
		{Kind: "tool_use", Name: "bash", Text: "ls", Args: "ls -la /secret"},
		{Kind: "image", Text: "[image]"},
	}
	cites := []FileCite{{Raw: "a.go", Snapshot: "abc"}}
	got, cites := ApplyLevel(parts, cites, LevelText)
	if len(got) != 1 || got[0].Kind != "text" || cites[0].Snapshot != "" {
		t.Fatalf("L0 %+v %+v", got, cites)
	}
	got, _ = ApplyLevel(parts, nil, LevelSummary)
	if len(got) != 3 || got[1].Text != "bash" || got[1].Args != "" {
		t.Fatalf("L1 %+v", got)
	}
	got, cites = ApplyLevel(parts, []FileCite{{Snapshot: "abc"}}, LevelFull)
	if len(got) != 3 || cites[0].Snapshot != "abc" {
		t.Fatalf("L2 %+v %+v", got, cites)
	}
}

func TestCiteKeepsBothPaths(t *testing.T) {
	root := t.TempDir()
	raw := filepath.Join(root, "src", "a.go")
	c := Cite(root, raw, 2, 4, true)
	if c.Raw != raw || c.Rel != "src/a.go" || !c.Existed || c.Start != 2 {
		t.Fatalf("%+v", c)
	}
	out := Cite(root, filepath.Join(filepath.Dir(root), "other.go"), 1, 1, false)
	if out.Rel != "" || out.Existed {
		t.Fatalf("outside: %+v", out)
	}
}

func TestSearchReadsWhatWasTyped(t *testing.T) {
	p := Part{Kind: "text", Text: "expanded rules and the question", Raw: "the question"}
	h, ok := hitIn(p, "question")
	if !ok || strings.Contains(h.Before+h.Match+h.After, "expanded") {
		t.Fatalf("searched the expanded text: %+v %v", h, ok)
	}
	if _, ok := hitIn(p, "rules"); ok {
		t.Fatal("the expanded words were searched")
	}
}

func TestToolArgsStayWholeWhenTheDisplayIsCut(t *testing.T) {
	full := strings.Repeat("z", partMax+20)
	p, ok := keep(Part{Role: "assistant", Kind: "tool_use", Name: "bash", Text: full})
	if !ok || p.Args != full || len([]rune(p.Text)) != partMax || p.CutBy != "agentferry" {
		t.Fatalf("args %d text %d by %s", len(p.Args), len([]rune(p.Text)), p.CutBy)
	}
}

func TestSourceCutIsNamedApartFromOurs(t *testing.T) {
	p, ok := keep(Part{Kind: "text", Text: "short", Cut: 4})
	if !ok || p.SourceCut != 4 || p.CutBy != "source" {
		t.Fatalf("%+v %v", p, ok)
	}
}

func TestUnknownClaudeBlockIsKept(t *testing.T) {
	raw := []byte(`[{"type":"text","text":"hi"},{"type":"widget","weather":"rain"},{"type":"tool_use","id":"t","name":"Bash","input":{"cmd":"ls"},"caller":"plugin"}]`)
	parts := claudeParts(raw, "assistant")
	if len(parts) != 3 || parts[1].Kind != "unknown" || !strings.Contains(parts[1].Extra, "weather") {
		t.Fatalf("%+v", parts)
	}
	if parts[2].Kind != "tool_use" || !strings.Contains(parts[2].Extra, "caller") || strings.Contains(parts[2].Extra, `"id"`) {
		t.Fatalf("tool extra: %+v", parts[2])
	}
}

func TestImageWithoutBytesIsMarked(t *testing.T) {
	p := noteImage([]byte(`{"type":"image","source":{}}`), Part{Kind: "image", Text: "[image]"})
	if !p.Placeholder || p.Hash != "" {
		t.Fatalf("%+v", p)
	}
	p = noteImage([]byte(`{"type":"image","source":{"data":"abc"}}`), Part{Kind: "image", Text: "[image]"})
	if p.Placeholder || p.Hash == "" {
		t.Fatalf("%+v", p)
	}
}

func TestArchiveDoesNotKeepTheSourcePath(t *testing.T) {
	dir := t.TempDir()
	a := Archive{Dir: dir}
	sum, err := a.Put([]byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := a.Get(sum)
	if err != nil || string(got) != "hello" {
		t.Fatalf("%q %v", got, err)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.Contains(e.Name(), "secret") || strings.Contains(e.Name(), string(filepath.Separator)) {
			t.Fatal(e.Name())
		}
	}
	src := filepath.Join(t.TempDir(), "note.txt")
	os.WriteFile(src, []byte("body"), 0o600)
	snap, err := a.PutFile(src, LevelSnap, false)
	if err != nil || snap == "" {
		t.Fatal(err, snap)
	}
	env := filepath.Join(t.TempDir(), ".env")
	os.WriteFile(env, []byte("TOKEN=1"), 0o600)
	if s, err := a.PutFile(env, LevelSnap, false); err != nil || s != "" {
		t.Fatalf("secret snap %q %v", s, err)
	}
	priv := filepath.Join(t.TempDir(), "pic.bin")
	os.WriteFile(priv, []byte("pixels"), 0o600)
	sum, err = a.PutFile(priv, LevelSnap, true)
	if err != nil || sum == "" {
		t.Fatal(err)
	}
	if _, err := a.Get(sum); err == nil {
		t.Fatal("privacy kept the bytes")
	}
}

func TestPathsAndWSLShareOneRoot(t *testing.T) {
	a := `\\wsl$\Ubuntu\home\me\.claude`
	b := `\\wsl.localhost\Ubuntu\home\me\.claude`
	if CanonicalStorePath(a) != CanonicalStorePath(b) {
		t.Fatalf("%s vs %s", CanonicalStorePath(a), CanonicalStorePath(b))
	}
	if !SameStorageRoot("/home/me/.claude", a, "Ubuntu") {
		t.Fatal("linux and wsl share")
	}
	unc := `\\?\UNC\server\share\OneDrive - Contoso\a`
	if !strings.Contains(CanonicalStorePath(unc), "onedrive/") || strings.Contains(strings.ToLower(CanonicalStorePath(unc)), "contoso") {
		t.Fatal(CanonicalStorePath(unc))
	}
	drive := CanonicalStorePath(`\\?\c:\Work`)
	if drive != "C:/Work" {
		t.Fatal(drive)
	}
	nfd := string([]rune{'c', 'a', 'f', 'e', '\u0301'})
	nfc := "café"
	if foldKey(nfd) != foldKey(nfc) {
		t.Fatalf("%q %q", foldKey(nfd), foldKey(nfc))
	}
}

func TestFileIdentityFollowsAHardLink(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a")
	b := filepath.Join(dir, "b")
	if err := os.WriteFile(a, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(a, b); err != nil {
		t.Skip(err)
	}
	if !SameFile(a, b) {
		t.Fatal("hard link is another file")
	}
	c := filepath.Join(dir, "c")
	os.WriteFile(c, []byte("y"), 0o600)
	if SameFile(a, c) {
		t.Fatal("two files share an identity")
	}
}

func TestProbeExpires(t *testing.T) {
	s := stampProbe(StoreSource{}, time.Now())
	if !s.Fresh(time.Now()) || s.Fresh(time.Now().Add(probeTTL+time.Second)) {
		t.Fatalf("%v %v", s.VerifiedAt, s.ExpiresAt)
	}
}

func TestExportHasNoPathOrText(t *testing.T) {
	h := Health{Files: 2, Parseable: 1, Unrecognized: 1, Agents: []AgentHealth{{
		Agent: "claude", Roots: []string{"/secret/home/.claude"}, Files: 2, Failed: 1, Unrecognized: 1,
		Samples: []string{"token sk-abcdefghij"},
	}}}
	ex := ExportHealth(h)
	b, _ := json.Marshal(ex)
	if strings.Contains(string(b), "/secret") || strings.Contains(string(b), "sk-") {
		t.Fatalf("export leaked: %s", b)
	}
	if ex.Agents[0].Skip != "unreadable" || ex.Agents[0].RootHashes[0] == "" {
		t.Fatalf("%+v", ex.Agents[0])
	}
}

func TestRedactSnippet(t *testing.T) {
	s := RedactSnippet([]byte("see sk-abcdefghijklmnop and someone@example.com later"))
	if strings.Contains(s, "sk-") || strings.Contains(s, "someone@") {
		t.Fatal(s)
	}
}

func TestTypedWordsAreWhatSearchReads(t *testing.T) {
	p := preparePart(Part{Role: "user", Kind: "text", Text: "<user_info>OS</user_info>\n<user_query>plant beans</user_query>"}, "")
	if p.Raw != "plant beans" {
		t.Fatalf("raw %q", p.Raw)
	}
	if _, ok := hitIn(p, "OS"); ok {
		t.Fatal("the injected context was searched")
	}
	if _, ok := hitIn(p, "beans"); !ok {
		t.Fatal("the typed words were missed")
	}
}

func TestToolPathIsCitedInTheProject(t *testing.T) {
	p := preparePart(Part{Kind: "tool_use", Name: "Read", Text: `{"path":"/work/app/main.go","start_line":4,"end_line":9}`}, "/work/app")
	if p.FileRaw != "/work/app/main.go" || p.FileRel != "main.go" || p.FileStart != 4 || p.FileEnd != 9 || p.Block != "file" {
		t.Fatalf("%+v", p)
	}
	cmd := preparePart(Part{Kind: "tool_use", Name: "Bash", Text: `{"command":"go test"}`}, "")
	if cmd.Block != "command" {
		t.Fatalf("%+v", cmd)
	}
	patch := preparePart(Part{Kind: "tool_use", Name: "Edit", Text: `{"path":"a.go"}`}, "")
	if patch.Block != "patch" {
		t.Fatalf("%+v", patch)
	}
}

func TestSourceTruncationIsMarked(t *testing.T) {
	p := preparePart(Part{Kind: "tool_result", Text: "head", Extra: `{"truncated":true}`}, "")
	if p.SourceCut == 0 || p.CutBy != "source" {
		t.Fatalf("%+v", p)
	}
}

func TestImageKeepsItsType(t *testing.T) {
	p := noteImage([]byte(`{"type":"image","source":{"type":"base64","media_type":"image/png","data":"aGk="}}`), Part{Kind: "image", Text: "[image]"})
	if p.Mime != "image/png" || p.Hash == "" {
		t.Fatalf("%+v", p)
	}
}

func TestExportNamesTheAccount(t *testing.T) {
	ex := ExportHealth(Health{})
	if ex.Account.Origin != OriginNative {
		t.Fatal(ex.Account)
	}
}

func TestNativeIDsAreNamed(t *testing.T) {
	for _, a := range listedAgents(t) {
		if nativeIDFrom[a] == "" {
			t.Errorf("%s has no native id source", a)
		}
	}
}

func TestFixtureVersionsCoverListedAgents(t *testing.T) {
	for _, a := range listedAgents(t) {
		if fixtureVersion[a] == "" {
			t.Errorf("%s has no fixture version", a)
		}
	}
}

func TestScanPrefsRoundTrip(t *testing.T) {
	setup(t)
	on := false
	if err := SaveScanPrefs(ScanPrefs{Fidelity: LevelText, Privacy: true, Archive: &on}); err != nil {
		t.Fatal(err)
	}
	p := LoadScanPrefs()
	if p.Fidelity != LevelText || !p.Privacy || p.Archive == nil || *p.Archive {
		t.Fatalf("%+v", p)
	}
}

func TestSyncSameSkipsAFullCompare(t *testing.T) {
	a := Fingerprint{MessageCount: 2, LastUUID: "u2", ContentHash: "abc"}
	if !SyncSame(a, a) {
		t.Fatal("the same summary was not equal")
	}
	b := a
	b.MessageCount = 3
	if SyncSame(a, b) {
		t.Fatal("a longer conversation compared equal")
	}
	b = a
	b.LastSeq = 9
	if SyncSame(a, b) {
		t.Fatal("a different last seq compared equal")
	}
	b = a
	b.MetaVersion = 2
	if SyncSame(a, b) {
		t.Fatal("a different meta version compared equal")
	}
	empty := Fingerprint{}
	if SyncSame(empty, empty) {
		t.Fatal("an empty hash compared equal")
	}
}

func TestSyncFingerprintIsStable(t *testing.T) {
	var c Conversation
	if err := c.Append(Message{UUID: "a", Seq: 1, RawInput: "hi", Sent: "hi plus rules"}); err != nil {
		t.Fatal(err)
	}
	if SyncFingerprint(c) != SyncFingerprint(c) {
		t.Fatal("fingerprint moved")
	}
}

func TestScanPrefsStartPrivate(t *testing.T) {
	setup(t)
	p := LoadScanPrefs()
	if !p.Privacy || p.Fidelity != LevelFull {
		t.Fatalf("%+v", p)
	}
}

func TestFidelityHidesToolsWhenAsked(t *testing.T) {
	setup(t)
	if err := SaveScanPrefs(ScanPrefs{Fidelity: LevelText}); err != nil {
		t.Fatal(err)
	}
	tr := Transcript{Parts: []Part{{Kind: "text", Text: "hi"}, {Kind: "tool_use", Name: "bash", Text: "ls"}}}
	tr.finish()
	if len(tr.Parts) != 1 || tr.Parts[0].Kind != "text" || tr.Level != LevelText {
		t.Fatalf("%+v", tr.Parts)
	}
}

func TestMeasuredScanFeedsTheGate(t *testing.T) {
	setup(t)
	g := MeasureScan(map[string]string{
		"11111111-2222-3333-4444-555555555555": "/work/app",
		"01a0bdc9-b5fd-7e63-9658-68bc8dce5ecd": "/work/it's",
	}, map[string]string{
		"/work/app":  "app",
		"/work/it's": "it's",
	})
	if !g.AttributionKnown || !g.NamesKnown {
		t.Fatalf("attribution or names were not measured: %+v", g)
	}
	h := ScanHealth()
	denom := h.Parseable + h.Incomplete + h.Unrecognized
	if denom == 0 || h.Incomplete == 0 {
		t.Fatal("the fixture corpus no longer contains the empty session file")
	}
	if !g.CoverageKnown || g.Coverage >= 99 || g.Pass() {
		t.Fatalf("a low coverage passed: %+v health %+v", g, h)
	}
	want := 100 * float64(h.Parseable) / float64(denom)
	if g.Coverage != want {
		t.Fatalf("coverage %v, scan says %v", g.Coverage, want)
	}
	if PlatformKey() == "" || PlatformKey() != PlatformKey() {
		t.Fatal("platform key")
	}
}

func TestReleaseStopsOnAMissedFloor(t *testing.T) {
	if os.Getenv("AGENTFERRY_RELEASE_GATE") == "" {
		t.Skip("the release workflow sets AGENTFERRY_RELEASE_GATE")
	}
	setup(t)
	g := MeasureScan(map[string]string{
		"11111111-2222-3333-4444-555555555555": "/work/app",
		"01a0bdc9-b5fd-7e63-9658-68bc8dce5ecd": "/work/it's",
	}, map[string]string{
		"/work/app":  "app",
		"/work/it's": "it's",
	})
	if !g.Pass() {
		t.Fatalf("release refused: coverage %.1f (empty session files stay in the denominator): %+v", g.Coverage, g)
	}
}

func TestWritePlatformKey(t *testing.T) {
	out := os.Getenv("PLATFORM_KEY_OUT")
	if out == "" {
		return
	}
	if err := os.WriteFile(out, []byte(PlatformKey()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func measured(g Gate) Gate {
	g.AttributionKnown, g.NamesKnown, g.CoverageKnown = true, true, true
	return g
}

func TestReleaseMetrics(t *testing.T) {
	pass := measured(Gate{Attribution: 99.5, Names: 98, Coverage: 99, RerunDiff: 0, Platforms: true})
	if !pass.Pass() {
		t.Fatal("the documented floors were refused")
	}
	for _, g := range []Gate{
		measured(Gate{Attribution: 99.4, Names: 98, Coverage: 99, Platforms: true}),
		measured(Gate{Attribution: 99.5, Names: 97.9, Coverage: 99, Platforms: true}),
		measured(Gate{Attribution: 99.5, Names: 98, Coverage: 98.9, Platforms: true}),
		measured(Gate{Attribution: 99.5, Names: 98, Coverage: 99, RerunDiff: 1, Platforms: true}),
		measured(Gate{Attribution: 99.5, Names: 98, Coverage: 99, Platforms: false}),
		measured(Gate{Attribution: 99.5, Names: 98, Coverage: 99, Unrecognized: 1, Platforms: true}),
		{Attribution: 100, Names: 100, Coverage: 75, RerunDiff: 0, Platforms: true, AttributionKnown: true, NamesKnown: true},
	} {
		if g.Pass() {
			t.Fatalf("a miss was allowed: %+v", g)
		}
	}
}

func TestScanGate(t *testing.T) {
	win := CanonicalStorePath(`C:\Work\App`)
	slash := CanonicalStorePath(`C:/Work/App`)
	if win != slash {
		t.Fatalf("platforms %q %q", win, slash)
	}
	var c Conversation
	if err := c.Append(Message{UUID: "a", Seq: 1, RawInput: "hi"}); err != nil {
		t.Fatal(err)
	}
	rerun := 0
	if SyncFingerprint(c) != FingerprintOf(c) {
		rerun = 1
	}
	g := measured(Gate{Attribution: 100, Names: 100, Coverage: 100, RerunDiff: rerun, Platforms: true})
	if !g.Pass() {
		t.Fatalf("gate %+v", g)
	}
}

func TestGateBlocksAShortScan(t *testing.T) {
	ok := measured(Gate{Attribution: 100, Names: 100, Coverage: 100, RerunDiff: 0, Platforms: true})
	if !ok.Pass() {
		t.Fatal("a clean fixture was refused")
	}
	ok.Coverage = 90
	if ok.Pass() {
		t.Fatal("a short scan was allowed")
	}
	ok.Coverage = 100
	ok.Unrecognized = 2
	if ok.Pass() {
		t.Fatal("unrecognized files were allowed")
	}
}

func TestHostedSessionIsMarked(t *testing.T) {
	s := Session{Gateway: true}
	s.NoteOrigin()
	if s.Origin != OriginHosted {
		t.Fatal(s.Origin)
	}
	n := Session{}
	n.NoteOrigin()
	if n.Origin != OriginNative {
		t.Fatal(n.Origin)
	}
}

func TestGoldenShapesStayInTheirClass(t *testing.T) {
	dir := t.TempDir()
	known := map[string]bool{}
	write := func(name, body string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("empty.jsonl", "")
	write("broken.jsonl", "{")
	write("café.jsonl", "{\"ok\":true}\n")
	write("settings.json", "{}")
	known[filepath.Clean(filepath.Join(dir, "empty.jsonl"))] = true
	u, n := siblingsUnclaimed(dir, known, []string{"settings.json"})
	if u < 2 || n < 1 {
		t.Fatalf("unrecognized %d non-session %d", u, n)
	}
	link := filepath.Join(dir, "link.jsonl")
	if err := os.Symlink(filepath.Join(dir, "broken.jsonl"), link); err != nil {
		t.Fatal(err)
	}
	if !looksLikeSession("link.jsonl") {
		t.Fatal("a linked transcript is not a session name")
	}
}
