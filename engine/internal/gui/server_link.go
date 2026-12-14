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
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/agentferry/agentferry/engine/internal/deviceagent"
	"github.com/agentferry/agentferry/engine/internal/serverlink"
	"github.com/agentferry/agentferry/engine/internal/sessions"
	"github.com/agentferry/agentferry/engine/internal/settings"
)

// serverLinkJSON is GET /api/server-link: what this computer is signed in
// to, the devices of the account, and what the server said when it couldn't
// be reached (the link is kept, so a server that is down is not a sign-out).
type serverLinkJSON struct {
	Connected bool                `json:"connected"`
	State     string              `json:"state,omitempty"` // signed-out | connected | offline
	URL       string              `json:"url,omitempty"`
	Username  string              `json:"username,omitempty"`
	Account   *serverlink.Account `json:"account,omitempty"`
	Device    *serverlink.Device  `json:"device,omitempty"`
	Devices   []serverlink.Device `json:"devices,omitempty"`
	Offline   string              `json:"offline,omitempty"`
	// Hostname is the device name the page offers for a new sign-in.
	Hostname string `json:"hostname,omitempty"`
	// What the server said about itself, and what the two sides settled on.
	ServerVersion string   `json:"server_version,omitempty"`
	MinClient     string   `json:"min_client_version,omitempty"`
	Protocol      int      `json:"protocol,omitempty"`
	Features      []string `json:"features,omitempty"`
	Registration  bool     `json:"registration"`
	Admin         bool     `json:"admin,omitempty"`
}

// serverPullsDir is where a conversation taken from the server is saved.
func serverPullsDir() string { return filepath.Join(settings.Dir(), "server-pulls") }

