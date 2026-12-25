package projectfork

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/agentferry/agentferry/engine/internal/library"
)

func stepsPath(dir string) string {
	return filepath.Join(dir, ".agentferry", "steps.json")
}

func loadSteps(dir string) []Step {
	b, err := os.ReadFile(stepsPath(dir))
	if err != nil {
		return nil
	}
	var steps []Step
	if json.Unmarshal(b, &steps) != nil {
		return nil
	}
	return steps
}

func saveSteps(dir string, steps []Step) error {
	if len(steps) == 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(stepsPath(dir)), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(steps, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(stepsPath(dir), append(b, '\n'), 0o644)
}

// retryStep runs one named step again and leaves the others as they were.
func retryStep(r Request, carry func(Relay) (Session, error)) (Applied, error) {
	steps := loadSteps(r.Dir)
	if len(steps) != 6 {
		steps = ferrySteps("", false, "")
	}
	var note string
	var err error
	var restart bool
	switch r.Retry {
	case "preview":
		_, err = Plan(Request{Dir: r.Dir, From: r.From, To: r.To, Home: r.Home, Seed: r.Seed})
	case "write", "stamp":
		err = restamp(r)
	case "list":
		var official *Official
		official, note, err = registerOfficial(r)
		if err == nil {
			err = confirmList(r)
		}
		if err == nil && r.To == "claude-desktop" && official != nil {
			restart = true
		}
	case "readback":
		err = confirmList(r)
	case "sessions":
		var carried []Session
		var tally Tally
		carried, tally, err = carrySessions(r, carry)
		if err == nil && tally.Failed > 0 {
			err = errors.New(strings.Join(tally.Reasons, "; "))
		}
		restart = err == nil && r.To == "claude-desktop" && len(carried) > 0
	default:
		return Applied{}, fmt.Errorf("unknown step %s", r.Retry)
	}
	if note != "" && err == nil {
		err = errors.New(note)
	}
	for i := range steps {
		if steps[i].Name != r.Retry && !(r.Retry == "list" && steps[i].Name == "readback") {
			continue
		}
		steps[i].Done = err == nil
		if err != nil {
			steps[i].Note = err.Error()
		} else {
			steps[i].Note = ""
		}
	}
	_ = saveSteps(r.Dir, steps)
	out := Applied{Result: Result{Dir: r.Dir, From: r.From, To: r.To}, Steps: steps, Restart: restart}
	return out, err
}

func confirmList(r Request) error {
	if !HasOfficialList(r.To) {
		_, note, err := readFolderProject(r)
		if err != nil {
			return err
		}
		if note != "" {
			return errors.New(note)
		}
		return nil
	}
	listed, err := ReadOfficial(r.Home, r.To)
	if err != nil {
		return err
	}
	if !officialHas(listed, r.Dir) {
		return errors.New("the target agent's project list does not show this folder")
	}
	// A retry of the readback step checks the agent's own lists again,
	// not only the file written by the ferry.
	read, err := nativeVisible(r.Home, r.To, r.Dir, nil)
	if err != nil {
		return err
	}
	if read.verdict != nativeConfirmed {
		return errors.New(nativeNotes(&Official{Native: read.verdict, Notes: read.notes}))
	}
	return nil
}

// restamp puts the loop mark on the target instruction file when a retry
// finds it missing. A file that already has the mark is left as it is.
func restamp(r Request) error {
	rel := library.ProjectInstrShown(r.Dir, r.To)
	if rel == "" {
		return errors.New(ProjectFerry(r.To, false).Why)
	}
	path := filepath.Join(r.Dir, filepath.FromSlash(rel))
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if Marked(string(b)) {
		return nil
	}
	return os.WriteFile(path, []byte(Stamp(string(b))), 0o644)
}
