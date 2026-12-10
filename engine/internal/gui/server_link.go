package gui

// The Server page: connecting this computer to an agentferry server the user
// runs (server/, internal/serverlink), seeing the projects and conversations
// the same account's other computers pushed, sending this computer's, and
// handing the user's own items to their other devices. The account is the
// server's, not any agent's.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/agentferry/agentferry/engine/internal/serverlink"
	"github.com/agentferry/agentferry/engine/internal/settings"
)

// serverLinkJSON is GET /api/server-link: what this computer is signed in
// to, the devices of the account, and what the server said when it couldn't
// be reached (the link is kept, so a server that is down is not a sign-out).
type serverLinkJSON struct {
	Connected bool                `json:"connected"`
	URL       string              `json:"url,omitempty"`
	Username  string              `json:"username,omitempty"`
	Account   *serverlink.Account `json:"account,omitempty"`
	Device    *serverlink.Device  `json:"device,omitempty"`
	Devices   []serverlink.Device `json:"devices,omitempty"`
	Offline   string              `json:"offline,omitempty"`
	// Hostname is the device name the page offers for a new sign-in.
	Hostname string `json:"hostname,omitempty"`
}

// serverPullsDir is where a conversation taken from the server is saved.
func serverPullsDir() string { return filepath.Join(settings.Dir(), "server-pulls") }

// state reads the link and asks the server who it is and which devices the
// account has; a server that doesn't answer is an Offline state, not an
// error.
func serverLinkState(ctx context.Context) serverLinkJSON {
	out := serverLinkJSON{}
	if host, err := os.Hostname(); err == nil {
		out.Hostname = host
	}
	conf, err := serverlink.Load()
	if err != nil {
		out.Offline = err.Error()
		return out
	}
	if conf.URL == "" || conf.Token == "" {
		return out
	}
	out.Connected, out.URL, out.Username = true, conf.URL, conf.Username
	c := serverlink.New(conf)
	st, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	me, err := c.Me(st)
	if err != nil {
		out.Offline = err.Error()
		return out
	}
	out.Account = &me.Account
	out.Device = &me.Device
	devices, err := c.Devices(st)
	if err != nil {
		out.Offline = err.Error()
		return out
	}
	out.Devices = devices
	return out
}

// signedInClient is the link's client, or the error saying why there is none.
func signedInClient() (*serverlink.Client, serverlink.Conf, error) {
	conf, err := serverlink.Load()
	if err != nil {
		return nil, conf, err
	}
	if conf.URL == "" || conf.Token == "" {
		return nil, conf, errors.New("this computer isn't connected to a server yet")
	}
	return serverlink.New(conf), conf, nil
}

