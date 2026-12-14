// Package proto is the wire between an agentferry client and its server: the
// account and device it signs in with, the projects and sessions it pushes,
// what the user shares to another device, and the library items the server
// keeps. The server stores what a client sends as it sent it; the fields here
// are the ones it lists, filters and shares by.
package proto

import (
	"encoding/json"
	"strings"
	"time"
)

// Account is one server account: not an agent's sign-in, but the account
// this server was given, which several computers' clients use together.
type Account struct {
	ID          string    `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	// Admin says this account may read and manage every account's data on the
	// server; it is the only role there is.
	Admin bool `json:"admin,omitempty"`
	// Disabled accounts keep their rows but cannot sign in.
	Disabled bool      `json:"disabled,omitempty"`
	Updated  time.Time `json:"updated,omitempty"`
}

// ServerInfo is what a server says about itself before a client commits to
// it: its version, the protocol it speaks, and the features a client may use.
// A client works by the intersection of Features and its own, so a newer
// server and an older client keep working together.
type ServerInfo struct {
	Service      string   `json:"service"`
	Version      string   `json:"version"`
	Protocol     int      `json:"protocol"`
	Features     []string `json:"features"`
	MinClient    string   `json:"min_client_version,omitempty"`
	Registration bool     `json:"registration"` // whether a client may make the first account
	// Negotiated is what the asking client and this server settled on: the
	// lower protocol both speak and the features both know. It is absent
	// when the client named neither.
	Negotiated *Negotiation `json:"negotiated,omitempty"`
}

// Negotiation is a client's and a server's common ground: the protocol and
// the features both of them have. Each side goes on with this, so a newer
// server and an older client (or the other way round) never use a call or a
// field the other does not have.
type Negotiation struct {
	Protocol int      `json:"protocol"`
	Features []string `json:"features"`
}

// Protocol is the API's version: a call or a field added to it means the
// next one, so /v2/info alone still tells a very old client what it faces.
const Protocol = 2

// Features is everything this server's protocol offers.
var Features = []string{"accounts", "devices", "sync", "share", "inbox", "library", "knowledge", "extract", "tombstones", "delta", "zstd", "admin", "audit"}

// Negotiate intersects what a client offers with the server's, and takes
// the lower protocol of the two. Unknown features are left out; a feature
// only one side knows is never used.
func Negotiate(clientProtocol int, clientFeatures []string) Negotiation {
	p := Protocol
	if clientProtocol > 0 && clientProtocol < p {
		p = clientProtocol
	}
	have := make(map[string]bool, len(Features))
	for _, f := range Features {
		have[f] = true
	}
	var out []string
	seen := make(map[string]bool, len(clientFeatures))
	for _, f := range clientFeatures {
		f = strings.ToLower(strings.TrimSpace(f))
		if f != "" && have[f] && !seen[f] {
			out = append(out, f)
			seen[f] = true
		}
	}
	if out == nil {
		out = []string{}
	}
	return Negotiation{Protocol: p, Features: out}
}

// AuditEvent is one administrative action that was taken on this account.
type AuditEvent struct {
	ID        int64     `json:"id"`
	Actor     string    `json:"actor"`
	Action    string    `json:"action"`
	Target    string    `json:"target,omitempty"`
	Detail    string    `json:"detail,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// Device is one client computer signed in to an account. Its token is shown
// once, when it signs in, and never again. The sync fields are what this
// computer has pushed, so a user can see which computer is behind.
type Device struct {
	ID         string    `json:"id"`
	AccountID  string    `json:"account_id,omitempty"`
	Name       string    `json:"name"`
	Platform   string    `json:"platform,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at,omitempty"`
	Revoked    bool      `json:"revoked,omitempty"`
	Current    bool      `json:"current,omitempty"` // the device asking
	// What this computer has pushed: its conversations and projects, how
	// large they are, when the last push arrived, and when the newest of
	// those conversations last had something said in it. A computer that
	// never pushed has zeroes and zero times.
	Sessions    int       `json:"sessions,omitempty"`
	Projects    int       `json:"projects,omitempty"`
	Bytes       int64     `json:"bytes,omitempty"`
	LastPush    time.Time `json:"last_push,omitempty"`
	LastSession time.Time `json:"last_session,omitempty"`
}

// Login is one client signing in: the account, the computer's name, and what
// it runs on.
type Login struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Device   Device `json:"device"`
}

