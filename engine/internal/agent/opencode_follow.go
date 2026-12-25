package agent

import (
	"encoding/json"
	"strings"

	"github.com/agentferry/agentferry/engine/internal/edit"
)

// The protocol an OpenCode client set for agentferry's provider stays (#10762,
// 7up6666 on X; #9777): OpenChamber's provider form writes the package it
// asks on, OpenAI Responses as providers.agentferry.package
// "aisdk:@ai-sdk/openai" (packages/web/server/lib/opencode/config-v2.js),
// and agentferry's next sync wrote its own @ai-sdk/openai-compatible back over
// it, and a provider.agentferry on Chat beside it. A package in the file that
// agentferry didn't write there is the client's (or the user's by hand), and
// agentferry's provider is written on its protocol: the variants in that
// protocol's words, no model with a package of its own, and the package as
// the file names it. A provider.agentferry or providers.agentferry agentferry writes
// beside it follows it too, in its own words. Only a protocol the gateway
// serves at the baseURL agentferry writes is followed: Chat Completions,
// Responses and Messages (openCodeAPIOfPackage); another package goes
// back to agentferry's.
//
// A protocol picked in OpenCode's row (opencode_protocol.go) is the user's
// word in agentferry, over the client's: the file is written on it. Unpicked,
// agentferry's own (each model's own for OpenCode 2, Chat for any other)
// applies where the client set none.
//
// Whether a package is agentferry's is told, as Pi's api is (pi_api_kept.go),
// by what agentferry last wanted at that key of that file, kept in the stash
// (openCodeWantedKey) as the package and whether a model there named its
// own (openCodeSig). With no record, a Chat package is agentferry's, which is
// all agentferry wrote there unpicked, and any other the client's. Where the
// models aren't in the file (OpenCode finds them through agentferry's plugin,
// opencode_discover.go), a Chat the client set can't be told from agentferry's
// each model's own, which the plugin then lists.

// ocPick is the protocol the client set at a key of an OpenCode config:
// api as openCodePackages has it, pkg the package as the file names it
// ("" where it follows the other key, in agentferry's words).
type ocPick struct{ api, pkg string }

// openCodeV1Key is agentferry's provider in OpenCode 1's words.
const openCodeV1Key = "provider." + agentferryID

// openCodeAPIOfPackage is the api an OpenCode provider package is asked
// on ("" Chat), as OpenCode 2 maps an AI SDK package to its own
// (packages/core/src/aisdk-native.ts) and OpenChamber 2.11 reads one
// (config-v2.js); served false for a package of another protocol, which
// the gateway doesn't serve at /v1.
func openCodeAPIOfPackage(pkg string) (api string, served bool) {
	switch strings.TrimPrefix(pkg, "aisdk:") {
	case "@ai-sdk/openai-compatible", "@opencode/ai/providers/openai-compatible", "@opencode/ai/providers/openai/chat":
		return "", true
	case "@ai-sdk/openai", "@opencode/ai/providers/openai", "@opencode/ai/providers/openai/responses",
		"@opencode/ai/providers/openai-compatible/responses", "@opencode/ai/providers/openai-compatible-responses":
		return openCodeResponses, true
	case "@ai-sdk/anthropic", "@opencode/ai/providers/anthropic", "@opencode/ai/providers/anthropic-compatible":
		return openCodeMessages, true
	}
	return "", false
}

// openCodeWantedKey is where the stash keeps what agentferry last wanted at
// key of the OpenCode config at path (openCodeSig).
func openCodeWantedKey(path, key string) string { return "opencode-package:" + path + ":" + key }

// openCodeSig is a provider's package, without "aisdk:", and "+each"
// where a model it lists names a package of its own.
func openCodeSig(pkg string, each bool) string {
	s := strings.TrimPrefix(pkg, "aisdk:")
	if each {
		s += "+each"
	}
	return s
}

// openCodeFileSig is the package agentferry's provider has at key of the
// OpenCode config at path (npm under provider, package under providers),
// its signature, and whether it lists models; ok false with none.
func openCodeFileSig(path, key string) (pkg, sig string, listed, ok bool) {
	raw, has := edit.GetJSONRaw(path, key)
	var b map[string]json.RawMessage
	if !has || json.Unmarshal([]byte(raw), &b) != nil || b == nil {
		return "", "", false, false
	}
	field := "package"
	if key == openCodeV1Key {
		field = "npm"
	}
	if json.Unmarshal(b[field], &pkg) != nil || pkg == "" {
		return "", "", false, false
	}
	var ms map[string]json.RawMessage
	json.Unmarshal(b["models"], &ms)
	each := false
	for _, m := range ms {
		var e struct {
			Package  string `json:"package"`
			Provider struct {
				NPM string `json:"npm"`
			} `json:"provider"`
		}
		if json.Unmarshal(m, &e) == nil && (e.Package != "" || e.Provider.NPM != "") {
			each = true
		}
	}
	return pkg, openCodeSig(pkg, each), len(ms) > 0, true
}

// openCodeBlockSig is the signature of agentferry's block, in OpenCode 1's
// words.
func openCodeBlockSig(block any) string {
	b, _ := block.(map[string]any)
	pkg, _ := b["package"].(string)
	if pkg == "" {
		pkg, _ = b["npm"].(string)
	}
	each := false
	ms, _ := b["models"].(orderedJSON)
	for _, p := range ms {
		if e, _ := p.v.(map[string]any); e != nil && e["provider"] != nil {
			each = true
		}
	}
	return openCodeSig(pkg, each)
}

