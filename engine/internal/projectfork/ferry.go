package projectfork

import (
	"errors"
	"fmt"
	"strings"
)

// LoopMark is written into a file this program ferried, so a later scan
// does not treat that copy as a new conversation to ferry back.
const LoopMark = "agentferry-ferry"

// Stamp adds the loop mark once. A second stamp does not add another.
func Stamp(body string) string {
	if Marked(body) {
		return body
	}
	if body != "" && !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	return body + "<!-- " + LoopMark + " -->\n"
}

// Marked says body already came from a ferry.
func Marked(body string) bool {
	return strings.Contains(body, LoopMark)
}

// Tally is the count after a ferry: source N, written M, skipped K, failed F.
// A difference from the source needs a reason.
type Tally struct {
	Source  int      `json:"source"`
	Written int      `json:"written"`
	Skipped int      `json:"skipped"`
	Failed  int      `json:"failed"`
	Reasons []string `json:"reasons,omitempty"`
}

// Balanced reports whether the four counts add up and a gap has a reason.
func (t Tally) Balanced() error {
	if t.Source != t.Written+t.Skipped+t.Failed {
		return fmt.Errorf("source %d is not written %d + skipped %d + failed %d", t.Source, t.Written, t.Skipped, t.Failed)
	}
	if t.Source != t.Written && len(t.Reasons) == 0 {
		return errors.New("a session that was not written needs a reason")
	}
	return nil
}

// FerryCap says whether an agent can receive a project. When it cannot,
// Why is the sentence the page shows instead of a success.
type FerryCap struct {
	Agent   string `json:"agent"`
	Project bool   `json:"project"`
	Why     string `json:"why,omitempty"`
}

// ProjectFerry is the project-level column of the capability table.
// canWrite is whether agentferry knows a project file that agent reads.
func ProjectFerry(agent string, canWrite bool) FerryCap {
	if canWrite {
		return FerryCap{Agent: agent, Project: true}
	}
	return FerryCap{Agent: agent, Why: "this agent has no project file agentferry can write, so a project ferry is not offered"}
}