// Session is what one client pushed: a conversation's metadata and its whole
// payload as the client read it (its parts, in order). The server does not
// parse the payload; it lists by the metadata and hands the payload back.
type Session struct {
	ID      string    `json:"id,omitempty"` // the server's row
	Agent   string    `json:"agent"`
	Key     string    `json:"key"` // the session's id in its agent
	Project string    `json:"project,omitempty"`
	Title   string    `json:"title,omitempty"`
	Cwd     string    `json:"cwd,omitempty"`
	Start   time.Time `json:"start,omitempty"`
	Last    time.Time `json:"last,omitempty"`
	Turns   int       `json:"turns,omitempty"`
	Hash    string    `json:"hash,omitempty"`
	Tags    []string  `json:"tags,omitempty"`
	// Starred is set when this computer has a mark for the conversation,
	// including a star that is off, so the other computers can match it.
	Starred  *bool           `json:"starred,omitempty"`
	Redacted bool            `json:"redacted,omitempty"`
	Source   string          `json:"source,omitempty"`
	Payload  json.RawMessage `json:"payload,omitempty"`
	// BaseHash and PartsFrom make a session a continuation: The payload's
	// parts follow the first PartsFrom parts of the version whose hash was
	// BaseHash, which the server holds. The server appends them, and answers
	// the session in PushResult.Stale instead when that version is not the
	// one it has, so the client sends it whole.
	BaseHash  string `json:"base_hash,omitempty"`
	PartsFrom int    `json:"parts_from,omitempty"`
	// Device, Bytes and Pushed are the server's: which computer pushed it,
	// how large the payload is, and when it last changed there.
	Device string    `json:"device,omitempty"`
	Bytes  int64     `json:"bytes,omitempty"`
	Pushed time.Time `json:"pushed,omitempty"`
}

// Project is one folder the sessions ran in, as a client pushed it.
type Project struct {
	Key      string    `json:"key"` // the folder, canonical
	Name     string    `json:"name,omitempty"`
	Path     string    `json:"path,omitempty"`
	Sessions int       `json:"sessions,omitempty"`
	Agents   []string  `json:"agents,omitempty"`
	Last     time.Time `json:"last,omitempty"`
	Device   string    `json:"device,omitempty"` // the computer that pushed it
	Updated  time.Time `json:"updated,omitempty"`
}

// Removed is one item a client no longer has: a project by its key, or a
// conversation by its "agent:key". The server deletes its copy and records a
// tombstone so the account's other computers can drop the copy they took.
type Removed struct {
	Kind string `json:"kind"` // project | session
	Key  string `json:"key"`
}

// Push is one client's batch of what changed on it: projects and sessions,
// upserted by (device, project key) and (device, agent, session key), and
// what it removed.
type Push struct {
	Projects []Project `json:"projects"`
	Sessions []Session `json:"sessions"`
	Removed  []Removed `json:"removed,omitempty"`
}

// PushResult says what the server took. Stale names the sessions sent as a
// continuation of a version the server does not have (by "agent:key"): they
// were not stored, and are asked for whole. Failed names the items that were
// not stored because they were not valid: the rest of the push was, so one
// bad item never loses a batch.
type PushResult struct {
	Projects int           `json:"projects"`
	Sessions int           `json:"sessions"`
	Removed  int           `json:"removed,omitempty"`
	Stale    []string      `json:"stale,omitempty"`
	Failed   []PushFailure `json:"failed,omitempty"`
}

