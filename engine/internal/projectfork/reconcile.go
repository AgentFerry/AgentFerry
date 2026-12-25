package projectfork

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/agentferry/agentferry/engine/internal/sessions"
)

// reconcileFerry counts a ferry back from the target: what was written and
// how many conversations the target's own store lists in the folder now
// (F-281). A shortfall is named per conversation, never rounded away.
func reconcileFerry(r Request, carried []Session, tally Tally) *Reconcile {
	if !sessions.CanTakeConversation(r.To) && !r.Project {
		return nil
	}
	rec := &Reconcile{
		Source:     tally.Source,
		Importable: tally.Written + tally.Skipped,
		Ok:         true,
	}
	if !sessions.CanTakeConversation(r.To) {
		rec.Importable = 0
		rec.Ok = tally.Failed == 0
		if tally.Failed > 0 {
			rec.Note = fmt.Sprintf("%d conversation(s) could not be written into %s", tally.Failed, r.To)
		}
		return rec
	}
	defer sessions.OneListing()()
	have := map[string]bool{}
	list := sessions.List(sessions.All)
	for _, s := range list {
		if !sameProjectPath(s.Cwd, r.Dir) {
			continue
		}
		a := s.Agent
		if s.App != "" {
			a = s.App
		}
		if a != r.To {
			continue
		}
		have[s.ID] = true
		rec.Target++
	}
	for _, c := range carried {
		if c.ID == "" || !have[c.ID] {
			rec.Missing = append(rec.Missing, c.Source)
		}
	}
	if len(rec.Missing) > 0 || tally.Failed > 0 {
		rec.Ok = false
		rec.Note = fmt.Sprintf("%s lists %d conversation(s) in this folder; %d could not be confirmed", r.To, rec.Target, len(rec.Missing)+tally.Failed)
	}
	return rec
}

// FerriedIDs are the target conversation ids an earlier ferry wrote into
// dir for agent to. They are not offered as a ferry source back (F-307):
// a scan reads them, and they never loop back as new.
func FerriedIDs(dir, agent string) map[string]bool {
	out := map[string]bool{}
	root := filepath.Join(dir, filepath.FromSlash(forksDir))
	es, err := os.ReadDir(root)
	if err != nil {
		return out
	}
	for _, e := range es {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		m, err := readManifest(filepath.Join(root, e.Name()))
		if err != nil || m == nil || m.To != agent {
			continue
		}
		for _, c := range m.Carried {
			a := c.Agent
			if a == "" {
				a = m.To
			}
			if a == agent && c.ID != "" {
				out[c.ID] = true
			}
		}
	}
	return out
}
