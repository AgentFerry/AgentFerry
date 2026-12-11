package sessions

// The scan record: a session is an append-only list of messages, the
// file it was read from stays untouched, and a second copy of those
// bytes can be kept by hash so a parser can be run again later.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/agentferry/agentferry/engine/internal/lazyre"
	"github.com/agentferry/agentferry/engine/internal/settings"
	"golang.org/x/text/unicode/norm"
)

const (
	OriginNative = "native"
	OriginHosted = "hosted"

	LevelText    = 0 // words only
	LevelSummary = 1 // words and a tool's name
	LevelFull    = 2 // events and attachments, the default
	LevelSnap    = 3 // LevelFull plus a small file snapshot

	probeTTL = 24 * time.Hour
	snapMax  = 32 << 10
)

// Message is one turn. Seq only grows. UUID is the agent's own id when
// it has one.
type Message struct {
	UUID     string `json:"uuid"`
	Seq      int    `json:"seq"`
	ParentID string `json:"parent_id,omitempty"`
	Role     string `json:"role"`
	RawInput string `json:"raw_input,omitempty"`
	Sent     string `json:"sent,omitempty"`
	Parts    []Part `json:"parts,omitempty"`
}

// Conversation is one session as that stream.
type Conversation struct {
	ID         string    `json:"id"`
	Agent      string    `json:"agent"`
	Origin     string    `json:"origin"`
	ProjectKey string    `json:"project_key,omitempty"`
	Level      int       `json:"level"`
	RawHash    string    `json:"raw_hash,omitempty"`
	Messages   []Message `json:"messages"`
}

// Fingerprint is enough to tell two copies of a conversation apart
// without reading every byte again.
type Fingerprint struct {
	MessageCount int    `json:"message_count"`
	LastSeq      int    `json:"last_seq"`
	LastUUID     string `json:"last_uuid"`
	ContentHash  string `json:"content_hash"`
	MetaVersion  int    `json:"meta_version"`
}

// FileCite is a path a message named, both as the file wrote it and
// relative to the project, plus whether it was there when it was read.
type FileCite struct {
	Raw      string `json:"raw"`
	Rel      string `json:"rel,omitempty"`
	Start    int    `json:"start,omitempty"`
	End      int    `json:"end,omitempty"`
	Existed  bool   `json:"existed"`
	Snapshot string `json:"snapshot,omitempty"`
}

// SessionReport counts what one conversation kept.
type SessionReport struct {
	Messages   int `json:"messages"`
	Events     int `json:"events"`
	Images     int `json:"images"`
	FileRefs   int `json:"file_refs"`
	ToolCalls  int `json:"tool_calls"`
	SourceCuts int `json:"source_cuts"`
	Unknown    int `json:"unknown"`
	Failed     int `json:"failed"`
}

// ScanExport is a scan report with no session text and no raw path.
type ScanExport struct {
	ScannedAt    time.Time         `json:"scanned_at"`
	Platform     string            `json:"platform"`
	Device       string            `json:"device,omitempty"`
	Files        int               `json:"files"`
	Parseable    int               `json:"parseable"`
	Incomplete   int               `json:"incomplete"`
	Unrecognized int               `json:"unrecognized"`
	NonSession   int               `json:"non_session"`
	Sync         SyncCursor        `json:"sync"`
	Agents       []ScanExportAgent `json:"agents"`
	// Account is this computer's scan identity. It is not a login.
	Account Account `json:"account"`
}

// Account is the machine a scan was made on. Origin is native when the
// files were read here.
type Account struct {
	ID     string `json:"id"`
	Origin string `json:"origin"`
}

// Resource is an attachment kept by hash. The message cites Hash; the
// bytes live in the archive.
type Resource struct {
	Hash  string `json:"hash"`
	Mime  string `json:"mime,omitempty"`
	Bytes int    `json:"bytes,omitempty"`
}

// SyncCursor is the fingerprint a later sync (the sync batch) compares.
// This scan fills it from the report it just made.
type SyncCursor struct {
	MetaVersion int    `json:"meta_version"`
	ContentHash string `json:"content_hash"`
}

// ScanExportAgent is one agent's counts. Roots are hashes.
type ScanExportAgent struct {
	Agent        string   `json:"agent"`
	RootHashes   []string `json:"root_hashes,omitempty"`
	Files        int      `json:"files"`
	Parseable    int      `json:"parseable"`
	Incomplete   int      `json:"incomplete"`
	Unrecognized int      `json:"unrecognized"`
	NonSession   int      `json:"non_session"`
	Failed       int      `json:"failed"`
	Skip         string   `json:"skip,omitempty"`
}