// state reads the link and asks the server who it is and which devices the
// account has; a server that doesn't answer is an Offline state, not an
// error.
func serverLinkState(ctx context.Context) serverLinkJSON {
	out := serverLinkJSON{State: "signed-out"}
	if host, err := os.Hostname(); err == nil {
		out.Hostname = host
	}
	conf, err := serverlink.Load()
	if err != nil {
		out.State, out.Offline = "offline", err.Error()
		return out
	}
	if conf.URL == "" || conf.Token == "" {
		return out
	}
	out.Connected, out.State, out.URL, out.Username = true, "connected", conf.URL, conf.Username
	st, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	info, err := serverlink.InfoOf(st, conf.URL)
	if err != nil {
		out.Offline, out.State = err.Error(), "offline"
		return out
	}
	out.ServerVersion, out.MinClient, out.Registration = info.Version, info.MinClient, info.Registration
	if info.Negotiated != nil {
		out.Protocol, out.Features = info.Negotiated.Protocol, info.Negotiated.Features
	}
	c := serverlink.New(conf)
	me, err := c.Me(st)
	if err != nil {
		out.Offline, out.State = err.Error(), "offline"
		return out
	}
	out.Account = &me.Account
	out.Device = &me.Device
	out.Admin = me.Account.Admin
	devices, err := c.Devices(st)
	if err != nil {
		out.Offline, out.State = err.Error(), "offline"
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

// removedPushedSessions tells the server that conversations just deleted here
// are gone from this computer: it keeps a tombstone, which the account's other
// computers read. Only those this computer had pushed are named (conf.Pushed
// keeps them by "agent:key"), and only the ones the server took leave it. A
// server that can't be reached changes nothing here: the delete stands, and a
// later removal or push sets the server straight.
func removedPushedSessions(agentID string, ids []string) {
	conf, err := serverlink.Load()
	if err != nil || conf.URL == "" || conf.Token == "" || len(conf.Pushed) == 0 {
		return
	}
	keys := make([]string, 0, len(ids))
	for _, id := range ids {
		if key := agentID + ":" + id; conf.Pushed[key] != "" {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := serverlink.New(conf).RemoveSessions(ctx, keys); err != nil {
		return
	}
	for _, key := range keys {
		delete(conf.Pushed, key)
	}
	_ = serverlink.Save(conf)
}

func serverLinkRoutes(mux *http.ServeMux, w Windows) {
	mux.HandleFunc("GET /api/server-link/conflicts", func(rw http.ResponseWriter, r *http.Request) {
		c, _, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		out, err := c.Conflicts(r.Context())
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, out)
	})
	mux.HandleFunc("GET /api/server-link/failures", func(rw http.ResponseWriter, r *http.Request) {
		c, _, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		out, err := c.PushFailures(r.Context(), limit)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"failures": out})
	})
	deviceAgentRoutes(mux)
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
	mux.HandleFunc("GET /api/server-link/info", func(rw http.ResponseWriter, r *http.Request) {
		addr, err := serverlink.ParseURL(r.URL.Query().Get("url"))
		if err != nil {
			fail(rw, err)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		info, err := serverlink.InfoOf(ctx, addr)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, info)
	})
	mux.HandleFunc("GET /api/server-link/plan", func(rw http.ResponseWriter, r *http.Request) {
		conf, err := serverlink.Load()
		if err != nil {
			fail(rw, err)
			return
		}
		sel := selectionOf(r)
		plan, err := serverlink.PlanPush(&conf, r.URL.Query().Get("all") == "1", sel)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, plan)
	})
	mux.HandleFunc("POST /api/server-link/push", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			All      bool     `json:"all"`
			Projects []string `json:"projects"`
			Agents   []string `json:"agents"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1<<20)).Decode(&in)
		c, conf, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		sel := &serverlink.Selection{Projects: in.Projects, Agents: in.Agents}
		if len(sel.Projects) == 0 && len(sel.Agents) == 0 {
			sel = nil
		}
		out, err := serverlink.PushSelected(r.Context(), c, &conf, in.All, sel)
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
	mux.HandleFunc("GET /api/server-link/timeline", func(rw http.ResponseWriter, r *http.Request) {
		c, _, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		q := r.URL.Query()
		agent, key := q.Get("agent"), q.Get("key")
		if agent == "" || key == "" {
			fail(rw, errors.New("a session is named by its agent and its key"))
			return
		}
		t, err := c.Timeline(r.Context(), agent, key)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, t)
	})
	mux.HandleFunc("POST /api/server-link/save", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Device string `json:"device"`
			Agent  string `json:"agent"`
			Key    string `json:"key"`
			// To carries the conversation into that agent here: the file it
			// keeps for the new session, into Cwd when one is named.
			To  string `json:"to"`
			Cwd string `json:"cwd"`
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
		if in.To != "" {
			var archived struct {
				Agent string          `json:"agent"`
				Title string          `json:"title"`
				Cwd   string          `json:"cwd"`
				Parts []sessions.Part `json:"parts"`
			}
			if err := json.Unmarshal(s.Payload, &archived); err != nil {
				fail(rw, err)
				return
			}
			cwd := in.Cwd
			if cwd == "" {
				cwd = archived.Cwd
			}
			got, err := sessions.CarryArchive(archived.Agent, archived.Parts, cwd, archived.Title, in.To)
			if err != nil {
				fail(rw, err)
				return
			}
			writeJSON(rw, map[string]string{
				"agent": got.Agent, "session": got.ID,
				"path": tilde(got.Path), "command": got.Command,
			})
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
	mux.HandleFunc("GET /api/server-link/carry/targets", func(rw http.ResponseWriter, r *http.Request) {
		writeJSON(rw, map[string]any{"agents": sessions.CarryTargets()})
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
	mux.HandleFunc("POST /api/server-link/share/preview", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Kind    string                 `json:"kind"`
			Items   []serverlink.ShareItem `json:"items"`
			Targets []string               `json:"targets"`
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
		devices, err := c.PreviewShare(r.Context(), serverlink.Preview{Kind: in.Kind, Items: in.Items, Targets: in.Targets})
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"devices": devices})
	})
	mux.HandleFunc("GET /api/server-link/inbox/preview", func(rw http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		if id == "" {
			fail(rw, errors.New("name the delivery to preview"))
			return
		}
		c, _, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		preview, err := c.PreviewDelivery(r.Context(), id)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"preview": preview})
	})
	// An administrator sees and manages every account of the server through
	// these; the account page shows them only when the server says so.
	mux.HandleFunc("GET /api/server-link/admin/accounts", func(rw http.ResponseWriter, r *http.Request) {
		c, _, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		accounts, err := c.Accounts(r.Context())
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"accounts": accounts})
	})
	mux.HandleFunc("POST /api/server-link/admin/create", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Username    string `json:"username"`
			DisplayName string `json:"display_name"`
			Password    string `json:"password"`
			Admin       bool   `json:"admin"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1<<16)).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		c, _, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		account, err := c.CreateAccount(r.Context(), strings.TrimSpace(in.Username), strings.TrimSpace(in.DisplayName), in.Password, in.Admin)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"account": account})
	})
	mux.HandleFunc("POST /api/server-link/admin/password", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			ID       string `json:"id"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1<<16)).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		c, _, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		if err := c.SetAccountPassword(r.Context(), in.ID, in.Password); err != nil {
			fail(rw, err)
			return
		}
		rw.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/server-link/admin/admin", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			ID    string `json:"id"`
			Admin bool   `json:"admin"`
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
		if err := c.SetAccountAdmin(r.Context(), in.ID, in.Admin); err != nil {
			fail(rw, err)
			return
		}
		rw.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/server-link/admin/disabled", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			ID       string `json:"id"`
			Disabled bool   `json:"disabled"`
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
		if err := c.SetAccountDisabled(r.Context(), in.ID, in.Disabled); err != nil {
			fail(rw, err)
			return
		}
		rw.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /api/server-link/admin/audit", func(rw http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		if id == "" {
			fail(rw, errors.New("name the account"))
			return
		}
		c, _, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		events, err := c.AuditEvents(r.Context(), id, atoiOr(r.URL.Query().Get("limit"), 100))
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"events": events})
	})
	mux.HandleFunc("GET /api/server-link/admin/projects", func(rw http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		if id == "" {
			fail(rw, errors.New("name the account"))
			return
		}
		c, _, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		projects, err := c.AdminProjects(r.Context(), id)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"projects": projects})
	})
	mux.HandleFunc("GET /api/server-link/admin/sessions", func(rw http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		if id == "" {
			fail(rw, errors.New("name the account"))
			return
		}
		c, _, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		q := r.URL.Query()
		sessions, err := c.AdminSessions(r.Context(), id, serverlink.Filter{
			Device: q.Get("device"), Agent: q.Get("agent"), Project: q.Get("project"), Limit: atoiOr(q.Get("limit"), 0),
		})
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"sessions": sessions})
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
	// The knowledge base: what a search of it finds, plain text in, and one
	// archived conversation turned into a document for it.
	mux.HandleFunc("GET /api/server-link/knowledge/search", func(rw http.ResponseWriter, r *http.Request) {
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		if q == "" {
			writeJSON(rw, map[string]any{"query": "", "results": []any{}})
			return
		}
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		c, _, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		out, err := c.SearchKnowledge(r.Context(), q, limit)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, out)
	})
	mux.HandleFunc("POST /api/server-link/knowledge/ingest", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Docs []serverlink.KnowledgeDoc `json:"docs"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 16<<20)).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		c, _, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		out, err := c.IngestKnowledge(r.Context(), in.Docs)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, out)
	})
	mux.HandleFunc("POST /api/server-link/knowledge/session", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Device string `json:"device"`
			Agent  string `json:"agent"`
			Key    string `json:"key"`
			Name   string `json:"name"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1<<12)).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if in.Agent == "" || in.Key == "" {
			fail(rw, errors.New("a conversation needs its agent and key"))
			return
		}
		c, _, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		s, err := c.Session(r.Context(), in.Device, in.Agent, in.Key)
		if err != nil {
			fail(rw, err)
			return
		}
		name := strings.TrimSpace(in.Name)
		if name == "" {
			name = s.Title
		}
		out, err := c.IngestKnowledge(r.Context(), []serverlink.KnowledgeDoc{{
			Kind: "conversation", Name: name, SourceAgent: in.Agent, SourceKey: in.Key,
			Text: knowledgeTextOf(s.Payload), Meta: knowledgeMetaOf(s),
		}})
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, out)
	})
	// The server's model writes one document from a conversation; the page
	// shows it for the user to edit and save, and nothing is stored here.
	mux.HandleFunc("POST /api/server-link/knowledge/extract", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Device       string `json:"device"`
			Agent        string `json:"agent"`
			Key          string `json:"key"`
			Name         string `json:"name"`
			Kind         string `json:"kind"`
			Instructions string `json:"instructions"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1<<13)).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if in.Agent == "" || in.Key == "" {
			fail(rw, errors.New("a conversation needs its agent and key"))
			return
		}
		c, _, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		s, err := c.Session(r.Context(), in.Device, in.Agent, in.Key)
		if err != nil {
			fail(rw, err)
			return
		}
		out, err := c.ExtractKnowledge(r.Context(), serverlink.KnowledgeExtract{
			Kind: in.Kind, Name: in.Name, Instructions: in.Instructions,
			Sources: []serverlink.KnowledgeSource{{
				Agent: in.Agent, Key: in.Key, Title: s.Title, Text: knowledgeTextOf(s.Payload),
			}},
		})
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, out)
	})
	mux.HandleFunc("POST /api/server-link/library/put", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Item serverlink.LibraryItem `json:"item"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 8<<20)).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		c, _, err := signedInClient()
		if err != nil {
			fail(rw, err)
			return
		}
		item, err := c.PutLibrary(r.Context(), in.Item)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, item)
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

// knowledgeTextOf is an archived conversation as text for the knowledge
// base: what was asked and what was answered. Tool calls and their output
// are the agent's working, not the knowledge the user would search for.
func knowledgeTextOf(payload []byte) string {
	var p struct {
		Parts []sessions.Part `json:"parts"`
	}
	_ = json.Unmarshal(payload, &p)
	var b strings.Builder
	for _, part := range p.Parts {
		if part.Kind != "text" || strings.TrimSpace(part.Text) == "" {
			continue
		}
		b.WriteString(part.Role)
		b.WriteString(": ")
		b.WriteString(strings.TrimSpace(part.Text))
		b.WriteString("\n\n")
	}
	return b.String()
}

// knowledgeMetaOf is what a chunk of this conversation keeps beside its text:
// where it came from, so a search result can say so.
func knowledgeMetaOf(s serverlink.Session) json.RawMessage {
	meta, _ := json.Marshal(map[string]any{
		"agent": s.Agent, "key": s.Key, "title": s.Title,
		"cwd": s.Project, "last": s.Last,
	})
	return meta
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

// selectionOf is the projects and agents a plan or a push is narrowed to,
// named comma separated; none named is nil, which is everything.
func selectionOf(r *http.Request) *serverlink.Selection {
	split := func(v string) []string {
		var out []string
		for _, x := range strings.Split(v, ",") {
			if x = strings.TrimSpace(x); x != "" {
				out = append(out, x)
			}
		}
		return out
	}
	q := r.URL.Query()
	sel := &serverlink.Selection{Projects: split(q.Get("projects")), Agents: split(q.Get("agents"))}
	if len(sel.Projects) == 0 && len(sel.Agents) == 0 {
		return nil
	}
	return sel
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

func deviceAgentRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/device-agent", func(rw http.ResponseWriter, r *http.Request) {
		writeJSON(rw, map[string]any{"enabled": deviceagent.Enabled})
	})
	mux.HandleFunc("POST /api/device-agent", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Enabled bool `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		deviceagent.Enabled = in.Enabled
		writeJSON(rw, map[string]any{"enabled": deviceagent.Enabled})
	})
	mux.HandleFunc("POST /api/device-agent/run", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Confirm     bool      `json:"confirm"`
			Secret      string    `json:"secret"`
			ID          string    `json:"id"`
			Kind        string    `json:"kind"`
			Idempotency string    `json:"idempotency"`
			Signature   string    `json:"signature"`
			Dangerous   bool      `json:"dangerous"`
			Expires     time.Time `json:"expires"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if !in.Confirm {
			fail(rw, errors.New("confirm this run on this computer"))
			return
		}
		task := deviceagent.Task{
			ID: in.ID, Kind: in.Kind, Idempotency: in.Idempotency, Signature: in.Signature,
			Dangerous: in.Dangerous, Expires: in.Expires,
		}
		if task.Dangerous {
			task.Confirm = "this-computer"
		}
		if task.Signature == "" {
			task.Signature = deviceagent.Signature(in.Secret, task.Kind, task.Idempotency)
		}
		runner := &deviceagent.Runner{Secret: in.Secret, Machine: "this-computer"}
		if err := runner.Run(task, time.Now(), func() error { return runDeviceTask(task) }); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"ok": true, "enabled": deviceagent.Enabled, "ran": in.Kind})
	})
}

// runDeviceTask is the work a confirmed task does. The agent stays off
// until this process is asked to turn it on, and a restart starts off.
// scan reads this computer's sessions again. Any other kind is refused.
func runDeviceTask(t deviceagent.Task) error {
	switch t.Kind {
	case "scan":
		sessions.Reset()
		_ = sessions.List(sessions.All)
		return nil
	default:
		return fmt.Errorf("this computer does not run a %q task", t.Kind)
	}
}
