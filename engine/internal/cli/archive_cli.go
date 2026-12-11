package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	arch "github.com/agentferry/agentferry/engine/internal/archive"
	"github.com/agentferry/agentferry/engine/internal/archiveclient"
	"github.com/agentferry/agentferry/engine/internal/edit"
	"github.com/agentferry/agentferry/engine/internal/provider"
	"github.com/agentferry/agentferry/engine/internal/redact"
	"github.com/agentferry/agentferry/engine/internal/sessions"
	"github.com/agentferry/agentferry/engine/internal/settings"
)

const archiveUsage = `usage:
  agentferry archive push [--remote <id>] [--agent <id>] [--days N] [--all] [--dry-run] [--no-redact]
  agentferry archive list [--remote <id>] [--agent <id>] [--json]
  agentferry archive pull <agent>:<id> [--remote <id>] [--out <folder>]
  agentferry archive rm <agent>:<id> [--remote <id>]
  agentferry archive users [--remote <id>]
  agentferry archive status

The conversation archive of a server you run yourself (Docker, a home
server): every computer pushes the sessions of its agents to it, in a folder
for each user and one for each agent, and reads back what the user's other
computers pushed. The server is a Remote agentferry provider (Providers →
Add provider → Remote agentferry); with only one, --remote may be left out.

push sends the sessions whose conversation changed since this computer last
pushed them; --all sends every one again, --dry-run only says what it would
send. A push is redacted (API keys, tokens and passwords taken out) unless
--no-redact. Only the agents Settings › Sessions lets agentferry read are
pushed: agentferry sessions read on all.

The same server shares its Library — its skills, prompts and MCP servers —
with the computers through the Remote agentferry provider's switches, so a
skill made there is on every computer, and a conversation pushed from one is
read on all of them.`

// archiveCmd: `agentferry archive …` — the conversation archive on a server
// the user runs (internal/archive, provider.RemoteSend).
func archiveCmd(args []string) error {
	if len(args) < 2 {
		fmt.Print(archiveUsage)
		return nil
	}
	sub, rest := args[1], args[2:]
	f, err := parseArchiveFlags(rest)
	if err != nil {
		return err
	}
	switch sub {
	case "push":
		return archivePushCmd(f)
	case "list", "ls":
		return archiveListCmd(f)
	case "pull", "get":
		return archivePullCmd(f)
	case "rm", "delete":
		return archiveRmCmd(f)
	case "users", "folders":
		return archiveUsersCmd(f)
	case "status":
		return archiveStatusCmd(f)
	case "help", "-h", "--help":
		fmt.Print(archiveUsage)
		return nil
	}
	return fmt.Errorf("unknown archive command %q\n\n%s", sub, archiveUsage)
}

type archiveFlags struct {
	remote, agent, out string
	days               int
	all, dryRun        bool
	noRedact, asJSON   bool
	args               []string
}

func parseArchiveFlags(args []string) (*archiveFlags, error) {
	f := &archiveFlags{}
	value := func(i *int, name, inline string) (string, error) {
		if inline != "" {
			return inline, nil
		}
		if *i+1 >= len(args) {
			return "", fmt.Errorf("%s needs a value\n\n%s", name, archiveUsage)
		}
		*i++
		return args[*i], nil
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") || a == "-" {
			f.args = append(f.args, a)
			continue
		}
		name, inline, _ := strings.Cut(strings.TrimLeft(a, "-"), "=")
		switch name {
		case "remote":
			v, err := value(&i, "--remote", inline)
			if err != nil {
				return nil, err
			}
			f.remote = v
		case "agent":
			v, err := value(&i, "--agent", inline)
			if err != nil {
				return nil, err
			}
			f.agent = v
		case "out", "output":
			v, err := value(&i, "--out", inline)
			if err != nil {
				return nil, err
			}
			f.out = v
		case "days":
			v, err := value(&i, "--days", inline)
			if err != nil {
				return nil, err
			}
			n, err := strconv.Atoi(v)
			if err != nil || n <= 0 {
				return nil, fmt.Errorf("--days takes a number of days, not %q", v)
			}
			f.days = n
		case "all":
			f.all = true
		case "dry-run":
			f.dryRun = true
		case "no-redact":
			f.noRedact = true
		case "json":
			f.asJSON = true
		default:
			return nil, fmt.Errorf("unknown flag --%s\n\n%s", name, archiveUsage)
		}
	}
	return f, nil
}

