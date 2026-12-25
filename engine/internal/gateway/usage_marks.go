package gateway

import (
	"net/http"

	"github.com/agentferry/agentferry/engine/internal/provider"
)

// Two marks in a reply's usage say how to read its counts:
//
//   - agentferry_estimated (Usage.Estimated): this much of them is a guess,
//     told to the client for its context meter. The vendor's own count
//     comes later, as a step's agentferry_deferred.
//   - agentferry_cache_unknown (Usage.cacheUnknown): the vendor counts no
//     cache, so a zero is not a miss.
//
// A plugin sets them and agentferry books by them; a reply agentferry translates
// tells its client neither. Another agentferry books too: one this agentferry is
// a Remote agentferry provider of, whose request a routing group here may send
// on to such a plugin. Told the counts without the marks, it booked a
// Cursor tool step's estimate as a prompt none of which was cached, and
// the real count beside it when it came (Anotiaww on X). So another
// agentferry, and nobody else, is told them, in whichever API it asked in
// (toldTo).
//
// Nor is it told agentferry's own estimate, the prompt message_start counts
// for a client that reads it there alone (start_usage.go): the agentferry its
// client talks to makes one of its own for such a client, and books none.
//
// The marks take counts out of the ledger, so not every provider's are
// believed: a relay that marked its whole reply as estimated would cost
// nothing in the user's own Usage. Only a plugin's are, which agentferry runs
// itself, and those of a provider added as a Remote agentferry (takesMarks);
// any other's counts are booked whole (saidBy). agentferry_deferred only adds
// to what a reply cost, and is read from all.

// takesMarks is whether the marks in p's replies are believed. A variable
// for the tests whose plugin is a plain provider.
var takesMarks = func(p provider.Provider) bool { return p.IsPlugin() || p.IsRemoteAgentFerry() }

// saidBy is u as a reply of p's counted it: without its marks, unless p's
// are believed.
func (u Usage) saidBy(p provider.Provider) Usage {
	if !takesMarks(p) {
		u.Estimated, u.cacheUnknown = nil, false
	}
	return u
}

// toldTo notes on q who its reply is for: r's client, and whether that is
// another agentferry, which is told the marks when p's are believed.
func (q *Request) toldTo(r *http.Request, p provider.Provider) {
	q.startAlone = readsStartAlone(r)
	q.marked = agentferryAsks(r) && takesMarks(p)
}
