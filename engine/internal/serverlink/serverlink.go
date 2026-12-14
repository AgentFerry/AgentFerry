// Package serverlink is this computer's side of an agentferry server
// (server/, the Go service a user deploys): signing in to an account on it,
// pushing the conversations this computer's agents had, reading what the
// account's other computers pushed, sharing the user's own items between
// them, and keeping the server's library.
//
// The account is the server's, not any agent's: several computers' clients
// sign in to one account and see one another's work there. The token is
// this computer's, shown once by the server; server-link.json beside
// settings.json keeps it, 0600, as remote-agentferry.json keeps that key.
package serverlink

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"

	arch "github.com/agentferry/agentferry/engine/internal/archive"
	"github.com/agentferry/agentferry/engine/internal/edit"
	"github.com/agentferry/agentferry/engine/internal/marks"
	"github.com/agentferry/agentferry/engine/internal/redact"
	"github.com/agentferry/agentferry/engine/internal/sessions"
	"github.com/agentferry/agentferry/engine/internal/settings"
)

// Wait is the longest a call waits for the server: a push of a whole
// computer's conversations is the slow one.
const Wait = 2 * time.Minute

// Version is this client's release, sent as X-AgentFerry-Client so the
// server can refuse a client too old for its API. The CLI sets it from
// the build's version.
var Version = "dev"

// maxRead is the most of an answer read: a session's whole payload.
const maxRead = 64 << 20