// archiveRemote is the Remote agentferry a command uses: --remote's id, or
// the only one this computer has.
func archiveRemote(want string) (string, error) {
	if want != "" {
		return want, nil
	}
	hubs, err := provider.RemoteHubs()
	if err != nil {
		return "", err
	}
	switch len(hubs) {
	case 0:
		return "", errors.New("no Remote agentferry is set up: add one in Providers → Add provider → Remote agentferry (its address and a gateway key), or pass --remote <id>")
	case 1:
		return hubs[0].ID, nil
	}
	ids := make([]string, len(hubs))
	for i, h := range hubs {
		ids[i] = h.ID
	}
	slices.Sort(ids)
	return "", fmt.Errorf("several Remote agentferrys are set up: name one with --remote %s", strings.Join(ids, "|"))
}

// pushState is what this computer last pushed where:
// archive-push.json, keyed <remote>\n<agent>:<id>, by the conversation's hash.
type pushState struct {
	Pushed map[string]string `json:"pushed,omitempty"`
}

func pushStatePath() string { return filepath.Join(settings.Dir(), "archive-push.json") }

func loadPushState() pushState {
	st := pushState{Pushed: map[string]string{}}
	b, err := os.ReadFile(pushStatePath())
	if err == nil {
		json.Unmarshal(b, &st)
	}
	if st.Pushed == nil {
		st.Pushed = map[string]string{}
	}
	return st
}

func savePushState(st pushState) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(settings.Dir(), 0o700); err != nil {
		return err
	}
	if err := edit.WriteAtomic(pushStatePath(), append(b, '\n')); err != nil {
		return err
	}
	return os.Chmod(pushStatePath(), 0o600)
}

