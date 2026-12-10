package catalog

import (
	"crypto/rand"
	"encoding/hex"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

// Two agentferrys can each be the other's Remote agentferry (cdredfox on Discord:
// two computers on one Tailscale network). Each one's list to the other
// had the other's own models in it, under its Remote agentferry provider, and
// each fetch, every ten minutes (provider.RemoteAgentFerryEvery), took a turn
// more of the loop: rem/back/own/m1, then rem/back/rem/back/own/m1, … on
// both computers, without end. Every one of them joined its model's found
// group (auto/<model>), and a request to one went round the loop, masked
// again on each computer each time it came back.
//
// So a agentferry's list to another agentferry names, of each model, the agentferrys
// it passes through on its way to its vendor (agentferry_via): the one
// listing it, and those its own list had from, each by its Self. A list
// that names this agentferry and another along the way is of a model that
// leaves here and comes back: it isn't taken. A Remote agentferry that is
// this agentferry itself (sync brought one to the computer it names,
// hanslin1666 on Discord; the gateway's tests serve their remote from
// one process) has this agentferry's own models, through this one alone,
// once: a model that went that way twice or more (rem/rem/own/m1) isn't
// taken either. A list from a agentferry from before names nothing, and is
// taken as it was.

// MaxVia is the most agentferrys a model's way may pass through before a list
// is taken to loop through a agentferry from before agentferry_via, which
// stamps none of its own.
const MaxVia = 8

// Self is this run of agentferry's name in agentferry_via: random, made up once a
// run, and told only to a agentferry that asks for its list.
func Self() string {
	if s := selfForTest.Load(); s != nil {
		return *s
	}
	return self()
}

var self = sync.OnceValue(func() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
})

// selfForTest stands for Self while a test plays another agentferry
// (SetSelfForTest).
var selfForTest atomic.Pointer[string]

// SetSelfForTest has Self be s, for a test that plays several agentferrys
// in one process one after another, until the returned func puts it
// back.
func SetSelfForTest(s string) (restore func()) {
	was := selfForTest.Swap(&s)
	return func() { selfForTest.Store(was) }
}

// loops reports whether a model another agentferry lists by way of via leaves
// this agentferry and comes back to it.
func loops(via []string) bool {
	if len(via) > MaxVia {
		return true
	}
	if len(via) > 1 && slices.Contains(via, Self()) {
		return true
	}
	// a agentferry twice on one way is a loop through agentferrys this one may
	// not know by name (this agentferry restarted since, so its old name is
	// no longer Self)
	for i, v := range via {
		if slices.Contains(via[:i], v) {
			return true
		}
	}
	return false
}

// Loops reports whether what another agentferry passes on by way of via (a
// model's agentferry_via, a quota card's Via) leaves this agentferry and comes
// back to it, or has passed through more agentferrys than MaxVia.
func Loops(via []string) bool { return loops(via) }

// ViaHere is the agentferry_via a model goes out with in this agentferry's list
// to another: the way it came here by, when it came from another agentferry,
// then this one.
func ViaHere(came []string) []string {
	return append(slices.Clip(came), Self())
}

// ByGroup is what a agentferry's model list says serves one of its routing
// groups (agentferry_by, provider.Entry.ServedBy), where it names a provider
// for a model: the group, itself through a chain of agentferrys too.
const ByGroup = "routing group"

// RoutingGroup reports whether the model is a routing group of the agentferry
// whose list it came from, as that list said (agentferry_by), not as its id
// or name looks: a Remote agentferry's groups are drawn with the routing
// groups, not among its models' makers (maohy915 on X).
func (m Model) RoutingGroup() bool { return m.By == ByGroup }

// maxCards is the most member paths one routing group's agentferry_cards is
// read for: more is no list a group of anyone's has.
const maxCards = 64

// cardPaths is a list's agentferry_cards as kept: each a provider path of
// whole parts ("codex", "office/codex"), once, at most maxCards; any
// other value is no path. Never nil, as the list said them.
func cardPaths(said []string) []string {
	out := []string{}
	for _, c := range said {
		c = strings.TrimSpace(c)
		if c == "" || len(c) > 200 || slices.Contains(strings.Split(c, "/"), "") || slices.Contains(out, c) {
			continue
		}
		if out = append(out, c); len(out) == maxCards {
			break
		}
	}
	return out
}
