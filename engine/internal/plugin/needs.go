package plugin

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/agentferry/agentferry/engine/internal/update"
)

// AgentFerryVersion is the version the plugin gate compares engines.magpie
// against, set at start (cli.Main); "dev", a build from source, takes every
// plugin.
var AgentFerryVersion = "dev"

// MagpieCompatVersion is the Magpie release this engine is level with
// (engine/UPSTREAM). Community plugins gate on engines.magpie and write
// Magpie's own 0.1.<build> numbers (">=0.1.5217"); AgentFerry's release
// numbers are unrelated and smaller, so without this floor every plugin that
// names one would be refused as needing a newer engine.
const MagpieCompatVersion = "0.1.6127"

// PluginVersion is v as the plugin gate should see it: v itself when it is a
// build from source or at least MagpieCompatVersion, else that floor. The
// version commands and every other use keep the build's own v.
func PluginVersion(v string) string {
	if !update.Released(v) || update.Newer(v, MagpieCompatVersion) {
		return v
	}
	return MagpieCompatVersion
}

// needsOf is the lowest agentferry a package.json's engines.magpie names:
// ">=0.1.5217" (the form the community's plugins write), "" for none or
// any other form, which nothing is held back for.
func needsOf(engine string) string {
	v, ok := strings.CutPrefix(strings.TrimSpace(engine), ">=")
	if !ok {
		return ""
	}
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if strings.ContainsAny(v, " <>|^~*") || !update.Released(v) {
		return ""
	}
	return v
}

// engineAgentFerry is engines.magpie of a package.json's engines, "" when it
// names none or isn't an object of strings.
func engineAgentFerry(raw json.RawMessage) string {
	var e struct {
		Magpie     string `json:"magpie"`
		AgentFerry string `json:"agentferry"`
	}
	if json.Unmarshal(raw, &e) != nil {
		return ""
	}
	if e.Magpie != "" {
		return e.Magpie
	}
	return e.AgentFerry
}

// tooNew is the agentferry the version of pkg npm told last as its newest
// needs, when that is newer than this one; "" when it runs here or isn't
// known. Nothing is asked: npm's last answer (an update's look, Discover,
// newestOf) is read. A agentferry isn't updated with its plugins everywhere
// (a Docker image, a server's `agentferry serve`), so the hourly update
// brought a plugin that needs a newer agentferry onto one that can't run it
// (earayu on X: agy-tui 0.1.11, needing 0.1.5217, on a server's older
// agentferry, every request with tools refused).
func tooNew(pkg, version string) string {
	if !update.Released(AgentFerryVersion) {
		return ""
	}
	npmMu.Lock()
	e, ok := npmCached()[pkg]
	npmMu.Unlock()
	if !ok || e.Info.Version == "" || (version != "" && e.Info.Version != version) {
		return ""
	}
	return newerThanThis(e.Info.Needs)
}

// newerThanThis is needs when it is a agentferry newer than this one, else "".
func newerThanThis(needs string) string {
	if needs == "" || !update.Released(AgentFerryVersion) || !update.Newer(needs, AgentFerryVersion) {
		return ""
	}
	return needs
}

// NeedsAgentFerryError is a plugin version refused for needing a newer
// agentferry than this one.
type NeedsAgentFerryError struct {
	Package, Version, Needs, Have string
}

func (e *NeedsAgentFerryError) Error() string {
	v := e.Version
	if v == "" {
		v = "its newest version"
	}
	return fmt.Sprintf("%s %s needs agentferry %s or newer, and this agentferry is %s: update agentferry first", e.Package, v, e.Needs, e.Have)
}

// refuseTooNew is the error for installing pkg at version ("" for its
// newest) when npm's newest is that version and needs a newer agentferry.
func refuseTooNew(pkg, version string) error {
	if needs := tooNew(pkg, version); needs != "" {
		if version == "" {
			npmMu.Lock()
			version = npmCached()[pkg].Info.Version
			npmMu.Unlock()
		}
		return &NeedsAgentFerryError{Package: pkg, Version: version, Needs: needs, Have: AgentFerryVersion}
	}
	return nil
}

// refuseLatestTooNew is refuseTooNew for an npm spec that installs the
// newest version (name@latest); one naming a version or range is the
// user's choice and goes as it says.
func refuseLatestTooNew(spec string) error {
	if IsPath(spec) || IsGit(spec) {
		return nil
	}
	if v := strings.TrimPrefix(spec, Name(spec)); v != "" && v != "@latest" {
		return nil
	}
	return refuseTooNew(Name(spec), "")
}
