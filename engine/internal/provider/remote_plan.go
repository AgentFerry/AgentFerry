package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// RemotePlanPath is the gateway's answer of where one of its routing
// groups' requests would go now (GET /v1/agentferry/plan?model=), as another
// agentferry is told it: the groups in it, each member's provider and model
// and how many accounts or keys serve it, never whose (enocxzlw on X: the
// Routing page draws a Remote agentferry's group under its leaf).
const RemotePlanPath = "/v1/agentferry/plan"

// errRemoteNoPlan is a model the remote agentferry has no routing group for,
// one its key may not see, or a agentferry too old to tell a group's plan.
const errRemoteNoPlan = "the remote agentferry tells no routing group by this name"

// errRemotePlanHeld is a key held to a budget, models or accounts there,
// which is told nothing of that agentferry's accounts.
const errRemotePlanHeld = "the remote agentferry tells this gateway key nothing of its accounts"

// remotePlanFor is how long a plan read is kept, and a failed read
// remotePlanMiss: the Routing page asks on each redraw, and a remote
// agentferry is asked again only after this, or when asked fresh and the
// read is remotePlanFresh old or more (a member answered there that the
// plan doesn't have).
var (
	remotePlanFor   = time.Minute
	remotePlanMiss  = 30 * time.Second
	remotePlanFresh = 10 * time.Second
)

type remotePlanRead struct {
	at   time.Time
	plan json.RawMessage
	err  error
	wait chan struct{} // closed when a read under way ends
}

var (
	remotePlansMu sync.Mutex
	remotePlans   = map[string]*remotePlanRead{}
	// askRemotePlan is the read itself (a test counts it), and
	// remotePlanWaits is told of each asker waiting on another's read
	askRemotePlan   = readRemotePlan
	remotePlanWaits = func() {}
)

// RemotePlan is the routing group model names on p, a Remote agentferry, as
// it tells it to p's gateway key: the one whose fingerprint (KeyID) is
// key, else p's first. A read is kept a while (remotePlanFor) and shared
// by those asking at once; fresh asks again once the kept read is
// remotePlanFresh old. An error is "unknown": the page draws the member
// as a leaf, never an empty group.
func RemotePlan(ctx context.Context, p Provider, key, model string, fresh bool) (json.RawMessage, error) {
	if !p.IsRemoteAgentFerry() {
		return nil, fmt.Errorf("%s isn't a Remote agentferry", p.Name)
	}
	secret := ""
	for _, k := range append([]KeyAccount{{Key: p.Key}}, p.Keys...) {
		if k.Key != "" && (secret == "" || keyID(k.Key) == key) {
			secret = k.Key
			if keyID(k.Key) == key {
				break
			}
		}
	}
	if secret == "" {
		return nil, errors.New(errRemoteKey)
	}
	k := p.ID + "\x00" + p.Anthropic + "\x00" + keyID(secret) + "\x00" + model
	for {
		remotePlansMu.Lock()
		e := remotePlans[k]
		if e != nil && e.wait != nil {
			w := e.wait
			remotePlansMu.Unlock()
			remotePlanWaits()
			select {
			case <-w:
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		if e != nil {
			age, keep := time.Since(e.at), remotePlanFor
			if e.err != nil {
				keep = remotePlanMiss
			}
			if age < keep && !(fresh && age >= remotePlanFresh) {
				remotePlansMu.Unlock()
				return e.plan, e.err
			}
		}
		// the read goes on whether or not the one who asked waits for it
		n := &remotePlanRead{wait: make(chan struct{})}
		remotePlans[k] = n
		remotePlansMu.Unlock()
		plan, err := askRemotePlan(context.WithoutCancel(ctx), p, secret, model)
		remotePlansMu.Lock()
		n.at, n.plan, n.err = time.Now(), plan, err
		close(n.wait)
		n.wait = nil
		remotePlansMu.Unlock()
		return plan, err
	}
}

// readRemotePlan asks p for model's plan with secret.
func readRemotePlan(ctx context.Context, p Provider, secret, model string) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.Anthropic+RemotePlanPath+"?"+url.Values{"model": {model}}.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+secret)
	req.Header.Set("Accept", "application/json")
	res, err := p.Do(http.DefaultClient, req)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", errRemoteUnreachable, remoteName(p), err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusBadRequest:
		return nil, errors.New(errRemoteNoPlan)
	case res.StatusCode == http.StatusForbidden && bytes.Contains(b, []byte(KeyHeldCode)):
		return nil, errors.New(errRemotePlanHeld)
	case res.StatusCode == http.StatusForbidden:
		return nil, errors.New(errRemoteNotShared)
	case res.StatusCode == http.StatusUnauthorized:
		return nil, errors.New(errRemoteKey)
	case res.StatusCode < 200 || res.StatusCode >= 300:
		return nil, fmt.Errorf("remote agentferry answered %d", res.StatusCode)
	}
	var got struct {
		Members []json.RawMessage `json:"members"`
	}
	if err := json.Unmarshal(b, &got); err != nil || got.Members == nil {
		// a agentferry before plans may answer a path it doesn't know with its
		// own page or a model list: not a plan
		return nil, errors.New(errRemoteNoPlan)
	}
	return json.RawMessage(b), nil
}