// Gate is the five numbers a fixture run has to clear before a release.
type Gate struct {
	Attribution      float64 `json:"attribution"`
	Names            float64 `json:"names"`
	Coverage         float64 `json:"coverage"`
	RerunDiff        int     `json:"rerun_diff"`
	Unrecognized     int     `json:"unrecognized"`
	Platforms        bool    `json:"platforms"`
	AttributionKnown bool    `json:"attribution_known"`
	NamesKnown       bool    `json:"names_known"`
	CoverageKnown    bool    `json:"coverage_known"`
}

// BodyRev is a fingerprint of the conversation body. The title is not
// part of it, so a rename does not look like a new conversation.
func BodyRev(s Session) string {
	if !s.Transcript || s.Path == "" {
		return ""
	}
	tr, err := TranscriptOf(s)
	if err != nil {
		return ""
	}
	h := sha256.New()
	n := 0
	for _, p := range tr.Parts {
		if p.Kind == "thinking" {
			continue
		}
		if strings.TrimSpace(p.Text) == "" && p.Kind != "tool_use" {
			continue
		}
		h.Write([]byte(p.Role))
		h.Write([]byte{'\t'})
		h.Write([]byte(p.Kind))
		h.Write([]byte{'\t'})
		h.Write([]byte(p.Text))
		h.Write([]byte{'\n'})
		n++
	}
	if n == 0 {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (s *Session) NoteOrigin() {
	if s.Origin != "" {
		return
	}
	if s.Gateway {
		s.Origin = OriginHosted
		return
	}
	s.Origin = OriginNative
}

func (t *Transcript) finish() {
	level := scanFidelity()
	if n, ok := ProjectFidelity(t.project); ok {
		level = n
	}
	var cites []FileCite
	for _, p := range t.Parts {
		if p.FileRaw == "" {
			continue
		}
		c := FileCite{Raw: p.FileRaw, Rel: p.FileRel}
		if st, err := os.Stat(p.FileRaw); err == nil && !st.IsDir() {
			c.Existed = true
		}
		cites = append(cites, c)
	}
	t.Parts, cites = ApplyLevel(t.Parts, cites, level)
	if level != LevelFull {
		t.Level = level
	}
	conv := Conversation{Origin: OriginNative, Level: level}
	for i, p := range t.Parts {
		conv.Messages = append(conv.Messages, Message{
			UUID: strconv.Itoa(i + 1), Seq: i + 1, ParentID: p.Parent,
			RawInput: searchText(p), Sent: p.Text, Parts: []Part{p},
		})
	}
	t.Report = Report(conv, cites)
	t.Fingerprint = FingerprintOf(conv)
}

func preparePart(p Part, project string) Part {
	if p.Raw == "" && strings.Contains(p.Text, "<user_query>") {
		if m := cursorQuery.FindStringSubmatch(p.Text); len(m) == 2 {
			p.Raw = strings.TrimSpace(m[1])
		}
	}
	if p.Kind == "tool_use" {
		if p.Block == "" {
			p.Block = blockKind(p.Name)
		}
		if p.FileRaw == "" {
			body := p.Args
			if body == "" {
				body = p.Text
			}
			path := toolPath(body)
			if path != "" {
				start, end := toolSpan(body)
				c := Cite(project, path, start, end, false)
				p.FileRaw, p.FileRel = c.Raw, c.Rel
				p.FileStart, p.FileEnd = c.Start, c.End
				if c.Rel != "" && scanFidelity() >= LevelSnap {
					full := filepath.Join(project, filepath.FromSlash(c.Rel))
					if b, err := os.ReadFile(full); err == nil && len(b) > 0 && len(b) <= snapMax {
						p.FileSnap = hashBytes(b)
					}
				}
			}
		}
	}
	if p.SourceCut == 0 && sourceCut(p.Extra) {
		p.SourceCut = 1
		if p.CutBy == "" {
			p.CutBy = "source"
		}
	}
	return p
}

func blockKind(name string) string {
	n := strings.ToLower(name)
	switch {
	case strings.Contains(n, "bash") || strings.Contains(n, "shell") || n == "exec" || strings.Contains(n, "command"):
		return "command"
	case strings.Contains(n, "edit") || strings.Contains(n, "patch") || strings.Contains(n, "write") || strings.Contains(n, "apply"):
		return "patch"
	case strings.Contains(n, "read") || strings.Contains(n, "file") || strings.Contains(n, "grep") || strings.Contains(n, "glob"):
		return "file"
	}
	return ""
}

func sourceCut(extra string) bool {
	return strings.Contains(extra, `"truncated":true`) || strings.Contains(extra, `"isTruncated":true`)
}

var toolPathRE = lazyre.New(`"(?:path|file_path|filePath)"\s*:\s*"([^"]+)"`)
var toolStartRE = lazyre.New(`"(?:start_line|startLine|offset)"\s*:\s*(\d+)`)
var toolEndRE = lazyre.New(`"(?:end_line|endLine|limit)"\s*:\s*(\d+)`)

func toolSpan(s string) (start, end int) {
	if m := toolStartRE.FindStringSubmatch(s); len(m) == 2 {
		start, _ = strconv.Atoi(m[1])
	}
	if m := toolEndRE.FindStringSubmatch(s); len(m) == 2 {
		end, _ = strconv.Atoi(m[1])
	}
	return start, end
}

func toolPath(s string) string {
	m := toolPathRE.FindStringSubmatch(s)
	if len(m) != 2 {
		return ""
	}
	return m[1]
}

func searchText(p Part) string {
	if s := strings.TrimSpace(p.Raw); s != "" {
		return s
	}
	return p.Text
}

// Append adds m. Seq must be greater than the last message's, and UUID
// must be new. The slice is not rewritten in place of an older message.
func (c *Conversation) Append(m Message) error {
	if c.Origin == "" {
		c.Origin = OriginNative
	}
	if c.Level == 0 && len(c.Messages) == 0 {
		c.Level = LevelFull
	}
	if m.UUID == "" {
		return errNoPlace
	}
	for _, o := range c.Messages {
		if o.UUID == m.UUID {
			return errNoPlace
		}
	}
	if n := len(c.Messages); n > 0 && m.Seq <= c.Messages[n-1].Seq {
		return errNoPlace
	}
	c.Messages = append(c.Messages, m)
	return nil
}

// FingerprintOf hashes the messages currently kept.
func FingerprintOf(c Conversation) Fingerprint {
	f := Fingerprint{MessageCount: len(c.Messages), MetaVersion: 1}
	if len(c.Messages) == 0 {
		f.ContentHash = hashBytes(nil)
		return f
	}
	last := c.Messages[len(c.Messages)-1]
	f.LastSeq, f.LastUUID = last.Seq, last.UUID
	var b strings.Builder
	for _, m := range c.Messages {
		b.WriteString(m.UUID)
		b.WriteByte('\n')
		b.WriteString(m.RawInput)
		b.WriteByte('\n')
		b.WriteString(m.Sent)
		b.WriteByte('\n')
		for _, p := range m.Parts {
			b.WriteString(p.Kind)
			b.WriteByte('\t')
			b.WriteString(searchText(p))
			b.WriteByte('\n')
		}
	}
	f.ContentHash = hashBytes([]byte(b.String()))
	return f
}

// MainBranch is the messages that are not a side of another message.
// A message whose parent is in the conversation and is not the previous
// seq is a branch; the rest is the line the page shows first.
func MainBranch(ms []Message) []Message {
	ids := map[string]Message{}
	for _, m := range ms {
		ids[m.UUID] = m
	}
	var out []Message
	for _, m := range ms {
		if m.ParentID == "" {
			out = append(out, m)
			continue
		}
		parent, ok := ids[m.ParentID]
		if !ok || parent.Seq+1 == m.Seq {
			out = append(out, m)
			continue
		}
	}
	return out
}

// Cite names raw inside projectRoot. A path outside the root keeps Raw
// and leaves Rel empty. existed is what the caller saw on disk.
func Cite(projectRoot, raw string, start, end int, existed bool) FileCite {
	c := FileCite{Raw: raw, Start: start, End: end, Existed: existed}
	if projectRoot == "" || raw == "" {
		return c
	}
	rel, err := filepath.Rel(projectRoot, raw)
	if err != nil || strings.HasPrefix(rel, "..") {
		return c
	}
	c.Rel = filepath.ToSlash(rel)
	return c
}

// ApplyLevel drops what the chosen fidelity does not keep. L2 is the
// default and keeps every part. L3 also asks for a snapshot of a small
// file that existed; the hash is Cite.Snapshot when archive kept it.
func ApplyLevel(parts []Part, cites []FileCite, level int) ([]Part, []FileCite) {
	if level >= LevelFull {
		return parts, cites
	}
	var out []Part
	for _, p := range parts {
		switch level {
		case LevelText:
			if p.Kind == "text" || p.Kind == "thinking" {
				out = append(out, p)
			}
		case LevelSummary:
			if p.Kind == "tool_use" || p.Kind == "tool_result" {
				out = append(out, Part{Role: p.Role, Kind: p.Kind, Name: p.Name, Text: p.Name})
				continue
			}
			if p.Kind == "text" || p.Kind == "thinking" || p.Kind == "image" {
				out = append(out, p)
			}
		default:
			out = append(out, p)
		}
	}
	if level < LevelSnap {
		for i := range cites {
			cites[i].Snapshot = ""
		}
	}
	return out, cites
}

// Report counts the conversation.
func Report(c Conversation, cites []FileCite) SessionReport {
	r := SessionReport{Messages: len(c.Messages), FileRefs: len(cites)}
	for _, m := range c.Messages {
		r.Events += len(m.Parts)
		for _, p := range m.Parts {
			switch p.Kind {
			case "image":
				r.Images++
			case "tool_use":
				r.ToolCalls++
			case "unknown":
				r.Unknown++
			}
			if p.SourceCut > 0 || p.CutBy == "source" {
				r.SourceCuts++
			}
		}
	}
	return r
}

// Pass is the release bar on a fixture run: attribution, names and
// coverage at the documented floors, a second run that matches, and the
// same path key on each platform the pure normalizer can see.
func (g Gate) Pass() bool {
	return g.AttributionKnown && g.Attribution >= 99.5 && g.NamesKnown && g.Names >= 98 && g.CoverageKnown && g.Coverage >= 99 && g.RerunDiff == 0 && g.Unrecognized == 0 && g.Platforms
}

// FolderProjectName is the name a project row shows: the name an agent
// recorded, or the folder's own name when it recorded none.
func FolderProjectName(cwd, agentName string) string {
	if strings.TrimSpace(agentName) != "" {
		return strings.TrimSpace(agentName)
	}
	cwd = strings.TrimRight(cwd, `/\`)
	if cwd == "" {
		return ""
	}
	i := strings.LastIndexAny(cwd, `/\`)
	if i < 0 || i == len(cwd)-1 {
		return cwd
	}
	return cwd[i+1:]
}

// MeasureScan fills the gate from a scan of the stores this process can
// read. cwdOf is the golden folder of each session id. nameOf is the
// golden display name of each folder. An empty map means that metric is
// not claimed. Platforms is the local path-key check; the release
// workflow compares that key on Windows, macOS, and Linux.
// Coverage is 可解析会话 / 原生存储中的会话文件 (§14.5). An empty session
// file is 可识别但内容不完整 (§14.4): the parser opened it and found no
// title, folder, or tokens. §14.6 puts 空会话 in the corpus, and it is
// not 明确不是会话 (indexes, locks, temp files). It stays in the
// denominator and out of the numerator. 格式未识别 is also out of the
// numerator. A ratio that was not measured, or that is under 99, fails
// the gate. The fixture file is left as it is.
func MeasureScan(cwdOf, nameOf map[string]string) Gate {
	first := ScanHealth()
	second := ScanHealth()
	g := Gate{Platforms: localPlatformKeysMatch()}
	var placed, named, n, nn int
	seen := map[string]bool{}
	for _, s := range List(0) {
		n++
		if cwdOf[s.ID] != "" && s.Cwd == cwdOf[s.ID] {
			placed++
		}
		if seen[s.Cwd] || s.Cwd == "" {
			continue
		}
		seen[s.Cwd] = true
		if nameOf == nil {
			continue
		}
		nn++
		if FolderProjectName(s.Cwd, s.ProjectName) == nameOf[s.Cwd] && nameOf[s.Cwd] != "" {
			named++
		}
	}
	if len(cwdOf) > 0 && n > 0 {
		g.Attribution = 100 * float64(placed) / float64(n)
		g.AttributionKnown = true
	}
	if nameOf != nil && nn > 0 {
		g.Names = 100 * float64(named) / float64(nn)
		g.NamesKnown = true
	}
	denom := first.Parseable + first.Incomplete + first.Unrecognized
	if denom > 0 {
		g.Coverage = 100 * float64(first.Parseable) / float64(denom)
	}
	g.CoverageKnown = denom > 0
	if first.Files != second.Files || first.Parseable != second.Parseable || first.Unrecognized != second.Unrecognized || first.Incomplete != second.Incomplete {
		g.RerunDiff = 1
	}
	g.Unrecognized = first.Unrecognized
	return g
}

func localPlatformKeysMatch() bool {
	return CanonicalStorePath(`C:\Work\App`) == CanonicalStorePath(`C:/Work/App`) &&
		CanonicalStorePath(`\\wsl$\Ubuntu\home\me\.claude`) == CanonicalStorePath(`\\wsl.localhost\Ubuntu\home\me\.claude`)
}

// PlatformKey is the path-key string each operating system must produce
// the same, so a release can compare Windows, macOS, and Linux.
func PlatformKey() string {
	var b strings.Builder
	for _, s := range []string{
		`C:\Work\App`,
		`C:/Work/App`,
		`\\?\C:\Work\App`,
		`\\wsl$\Ubuntu\home\me\.claude`,
		`\\wsl.localhost\Ubuntu\home\me\.claude`,
		`\\?\UNC\server\share\OneDrive - Contoso\a`,
	} {
		b.WriteString(CanonicalStorePath(s))
		b.WriteByte('\n')
	}
	b.WriteString(foldKey(string([]rune{'c', 'a', 'f', 'e', '\u0301'})))
	b.WriteByte('\n')
	return b.String()
}

// Archive stores bytes by their hash and does not write the path they
// were read from.
type Archive struct{ Dir string }

func (a Archive) Put(b []byte) (string, error) {
	sum := hashBytes(b)
	if err := os.MkdirAll(a.Dir, 0o700); err != nil {
		return "", err
	}
	p := filepath.Join(a.Dir, sum)
	if _, err := os.Stat(p); err == nil {
		return sum, nil
	}
	return sum, os.WriteFile(p, b, 0o600)
}

func (a Archive) Get(sum string) ([]byte, error) {
	return os.ReadFile(filepath.Join(a.Dir, sum))
}

// SensitivePath is a file a snapshot must not keep: secrets live in it.
func SensitivePath(p string) bool {
	base := strings.ToLower(filepath.Base(p))
	switch base {
	case ".env", "id_rsa", "id_dsa", "credentials", "credentials.json":
		return true
	}
	ext := strings.ToLower(filepath.Ext(base))
	return ext == ".pem" || ext == ".key" || strings.HasPrefix(base, ".env.")
}

// PutFile snapshots p when level is L3, the file is small, and it is
// not a sensitive path. privacy keeps the hash and drops the bytes.
func (a Archive) PutFile(p string, level int, privacy bool) (string, error) {
	if level < LevelSnap || SensitivePath(p) {
		return "", nil
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	if len(b) > snapMax {
		return "", nil
	}
	sum := hashBytes(b)
	if privacy {
		return sum, nil
	}
	_, err = a.Put(b)
	return sum, err
}

func (s StoreSource) Fresh(now time.Time) bool {
	return !s.ExpiresAt.IsZero() && now.Before(s.ExpiresAt)
}

func stampProbe(s StoreSource, now time.Time) StoreSource {
	s.VerifiedAt = now
	s.ExpiresAt = now.Add(probeTTL)
	return s
}

// ScanPrefs is how a scan is shown and what it keeps. Fidelity is L0–L3.
// Privacy keeps a hash of an attachment instead of its bytes. Archive
// copies each scanned file by hash; a missing file means archive on.
type ScanPrefs struct {
	Fidelity int   `json:"fidelity"`
	Privacy  bool  `json:"privacy"`
	Archive  *bool `json:"archive,omitempty"`
}

func scanPrefsPath() string { return filepath.Join(settings.Dir(), "scan.json") }

func LoadScanPrefs() ScanPrefs {
	// Privacy starts on: an attachment is addressed by hash until this
	// computer turns that off. A saved file can turn it off.
	p := ScanPrefs{Fidelity: LevelFull, Privacy: true}
	b, err := os.ReadFile(scanPrefsPath())
	if err != nil {
		return p
	}
	_ = json.Unmarshal(b, &p)
	if p.Fidelity < LevelText || p.Fidelity > LevelSnap {
		p.Fidelity = LevelFull
	}
	return p
}

func SaveScanPrefs(p ScanPrefs) error {
	if p.Fidelity < LevelText || p.Fidelity > LevelSnap {
		p.Fidelity = LevelFull
	}
	if err := os.MkdirAll(settings.Dir(), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(scanPrefsPath(), b, 0o600)
}

func scanFidelity() int { return LoadScanPrefs().Fidelity }

func fidelityPath() string { return filepath.Join(settings.Dir(), "project-fidelity.json") }

var fidelityMu sync.Mutex

func loadFidelity() map[string]int {
	m := map[string]int{}
	b, err := os.ReadFile(fidelityPath())
	if err != nil {
		return m
	}
	_ = json.Unmarshal(b, &m)
	return m
}

// ProjectFidelity is the L0–L3 this folder asked for, stored in
// AgentFerry's own settings and keyed by the canonical path. The second
// result is false when the folder has no choice of its own. Nothing is
// written into the project.
func ProjectFidelity(dir string) (int, bool) {
	key := CanonicalStorePath(dir)
	if key == "" {
		return 0, false
	}
	fidelityMu.Lock()
	defer fidelityMu.Unlock()
	n, ok := loadFidelity()[key]
	if !ok || n < LevelText || n > LevelSnap {
		return 0, false
	}
	return n, true
}

// SetProjectFidelity records the level for one folder in AgentFerry's
// settings. It does not change the level used everywhere else, and it
// does not create a file in the project.
func SetProjectFidelity(dir string, level int) error {
	key := CanonicalStorePath(dir)
	if key == "" || level < LevelText || level > LevelSnap {
		return errors.New("fidelity is 0 to 3")
	}
	fidelityMu.Lock()
	defer fidelityMu.Unlock()
	m := loadFidelity()
	m[key] = level
	if err := os.MkdirAll(settings.Dir(), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(fidelityPath(), append(b, '\n'), 0o600)
}

// EstimateBytes is the space a folder's session files would take at level.
// L2 is the files themselves. L0 and L1 keep less. L3 adds a small snapshot.
func EstimateBytes(fileBytes int64, level int) int64 {
	if fileBytes < 0 {
		fileBytes = 0
	}
	switch level {
	case LevelText:
		return fileBytes / 10
	case LevelSummary:
		return fileBytes / 4
	case LevelSnap:
		return fileBytes + fileBytes/10
	default:
		return fileBytes
	}
}

func privacyOn() bool { return LoadScanPrefs().Privacy }

func archiveOn() bool {
	p := LoadScanPrefs()
	if p.Archive == nil {
		return true
	}
	return *p.Archive
}

func scanArchive() Archive { return Archive{Dir: filepath.Join(settings.Dir(), "scan-archive")} }

// rememberProbes is the store list from the last day, or a fresh one
// when that list is missing or older than the probe lifetime.
// ForgetProbes drops the cached store list so the next scan reads the
// folders again. It does not watch the filesystem.
func ForgetProbes() {
	_ = os.Remove(filepath.Join(settings.Dir(), "scan-probes.json"))
}

func rememberProbes() []StoreLocation {
	path := filepath.Join(settings.Dir(), "scan-probes.json")
	var saved struct {
		At   time.Time       `json:"at"`
		Locs []StoreLocation `json:"locs"`
	}
	if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &saved) == nil && time.Since(saved.At) < probeTTL && len(saved.Locs) > 0 {
		return saved.Locs
	}
	locs := StoreLocations()
	saved.At, saved.Locs = time.Now(), locs
	if b, err := json.Marshal(saved); err == nil {
		_ = os.MkdirAll(settings.Dir(), 0o700)
		_ = os.WriteFile(path, b, 0o600)
	}
	return locs
}

// dedupeRoots drops a later root that is the same file as one already
// kept. The match is this machine's file identity. A project is keyed by
// its git remote (memory.RemoteKey), which another machine can share; an
// inode cannot, so the inode never becomes the project key.
func dedupeRoots(roots []string) []string {
	var out []string
	for _, r := range roots {
		dup := false
		for _, o := range out {
			if r == o || SameStorageRoot(r, o, "") || SameFile(r, o) {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, r)
		}
	}
	return out
}

// archiveFile copies path into the scan archive when archiving is on.
// The source file is only read.
func archiveFile(path string) {
	if !archiveOn() || path == "" {
		return
	}
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return
	}
	_, _ = scanArchive().Put(b)
}

// SyncFingerprint is the tuple a later sync compares before it sends a
// session. The transport itself is the sync batch, not this scan.
func SyncFingerprint(c Conversation) Fingerprint { return FingerprintOf(c) }

// SyncSame says two sync summaries are the same conversation: the message
// count, the last part's identity and the content hash all match. A full
// compare is only needed when this is false.
func SyncSame(a, b Fingerprint) bool {
	return a.ContentHash != "" && a.MessageCount == b.MessageCount && a.LastSeq == b.LastSeq && a.LastUUID == b.LastUUID && a.ContentHash == b.ContentHash && a.MetaVersion == b.MetaVersion
}

// ExportHealth is h without paths or session text.
func ExportHealth(h Health) ScanExport {
	host, _ := os.Hostname()
	out := ScanExport{
		ScannedAt: h.ScannedAt, Platform: runtime.GOOS, Device: host,
		Files: h.Files, Parseable: h.Parseable,
		Incomplete: h.Incomplete, Unrecognized: h.Unrecognized, NonSession: h.NonSession,
		Sync:    SyncCursor{MetaVersion: 1, ContentHash: hashBytes([]byte(strconv.Itoa(h.Files) + ":" + strconv.Itoa(h.Parseable) + ":" + strconv.Itoa(h.Unrecognized)))},
		Account: Account{ID: host, Origin: OriginNative},
	}
	for _, a := range h.Agents {
		row := ScanExportAgent{
			Agent: a.Agent, Files: a.Files, Parseable: a.Parseable, Incomplete: a.Incomplete,
			Unrecognized: a.Unrecognized, NonSession: a.NonSession, Failed: a.Failed,
		}
		if a.Failed > 0 || a.Unrecognized > 0 {
			row.Skip = "unreadable"
		}
		for _, root := range a.Roots {
			row.RootHashes = append(row.RootHashes, hashBytes([]byte(root)))
		}
		out.Agents = append(out.Agents, row)
	}
	return out
}

var secretLike = lazyre.New(`(?i)(sk-[a-z0-9]{8,}|ghp_[a-z0-9]{8,}|[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,})`)

// RedactSnippet keeps a short prefix of a file that did not parse, with
// tokens and addresses removed.
func RedactSnippet(b []byte) string {
	s := string(b)
	if len(s) > 80 {
		s = s[:80]
	}
	s = secretLike.ReplaceAllString(s, "[redacted]")
	s = strings.Map(func(r rune) rune {
		if r < ' ' && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
	return s
}

func hashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func unknownKeys(raw []byte, known ...string) string {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil || len(m) == 0 {
		return ""
	}
	skip := map[string]bool{}
	for _, k := range known {
		skip[k] = true
	}
	extra := map[string]json.RawMessage{}
	for k, v := range m {
		if !skip[k] {
			extra[k] = v
		}
	}
	if len(extra) == 0 {
		return ""
	}
	b, err := json.Marshal(extra)
	if err != nil {
		return ""
	}
	return string(b)
}

func noteImage(raw []byte, p Part) Part {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return p
	}
	data := imageData(m["source"])
	if data == "" {
		data = imageData(m["data"])
	}
	if p.Mime == "" {
		p.Mime = mediaType(m)
	}
	if data == "" {
		if _, ok := m["source"]; ok || p.Mime != "" {
			p.Placeholder = true
		}
		return p
	}
	p.Hash = hashBytes([]byte(data))
	if archiveOn() && !privacyOn() {
		_, _ = scanArchive().Put([]byte(data))
	}
	return p
}

func mediaType(m map[string]json.RawMessage) string {
	for _, k := range []string{"media_type", "mediaType", "mime"} {
		raw, ok := m[k]
		if !ok {
			continue
		}
		var s string
		if json.Unmarshal(raw, &s) == nil && s != "" {
			return s
		}
	}
	if src, ok := m["source"]; ok {
		var o map[string]json.RawMessage
		if json.Unmarshal(src, &o) == nil {
			return mediaType(o)
		}
	}
	return ""
}

func imageData(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var o struct {
		Data string `json:"data"`
	}
	if json.Unmarshal(raw, &o) == nil {
		return o.Data
	}
	return ""
}

// CanonicalStorePath is a path compared across machines: slashes one
// way, a drive letter in one case, a \\?\ prefix removed, Unicode
// composed, and a WSL share written as wsl://distro/....
// expandShort is replaced on Windows with the long path of an 8.3 name.
var expandShort = func(p string) string { return p }

func CanonicalStorePath(p string) string {
	p = expandShort(strings.TrimSpace(p))
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	p = norm.NFC.String(p)
	p = strings.ReplaceAll(p, "/", `\`)
	lower := strings.ToLower(p)
	switch {
	case strings.HasPrefix(lower, `\\?\unc\`):
		p = `\\` + p[len(`\\?\unc\`):]
	case strings.HasPrefix(lower, `\\?\`):
		p = p[len(`\\?\`):]
	}
	p = strings.TrimRight(p, `\`)
	if distro, rest, ok := wslShare(p); ok {
		rest = strings.ReplaceAll(rest, `\`, "/")
		return "wsl://" + distro + rest
	}
	if len(p) >= 2 && p[1] == ':' {
		p = strings.ToUpper(p[:1]) + p[1:]
	}
	p = strings.ReplaceAll(p, `\`, "/")
	return collapseOneDrive(p)
}

func wslShare(p string) (distro, rest string, ok bool) {
	lower := strings.ToLower(p)
	for _, prefix := range []string{`\\wsl$\`, `\\wsl.localhost\`} {
		if strings.HasPrefix(lower, prefix) {
			body := p[len(prefix):]
			distro, rest, ok = strings.Cut(body, `\`)
			if !ok {
				return strings.ToLower(body), "", true
			}
			return strings.ToLower(distro), `\` + rest, true
		}
	}
	return "", "", false
}

func collapseOneDrive(p string) string {
	parts := strings.Split(p, "/")
	for i, part := range parts {
		l := strings.ToLower(part)
		if l == "onedrive" || strings.HasPrefix(l, "onedrive - ") || strings.HasPrefix(l, "onedrive-") {
			parts[i] = "onedrive"
		}
	}
	return strings.Join(parts, "/")
}

// SameStorageRoot says a and b name one store. A Linux path and a WSL
// share match when distro is the share's distro.
func SameStorageRoot(a, b, distro string) bool {
	ca, cb := CanonicalStorePath(a), CanonicalStorePath(b)
	if ca == cb {
		return true
	}
	da, db := linuxAsWSL(ca, distro), linuxAsWSL(cb, distro)
	return da != "" && da == db || da != "" && da == cb || db != "" && db == ca
}

func linuxAsWSL(p, distro string) string {
	if distro == "" || !strings.HasPrefix(p, "/") {
		return ""
	}
	return "wsl://" + strings.ToLower(distro) + p
}

// foldKey is a path key that ignores case, for a volume that does.
func foldKey(p string) string {
	return strings.Map(func(r rune) rune { return unicode.ToLower(r) }, CanonicalStorePath(p))
}

// ProjectPathKey is the key two folders share when they are one project
// path. Windows and macOS compare it without case. A Linux path keeps its
// case. The row still shows CanonicalStorePath.
func ProjectPathKey(p string) string {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return foldKey(p)
	}
	return CanonicalStorePath(p)
}

// nativeIDFrom is where each listed agent's session id is read. It is the
// id in the agent's own file, not a hash of the path.
var nativeIDFrom = map[string]string{
	"claude": "sessionId", "codex": "payload.id", "opencode": "session id column",
	"pi": "session header id", "omp": "session header id", "zcode": "session id column",
	"dsh": "header id", "cline": "manifest session_id", "qoder": "sessionId",
	"qoder-cn": "sessionId", "grok": "session id", "workbuddy": "sessionId",
	"workbuddy-ai": "sessionId", "codebuddy": "sessionId", "droid": "session_start id",
	"cursor": "composer or agent id", "hermes": "session row id", "alma": "thread id",
	"openmausbot": "thread id", "catpaw": "conversation id", "liveagent": "session id",
	"kimi": "session id", "agy": "conversation id", "dim": "session_id", "devin": "session id",
}

// fixtureVersion is the synthetic fixture generation beside each agent's
// empty and broken session files. These are not copies of anyone's real chats.
var fixtureVersion = map[string]string{
	"claude": "shape-1", "codex": "shape-1", "opencode": "shape-1", "pi": "shape-1",
	"omp": "shape-1", "zcode": "shape-1", "dsh": "shape-1", "cline": "shape-1",
	"qoder": "shape-1", "qoder-cn": "shape-1", "grok": "shape-1", "workbuddy": "shape-1",
	"workbuddy-ai": "shape-1", "codebuddy": "shape-1", "droid": "shape-1", "cursor": "shape-1",
	"hermes": "shape-1", "alma": "shape-1", "openmausbot": "shape-1", "catpaw": "shape-1",
	"liveagent": "shape-1", "kimi": "shape-1", "agy": "shape-1", "dim": "shape-1", "devin": "shape-1",
}