// PushFailure is one item a push carried that the server could not store,
// with the reason. A client has the item still and may send it again after
// fixing whatever is named; nothing is silently dropped.
type PushFailure struct {
	Kind   string `json:"kind"` // project | session | removal
	Agent  string `json:"agent,omitempty"`
	Key    string `json:"key"`
	Reason string `json:"reason"`
	Detail string `json:"detail,omitempty"`
}

// PushFailureRecord is one kept failure: what was wrong, which computer sent
// it, and when. It is read back so a failure does not disappear with the
// answer that first reported it.
type PushFailureRecord struct {
	PushFailure
	Device string    `json:"device,omitempty"`
	At     time.Time `json:"at"`
}

// Tombstone is one item that was removed from one computer of the account.
// A client that took a copy asks for what changed since it last did and
// drops the copies named here.
type Tombstone struct {
	Kind      string    `json:"kind"`
	Key       string    `json:"key"`
	Device    string    `json:"device,omitempty"`
	DeletedAt time.Time `json:"deleted_at"`
}

// TombstoneRetention is how long a removal stays listed. A computer away
// longer than this no longer hears that one removal.
const TombstoneRetention = 90 * 24 * time.Hour

// IdempotencyRetention is how long a push's answer is kept for a client that
// sends the same request id again. A retry after a lost answer gets the
// first answer; a retry days later is a new push.
const IdempotencyRetention = 7 * 24 * time.Hour

// PushFailureRetention is how long a dead-letter row is kept. It is for
// looking at what a push got wrong, not an archive; the client still has
// the item it sent.
const PushFailureRetention = 90 * 24 * time.Hour

// TombstoneFresh says a removal is still inside the retention window.
func TombstoneFresh(deleted, now time.Time) bool {
	if deleted.IsZero() {
		return false
	}
	return !deleted.Before(now.Add(-TombstoneRetention))
}

// MetaEvent is a title change, apart from the conversation body.
type MetaEvent struct {
	Agent  string    `json:"agent"`
	Key    string    `json:"key"`
	Field  string    `json:"field"`
	Value  string    `json:"value"`
	Device string    `json:"device,omitempty"`
	At     time.Time `json:"at"`
}

// Conflict is the same conversation on two computers with different content
// hashes. Nothing is overwritten.
type Conflict struct {
	Agent    string `json:"agent"`
	Key      string `json:"key"`
	DeviceA  string `json:"device_a"`
	DeviceB  string `json:"device_b"`
	HashA    string `json:"hash_a"`
	HashB    string `json:"hash_b"`
	TitleA   string `json:"title_a,omitempty"`
	TitleB   string `json:"title_b,omitempty"`
	ExcerptA string `json:"excerpt_a,omitempty"`
	ExcerptB string `json:"excerpt_b,omitempty"`
	// BodyA and BodyB are the stored payloads, so the two copies can be read
	// in full. Nothing is merged or overwritten.
	BodyA string `json:"body_a,omitempty"`
	BodyB string `json:"body_b,omitempty"`
}

// TimelineCopy is one computer's copy of a conversation, as a merged
// timeline read it: the metadata and how much of the conversation it holds.
// The parts themselves are not repeated here; they are in the timeline.
type TimelineCopy struct {
	Device     string    `json:"device"`
	DeviceName string    `json:"device_name,omitempty"`
	Title      string    `json:"title,omitempty"`
	Hash       string    `json:"hash,omitempty"`
	Parts      int       `json:"parts"`
	Last       time.Time `json:"last,omitempty"`
	Pushed     time.Time `json:"pushed,omitempty"`
	// Cut says the client shortened this copy's transcript before pushing it,
	// so a part missing here does not mean the conversation never had it.
	Cut bool `json:"cut,omitempty"`
}

// TimelinePart is one part of a merged timeline. Device is set only where
// the copies part ways: the first part after the shared prefix, on, names
// the computer whose branch it belongs to. A part every copy shares has none.
type TimelinePart struct {
	Role   string `json:"role,omitempty"`
	Kind   string `json:"kind,omitempty"`
	Name   string `json:"name,omitempty"`
	Text   string `json:"text"`
	Cut    int    `json:"cut,omitempty"`
	Model  string `json:"model,omitempty"`
	By     string `json:"by,omitempty"`
	Extra  string `json:"extra,omitempty"`
	Device string `json:"device,omitempty"`
}

