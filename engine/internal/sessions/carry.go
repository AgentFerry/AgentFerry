package sessions

// Carrying a session on in another agent (#845): only where that agent reads
// the session's own file as it is, so nothing is converted, and the file is
// left as it was.
//
// oh-my-pi grew from Pi and reads Pi's sessions: `omp --fork <file>` loads a
// Pi session (its version-3 entries, messages, tool calls and results,
// thinking; the model from its assistant messages, as omp names models
// provider/id) and writes a new omp session from it, the Pi file untouched.
// The other way Pi can't: it opens a file only when its first line is the
// session header, and omp's first line is its title, so an omp session is
// converted for Pi. Claude Code's, Codex's, OpenCode's, Grok Build's, Pi's
// and omp's sessions are converted for each other (carry_convert.go), and
// Raft's, Cindy's and Qoder's for them. Plain claude and claude-agentferry
// read each other's as they are (carry_claude.go).

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/agentferry/agentferry/engine/internal/proc"
)

// Carry is another agent a session can be carried on in, and the shell
// line that does it in the session's folder. A Convert one has no line
// yet: the session is converted into a new one of that agent's when the
// user asks (CarryOver, carry_convert.go), and the line opens that.
type Carry struct {
	Agent   string `json:"agent"`
	Command string `json:"command,omitempty"`
	Convert bool   `json:"convert,omitempty"`
}

// ompThere says whether oh-my-pi is installed: its command, or its folder.
// A var so tests can say.
var ompThere = func() bool {
	if _, err := proc.Look("omp"); err == nil {
		return true
	}
	_, err := os.Stat(OmpDir())
	return err == nil
}

// carries are the other agents a session can be carried on in.
func carries(s Session) []Carry {
	if s.WSL != "" || s.Path == "" || s.Gateway {
		return nil
	}
	// Crew can only be copied, never resumed in place. The desktop
	// asks for a project at conversion time if Crew saved none.
	if s.Agent == "kirocrew" {
		if !s.crewHasPrompt {
			return nil
		}
	} else if s.Cwd == "" {
		return nil
	}
	// plain claude's and claude-agentferry's the same file (carry_claude.go)
	out := claudeCarry(s)
	// A read-only row kept for its conversation (a Hermes or Alma
	// database row, an app's live store) has no file a command could open
	// again in place, but the conversation can still be converted. A
	// read-only Claude session keeps only claudeCarry's own carry.
	if s.Agent != "kirocrew" && s.ReadOnly {
		out = claudeCarry(s)
	}
	// Raft's and Cindy's agents keep Pi's own files; a session read from an
	// app's live store has no file a command could open again, so it gets
	// conversions only (below).
	if !s.ReadOnly && (s.Agent == "pi" || s.Agent == "raft" || s.Agent == "cindy") && ompThere() {
		out = append(out, Carry{Agent: "omp", Command: inFolder(s.Cwd, "omp --fork "+argQuote(s.Path))})
	}
	tos := convertsTo[s.Agent]
	if tos == nil && HasTranscript(s.Agent) {
		tos = genericCarryTargets(s.Agent)
	}
	// A read-only session — Hermes's and Alma's database rows, an app's own
	// store — can still be converted: the copy is written as the target's
	// own session and the source is only read. One with no readable
	// conversation has nothing to carry.
	if s.ReadOnly && !HasTranscript(s.Agent) {
		tos = nil
	}
	for _, to := range tos {
		if agentThere(to) {
			out = append(out, Carry{Agent: to, Convert: true})
		}
	}
	return out
}

// CarryTargets are the agents a conversation taken from a server can be
// written into here: a conversion target installed on this computer, in the
// order they are offered.
func CarryTargets() []string {
	var out []string
	for _, to := range []string{"claude", "codex", "grok", "pi", "omp"} {
		if agentThere(to) {
			out = append(out, to)
		}
	}
	return out
}

// inFolder is a shell line running run in the folder cwd.
func inFolder(cwd, run string) string {
	if runtime.GOOS == "windows" {
		return "Set-Location -LiteralPath " + argQuote(cwd) + "; " + run
	}
	return "cd " + argQuote(cwd) + " && " + run
}

// argQuote is s as one argument of this system's shell.
func argQuote(s string) string {
	if runtime.GOOS == "windows" {
		return "'" + strings.ReplaceAll(s, "'", "''") + "'"
	}
	return shellQuote(s)
}

// FerryFingerprint is a session's summary for an incremental ferry: its
// message count, an id for the last message, and a hash of the words. Two
// reads of an unchanged session give the same tuple; a continued session
// changes the count and the hash; a rename alone changes neither.
func FerryFingerprint(s Session) (messages int, lastID, rev string) {
	tr, err := TranscriptOf(s)
	if err != nil {
		return 0, "", ""
	}
	messages = len(tr.Parts)
	h := sha256.New()
	for _, p := range tr.Parts {
		fmt.Fprintf(h, "%s\t%s\t%s\t%s\t%s\n", p.Role, p.Kind, p.At, p.Text, p.Args)
	}
	if messages > 0 {
		last := tr.Parts[messages-1]
		b := sha256.Sum256([]byte(last.Role + "\t" + last.Kind + "\t" + last.At + "\t" + last.Text + "\t" + last.Args))
		lastID = hex.EncodeToString(b[:8])
	}
	sum := h.Sum(nil)
	return messages, lastID, hex.EncodeToString(sum[:16])
}
