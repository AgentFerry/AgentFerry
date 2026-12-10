package agent

import (
	"os"

	"github.com/agentferry/agentferry/engine/internal/edit"
	"github.com/agentferry/agentferry/engine/internal/lazyre"
)

// piAgentFerryExt matches a Pi package source for the pi-agentferry extension:
// npm:pi-agentferry, npm:pi-agentferry@0.1.6, or a path or git source ending in it.
var piAgentFerryExt = lazyre.New(`(^|[:/\\])pi-agentferry(@[^/\\]*)?(#.*)?$`)

// piAgentFerryInstalled says Pi's settings.json lists the pi-agentferry extension
// in "packages". It serves provider "agentferry" from agentferry's live catalog,
// and warns at every start while models.json also names providers.agentferry:
// that block gives every model one baseUrl and a frozen list. A settings
// file that can't be read is unknown, so not installed.
func piAgentFerryInstalled(settings string) bool {
	return piPackageListed(settings, piAgentFerryExt.MatchString)
}

// dropPiBlock takes agentferry's own providers.agentferry out of models.json, the
// rest of the file as it was, after keeping a copy of the file beside it
// (models.json.before-pi-agentferry, the first one kept). off is wiringOff for
// the block: "" says it points at this gateway with agentferry's key, so it is
// agentferry's; any other block is the user's and stays.
func dropPiBlock(modelsPath string, off func() string) error {
	if _, has := edit.GetJSON(modelsPath, "providers."+agentferryID); !has || off() != "" {
		return nil
	}
	if raw, err := os.ReadFile(modelsPath); err == nil {
		if _, e := os.Stat(modelsPath + ".before-pi-agentferry"); e != nil {
			if err := edit.WriteAtomic(modelsPath+".before-pi-agentferry", raw); err != nil {
				return err
			}
		}
	}
	return edit.DelJSON(modelsPath, "providers."+agentferryID)
}