// Timeline is one conversation as every computer of the account holds it,
// merged for reading: the parts all copies share, in order, once, then each
// computer's own tail. Nothing is written back. Diverged says the copies
// were not identical; Complete is false when any copy was cut.
type Timeline struct {
	Agent    string         `json:"agent"`
	Key      string         `json:"key"`
	Title    string         `json:"title,omitempty"`
	Parts    []TimelinePart `json:"parts"`
	Copies   []TimelineCopy `json:"copies"`
	Shared   int            `json:"shared"`
	Diverged bool           `json:"diverged"`
	Complete bool           `json:"complete"`
}

// ShareItem names what the user shares: a project's key, a session's
// "agent:key", or a library item's id.
type ShareItem struct {
	Device string `json:"device"` // the computer it came from (project, session)
	Key    string `json:"key"`
}

// Share is the user's own action: these items, from these computers, to
// these devices. No targets means every device of the account, the one it
// came from included.
type Share struct {
	Kind          string      `json:"kind"` // project | session | library
	Items         []ShareItem `json:"items"`
	TargetDevices []string    `json:"target_devices,omitempty"`
	Note          string      `json:"note,omitempty"`
}

// Delivery is one item shared to one device, with what the device needs to
// take it: the project or session itself, or the library item.
type Delivery struct {
	ID             string       `json:"id"`
	DistributionID string       `json:"distribution_id"`
	Kind           string       `json:"kind"`
	ItemKey        string       `json:"item_key"`              // project key, agent:key, or library id
	ItemDevice     string       `json:"item_device,omitempty"` // the computer it came from
	Title          string       `json:"title,omitempty"`
	FromDevice     string       `json:"from_device,omitempty"`
	FromName       string       `json:"from_name,omitempty"`
	ToDevice       string       `json:"to_device"`
	Note           string       `json:"note,omitempty"`
	CreatedAt      time.Time    `json:"created_at"`
	AckedAt        *time.Time   `json:"acked_at,omitempty"`
	Project        *Project     `json:"project,omitempty"`
	Sessions       []Session    `json:"sessions,omitempty"` // a project's, or the one session
	Library        *LibraryItem `json:"library,omitempty"`
}

// LibraryItem is one resource the server keeps and hands out: a skill, an MCP
// server, a prompt, or an extracted knowledge document.
type LibraryItem struct {
	ID          string          `json:"id"`
	Kind        string          `json:"kind"` // skill | mcp | prompt | knowledge | instruction | subagent | memory
	Name        string          `json:"name"`
	Version     string          `json:"version,omitempty"`
	Source      string          `json:"source,omitempty"` // user, or the repository it came from
	Description string          `json:"description,omitempty"`
	Payload     json.RawMessage `json:"payload,omitempty"`
	Updated     time.Time       `json:"updated,omitempty"`
}

// KnowledgeDoc is one conversation or document a client hands to the
// knowledge base to be chunked, embedded and searched. Meta is passed through
// (its project, its last time, what it was); the server stores it with each
// chunk.
type KnowledgeDoc struct {
	Kind        string          `json:"kind,omitempty"` // conversation | document
	Name        string          `json:"name,omitempty"`
	SourceAgent string          `json:"source_agent,omitempty"`
	SourceKey   string          `json:"source_key,omitempty"`
	Text        string          `json:"text"`
	Meta        json.RawMessage `json:"meta,omitempty"`
}

// KnowledgeIngest is one client's batch for the knowledge base.
type KnowledgeIngest struct {
	Docs []KnowledgeDoc `json:"docs"`
}

