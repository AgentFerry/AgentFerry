// Package archiveclient is a desktop's side of the conversation archive a
// Remote agentferry keeps: pushing this computer's sessions to it, and
// reading back what the user's other computers pushed. The archive's format
// and its API's paths are package archive's; the call is provider's.
package archiveclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	arch "github.com/agentferry/agentferry/engine/internal/archive"
	"github.com/agentferry/agentferry/engine/internal/provider"
)

// Wait is how long a push or a read of the archive waits for the server.
const Wait = 2 * time.Minute

// maxRead is the most a read of the archive is read to: a whole session.
const maxRead = 32 << 20

const errNoArchive = "remote agentferry doesn't serve its conversation archive; update agentferry on that computer"

// Remote is the Remote agentferry provider id, ready to be called: one
// address and a key.
func Remote(id string) (*provider.Provider, error) {
	if id == "" {
		return nil, errors.New("name the Remote agentferry to use: its id, as agentferry providers lists it")
	}
	p, err := provider.Find(id)
	if err != nil {
		return nil, err
	}
	if !p.IsRemoteAgentFerry() {
		return nil, fmt.Errorf("%s is no Remote agentferry", id)
	}
	if p.SelfAnswered() {
		return nil, fmt.Errorf("%s is this agentferry", id)
	}
	if p.Key == "" || p.Anthropic == "" {
		return nil, errors.New("the Remote agentferry's address and key are needed: add it in Providers → Add provider → Remote agentferry")
	}
	return p, nil
}

// Push sends one session, and says whether the server's archive changed:
// false is a conversation it already holds as pushed.
func Push(ctx context.Context, id string, s arch.Session) (arch.Meta, bool, error) {
	p, err := Remote(id)
	if err != nil {
		return arch.Meta{}, false, err
	}
	body, err := json.Marshal(s)
	if err != nil {
		return arch.Meta{}, false, err
	}
	b, err := provider.RemoteSend(ctx, *p, http.MethodPost, arch.PushPath, body, Wait, maxRead, errNoArchive)
	if err != nil {
		return arch.Meta{}, false, err
	}
	var out struct {
		Added   bool      `json:"added"`
		Session arch.Meta `json:"session"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return arch.Meta{}, false, fmt.Errorf("%s answered the push with something that isn't its archive's: %w", name(*p), err)
	}
	return out.Session, out.Added, nil
}

// List is what the server has archived for this key's user: agent's
// sessions, or every agent's when agent is "".
func List(ctx context.Context, id, agent string) ([]arch.Meta, error) {
	p, err := Remote(id)
	if err != nil {
		return nil, err
	}
	path := arch.SessionsPath
	if agent != "" {
		path += "?agent=" + url.QueryEscape(agent)
	}
	b, err := provider.RemoteSend(ctx, *p, http.MethodGet, path, nil, Wait, maxRead, errNoArchive)
	if err != nil {
		return nil, err
	}
	var out struct {
		Sessions []arch.Meta `json:"sessions"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("%s answered the listing with something that isn't its archive's: %w", name(*p), err)
	}
	return out.Sessions, nil
}

// Get reads one archived session as its push left it.
func Get(ctx context.Context, id, agent, session string) (arch.Session, error) {
	p, err := Remote(id)
	if err != nil {
		return arch.Session{}, err
	}
	b, err := provider.RemoteSend(ctx, *p, http.MethodGet, arch.SessionAt(agent, session), nil, Wait, maxRead, errNoArchive)
	if err != nil {
		return arch.Session{}, err
	}
	var s arch.Session
	if err := json.Unmarshal(b, &s); err != nil {
		return arch.Session{}, fmt.Errorf("%s answered the read with something that isn't a session: %w", name(*p), err)
	}
	return s, nil
}

// Delete removes one archived session from this key's user's folder.
func Delete(ctx context.Context, id, agent, session string) error {
	p, err := Remote(id)
	if err != nil {
		return err
	}
	_, err = provider.RemoteSend(ctx, *p, http.MethodDelete, arch.SessionAt(agent, session), nil, Wait, maxRead, errNoArchive)
	return err
}

// Users is what each user's folder holds: the key's own user alone.
func Users(ctx context.Context, id string) ([]arch.UserInfo, error) {
	p, err := Remote(id)
	if err != nil {
		return nil, err
	}
	b, err := provider.RemoteSend(ctx, *p, http.MethodGet, arch.UsersPath, nil, Wait, maxRead, errNoArchive)
	if err != nil {
		return nil, err
	}
	var out struct {
		Users []arch.UserInfo `json:"users"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("%s answered with something that isn't its archive's: %w", name(*p), err)
	}
	return out.Users, nil
}

func name(p provider.Provider) string {
	if p.Name != "" {
		return p.Name
	}
	return p.ID
}