func serverLinkRoutes(mux *http.ServeMux, w Windows) {
	mux.HandleFunc("GET /api/server-link", func(rw http.ResponseWriter, r *http.Request) {
		writeJSON(rw, serverLinkState(r.Context()))
	})
	mux.HandleFunc("POST /api/server-link/connect", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			URL      string `json:"url"`
			Username string `json:"username"`
			Password string `json:"password"`
			Device   string `json:"device"`
			Register bool   `json:"register"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1<<16)).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		addr, err := serverlink.ParseURL(in.URL)
		if err != nil {
			fail(rw, err)
			return
		}
		old, _ := serverlink.Load()
		ctx, cancel := context.WithTimeout(r.Context(), serverlink.Wait)
		defer cancel()
		si, err := serverlink.SignIn(ctx, addr, strings.TrimSpace(in.Username), in.Password, strings.TrimSpace(in.Device), in.Register)
		if err != nil {
			fail(rw, err)
			return
		}
		conf := serverlink.Conf{
			URL: addr, Username: si.Account.Username, Token: si.Token,
			DeviceID: si.Device.ID, DeviceName: si.Device.Name,
		}
		// what was pushed to one server says nothing about another
		if old.URL == addr && old.Username == conf.Username {
			conf.Pushed = old.Pushed
		}
		if err := serverlink.Save(conf); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, serverLinkState(r.Context()))
	})
	mux.HandleFunc("POST /api/server-link/disconnect", func(rw http.ResponseWriter, r *http.Request) {
		conf, err := serverlink.Load()
		if err != nil {
			fail(rw, err)
			return
		}
		// signing out this computer is the device's own act: the server
		// revokes the row, and the token with it. A server that can't be
		// reached still loses the link here.
		if conf.URL != "" && conf.Token != "" && conf.DeviceID != "" {
			ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
			_ = serverlink.New(conf).Revoke(ctx, conf.DeviceID)
			cancel()
		}
		if err := serverlink.Save(serverlink.Conf{}); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, serverLinkState(r.Context()))
	})
	mux.HandleFunc("POST /api/server-link/push", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			All bool `json:"all"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1<<12)).Decode(&in)
		c, conf, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		out, err := serverlink.Push(r.Context(), c, &conf, in.All)
		if err != nil {
			fail(rw, err)
			return
		}
		if err := serverlink.Save(conf); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, out)
	})
	mux.HandleFunc("GET /api/server-link/projects", func(rw http.ResponseWriter, r *http.Request) {
		c, _, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		projects, err := c.Projects(r.Context())
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"projects": projects})
	})
	mux.HandleFunc("GET /api/server-link/sessions", func(rw http.ResponseWriter, r *http.Request) {
		c, _, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		q := r.URL.Query()
		list, err := c.Sessions(r.Context(), serverlink.Filter{
			Device: q.Get("device"), Agent: q.Get("agent"), Project: q.Get("project"), Limit: atoiOr(q.Get("limit"), 0),
		})
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"sessions": list})
	})
	mux.HandleFunc("GET /api/server-link/session", func(rw http.ResponseWriter, r *http.Request) {
		c, conf, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		q := r.URL.Query()
		device := q.Get("device")
		if device == "" {
			device = conf.DeviceID
		}
		agent, key := q.Get("agent"), q.Get("key")
		if agent == "" || key == "" {
			fail(rw, errors.New("a session is named by its agent and its key"))
			return
		}
		s, err := c.Session(r.Context(), device, agent, key)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, s)
	})
	mux.HandleFunc("POST /api/server-link/save", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Device string `json:"device"`
			Agent  string `json:"agent"`
			Key    string `json:"key"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1<<14)).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		c, conf, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		if in.Device == "" {
			in.Device = conf.DeviceID
		}
		s, err := c.Session(r.Context(), in.Device, in.Agent, in.Key)
		if err != nil {
			fail(rw, err)
			return
		}
		if len(s.Payload) == 0 {
			fail(rw, errors.New("the server has no conversation for that session"))
			return
		}
		dir := filepath.Join(serverPullsDir(), safeName(in.Device, "device"), safeName(in.Agent, "agent"))
		if err := os.MkdirAll(dir, 0o700); err != nil {
			fail(rw, err)
			return
		}
		p := filepath.Join(dir, safeName(in.Key, "session")+".json")
		if err := os.WriteFile(p, append(s.Payload, '\n'), 0o600); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]string{"path": tilde(p), "dir": tilde(dir)})
	})
	mux.HandleFunc("POST /api/server-link/revoke", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1<<12)).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if in.ID == "" {
			fail(rw, errors.New("name the computer to sign out"))
			return
		}
		c, conf, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		if in.ID == conf.DeviceID {
			fail(rw, errors.New("this computer signs out with Disconnect"))
			return
		}
		if err := c.Revoke(r.Context(), in.ID); err != nil {
			fail(rw, err)
			return
		}
		rw.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/server-link/share", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Kind    string                 `json:"kind"`
			Items   []serverlink.ShareItem `json:"items"`
			Targets []string               `json:"targets"`
			Note    string                 `json:"note"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1<<20)).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		c, _, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		n, err := c.Share(r.Context(), serverlink.Share{Kind: in.Kind, Items: in.Items, TargetDevices: in.Targets, Note: in.Note})
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]int{"deliveries": n})
	})
	mux.HandleFunc("GET /api/server-link/inbox", func(rw http.ResponseWriter, r *http.Request) {
		c, _, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		list, err := c.Inbox(r.Context(), r.URL.Query().Get("all") == "1")
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"deliveries": list})
	})
	mux.HandleFunc("POST /api/server-link/ack", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1<<12)).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		c, _, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		if err := c.Ack(r.Context(), in.ID); err != nil {
			fail(rw, err)
			return
		}
		rw.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /api/server-link/library", func(rw http.ResponseWriter, r *http.Request) {
		c, _, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		items, err := c.Library(r.Context())
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"items": items})
	})
	// a library item saved as its JSON, into the folder pulled sessions
	// go to: installing a skill or an MCP server comes with the library's
	// own sync, and this page shows the server's copies until then
	mux.HandleFunc("POST /api/server-link/library/save", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1<<12)).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		c, _, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		item, err := c.LibraryItem(r.Context(), in.ID)
		if err != nil {
			fail(rw, err)
			return
		}
		dir := filepath.Join(serverPullsDir(), "library", safeName(item.Kind, "item"))
		if err := os.MkdirAll(dir, 0o700); err != nil {
			fail(rw, err)
			return
		}
		name := item.Name
		if item.Version != "" {
			name += "-" + item.Version
		}
		p := filepath.Join(dir, safeName(name, "item")+".json")
		body := item.Payload
		if len(body) == 0 {
			body = []byte("{}")
		}
		if err := os.WriteFile(p, append(body, '\n'), 0o600); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]string{"path": tilde(p), "dir": tilde(dir)})
	})
	mux.HandleFunc("POST /api/server-link/reveal", func(rw http.ResponseWriter, r *http.Request) {
		if err := os.MkdirAll(serverPullsDir(), 0o700); err != nil {
			fail(rw, err)
			return
		}
		if err := w.OpenFolder(serverPullsDir()); err != nil {
			fail(rw, err)
			return
		}
		rw.WriteHeader(http.StatusNoContent)
	})
}

// safeName is s usable as one path element on every platform: no
// separators, no characters Windows refuses, no trailing dot or space.
func safeName(s, fallback string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r < 32, r == '/', r == '\\', r == ':', r == '*', r == '?', r == '"', r == '<', r == '>', r == '|':
			b.WriteByte('-')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.TrimRight(b.String(), ". ")
	if out == "" {
		out = fallback
	}
	if len(out) > 120 {
		out = out[:120]
	}
	return out
}

// atoiOr is n parsed, or def when it isn't a number.
func atoiOr(n string, def int) int {
	if n == "" {
		return def
	}
	v := 0
	for _, c := range n {
		if c < '0' || c > '9' || v > 1e7 {
			return def
		}
		v = v*10 + int(c-'0')
	}
	return v
}