// KnowledgeIngestResult says what happened to a batch: how many chunks the
// documents made, how many were new, and whether vectors were made. An
// embedding provider that failed does not fail the ingest: the chunks are
// kept for lexical search and EmbeddingError says why there are no vectors.
type KnowledgeIngestResult struct {
	Docs           int    `json:"docs"`
	Chunks         int    `json:"chunks"`
	Added          int    `json:"added"`
	Skipped        int    `json:"skipped"`
	Embedded       int    `json:"embedded"`
	EmbeddingError string `json:"embedding_error,omitempty"`
}

// KnowledgeHit is one chunk a search found, with how well it matched. Vector
// is true when the search compared embeddings rather than words.
type KnowledgeHit struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind,omitempty"`
	Name        string    `json:"name,omitempty"`
	SourceAgent string    `json:"source_agent,omitempty"`
	SourceKey   string    `json:"source_key,omitempty"`
	Text        string    `json:"text"`
	Meta        string    `json:"meta,omitempty"`
	Score       float64   `json:"score"`
	CreatedAt   time.Time `json:"created_at,omitempty"`
}

// KnowledgeSearch is an answer for one query.
type KnowledgeSearch struct {
	Query   string         `json:"query"`
	Vector  bool           `json:"vector"`
	Results []KnowledgeHit `json:"results"`
}

// KnowledgeSource is one conversation handed to extraction: its agent and
// key (so the result can name where the knowledge came from) and its text.
type KnowledgeSource struct {
	Agent string `json:"agent,omitempty"`
	Key   string `json:"key,omitempty"`
	Title string `json:"title,omitempty"`
	Text  string `json:"text"`
}

// KnowledgeExtract is the user asking the server's configured model to turn
// chosen conversations into one document. Instructions are the user's own
// additions; Kind is knowledge, skill or prompt.
type KnowledgeExtract struct {
	Kind         string            `json:"kind,omitempty"`
	Name         string            `json:"name,omitempty"`
	Instructions string            `json:"instructions,omitempty"`
	Sources      []KnowledgeSource `json:"sources"`
}

// KnowledgeExtracted is the document the model wrote, with the sources it
// was given, ready for the user to edit and then save to the library.
type KnowledgeExtracted struct {
	Kind        string            `json:"kind"`
	Name        string            `json:"name"`
	Description string            `json:"description,omitempty"`
	Text        string            `json:"text"`
	Sources     []KnowledgeSource `json:"sources"`
}

// SessionFilter narrows a listing.
type SessionFilter struct {
	Device  string
	Agent   string
	Project string
	Limit   int
}

// Preview is what handing these items to these devices would mean, asked
// before the user commits to it: what each device would receive, how much,
// and what it would replace or collide with there. It changes nothing.
type Preview struct {
	Kind          string      `json:"kind"` // project | session | library
	Items         []ShareItem `json:"items"`
	TargetDevices []string    `json:"target_devices,omitempty"`
}

// PreviewDevice is one target computer's part of a preview.
type PreviewDevice struct {
	DeviceID string        `json:"device_id"`
	Name     string        `json:"name,omitempty"`
	Items    []PreviewItem `json:"items"`
	Sessions int           `json:"sessions"`
	Bytes    int64         `json:"bytes"`
	Conflict int           `json:"conflicts"`
}

// PreviewItem is one shared item as a target would take it.
type PreviewItem struct {
	Kind     string `json:"kind"`
	Key      string `json:"key"`
	Title    string `json:"title,omitempty"`
	Sessions int    `json:"sessions,omitempty"`
	Bytes    int64  `json:"bytes,omitempty"`
	// Replace counts what is already on the target under the same name and
	// would be overwritten or duplicated: a project of the same folder, a
	// conversation of the same agent and key, a library item of the same
	// kind and name.
	Replace   int               `json:"replace,omitempty"`
	Conflicts []PreviewConflict `json:"conflicts,omitempty"`
}

// PreviewConflict is one thing already on the target that the item meets.
type PreviewConflict struct {
	What   string `json:"what"` // project | session | library
	Key    string `json:"key"`
	Detail string `json:"detail,omitempty"`
}