func archivePushCmd(f *archiveFlags) error {
	remote, err := archiveRemote(f.remote)
	if err != nil {
		return err
	}
	if r := sessions.SettleReads(); !r.Asked {
		return errors.New(notAskedLine)
	}
	host, _ := os.Hostname()
	since := time.Time{}
	if f.days > 0 {
		since = time.Now().AddDate(0, 0, -f.days)
	}
	state := loadPushState()
	ctx := context.Background()
	var sent, added, unchanged, skipped, failed, bytes int64
	var firstErr error
	for _, s := range sessions.List(sessions.All) {
		if f.agent != "" && s.Agent != f.agent || !since.IsZero() && s.Last.Before(since) {
			continue
		}
		if !sessions.Reads(s.Agent) || !sessions.HasTranscript(s.Agent) || s.Path == "" {
			skipped++
			continue
		}
		tr, err := sessions.TranscriptOf(s)
		if err != nil || len(tr.Parts) == 0 {
			skipped++
			continue
		}
		a := arch.Session{
			Version: arch.Version, Agent: s.Agent, ID: s.ID, Title: s.Title, Cwd: s.Cwd,
			Start: s.Start, Last: s.Last, Turns: tr.Turns, Cut: tr.Cut, Parts: tr.Parts,
			Source: host, Redacted: !f.noRedact,
		}
		if !f.noRedact {
			scrubSession(&a)
		}
		key := remote + "\n" + s.Agent + ":" + s.ID
		hash := arch.Sum(a)
		if !f.all && state.Pushed[key] == hash {
			unchanged++
			continue
		}
		size := 0
		for _, p := range a.Parts {
			size += len(p.Text)
		}
		if f.dryRun {
			sent++
			fmt.Printf("would push %s:%s · %s · %d messages · %s\n", s.Agent, s.ID, orDash(s.Title), len(a.Parts), humanBytes(int64(size)))
			continue
		}
		meta, isNew, err := archiveclient.Push(ctx, remote, a)
		if err != nil {
			failed++
			fmt.Printf("✗ %s:%s · %v\n", s.Agent, s.ID, err)
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		state.Pushed[key] = hash
		if err := savePushState(state); err != nil {
			return err
		}
		sent++
		if isNew {
			added++
			fmt.Printf("✓ %s:%s · %s · %d messages · %s\n", s.Agent, s.ID, orDash(s.Title), meta.Parts, humanBytes(meta.Bytes))
			bytes += meta.Bytes
		} else {
			unchanged++
		}
	}
	switch {
	case f.dryRun:
		fmt.Printf("\n%d would be pushed, %d unchanged, %d skipped.\n", sent, unchanged, skipped)
	case sent == 0 && unchanged == 0 && skipped == 0:
		fmt.Println("Nothing to push: no session of an agent agentferry may read was found.")
	default:
		fmt.Printf("\n%d pushed (%d new, %s), %d unchanged, %d skipped", sent, added, humanBytes(bytes), unchanged, skipped)
		if failed > 0 {
			fmt.Printf(", %d failed", failed)
		}
		fmt.Printf(".\nRemote agentferry: %s\n", remote)
	}
	return firstErr
}

// scrubSession takes the secrets out of what a push sends: the title and
// each message's text. A name of a tool is no secret.
func scrubSession(s *arch.Session) {
	s.Title = redact.Scrub(s.Title)
	for i := range s.Parts {
		s.Parts[i].Text = redact.Scrub(s.Parts[i].Text)
	}
}

func archiveListCmd(f *archiveFlags) error {
	remote, err := archiveRemote(f.remote)
	if err != nil {
		return err
	}
	metas, err := archiveclient.List(context.Background(), remote, f.agent)
	if err != nil {
		return err
	}
	if f.asJSON {
		b, err := json.MarshalIndent(metas, "", "  ")
		if err != nil {
			return err
		}
		os.Stdout.Write(append(b, '\n'))
		return nil
	}
	if len(metas) == 0 {
		fmt.Printf("The archive on %s is empty for this key's user.\n", remote)
		return nil
	}
	fmt.Printf("%-10s %-10s %-16s %6s %9s  %s\n", "USER", "AGENT", "LAST", "MSGS", "SIZE", "TITLE")
	for _, m := range metas {
		fmt.Printf("%-10s %-10s %-16s %6d %9s  %s\n", orDash(m.User), m.Agent,
			m.Last.Local().Format("2006-01-02 15:04"), m.Parts, humanBytes(m.Bytes), orDash(m.Title))
	}
	fmt.Printf("\n%d sessions. Read one with: agentferry archive pull <agent>:<id>\n", len(metas))
	return nil
}

func archivePullCmd(f *archiveFlags) error {
	if len(f.args) != 1 {
		return fmt.Errorf("usage: agentferry archive pull <agent>:<id> [--remote <id>] [--out <folder>]")
	}
	agent, id, ok := strings.Cut(f.args[0], ":")
	if !ok || agent == "" || id == "" {
		return fmt.Errorf("name the session as <agent>:<id>, as agentferry archive list shows it")
	}
	remote, err := archiveRemote(f.remote)
	if err != nil {
		return err
	}
	s, err := archiveclient.Get(context.Background(), remote, agent, id)
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if f.out == "" {
		_, err = os.Stdout.Write(b)
		return err
	}
	rel, err := arch.RelPath(s.User, s.Agent, s.ID)
	if err != nil {
		return err
	}
	file := filepath.Join(f.out, rel)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(file, b, 0o600); err != nil {
		return err
	}
	fmt.Println(file)
	return nil
}

func archiveRmCmd(f *archiveFlags) error {
	if len(f.args) != 1 {
		return fmt.Errorf("usage: agentferry archive rm <agent>:<id> [--remote <id>]")
	}
	agent, id, ok := strings.Cut(f.args[0], ":")
	if !ok || agent == "" || id == "" {
		return fmt.Errorf("name the session as <agent>:<id>, as agentferry archive list shows it")
	}
	remote, err := archiveRemote(f.remote)
	if err != nil {
		return err
	}
	if err := archiveclient.Delete(context.Background(), remote, agent, id); err != nil {
		return err
	}
	state := loadPushState()
	delete(state.Pushed, remote+"\n"+agent+":"+id)
	savePushState(state)
	fmt.Printf("Removed %s:%s from %s.\n", agent, id, remote)
	return nil
}

func archiveUsersCmd(f *archiveFlags) error {
	remote, err := archiveRemote(f.remote)
	if err != nil {
		return err
	}
	users, err := archiveclient.Users(context.Background(), remote)
	if err != nil {
		return err
	}
	if f.asJSON {
		b, _ := json.MarshalIndent(users, "", "  ")
		os.Stdout.Write(append(b, '\n'))
		return nil
	}
	if len(users) == 0 {
		fmt.Printf("The archive on %s is empty for this key's user.\n", remote)
		return nil
	}
	for _, u := range users {
		fmt.Printf("%s · %d sessions · %s · last %s\n", u.User, u.Sessions, humanBytes(u.Bytes),
			u.Last.Local().Format("2006-01-02 15:04"))
		for _, a := range u.Agents {
			fmt.Printf("  %-12s %5d sessions · %9s\n", a.Agent, a.Sessions, humanBytes(a.Bytes))
		}
	}
	return nil
}

func archiveStatusCmd(f *archiveFlags) error {
	hubs, err := provider.RemoteHubs()
	if err != nil {
		return err
	}
	if len(hubs) == 0 {
		fmt.Println("No Remote agentferry is set up: add one in Providers → Add provider → Remote agentferry.")
		return nil
	}
	state := loadPushState()
	for _, h := range hubs {
		n := 0
		for k := range state.Pushed {
			if strings.HasPrefix(k, h.ID+"\n") {
				n++
			}
		}
		fmt.Printf("%s · %s · %d sessions pushed from this computer\n", h.ID, h.Root, n)
	}
	return nil
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
