package gateway

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"

	"github.com/agentferry/agentferry/engine/internal/provider"
)

// A Remote agentferry searches the web for the models it serves as it would
// for its own agents: by the model's provider, when that searches by
// itself, else with its own searcher. Its list says which of the two for
// each model (web_search: "native" or "agentferry"), and a web search offered
// to one of them goes to it as it was offered rather than being run here
// with this agentferry's searcher (Player on Discord: remoteAgentFerry/glm-5.3's
// searches went to another model). Only a model it searches by itself,
// natively, is one this agentferry may search with for its other models: a
// search agentferry runs for another model is marked (SearchingHeader), and
// the other agentferry runs no searcher of its own for it, so two agentferrys
// that each name the other never ask each other in turn.

// SearchingHeader marks a request a agentferry made to search for another
// model, to a remote agentferry, which then searches only by the model itself.
const SearchingHeader = "X-Agentferry-Searching"

// Web search as a Remote agentferry's list says it.
const (
	searchNative     = "native"
	searchAgentFerry = "agentferry"
)

type remoteSearchKey struct {
	id, key, chat, responses, anthropic, gemini string
}

type remoteSearchIndex struct {
	byModel   map[string]string
	anyNative bool
}

// remoteSearchKept caches each Remote agentferry's per-model WebSearch capability
// per provider.StampNow (with singleflight), avoiding O(N²) p.Available()
// rebuilds across Searchers(), smallCandsOf(), and /v1/models (#10997).
var remoteSearchKept stamped[remoteSearchKey, remoteSearchIndex]

// remoteSearchBuilds counts how many times a Remote agentferry's search index was
// built from p.Available(), for tests verifying O(1) rebuilds per stamp.
var remoteSearchBuilds atomic.Int64

func remoteSearchOf(p provider.Provider) remoteSearchIndex {
	k := remoteSearchKey{
		id:        p.ID,
		key:       p.Key,
		chat:      p.Chat,
		responses: p.Responses,
		anthropic: p.Anthropic,
		gemini:    p.Gemini,
	}
	return remoteSearchKept.get(k, func() remoteSearchIndex {
		remoteSearchBuilds.Add(1)
		avail := p.Available()
		idx := remoteSearchIndex{byModel: make(map[string]string)}
		for _, m := range avail {
			if m.WebSearch == "" {
				continue
			}
			if _, ok := idx.byModel[m.ID]; !ok {
				idx.byModel[m.ID] = m.WebSearch
			}
			if m.WebSearch == searchNative {
				idx.anyNative = true
			}
		}
		return idx
	})
}

// remoteSearch is how a Remote agentferry says it searches the web for model,
// "" for another provider or a model it doesn't.
func remoteSearch(p provider.Provider, model string) string {
	if !p.IsRemoteAgentFerry() {
		return ""
	}
	return remoteSearchOf(p).byModel[model]
}

// remoteSearchesAny is whether a Remote agentferry searches natively for any
// of its models, which makes it one this agentferry may search with.
func remoteSearchesAny(p provider.Provider) bool {
	return p.IsRemoteAgentFerry() && remoteSearchOf(p).anyNative
}

// searchableModel is a model of p that agentferry may search with: a Gemini
// on a Google sign-in, one a Remote agentferry searches natively for, one of
// searchModels or a plugin marks that searches by itself (partSearcher),
// any other
// provider's.
func searchableModel(p provider.Provider, model string) bool {
	switch {
	case googleAccount(p), geminiKeySearches(p):
		return searchModel(model)
	case p.IsRemoteAgentFerry():
		return remoteSearch(p, model) == searchNative
	case partSearcher(p):
		return searchesAlone(p, model)
	}
	return true
}

// webSearchOf is what this agentferry's list tells another agentferry of how it
// searches for e (remoteSearch): agentferry is whether it has a searcher.
// Native is every model this agentferry would itself search with by the
// model alone (searchRank's searchers, each with its own models): the
// other agentferry's search comes marked (SearchingHeader), so only the
// model's own search answers it. A Claude subscription (Claude Code's
// WebSearch, as for this agentferry's own searches) and a plugin's model it
// marks as one that searches were left at "agentferry", so another agentferry
// could pick none of them to search with (#7475); an AI Studio key's
// image models were said to search, which googleSearch doesn't do for
// them.
func webSearchOf(e provider.Entry, agentferry bool) string {
	p := *e.Provider
	// one that acts only when asked (agy-cli) is never another agentferry's
	// to pick by itself (searchRank)
	if e.Group == "" && !askedOnlySearcher(p) {
		if p.IsRemoteAgentFerry() && remoteSearch(p, e.Model) == searchNative || codeAssistSearches(p, provider.CodeAssist, e.Model) ||
			claudeAccount(p) || pluginSearches(p, e.Model) {
			return searchNative
		}
		for _, proto := range p.Speaks() {
			if proto == provider.Gemini && geminiKeySearches(p) {
				// googleSearch is Gemini's own (searchesFor): an image
				// model on the key searches for nothing
				if searchModel(e.Model) {
					return searchNative
				}
				continue
			}
			if proto == provider.Chat && chatPluginSearches(p) {
				// never another agentferry's searcher for other models
				continue
			}
			if searchesItself(p, proto) || modelSearches(p, proto, e.Model) {
				return searchNative
			}
		}
	}
	if agentferry || searchesOwn(p) || chatPluginSearches(p) {
		return searchAgentFerry
	}
	return ""
}

// claudeAccount is a Claude subscription's sign-in, whose Claude Code runs
// a search offered to it with its own WebSearch (claudeCLIArgs): the
// searcher agentferry picks first (searchRank).
func claudeAccount(p provider.Provider) bool {
	return p.Account != nil && p.Account.Agent == "claude"
}

// markSearching marks a request to a remote agentferry made for a search.
func markSearching(ctx context.Context, req *http.Request) {
	if searching(ctx) {
		req.Header.Set(SearchingHeader, "1")
	}
}

// searchingFrom is whether a request is a search another agentferry made.
func searchingFrom(r *http.Request) bool {
	return strings.HasPrefix(r.Header.Get("User-Agent"), "agentferry/") && r.Header.Get(SearchingHeader) != ""
}
