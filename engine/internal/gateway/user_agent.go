package gateway

import (
	"context"
	"net/http"
	"strings"

	"github.com/agentferry/agentferry/engine/internal/provider"
)

// agentferryUA is the User-Agent agentferry's requests go to a vendor with.
func agentferryUA() string { return "agentferry/" + Version }

// userAgentFor is the User-Agent a request to p goes with, ua being the
// one the request came to agentferry with: the agent's own, as it sent it,
// where p passes it on (provider.PassesUserAgent: a key+URL provider not
// set to go as agentferry, #1851), and agentferry's where it doesn't, where the
// agent sent none, and on agentferry's own
// requests — its classifier's, vision's, search's, the image tool's
// (agentferrysOwn) — which no agent sent. A User-Agent the user set among the
// provider's headers is put on after, when the request is signed, and
// stands over either.
func userAgentFor(p provider.Provider, ua string) string {
	if ua != "" && p.PassesUserAgent() && !agentferrysOwn(ua) {
		return ua
	}
	return agentferryUA()
}

// agentferrysOwn is a User-Agent agentferry's own requests carry: another agentferry's
// (agentferry/…), the classifier's, vision's and search's (agentferry-router/1,
// agentferry-vision/1, agentferry-search/1), and the image tool's, which names the
// agent it draws for before its own (claude-code/2.1.0 agentferry-image/1)
// from what the agent told it, not from a User-Agent the agent sent.
func agentferrysOwn(ua string) bool {
	return strings.HasPrefix(ua, "agentferry/") || strings.HasPrefix(ua, "agentferry-") || strings.HasSuffix(ua, " "+DrawAgent)
}

// callerUA is the User-Agent the request ctx is for came with (withCaller),
// or the agent's another agentferry passed it on for; "" when there is none.
func callerUA(ctx context.Context) string {
	c, _ := ctx.Value(callerCtx{}).(caller)
	return c.ua
}

// stampUA puts on req, a request to p that isn't agentferry's own forwarded
// one (an embedding, a drawing, a video), the User-Agent forwardOnce's
// carry: agentferry's, or the agent's where p passes it on. A signed-in
// account's is left to its signing, as before, and another agentferry's is
// set where it is asked.
func stampUA(ctx context.Context, p provider.Provider, h http.Header) {
	if p.Account != nil || p.IsRemoteAgentFerry() {
		return
	}
	h.Set("User-Agent", userAgentFor(p, callerUA(ctx)))
}

// agentUA is the User-Agent of the agent a request with headers in is
// for: the one it came with, or, from another agentferry (agentferry/…), the
// agent's that agentferry named (ClientUAHeader). agentferry's own requests made
// here (agentferry-router/1, …) keep theirs.
func agentUA(ctx context.Context, in http.Header) string {
	ua := in.Get("User-Agent")
	if c, ok := ctx.Value(callerCtx{}).(caller); ok && c.relayed && strings.HasPrefix(ua, "agentferry/") {
		return c.ua
	}
	return ua
}

// passOnUA names, on a request to a remote agentferry, the agent's User-Agent
// ua, for that agentferry to send on as this one would; agentferry's own is
// never named, and a vendor is never sent the header (withCaller takes
// it off what comes in).
func passOnUA(req *http.Request, ua string) {
	req.Header.Del(ClientUAHeader)
	if ua != "" && !agentferrysOwn(ua) {
		req.Header.Set(ClientUAHeader, ua)
	}
}