// openCodeClientPick is the protocol the client set at key of the
// OpenCode config at path, ok false where the package there is agentferry's,
// or not one the gateway serves. bare: the models aren't agentferry's to
// write there, so whether one names its own package says nothing.
func openCodeClientPick(path, key string, bare bool) (ocPick, bool) {
	pkg, sig, listed, ok := openCodeFileSig(path, key)
	if !ok {
		return ocPick{}, false
	}
	api, served := openCodeAPIOfPackage(pkg)
	if !served {
		return ocPick{}, false
	}
	rec, known := stashShared()[openCodeWantedKey(path, key)]
	if !known || rec == "" {
		// agentferry has only written Chat there unpicked
		if api == "" {
			return ocPick{}, false
		}
		return ocPick{api: api, pkg: pkg}, true
	}
	if bare || !listed {
		sig, rec = strings.TrimSuffix(sig, "+each"), strings.TrimSuffix(rec, "+each")
	}
	if sig == rec {
		return ocPick{}, false
	}
	return ocPick{api: api, pkg: pkg}, true
}

// openCodeOnPick is agentferry's block for key on the protocol p: on(api) is
// agentferry's block, in OpenCode 1's words, on api (nil: block, as it is).
// Under provider, read by an OpenCode 1 too, Messages has Chat's variants:
// OpenCode 1 hands a variant to the package as its options, where
// Anthropic's thinking has other words, which isn't tried.
func openCodeOnPick(key string, p ocPick, on func(string) any, block func() any) any {
	var v any
	if on != nil {
		api := p.api
		if key == openCodeV1Key && api == openCodeMessages {
			api = ""
		}
		v = on(api)
	} else {
		v = block()
	}
	return openCodeWithPackage(v, key, p)
}

// openCodeWithPackage is block, agentferry's in OpenCode 1's words, with p's
// package, as the file names it where it does (package, which
// openCodeNative writes as it is, under providers), else agentferry's for its
// api.
func openCodeWithPackage(v any, key string, p ocPick) any {
	b, _ := v.(map[string]any)
	if b == nil {
		return v
	}
	npm := openCodePackages[p.api]
	if p.pkg != "" {
		npm = strings.TrimPrefix(p.pkg, "aisdk:")
		if key == openCodeNativeKey {
			b["package"] = p.pkg
		}
	}
	b["npm"] = npm
	return b
}

// clientPicks are the protocols the client set in the file, by key; none
// where one is picked in OpenCode's row.
func (f ocFile) clientPicks() map[string]ocPick {
	if f.fixed {
		return nil
	}
	picks := map[string]ocPick{}
	for _, key := range []string{openCodeV1Key, openCodeNativeKey} {
		if p, ok := openCodeClientPick(f.path, key, f.discover); ok {
			picks[key] = p
		}
	}
	return picks
}

// pickFor is the protocol agentferry's provider at key is written on: the
// client's there, else the one it set at the other key, which OpenCode 2
// reads first under providers.
func (f ocFile) pickFor(key string) (ocPick, bool) {
	if p, ok := f.picks[key]; ok {
		return p, true
	}
	for _, k := range []string{openCodeNativeKey, openCodeV1Key} {
		if p, ok := f.picks[k]; ok {
			return ocPick{api: p.api}, true
		}
	}
	return ocPick{}, false
}

// blockAt is the block agentferry writes at key, in OpenCode 1's words: on the
// client's protocol where it set one (pickFor), without models where the
// plugin lists them (bare).
func (f ocFile) blockAt(key string) func() any {
	block := f.block
	if p, ok := f.pickFor(key); ok {
		block = func() any { return openCodeOnPick(key, p, f.on, f.block) }
	}
	if f.bare {
		return withoutModels(block)
	}
	return block
}

// chamberAt is chamber for key, on the client's protocol as blockAt.
func (f ocFile) chamberAt(key string) any {
	if f.chamber == nil {
		return nil
	}
	p, ok := f.pickFor(key)
	if !ok {
		return f.chamber()
	}
	if f.chamberOn != nil {
		api := p.api
		if key == openCodeV1Key && api == openCodeMessages {
			api = ""
		}
		v := f.chamberOn(api)
		if v == nil {
			return nil
		}
		return openCodeWithPackage(v, key, p)
	}
	v := f.chamber()
	if v == nil {
		return nil
	}
	return openCodeWithPackage(v, key, p)
}

// recordWanted keeps, for each key the file has agentferry's provider at,
// what agentferry wanted there: where the client set the protocol, what agentferry
// would have written (kept as it was when there is a record), else what it
// wrote.
func (f ocFile) recordWanted() {
	put := map[string]string{}
	for _, key := range []string{openCodeV1Key, openCodeNativeKey} {
		_, sig, _, ok := openCodeFileSig(f.path, key)
		if !ok {
			continue
		}
		k := openCodeWantedKey(f.path, key)
		have := stashShared()[k]
		if _, client := f.picks[key]; client {
			if have != "" {
				continue
			}
			sig = openCodeBlockSig(f.block())
		}
		if sig != have {
			put[k] = sig
		}
	}
	if len(put) > 0 {
		stash(put)
	}
}

// openCodeFollowed is agentferry's provider, on(api) on api, for an OpenCode
// config agentferry keeps itself (Air's agentferry-opencode.json), under provider
// alone, where agentferry has only written Chat: on the protocol the file
// names, where the user set another one the gateway serves.
func openCodeFollowed(path string, on func(api string) any) func() any {
	return func() any {
		p, ok := openCodeClientPick(path, openCodeV1Key, false)
		if !ok {
			return on("")
		}
		return openCodeOnPick(openCodeV1Key, p, on, nil)
	}
}