// Account is one account of the server: not an agent's sign-in.
type Account struct {
	ID          string    `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	// Admin and Disabled are an administrator's view of the account.
	Admin    bool      `json:"admin,omitempty"`
	Disabled bool      `json:"disabled,omitempty"`
	Updated  time.Time `json:"updated,omitempty"`
}

// AuditEvent is one administrative action the server wrote down.
type AuditEvent struct {
	ID        int64     `json:"id"`
	Actor     string    `json:"actor"`
	Action    string    `json:"action"`
	Target    string    `json:"target,omitempty"`
	Detail    string    `json:"detail,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// Device is one computer signed in to the account. The last five fields say
// what it has pushed, so the Server page can show which computer is behind.
type Device struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Platform    string    `json:"platform,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	LastSeenAt  time.Time `json:"last_seen_at,omitempty"`
	Revoked     bool      `json:"revoked,omitempty"`
	Current     bool      `json:"current,omitempty"` // the computer asking
	Sessions    int       `json:"sessions,omitempty"`
	Projects    int       `json:"projects,omitempty"`
	Bytes       int64     `json:"bytes,omitempty"`
	LastPush    time.Time `json:"last_push,omitempty"`
	LastSession time.Time `json:"last_session,omitempty"`
}

// SignedIn is what a register or login answers: the account, the device,
// and the token this computer keeps.
type SignedIn struct {
	Account Account `json:"account"`
	Device  Device  `json:"device"`
	Token   string  `json:"token"`
}

// Session is one conversation this computer pushed, as the server lists it.
// Payload is the archived session (archive.Session) when the server hands
// the whole of it back.
type Session struct {
	ID       string          `json:"id,omitempty"`
	Agent    string          `json:"agent"`
	Key      string          `json:"key"`
	Project  string          `json:"project,omitempty"`
	Title    string          `json:"title,omitempty"`
	Cwd      string          `json:"cwd,omitempty"`
	Start    time.Time       `json:"start,omitempty"`
	Last     time.Time       `json:"last,omitempty"`
	Turns    int             `json:"turns,omitempty"`
	Hash     string          `json:"hash,omitempty"`
	Tags     []string        `json:"tags,omitempty"`
	Starred  *bool           `json:"starred,omitempty"`
	Redacted bool            `json:"redacted,omitempty"`
	Source   string          `json:"source,omitempty"`
	Payload  json.RawMessage `json:"payload,omitempty"`
	// BaseHash and PartsFrom make the payload a continuation of the version
	// the server holds (by its hash): its parts follow the first PartsFrom.
	BaseHash  string `json:"base_hash,omitempty"`
	PartsFrom int    `json:"parts_from,omitempty"`
	// Idempotency is stable for one conversation version. Sending it again
	// does not create a second copy.
	Idempotency string    `json:"idempotency,omitempty"`
	Device      string    `json:"device,omitempty"`
	Bytes       int64     `json:"bytes,omitempty"`
	Pushed      time.Time `json:"pushed,omitempty"`
}

// Project is one folder the sessions ran in, as a computer pushed it.
type Project struct {
	Key      string    `json:"key"`
	Name     string    `json:"name,omitempty"`
	Path     string    `json:"path,omitempty"`
	Sessions int       `json:"sessions,omitempty"`
	Agents   []string  `json:"agents,omitempty"`
	Last     time.Time `json:"last,omitempty"`
	Device   string    `json:"device,omitempty"`
	Updated  time.Time `json:"updated,omitempty"`
}

// ShareItem names an item the user shares: a project's key, a session's
// "agent:key", or a library item's id, from the computer it came from.
type ShareItem struct {
	Device string `json:"device"`
	Key    string `json:"key"`
}

// Share is the user's own action: these items to these devices (none: every
// device of the account).
type Share struct {
	Kind          string      `json:"kind"` // project | session | library
	Items         []ShareItem `json:"items"`
	TargetDevices []string    `json:"target_devices,omitempty"`
	Note          string      `json:"note,omitempty"`
}

// Delivery is one shared item handed to one device, with what that device
// needs to take it.
type Delivery struct {
	ID         string       `json:"id"`
	Kind       string       `json:"kind"`
	ItemKey    string       `json:"item_key"`
	ItemDevice string       `json:"item_device,omitempty"`
	Title      string       `json:"title,omitempty"`
	FromDevice string       `json:"from_device,omitempty"`
	FromName   string       `json:"from_name,omitempty"`
	ToDevice   string       `json:"to_device"`
	Note       string       `json:"note,omitempty"`
	CreatedAt  time.Time    `json:"created_at"`
	AckedAt    *time.Time   `json:"acked_at,omitempty"`
	Project    *Project     `json:"project,omitempty"`
	Sessions   []Session    `json:"sessions,omitempty"`
	Library    *LibraryItem `json:"library,omitempty"`
}

// LibraryItem is one resource the server keeps: a skill, an MCP server, a
// prompt or an extracted knowledge document.
type LibraryItem struct {
	ID          string          `json:"id"`
	Kind        string          `json:"kind"` // skill | mcp | prompt | knowledge
	Name        string          `json:"name"`
	Version     string          `json:"version,omitempty"`
	Source      string          `json:"source,omitempty"`
	Description string          `json:"description,omitempty"`
	Payload     json.RawMessage `json:"payload,omitempty"`
	Updated     time.Time       `json:"updated,omitempty"`
}

// Conf is server-link.json: the server this computer is signed in to, the
// token its device was given, and the hashes of what was last pushed.
type Conf struct {
	URL        string `json:"url,omitempty"`
	Username   string `json:"username,omitempty"`
	Token      string `json:"token,omitempty"`
	DeviceID   string `json:"deviceId,omitempty"`
	DeviceName string `json:"deviceName,omitempty"`
	// Pushed is "agent:key" → the hash the server last took: a push sends
	// only what changed (or all, when asked).
	Pushed map[string]string `json:"pushed,omitempty"`
	// Parts is "agent:key" → how much of it the server last took: a
	// conversation that only grew sends its new parts alone (a continuation
	// of the version Pushed names).
	Parts map[string]PartMark `json:"parts,omitempty"`
}

// PartMark is the end of the version of a conversation the server holds: how
// many parts it has, and the digest of those parts.
type PartMark struct {
	Count int    `json:"count"`
	Hash  string `json:"hash"`
	// The sync summary: message count, the last part's identity, and the
	// content hash. A push skips the body when all three still match.
	MessageCount int    `json:"message_count,omitempty"`
	LastUUID     string `json:"last_uuid,omitempty"`
	ContentHash  string `json:"content_hash,omitempty"`
	Idempotency  string `json:"idempotency,omitempty"`
}

// ConfPath is where server-link.json lives.
func ConfPath() string { return filepath.Join(settings.Dir(), "server-link.json") }

// Load reads server-link.json; not signed in is an empty Conf.
func Load() (Conf, error) {
	var c Conf
	b, err := os.ReadFile(ConfPath())
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return Conf{}, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return Conf{}, fmt.Errorf("%s: %w", ConfPath(), err)
	}
	if c.URL != "" {
		c.URL = strings.TrimRight(c.URL, "/")
	}
	return c, nil
}

// Save writes server-link.json readable by its owner alone: the token opens
// the account's conversations and library.
func Save(c Conf) error {
	p := ConfPath()
	if c.URL == "" && c.Token == "" && c.Username == "" {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	if f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600); err == nil {
		f.Close()
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	if err := edit.WriteAtomic(p, append(b, '\n')); err != nil {
		return err
	}
	return os.Chmod(p, 0o600)
}

// URL is what was typed as the server's address, canonical: http:// or
// https://, with no user name, query or fragment. An address typed
// without a scheme is http:// on this computer and on a private network
// (where a self-hosted server usually has no TLS yet), https:// elsewhere.
func ParseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("type the server's address")
	}
	if !strings.Contains(raw, "://") {
		scheme := "https"
		if privateHost(raw) {
			scheme = "http"
		}
		raw = scheme + "://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Hostname() == "" {
		return "", fmt.Errorf("%q isn't an address such as https://agentferry.example.com", raw)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("the address is http:// or https://, not %s://", u.Scheme)
	}
	if u.User != nil {
		return "", errors.New("the address can't carry a user name or password: the account signs in")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawQuery, u.Fragment, u.RawFragment = "", "", ""
	return u.String(), nil
}

// privateHost says whether a bare host[:port] names this computer or a
// private network: localhost, a loopback address, or an address in an
// RFC 1918 / RFC 4193 range.
func privateHost(raw string) bool {
	host := raw
	if i := strings.IndexByte(host, '/'); i >= 0 {
		host = host[:i]
	}
	if strings.HasPrefix(host, "[") {
		if i := strings.IndexByte(host, ']'); i > 0 {
			host = host[1:i]
		}
	} else if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast())
}

// Client is one signed-in computer's calls to a server.
type Client struct {
	URL   string
	Token string
	HTTP  *http.Client
	// Protocol and Features are what the last answer settled on: the lower
	// protocol of the two and the features both know. Feature-known says
	// whether an answer carried them at all (an older server doesn't).
	Protocol     int
	Features     []string
	FeatureKnown bool
}

// New is a client of the server in c.
func New(c Conf) *Client {
	return &Client{URL: strings.TrimRight(c.URL, "/"), Token: c.Token, HTTP: &http.Client{}, Protocol: Protocol, Features: Features}
}

// Protocol is the API this client speaks. The server takes the lower of the
// two, so a client that knows more never calls something the server lacks.
const Protocol = 2

// Features is what this client knows how to use; the server answers with
// the intersection of these and its own.
var Features = []string{"accounts", "devices", "sync", "share", "inbox", "library", "knowledge", "extract", "tombstones", "delta", "zstd", "admin", "audit"}

// Has says whether the last answer said both sides know feature f. A server
// that named none is assumed to know what this client does, as every server
// before the negotiation existed did.
func (c *Client) Has(f string) bool {
	if !c.FeatureKnown {
		return true
	}
	for _, x := range c.Features {
		if x == f {
			return true
		}
	}
	return false
}

// Knows says whether the last answer named feature f. Unlike Has, a server
// that named none is not assumed to know it: this is for what an older
// server would misread rather than ignore, like a compressed request body.
func (c *Client) Knows(f string) bool {
	if !c.FeatureKnown {
		return false
	}
	for _, x := range c.Features {
		if x == f {
			return true
		}
	}
	return false
}

// learn asks the server what it offers when no answer has said yet, so
// whether to compress a request or send a conversation as a continuation is
// decided by what the server itself named. A server that can't be reached
// leaves both off; the call that follows says why.
func (c *Client) learn(ctx context.Context) {
	if c.FeatureKnown {
		return
	}
	lctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var info Info
	_ = c.do(lctx, http.MethodGet, "/v2/info", nil, &info)
}

// Answer is a call's failure, with the server's own words when it gave any.
// Code, Retryable and RequestID are the server's machine-readable account of
// it; a server older than them leaves them empty and the status is read
// alone.
type Answer struct {
	Status    int
	Body      string
	Code      string
	Retryable bool
	RequestID string
}

func (a *Answer) Error() string {
	if a.Body != "" {
		return a.Body
	}
	return fmt.Sprintf("the server answered %d", a.Status)
}

// do makes a call and reads its answer into out, when out isn't nil. Calls
// that are safe to repeat (reads, a push, a library item's put) are tried
// again when the connection breaks or the server says it is busy, so a
// laptop that slept through a push finishes it on wake.
func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	ctx, cancel := context.WithTimeout(ctx, Wait)
	defer cancel()
	var body []byte
	compressed := false
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = b
		// a conversation's payload compresses severalfold; only a server
		// that named zstd is sent one, since an older one would take the
		// compressed bytes for its JSON
		if len(body) > 1024 && c.Knows("zstd") {
			if enc := zstdEnc.EncodeAll(body, nil); len(enc) < len(body) {
				body, compressed = enc, true
			}
		}
	}
	// the same id goes out with every try: a server that saw a request but
	// lost the answer is not handed a second, different one
	reqID := newRequestID()
	retry := method == http.MethodGet || method == http.MethodPut ||
		(method == http.MethodPost && path == "/v2/sync/push")
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * 700 * time.Millisecond):
			}
		}
		var rd io.Reader
		if body != nil {
			rd = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, c.URL+path, rd)
		if err != nil {
			return err
		}
		req.Header.Set("Accept", "application/json")
		if Version != "" {
			req.Header.Set("X-AgentFerry-Client", Version)
		}
		protocol := c.Protocol
		if protocol <= 0 {
			protocol = Protocol
		}
		req.Header.Set("X-AgentFerry-Protocol", strconv.Itoa(protocol))
		feats := c.Features
		if feats == nil {
			feats = Features
		}
		req.Header.Set("X-AgentFerry-Features", strings.Join(feats, ","))
		req.Header.Set("X-AgentFerry-Request-Id", reqID)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
			if compressed {
				req.Header.Set("Content-Encoding", "zstd")
			}
		}
		if c.Token != "" {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		}
		h := c.HTTP
		if h == nil {
			h = &http.Client{}
		}
		res, err := h.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("the server at %s: %w", c.URL, err)
			if retry && ctx.Err() == nil {
				continue
			}
			return lastErr
		}
		b, err := io.ReadAll(io.LimitReader(res.Body, maxRead+1))
		res.Body.Close()
		if err != nil {
			lastErr = err
			if retry && ctx.Err() == nil {
				continue
			}
			return err
		}
		c.noteNegotiation(res.Header)
		if len(b) > maxRead {
			return errors.New("the server's answer is larger than a session: it was not read")
		}
		if res.StatusCode < 200 || res.StatusCode > 299 {
			var e struct {
				Error     string `json:"error"`
				Code      string `json:"code"`
				RequestID string `json:"request_id"`
				Retryable bool   `json:"retryable"`
			}
			_ = json.Unmarshal(b, &e)
			ans := &Answer{Status: res.StatusCode, Body: e.Error, Code: e.Code, Retryable: e.Retryable, RequestID: e.RequestID}
			// A server that named retryable is believed; one too old to
			// name it is read by its status, as before.
			again := res.StatusCode == http.StatusBadGateway || res.StatusCode == http.StatusServiceUnavailable ||
				res.StatusCode == http.StatusGatewayTimeout || res.StatusCode == http.StatusTooManyRequests || e.Retryable
			if retry && again && ctx.Err() == nil {
				lastErr = ans
				continue
			}
			return ans
		}
		if out != nil {
			if err := json.Unmarshal(b, out); err != nil {
				return fmt.Errorf("the server answered with something that isn't its API's: %w", err)
			}
		}
		return nil
	}
	return lastErr
}

// noteNegotiation keeps what an answer's headers say the two sides have in
// common.
func (c *Client) noteNegotiation(h http.Header) {
	if v := h.Get("X-AgentFerry-Protocol"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			c.Protocol = n
		}
	}
	if vs := h.Values("X-AgentFerry-Features"); vs != nil {
		c.FeatureKnown = true
		c.Features = nil
		for _, f := range strings.Split(strings.Join(vs, ","), ",") {
			if f = strings.TrimSpace(f); f != "" {
				c.Features = append(c.Features, f)
			}
		}
	}
}

// newRequestID names one call, the same on each retry of it.
func newRequestID() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprint(time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

// SignIn registers a new account on the server, or signs in to one, and
// answers the token this computer keeps.
func SignIn(ctx context.Context, addr, username, password, deviceName string, register bool) (SignedIn, error) {
	addr, err := ParseURL(addr)
	if err != nil {
		return SignedIn{}, err
	}
	if strings.TrimSpace(deviceName) == "" {
		if host, err := os.Hostname(); err == nil {
			deviceName = host
		}
	}
	c := &Client{URL: addr, HTTP: &http.Client{}, Protocol: Protocol, Features: Features}
	body := map[string]any{
		"username": username,
		"password": password,
		"device":   Device{Name: deviceName, Platform: runtime.GOOS},
	}
	path := "/v2/accounts/login"
	if register {
		path = "/v2/accounts/register"
	}
	var out SignedIn
	if err := c.do(ctx, http.MethodPost, path, body, &out); err != nil {
		return SignedIn{}, err
	}
	if out.Token == "" {
		return SignedIn{}, errors.New("the server signed in but sent no token")
	}
	return out, nil
}

// Info is what a server says about itself: its release, the API protocol
// it answers, what it can do, and the oldest client it takes.
type Info struct {
	Service      string       `json:"service"`
	Version      string       `json:"version"`
	Protocol     int          `json:"protocol"`
	Features     []string     `json:"features,omitempty"`
	MinClient    string       `json:"min_client_version,omitempty"`
	Registration bool         `json:"registration"`
	Negotiated   *Negotiation `json:"negotiated,omitempty"`
}

// Negotiation is what a client and a server settled on: the protocol and
// the features both of them have.
type Negotiation struct {
	Protocol int      `json:"protocol"`
	Features []string `json:"features"`
}

// Info asks a server at addr what it is: works before signing in, so a
// client can show the server's release and refuse an API it doesn't know.
func InfoOf(ctx context.Context, addr string) (Info, error) {
	addr, err := ParseURL(addr)
	if err != nil {
		return Info{}, err
	}
	c := &Client{URL: addr, HTTP: &http.Client{}, Protocol: Protocol, Features: Features}
	var out Info
	if err := c.do(ctx, http.MethodGet, "/v2/info", nil, &out); err != nil {
		return Info{}, err
	}
	if out.Negotiated == nil {
		// an older server names one protocol and one feature list, with
		// nothing to intersect: what it offers is what the two have
		out.Negotiated = &Negotiation{Protocol: out.Protocol, Features: out.Features}
	}
	return out, nil
}

// Me is the account this token belongs to.
func (c *Client) Me(ctx context.Context) (SignedIn, error) {
	var out struct {
		Account Account `json:"account"`
		Device  Device  `json:"device"`
	}
	if err := c.do(ctx, http.MethodGet, "/v2/me", nil, &out); err != nil {
		return SignedIn{}, err
	}
	return SignedIn{Account: out.Account, Device: out.Device}, nil
}

// Devices is every computer signed in to the account.
func (c *Client) Devices(ctx context.Context) ([]Device, error) {
	var out struct {
		Devices []Device `json:"devices"`
	}
	if err := c.do(ctx, http.MethodGet, "/v2/devices", nil, &out); err != nil {
		return nil, err
	}
	return out.Devices, nil
}

// Revoke signs a computer out of the account.
func (c *Client) Revoke(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/v2/devices/"+url.PathEscape(id), nil, nil)
}

// Projects is every project the account's computers pushed.
func (c *Client) Projects(ctx context.Context) ([]Project, error) {
	var out struct {
		Projects []Project `json:"projects"`
	}
	if err := c.do(ctx, http.MethodGet, "/v2/sync/projects", nil, &out); err != nil {
		return nil, err
	}
	return out.Projects, nil
}

// Filter narrows the sessions listed.
type Filter struct {
	Device  string
	Agent   string
	Project string
	Limit   int
}

func (f Filter) query() string {
	q := url.Values{}
	if f.Device != "" {
		q.Set("device", f.Device)
	}
	if f.Agent != "" {
		q.Set("agent", f.Agent)
	}
	if f.Project != "" {
		q.Set("project", f.Project)
	}
	if f.Limit > 0 {
		q.Set("limit", fmt.Sprint(f.Limit))
	}
	if len(q) == 0 {
		return ""
	}
	return "?" + q.Encode()
}

// Sessions is the account's conversations, newest first.
func (c *Client) Sessions(ctx context.Context, f Filter) ([]Session, error) {
	var out struct {
		Sessions []Session `json:"sessions"`
	}
	if err := c.do(ctx, http.MethodGet, "/v2/sync/sessions"+f.query(), nil, &out); err != nil {
		return nil, err
	}
	return out.Sessions, nil
}

// Session reads one conversation whole, payload included; device is the
// computer that pushed it.
func (c *Client) Session(ctx context.Context, device, agent, key string) (Session, error) {
	q := ""
	if device != "" {
		q = "?device=" + url.QueryEscape(device)
	}
	var out struct {
		Session Session `json:"session"`
	}
	err := c.do(ctx, http.MethodGet, "/v2/sync/sessions/"+url.PathEscape(agent)+"/"+url.PathEscape(key)+q, nil, &out)
	return out.Session, err
}

// TimelineCopy is one computer's copy of a conversation as the merged
// timeline reads it.
type TimelineCopy struct {
	Device     string    `json:"device"`
	DeviceName string    `json:"device_name,omitempty"`
	Title      string    `json:"title,omitempty"`
	Hash       string    `json:"hash,omitempty"`
	Parts      int       `json:"parts"`
	Last       time.Time `json:"last,omitempty"`
	Pushed     time.Time `json:"pushed,omitempty"`
	Cut        bool      `json:"cut,omitempty"`
}

// TimelinePart is one part of a merged timeline. Device is set when the
// copies had parted ways at that point, naming the computer whose branch the
// part belongs to.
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

// Timeline is one conversation merged across every computer of the account:
// shared parts once, then each computer's branch. It is read-only; no
// computer's copy changes.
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

// Timeline reads one conversation merged across the account's computers.
func (c *Client) Timeline(ctx context.Context, agent, key string) (Timeline, error) {
	var out struct {
		Timeline Timeline `json:"timeline"`
	}
	err := c.do(ctx, http.MethodGet, "/v2/sync/sessions/"+url.PathEscape(agent)+"/"+url.PathEscape(key)+"/timeline", nil, &out)
	return out.Timeline, err
}

// Share hands the user's chosen items to the account's devices, and says
// how many deliveries it made.
func (c *Client) Share(ctx context.Context, s Share) (int, error) {
	var out struct {
		Deliveries int `json:"deliveries"`
	}
	err := c.do(ctx, http.MethodPost, "/v2/sync/share", s, &out)
	return out.Deliveries, err
}

// Inbox is what the account's other computers shared to this one; acked
// too when asked.
func (c *Client) Inbox(ctx context.Context, acked bool) ([]Delivery, error) {
	path := "/v2/sync/inbox"
	if acked {
		path += "?include_acked=1"
	}
	var out struct {
		Deliveries []Delivery `json:"deliveries"`
	}
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return out.Deliveries, nil
}

// Ack says this computer took a delivery.
func (c *Client) Ack(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodPost, "/v2/sync/inbox/"+url.PathEscape(id)+"/ack", nil, nil)
}

// Preview is what handing these items to these computers would mean: asked
// before the user commits to it, so nothing is delivered yet.
type Preview struct {
	Kind    string      `json:"kind"`
	Items   []ShareItem `json:"items"`
	Targets []string    `json:"target_devices,omitempty"`
}

// PreviewDevice is one computer's part of a preview: what it would receive,
// and what the item meets there already.
type PreviewDevice struct {
	DeviceID string        `json:"device_id"`
	Name     string        `json:"name,omitempty"`
	Items    []PreviewItem `json:"items"`
	Sessions int           `json:"sessions"`
	Bytes    int64         `json:"bytes"`
	Conflict int           `json:"conflicts"`
}

// PreviewItem is one item as a computer would take it.
type PreviewItem struct {
	Kind      string            `json:"kind"`
	Key       string            `json:"key"`
	Title     string            `json:"title,omitempty"`
	Sessions  int               `json:"sessions,omitempty"`
	Bytes     int64             `json:"bytes,omitempty"`
	Replace   int               `json:"replace,omitempty"`
	Conflicts []PreviewConflict `json:"conflicts,omitempty"`
}

// PreviewConflict is something already on the computer that the item meets.
type PreviewConflict struct {
	What   string `json:"what"`
	Key    string `json:"key"`
	Detail string `json:"detail,omitempty"`
}

// PreviewShare asks the server what a share would hand each computer, and
// what it would replace or collide with there, without delivering it.
func (c *Client) PreviewShare(ctx context.Context, p Preview) ([]PreviewDevice, error) {
	var out struct {
		Devices []PreviewDevice `json:"devices"`
	}
	if err := c.do(ctx, http.MethodPost, "/v2/sync/share/preview", p, &out); err != nil {
		return nil, err
	}
	return out.Devices, nil
}

// PreviewDelivery asks what one delivery waiting in this computer's inbox
// would take, and what it meets here.
func (c *Client) PreviewDelivery(ctx context.Context, id string) (PreviewDevice, error) {
	var out struct {
		Preview PreviewDevice `json:"preview"`
	}
	err := c.do(ctx, http.MethodGet, "/v2/sync/inbox/"+url.PathEscape(id)+"/preview", nil, &out)
	return out.Preview, err
}

// Accounts is every account on the server: an administrator's list.
func (c *Client) Accounts(ctx context.Context) ([]Account, error) {
	var out struct {
		Accounts []Account `json:"accounts"`
	}
	if err := c.do(ctx, http.MethodGet, "/v2/admin/accounts", nil, &out); err != nil {
		return nil, err
	}
	return out.Accounts, nil
}

// CreateAccount makes an account, as an administrator: registration can be
// closed and people added here instead.
func (c *Client) CreateAccount(ctx context.Context, username, display, password string, admin bool) (Account, error) {
	var out struct {
		Account Account `json:"account"`
	}
	err := c.do(ctx, http.MethodPost, "/v2/admin/accounts", map[string]any{
		"username": username, "display_name": display, "password": password, "admin": admin,
	}, &out)
	return out.Account, err
}

// SetAccountPassword gives an account a new password; its computers keep
// their sign-ins.
func (c *Client) SetAccountPassword(ctx context.Context, id, password string) error {
	return c.do(ctx, http.MethodPost, "/v2/admin/accounts/"+url.PathEscape(id)+"/password",
		map[string]string{"password": password}, nil)
}

// SetAccountAdmin makes an account an administrator, or takes that away.
func (c *Client) SetAccountAdmin(ctx context.Context, id string, admin bool) error {
	return c.do(ctx, http.MethodPost, "/v2/admin/accounts/"+url.PathEscape(id)+"/admin",
		map[string]bool{"admin": admin}, nil)
}

// SetAccountDisabled stops an account signing in, or lets it again.
func (c *Client) SetAccountDisabled(ctx context.Context, id string, disabled bool) error {
	return c.do(ctx, http.MethodPost, "/v2/admin/accounts/"+url.PathEscape(id)+"/disabled",
		map[string]bool{"disabled": disabled}, nil)
}

// AuditEvents is what was done to one account, newest first.
func (c *Client) AuditEvents(ctx context.Context, id string, limit int) ([]AuditEvent, error) {
	path := "/v2/admin/accounts/" + url.PathEscape(id) + "/audit"
	if limit > 0 {
		path += "?limit=" + strconv.Itoa(limit)
	}
	var out struct {
		Events []AuditEvent `json:"events"`
	}
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return out.Events, nil
}

// AdminProjects is another account's projects, as an administrator; the
// server writes the read down.
func (c *Client) AdminProjects(ctx context.Context, id string) ([]Project, error) {
	var out struct {
		Projects []Project `json:"projects"`
	}
	if err := c.do(ctx, http.MethodGet, "/v2/admin/accounts/"+url.PathEscape(id)+"/projects", nil, &out); err != nil {
		return nil, err
	}
	return out.Projects, nil
}

// AdminSessions is another account's conversations' metadata, as an
// administrator.
func (c *Client) AdminSessions(ctx context.Context, id string, f Filter) ([]Session, error) {
	var out struct {
		Sessions []Session `json:"sessions"`
	}
	if err := c.do(ctx, http.MethodGet, "/v2/admin/accounts/"+url.PathEscape(id)+"/sessions"+f.query(), nil, &out); err != nil {
		return nil, err
	}
	return out.Sessions, nil
}

// Library is the resources the server keeps.
func (c *Client) Library(ctx context.Context) ([]LibraryItem, error) {
	var out struct {
		Items []LibraryItem `json:"items"`
	}
	if err := c.do(ctx, http.MethodGet, "/v2/library/items", nil, &out); err != nil {
		return nil, err
	}
	return out.Items, nil
}

// LibraryItem reads one resource whole.
func (c *Client) LibraryItem(ctx context.Context, id string) (LibraryItem, error) {
	var out struct {
		Item LibraryItem `json:"item"`
	}
	err := c.do(ctx, http.MethodGet, "/v2/library/items/"+url.PathEscape(id), nil, &out)
	return out.Item, err
}

// PutLibrary stores or replaces one resource of the server's library, by
// its kind, name and version.
func (c *Client) PutLibrary(ctx context.Context, item LibraryItem) (LibraryItem, error) {
	var out struct {
		Item LibraryItem `json:"item"`
	}
	err := c.do(ctx, http.MethodPut, "/v2/library/items", item, &out)
	return out.Item, err
}

// DeleteLibrary removes one resource.
func (c *Client) DeleteLibrary(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/v2/library/items/"+url.PathEscape(id), nil, nil)
}

// KnowledgeDoc is one conversation or document handed to the server's
// knowledge base. Meta is kept with every chunk the document makes.
type KnowledgeDoc struct {
	Kind        string          `json:"kind,omitempty"`
	Name        string          `json:"name,omitempty"`
	SourceAgent string          `json:"source_agent,omitempty"`
	SourceKey   string          `json:"source_key,omitempty"`
	Text        string          `json:"text"`
	Meta        json.RawMessage `json:"meta,omitempty"`
}

// KnowledgeIngestResult is what the server did with a batch.
type KnowledgeIngestResult struct {
	Docs           int    `json:"docs"`
	Chunks         int    `json:"chunks"`
	Added          int    `json:"added"`
	Skipped        int    `json:"skipped"`
	Embedded       int    `json:"embedded"`
	EmbeddingError string `json:"embedding_error,omitempty"`
}

// KnowledgeHit is one chunk a search found.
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

// KnowledgeSearch is the answer to one query; Vector says whether the server
// compared embeddings or words.
type KnowledgeSearch struct {
	Query   string         `json:"query"`
	Vector  bool           `json:"vector"`
	Results []KnowledgeHit `json:"results"`
}

// IngestKnowledge adds conversations or documents to the server's knowledge
// base, chunked there. Sending the same text again is a skip.
func (c *Client) IngestKnowledge(ctx context.Context, docs []KnowledgeDoc) (KnowledgeIngestResult, error) {
	var out KnowledgeIngestResult
	err := c.do(ctx, http.MethodPost, "/v2/knowledge/ingest", map[string]any{"docs": docs}, &out)
	return out, err
}

// SearchKnowledge finds chunks in the server's knowledge base.
func (c *Client) SearchKnowledge(ctx context.Context, q string, limit int) (KnowledgeSearch, error) {
	var out KnowledgeSearch
	path := "/v2/knowledge/search?q=" + url.QueryEscape(q)
	if limit > 0 {
		path += "&limit=" + strconv.Itoa(limit)
	}
	err := c.do(ctx, http.MethodGet, path, nil, &out)
	return out, err
}

// KnowledgeSource is one conversation handed to extraction.
type KnowledgeSource struct {
	Agent string `json:"agent,omitempty"`
	Key   string `json:"key,omitempty"`
	Title string `json:"title,omitempty"`
	Text  string `json:"text"`
}

// KnowledgeExtract asks the server's configured model for one document from
// these conversations. The server stores nothing; the user edits and saves.
type KnowledgeExtract struct {
	Kind         string            `json:"kind,omitempty"`
	Name         string            `json:"name,omitempty"`
	Instructions string            `json:"instructions,omitempty"`
	Sources      []KnowledgeSource `json:"sources"`
}

// KnowledgeExtracted is the model's document.
type KnowledgeExtracted struct {
	Kind        string            `json:"kind"`
	Name        string            `json:"name"`
	Description string            `json:"description,omitempty"`
	Text        string            `json:"text"`
	Sources     []KnowledgeSource `json:"sources"`
}

// ExtractKnowledge has the server's model write a document from these
// conversations. A server with no model configured answers with an error
// that says so.
func (c *Client) ExtractKnowledge(ctx context.Context, in KnowledgeExtract) (KnowledgeExtracted, error) {
	var out KnowledgeExtracted
	err := c.do(ctx, http.MethodPost, "/v2/knowledge/extract", in, &out)
	return out, err
}

// Removed is one item this computer no longer has: a project by its key, or
// a conversation by "agent:key".
type Removed struct {
	Kind string `json:"kind"`
	Key  string `json:"key"`
}

// Tombstone is one item removed from one of the account's computers.
type Tombstone struct {
	Kind      string    `json:"kind"`
	Key       string    `json:"key"`
	Device    string    `json:"device,omitempty"`
	DeletedAt time.Time `json:"deleted_at"`
}

// Remove tells the server these items are gone from this computer. It keeps
// a tombstone, which the account's other computers read to drop their copies.
func (c *Client) Remove(ctx context.Context, items []Removed) (int, error) {
	var out struct {
		Removed int `json:"removed"`
	}
	if err := c.do(ctx, http.MethodPost, "/v2/sync/push", map[string]any{"removed": items}, &out); err != nil {
		return 0, err
	}
	return out.Removed, nil
}

// RemoveSessions is Remove for conversations, by "agent:key".
func (c *Client) RemoveSessions(ctx context.Context, keys []string) (int, error) {
	items := make([]Removed, 0, len(keys))
	for _, k := range keys {
		items = append(items, Removed{Kind: "session", Key: k})
	}
	return c.Remove(ctx, items)
}

// Tombstones is what was removed from the account's computers since then
// (all of it when zero).
func (c *Client) Tombstones(ctx context.Context, since time.Time) ([]Tombstone, error) {
	path := "/v2/sync/tombstones"
	if !since.IsZero() {
		path += "?since=" + url.QueryEscape(since.UTC().Format(time.RFC3339))
	}
	var out struct {
		Tombstones []Tombstone `json:"tombstones"`
	}
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return out.Tombstones, nil
}

// PushResult says what a push sent and what the server took. Failed is what
// the server would not store, by name and reason; the rest was stored.
type PushResult struct {
	Projects  int           `json:"projects"`
	Sessions  int           `json:"sessions"`
	Unchanged int           `json:"unchanged"`
	Skipped   int           `json:"skipped"`
	Bytes     int64         `json:"bytes"`
	Failed    []PushFailure `json:"failed,omitempty"`
}

// PushFailure is one item the server could not store: which kind, which
// conversation or project, and why.
type PushFailure struct {
	Kind   string `json:"kind"`
	Agent  string `json:"agent,omitempty"`
	Key    string `json:"key"`
	Reason string `json:"reason"`
	Detail string `json:"detail,omitempty"`
}

// PushFailureRecord is one failure the server kept, with the computer that
// sent it and when. Unlike the failures on a push's answer, it survives the
// answer, so the Server page can show what was not stored after the fact.
type PushFailureRecord struct {
	PushFailure
	Device string    `json:"device,omitempty"`
	At     time.Time `json:"at"`
}

// PushFailures is what this account's pushes carried and the server would
// not store, newest first.
func (c *Client) PushFailures(ctx context.Context, limit int) ([]PushFailureRecord, error) {
	path := "/v2/sync/failures"
	if limit > 0 {
		path += "?limit=" + strconv.Itoa(limit)
	}
	var out struct {
		Failures []PushFailureRecord `json:"failures"`
	}
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return out.Failures, nil
}

// Selection narrows what a push (or its preview) takes: some projects, some
// agents, or both. Empty lists mean everything, as before.
type Selection struct {
	Projects []string `json:"projects,omitempty"` // folder keys, as sessions report them
	Agents   []string `json:"agents,omitempty"`
}

func (sel *Selection) picks(s sessions.Session) bool {
	if sel == nil {
		return true
	}
	if len(sel.Agents) > 0 && !contains(sel.Agents, s.Agent) {
		return false
	}
	if len(sel.Projects) > 0 && !contains(sel.Projects, s.Cwd) {
		return false
	}
	return true
}

// PlanProject is one folder as a push would send it.
type PlanProject struct {
	Key      string    `json:"key"`
	Name     string    `json:"name"`
	Agents   []string  `json:"agents,omitempty"`
	Sessions int       `json:"sessions"`
	Changed  int       `json:"changed"`
	Bytes    int64     `json:"bytes"`
	Last     time.Time `json:"last,omitempty"`
}

// PushPlan is what a push would send, worked out without sending anything:
// the folders and conversations it would take, how many changed since the
// last push, and how large they are.
type PushPlan struct {
	Projects  []PlanProject `json:"projects"`
	Sessions  int           `json:"sessions"`
	Changed   int           `json:"changed"`
	Unchanged int           `json:"unchanged"`
	Skipped   int           `json:"skipped"`
	Bytes     int64         `json:"bytes"`
}

// PlanPush walks this computer's conversations as Push would, and reports
// what it would send and to which folders; nothing leaves the computer.
func PlanPush(conf *Conf, all bool, sel *Selection) (PushPlan, error) {
	var out PushPlan
	if conf == nil {
		conf = &Conf{}
	}
	folders := map[string]*PlanProject{}
	_, err := eachSession(conf, all, sel, func(f found) error {
		if unchanged(conf, all, f) {
			out.Unchanged++
			return nil
		}
		out.Sessions++
		out.Changed++
		out.Bytes += int64(len(f.payload))
		if f.cwd == "" {
			return nil
		}
		p := folders[f.cwd]
		if p == nil {
			p = &PlanProject{Key: f.cwd, Name: filepath.Base(f.cwd), Agents: []string{}}
			folders[f.cwd] = p
		}
		p.Sessions++
		p.Changed++
		p.Bytes += int64(len(f.payload))
		p.Last = later(p.Last, f.s.Last)
		if !contains(p.Agents, f.s.Agent) {
			p.Agents = append(p.Agents, f.s.Agent)
		}
		return nil
	})
	for _, p := range folders {
		out.Projects = append(out.Projects, *p)
	}
	if out.Projects == nil {
		out.Projects = []PlanProject{}
	}
	sort.Slice(out.Projects, func(i, j int) bool {
		if out.Projects[i].Last.Equal(out.Projects[j].Last) {
			return out.Projects[i].Key < out.Projects[j].Key
		}
		return out.Projects[i].Last.After(out.Projects[j].Last)
	})
	return out, err
}

// found is one conversation ready to send: its archive, the key it is
// pushed under, and its hash.
type found struct {
	s       sessions.Session
	cwd     string
	a       arch.Session
	payload []byte
	hash    string
	key     string
	turns   int
}

// eachSession walks the conversations this computer may push, in the order
// sessions.List gives them, and hands each prepared one to fn. Those that
// cannot be read (no transcript, a read that found nothing) are counted by
// the walk's second answer.
func eachSession(conf *Conf, all bool, sel *Selection, fn func(found) error) (int, error) {
	var (
		skipped = 0
		host, _ = os.Hostname()
	)
	for _, s := range sessions.List(sessions.All) {
		if !sessions.Reads(s.Agent) || !sessions.HasTranscript(s.Agent) || s.Path == "" || !sel.picks(s) {
			skipped++
			continue
		}
		tr, err := sessions.TranscriptOf(s)
		if err != nil || len(tr.Parts) == 0 {
			skipped++
			continue
		}
		turns := turnsIn(tr.Parts)
		if tr.Cut || tr.From > 0 {
			// this read kept only part of the file: it says how many turns
			// the whole conversation has, as a long session's sheet does
			if allTurns, _, err := sessions.TurnsOf(s, tr.From); err == nil {
				turns = allTurns
			}
		}
		cwd := noNUL(redact.Scrub(s.Cwd))
		a := arch.Session{
			Version: arch.Version, Agent: s.Agent, ID: s.ID, Title: s.Title, Cwd: cwd,
			Start: s.Start, Last: s.Last, Turns: turns, Cut: tr.Cut, Parts: tr.Parts,
			Source: host, Redacted: true,
		}
		a.Title = noNUL(redact.Scrub(a.Title))
		a.ID = noNUL(a.ID)
		a.Source = noNUL(a.Source)
		for i := range a.Parts {
			a.Parts[i].Text = noNUL(redact.Scrub(a.Parts[i].Text))
			a.Parts[i].Name = noNUL(a.Parts[i].Name)
			a.Parts[i].Model = noNUL(a.Parts[i].Model)
			a.Parts[i].By = noNUL(a.Parts[i].By)
		}
		payload, err := json.Marshal(a)
		if err != nil {
			return skipped, err
		}
		if err := fn(found{s: s, cwd: cwd, a: a, payload: payload, hash: arch.Sum(a), key: s.Agent + ":" + s.ID, turns: turns}); err != nil {
			return skipped, err
		}
	}
	return skipped, nil
}

// PushCourse is one folder as this computer pushed it.
type course struct {
	key      string
	name     string
	sessions int
	agents   []string
	last     time.Time
}

// Push sends the conversations of this computer's agents to the server,
// redacted, and the folders they ran in. Only those whose conversation
// changed since the last push are sent unless all is set; conf.Pushed keeps
// their hashes, and is not updated unless the push was taken.
func Push(ctx context.Context, c *Client, conf *Conf, all bool) (PushResult, error) {
	return PushSelected(ctx, c, conf, all, nil)
}

// PushSelected is Push for some projects or agents only.
func PushSelected(ctx context.Context, c *Client, conf *Conf, all bool, sel *Selection) (PushResult, error) {
	var (
		out     PushResult
		folders = map[string]*course{}
		items   []sentItem
	)
	if conf.Pushed == nil {
		conf.Pushed = map[string]string{}
	}
	if conf.Parts == nil {
		conf.Parts = map[string]PartMark{}
	}
	// whether a conversation may be sent as a continuation, and whether the
	// body may be compressed, are the server's to say
	c.learn(ctx)
	flush := func() error {
		if len(items) == 0 {
			return nil
		}
		projects := make([]Project, 0, len(folders))
		for _, p := range folders {
			projects = append(projects, Project{Key: p.key, Name: p.name, Path: p.key, Sessions: p.sessions, Agents: p.agents, Last: p.last})
		}
		send := func(list []sentItem) (int, []string, error) {
			sessions := make([]Session, len(list))
			for i := range list {
				sessions[i] = list[i].s
			}
			var res struct {
				Projects int           `json:"projects"`
				Sessions int           `json:"sessions"`
				Stale    []string      `json:"stale"`
				Failed   []PushFailure `json:"failed"`
			}
			if err := c.do(ctx, http.MethodPost, "/v2/sync/push", map[string]any{"projects": projects, "sessions": sessions}, &res); err != nil {
				return 0, nil, err
			}
			out.Failed = append(out.Failed, res.Failed...)
			return res.Projects, res.Stale, nil
		}
		nProjects, stale, err := send(items)
		if err != nil {
			return err
		}
		out.Projects += nProjects
		// a continuation the server can't place is sent again whole
		refused := map[string]bool{}
		for _, k := range stale {
			refused[k] = true
		}
		var retry []sentItem
		for _, it := range items {
			if refused[it.f.key] {
				delete(conf.Pushed, it.f.key)
				delete(conf.Parts, it.f.key)
				it.s.Payload, it.s.BaseHash, it.s.PartsFrom = it.f.payload, "", 0
				retry = append(retry, it)
			}
		}
		keep := func(list []sentItem) {
			for _, it := range list {
				conf.Pushed[it.f.key] = it.f.hash
				conf.Parts[it.f.key] = it.mark
				out.Bytes += int64(len(it.s.Payload))
			}
		}
		for _, it := range items {
			if !refused[it.f.key] {
				keep([]sentItem{it})
			}
		}
		if len(retry) > 0 {
			_, still, err := send(retry)
			if err != nil {
				return err
			}
			again := map[string]bool{}
			for _, k := range still {
				again[k] = true
			}
			for _, it := range retry {
				if !again[it.f.key] {
					keep([]sentItem{it})
				}
			}
		}
		items = items[:0]
		return nil
	}
	type pushedMark struct {
		tags []string
		star bool
	}
	markOf := map[string]pushedMark{}
	if list, err := marks.Load(filepath.Join(settings.Dir(), "session-marks.json")); err == nil {
		for _, m := range list {
			markOf[m.Agent+":"+m.ID] = pushedMark{tags: m.Tags, star: m.Star}
		}
	}
	skipped, err := eachSession(conf, all, sel, func(f found) error {
		if f.cwd != "" {
			p := folders[f.cwd]
			if p == nil {
				p = &course{key: f.cwd, name: filepath.Base(f.cwd), agents: []string{}}
				folders[f.cwd] = p
			}
			p.sessions++
			p.last = later(p.last, f.s.Last)
			if !contains(p.agents, f.s.Agent) {
				p.agents = append(p.agents, f.s.Agent)
			}
		}
		if unchanged(conf, all, f) {
			out.Unchanged++
			return nil
		}
		payload, base, from := f.payload, "", 0
		if !all && c.Knows("delta") {
			if baseHash := conf.Pushed[f.key]; baseHash != "" {
				if m, ok := conf.Parts[f.key]; ok && m.Count > 0 && m.Count < len(f.a.Parts) &&
					partsDigest(f.a.Parts, m.Count) == m.Hash {
					tail := f.a
					tail.Parts = f.a.Parts[m.Count:]
					if b, err := json.Marshal(tail); err == nil {
						payload, base, from = b, baseHash, m.Count
					}
				}
			}
		}
		sess := Session{
			Agent: f.s.Agent, Key: f.s.ID, Project: f.cwd, Title: f.a.Title, Cwd: f.cwd,
			Start: f.s.Start, Last: f.s.Last, Turns: f.turns, Hash: f.hash, Redacted: true,
			Source: hostName(), Payload: payload, BaseHash: base, PartsFrom: from,
			Idempotency: partMark(f).Idempotency,
		}
		if m, ok := markOf[f.s.Agent+":"+f.s.ID]; ok {
			star := m.star
			sess.Starred = &star
			sess.Tags = m.tags
		}
		items = append(items, sentItem{f: f, mark: partMark(f), s: sess})
		out.Sessions++
		if len(items) >= 500 {
			return flush()
		}
		return nil
	})
	out.Skipped = skipped
	if err != nil {
		return out, err
	}
	if err := flush(); err != nil {
		return out, err
	}
	_ = c.pullMarks(ctx)
	return out, nil
}

// pullMarks reads star and tag changes the account's other computers pushed
// and writes them into this computer's session marks. A field the stream
// does not mention stays as it is here.
func (c *Client) pullMarks(ctx context.Context) error {
	var out struct {
		Events []struct {
			Agent string `json:"agent"`
			Key   string `json:"key"`
			Field string `json:"field"`
			Value string `json:"value"`
		} `json:"events"`
	}
	if err := c.do(ctx, http.MethodGet, "/v2/sync/meta", nil, &out); err != nil {
		return err
	}
	path := filepath.Join(settings.Dir(), "session-marks.json")
	have, _ := marks.Load(path)
	type state struct {
		star bool
		tags []string
	}
	cur := map[string]state{}
	for _, m := range have {
		cur[m.Agent+":"+m.ID] = state{star: m.Star, tags: m.Tags}
	}
	seen := map[string]bool{}
	for _, e := range out.Events {
		if e.Field != "tags" && e.Field != "star" {
			continue
		}
		key := e.Agent + ":" + e.Key
		st := cur[key]
		switch e.Field {
		case "tags":
			var tags []string
			if json.Unmarshal([]byte(e.Value), &tags) != nil {
				continue
			}
			st.tags = tags
		case "star":
			st.star = e.Value == "1" || e.Value == "true"
		}
		cur[key] = st
		seen[key] = true
	}
	for key := range seen {
		agent, id, ok := strings.Cut(key, ":")
		if !ok {
			continue
		}
		st := cur[key]
		if err := marks.Save(path, marks.Mark{Agent: agent, ID: id, Star: st.star, Tags: st.tags}); err != nil {
			return err
		}
	}
	return nil
}

// Conflicts is the account's conversations that differ between computers,
// with a short excerpt of each side, and the sync watermark.
func (c *Client) Conflicts(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	err := c.do(ctx, http.MethodGet, "/v2/sync/conflicts", nil, &out)
	return out, err
}

func unchanged(conf *Conf, all bool, f found) bool {
	if all || conf == nil {
		return false
	}
	var mark PartMark
	if conf.Parts != nil {
		mark = conf.Parts[f.key]
	}
	if sessions.SyncSame(markBrief(mark), syncBrief(f)) {
		return true
	}
	return conf.Pushed[f.key] == f.hash
}

func syncBrief(f found) sessions.Fingerprint {
	return sessions.Fingerprint{MessageCount: len(f.a.Parts), LastUUID: lastPartID(f.a.Parts), ContentHash: f.hash}
}

func markBrief(m PartMark) sessions.Fingerprint {
	return sessions.Fingerprint{MessageCount: m.MessageCount, LastUUID: m.LastUUID, ContentHash: m.ContentHash}
}

func partMark(f found) PartMark {
	sum := sha256.Sum256([]byte(f.s.Agent + "\n" + f.s.ID + "\n" + f.hash))
	return PartMark{
		Count: len(f.a.Parts), Hash: partsDigest(f.a.Parts, len(f.a.Parts)),
		MessageCount: len(f.a.Parts), LastUUID: lastPartID(f.a.Parts), ContentHash: f.hash,
		Idempotency: hex.EncodeToString(sum[:]),
	}
}

func lastPartID(parts []sessions.Part) string {
	if len(parts) == 0 {
		return ""
	}
	p := parts[len(parts)-1]
	sum := sha256.Sum256([]byte(p.Role + "\n" + p.Kind + "\n" + p.Text))
	return hex.EncodeToString(sum[:8])
}

// sentItem is one conversation in a push's batch: what was read, how much of
// it the server holds once taken, and the wire session itself.
type sentItem struct {
	f    found
	mark PartMark
	s    Session
}

// hostName is this computer's name, as pushed conversations record it.
func hostName() string {
	h, _ := os.Hostname()
	return h
}

// zstdEnc compresses a request body. EncodeAll is safe for concurrent use.
var zstdEnc, _ = zstd.NewWriter(nil)

// partsDigest is the digest of a conversation's first upto parts, in order:
// a later push compares it to the mark of what the server took, and knows
// whether the version there still starts with the same parts.
func partsDigest(parts []sessions.Part, upto int) string {
	h := sha256.New()
	for i := 0; i < upto && i < len(parts); i++ {
		b, err := json.Marshal(parts[i])
		if err != nil {
			return ""
		}
		fmt.Fprintf(h, "%d\n", len(b))
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// noNUL drops NUL characters a transcript can carry: the server's jsonb
// column cannot hold \u0000, and one such escape fails a whole push.
func noNUL(s string) string {
	if !strings.Contains(s, "\x00") {
		return s
	}
	return strings.ReplaceAll(s, "\x00", "")
}

// turnsIn counts the user's messages among a transcript's parts: what
// TurnsOf counts in the whole file, for one read whole.
func turnsIn(parts []sessions.Part) int {
	n := 0
	for _, p := range parts {
		if p.Role == "user" && (p.Kind == "" || p.Kind == "text") {
			n++
		}
	}
	return n
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
