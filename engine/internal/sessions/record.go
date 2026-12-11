package sessions

// The scan record: a session is an append-only list of messages, the
// file it was read from stays untouched, and a second copy of those
// bytes can be kept by hash so a parser can be run again later.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/agentferry/agentferry/engine/internal/lazyre"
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
	Files        int               `json:"files"`
	Parseable    int               `json:"parseable"`
	Incomplete   int               `json:"incomplete"`
	Unrecognized int               `json:"unrecognized"`
	NonSession   int               `json:"non_session"`
	Agents       []ScanExportAgent `json:"agents"`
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
	Attribution float64 `json:"attribution"`
	Names       float64 `json:"names"`
	Coverage    float64 `json:"coverage"`
	RerunDiff   int     `json:"rerun_diff"`
	Platforms   bool    `json:"platforms"`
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
	return g.Attribution >= 99.5 && g.Names >= 98 && g.Coverage >= 99 && g.RerunDiff == 0 && g.Platforms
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

// ExportHealth is h without paths or session text.
func ExportHealth(h Health) ScanExport {
	out := ScanExport{
		ScannedAt: h.ScannedAt, Files: h.Files, Parseable: h.Parseable,
		Incomplete: h.Incomplete, Unrecognized: h.Unrecognized, NonSession: h.NonSession,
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
	if data == "" {
		if _, ok := m["source"]; ok {
			p.Placeholder = true
		}
		return p
	}
	p.Hash = hashBytes([]byte(data))
	return p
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
func CanonicalStorePath(p string) string {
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
