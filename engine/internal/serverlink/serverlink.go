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
	"strings"
	"time"

	arch "github.com/agentferry/agentferry/engine/internal/archive"
	"github.com/agentferry/agentferry/engine/internal/edit"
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
}

// Device is one computer signed in to the account.
type Device struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Platform   string    `json:"platform,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at,omitempty"`
	Revoked    bool      `json:"revoked,omitempty"`
	Current    bool      `json:"current,omitempty"` // the computer asking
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
	Redacted bool            `json:"redacted,omitempty"`
	Source   string          `json:"source,omitempty"`
	Payload  json.RawMessage `json:"payload,omitempty"`
	Device   string          `json:"device,omitempty"`
	Bytes    int64           `json:"bytes,omitempty"`
	Pushed   time.Time       `json:"pushed,omitempty"`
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
}

// New is a client of the server in c.
func New(c Conf) *Client {
	return &Client{URL: strings.TrimRight(c.URL, "/"), Token: c.Token, HTTP: &http.Client{}}
}

// Answer is a call's failure, with the server's own words when it gave any.
type Answer struct {
	Status int
	Body   string
}

func (a *Answer) Error() string {
	if a.Body != "" {
		return a.Body
	}
	return fmt.Sprintf("the server answered %d", a.Status)
}

// do makes a call and reads its answer into out, when out isn't nil.
func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	ctx, cancel := context.WithTimeout(ctx, Wait)
	defer cancel()
	var rd io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.URL+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if Version != "" {
		req.Header.Set("X-AgentFerry-Client", Version)
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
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
		return fmt.Errorf("the server at %s: %w", c.URL, err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, maxRead+1))
	if err != nil {
		return err
	}
	if len(b) > maxRead {
		return errors.New("the server's answer is larger than a session: it was not read")
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(b, &e)
		return &Answer{Status: res.StatusCode, Body: e.Error}
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			return fmt.Errorf("the server answered with something that isn't its API's: %w", err)
		}
	}
	return nil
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
	c := &Client{URL: addr, HTTP: &http.Client{}}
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
	Service      string   `json:"service"`
	Version      string   `json:"version"`
	Protocol     int      `json:"protocol"`
	Features     []string `json:"features,omitempty"`
	MinClient    string   `json:"min_client_version,omitempty"`
	Registration bool     `json:"registration"`
}

// Info asks a server at addr what it is: works before signing in, so a
// client can show the server's release and refuse an API it doesn't know.
func InfoOf(ctx context.Context, addr string) (Info, error) {
	addr, err := ParseURL(addr)
	if err != nil {
		return Info{}, err
	}
	c := &Client{URL: addr, HTTP: &http.Client{}}
	var out Info
	if err := c.do(ctx, http.MethodGet, "/v2/info", nil, &out); err != nil {
		return Info{}, err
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

// PushResult says what a push sent and what the server took.
type PushResult struct {
	Projects  int   `json:"projects"`
	Sessions  int   `json:"sessions"`
	Unchanged int   `json:"unchanged"`
	Skipped   int   `json:"skipped"`
	Bytes     int64 `json:"bytes"`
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
	var (
		out     PushResult
		folders = map[string]*course{}
		host, _ = os.Hostname()
		batch   []Session
		hashes  []string // batch's "agent:key" → hash, in step with batch
	)
	if conf.Pushed == nil {
		conf.Pushed = map[string]string{}
	}
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		projects := make([]Project, 0, len(folders))
		for _, p := range folders {
			projects = append(projects, Project{Key: p.key, Name: p.name, Path: p.key, Sessions: p.sessions, Agents: p.agents, Last: p.last})
		}
		var res struct {
			Projects int `json:"projects"`
			Sessions int `json:"sessions"`
		}
		if err := c.do(ctx, http.MethodPost, "/v2/sync/push", map[string]any{"projects": projects, "sessions": batch}, &res); err != nil {
			return err
		}
		out.Projects += res.Projects
		for i, s := range batch {
			out.Bytes += int64(len(s.Payload))
			conf.Pushed[hashes[i]] = s.Hash
		}
		batch, hashes = batch[:0], hashes[:0]
		return nil
	}
	for _, s := range sessions.List(sessions.All) {
		if !sessions.Reads(s.Agent) || !sessions.HasTranscript(s.Agent) || s.Path == "" {
			out.Skipped++
			continue
		}
		tr, err := sessions.TranscriptOf(s)
		if err != nil || len(tr.Parts) == 0 {
			out.Skipped++
			continue
		}
		turns := turnsIn(tr.Parts)
		if tr.Cut || tr.From > 0 {
			// this read kept only part of the file: it says how many turns
			// the whole conversation has, as a long session's sheet does
			if all, _, err := sessions.TurnsOf(s, tr.From); err == nil {
				turns = all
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
			return out, err
		}
		key := s.Agent + ":" + s.ID
		hash := arch.Sum(a)
		if cwd != "" {
			p := folders[cwd]
			if p == nil {
				p = &course{key: cwd, name: filepath.Base(cwd), agents: []string{}}
				folders[cwd] = p
			}
			p.sessions++
			p.last = later(p.last, s.Last)
			if !contains(p.agents, s.Agent) {
				p.agents = append(p.agents, s.Agent)
			}
		}
		if !all && conf.Pushed[key] == hash {
			out.Unchanged++
			continue
		}
		batch = append(batch, Session{
			Agent: s.Agent, Key: s.ID, Project: cwd, Title: a.Title, Cwd: cwd,
			Start: s.Start, Last: s.Last, Turns: turns, Hash: hash, Redacted: true,
			Source: host, Payload: payload,
		})
		hashes = append(hashes, key)
		out.Sessions++
		if len(batch) >= 500 {
			if err := flush(); err != nil {
				return out, err
			}
		}
	}
	if err := flush(); err != nil {
		return out, err
	}
	return out, nil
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
