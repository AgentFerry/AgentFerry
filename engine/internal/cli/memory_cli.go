package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agentferry/agentferry/engine/internal/memory"
)

const memoryUsage = `usage: agentferry memory <list|search|save|forget> [flags]
  AgentFerry Memory, one store for every agent, from a terminal. AgentFerry
  keeps it as Markdown files under its config folder; agents normally read
  and write it through the memory MCP server. These commands are for tools
  that keep a memory store of their own and mirror it here.

    agentferry memory list   [--scope S] [--kind K] [--status S] [--tag T] [--json]
    agentferry memory search <text> [--scope S] [--kind K] [--limit N] [--json]
    agentferry memory save   --text T [--kind K] [--scope S] [--why W] [--tags a,b]
                             [--dir D] [--in-project] [--agent A] [--session S]
                             [--source-file F] [--json]
    agentferry memory update <id> [--text T] [--kind K] [--why W] [--tags a,b]
                             [--status active|candidate|archived] [--json]
    agentferry memory forget <id> [--json]

  --kind is one of profile, preference, rule, fact, reference, procedure,
  episode. --scope is global, project:<key> or agent:<id>; without one, a
  project kind saved with --dir holds in that project and the others hold
  everywhere. --in-project puts it in --dir's project whatever its kind.
  --status is active (the default in a search), candidate, archived,
  superseded or all. --dir, --agent, --session and --source-file
  are kept as the memory's source. --json prints the answer as JSON, which is
  what a program should read.`

type memoryFlags struct {
	text    string
	kind    string
	scope   string
	status  string
	why     string
	tags    []string
	dir     string
	agent   string
	session string
	source  string
	limit   int
	json    bool
	inProj  bool
}

func memoryCmd(args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Println(memoryUsage)
		if len(args) == 0 {
			return nil
		}
		return nil
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list", "search", "save", "update", "forget":
	default:
		return fmt.Errorf("unknown memory command %q\n%s", sub, memoryUsage)
	}
	var text string
	if sub == "search" || sub == "forget" || sub == "update" {
		if len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
			text = rest[0]
			rest = rest[1:]
		} else if sub == "forget" || sub == "update" {
			return fmt.Errorf("memory %s needs the memory's id\n%s", sub, memoryUsage)
		}
	}
	f, err := parseMemoryFlags(rest)
	if err != nil {
		return err
	}
	switch sub {
	case "list":
		return memoryListCmd(f)
	case "search":
		if strings.TrimSpace(text) == "" {
			return errors.New("memory search needs the text to search for\n" + memoryUsage)
		}
		return memorySearchCmd(text, f)
	case "save":
		return memorySaveCmd(f)
	case "update":
		return memoryUpdateCmd(text, f)
	default:
		if strings.TrimSpace(text) == "" {
			return errors.New("memory forget needs the memory's id\n" + memoryUsage)
		}
		return memoryForgetCmd(text, f)
	}
}

func parseMemoryFlags(args []string) (memoryFlags, error) {
	f := memoryFlags{limit: 20}
	for i := 0; i < len(args); i++ {
		a := args[i]
		value := func() (string, error) {
			if i+1 >= len(args) {
				return "", fmt.Errorf("%s needs a value", a)
			}
			i++
			return args[i], nil
		}
		switch a {
		case "--json":
			f.json = true
		case "--in-project":
			f.inProj = true
		case "--text":
			v, err := value()
			if err != nil {
				return f, err
			}
			f.text = v
		case "--kind":
			v, err := value()
			if err != nil {
				return f, err
			}
			f.kind = v
		case "--scope":
			v, err := value()
			if err != nil {
				return f, err
			}
			f.scope = v
		case "--status":
			v, err := value()
			if err != nil {
				return f, err
			}
			f.status = v
		case "--why":
			v, err := value()
			if err != nil {
				return f, err
			}
			f.why = v
		case "--tag", "--tags":
			v, err := value()
			if err != nil {
				return f, err
			}
			for _, tag := range strings.Split(v, ",") {
				if tag = strings.TrimSpace(tag); tag != "" {
					f.tags = append(f.tags, tag)
				}
			}
		case "--dir":
			v, err := value()
			if err != nil {
				return f, err
			}
			f.dir = v
		case "--agent":
			v, err := value()
			if err != nil {
				return f, err
			}
			f.agent = v
		case "--session":
			v, err := value()
			if err != nil {
				return f, err
			}
			f.session = v
		case "--source-file":
			v, err := value()
			if err != nil {
				return f, err
			}
			f.source = v
		case "--limit":
			v, err := value()
			if err != nil {
				return f, err
			}
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return f, fmt.Errorf("--limit %q isn't a count", v)
			}
			f.limit = n
		default:
			return f, fmt.Errorf("unknown flag %s\n%s", a, memoryUsage)
		}
	}
	return f, nil
}

func memoryListCmd(f memoryFlags) error {
	all, _, err := memory.All()
	if err != nil {
		return err
	}
	status := f.status
	if status == "" {
		status = memory.Active
	}
	got := make([]*memory.Memory, 0, len(all))
	for _, m := range all {
		if status != "all" && m.Status != status {
			continue
		}
		if f.scope != "" && m.Scope != f.scope {
			continue
		}
		if f.kind != "" && m.Kind != f.kind {
			continue
		}
		if len(f.tags) > 0 && !slices.ContainsFunc(f.tags, func(t string) bool { return slices.Contains(m.Tags, t) }) {
			continue
		}
		got = append(got, m)
	}
	slices.SortFunc(got, func(a, b *memory.Memory) int { return b.Updated.Compare(a.Updated) })
	if f.limit > 0 && len(got) > f.limit {
		got = got[:f.limit]
	}
	if f.json {
		return writeMemoryJSON(got)
	}
	for _, m := range got {
		fmt.Printf("%s\t%s\t%s\t%s\n", m.ID, m.Kind, m.Scope, trunc(oneLine(m.Text), 100))
	}
	return nil
}

func memorySearchCmd(text string, f memoryFlags) error {
	status := f.status
	if status == "" {
		status = memory.Active
	}
	q := memory.Query{Text: text, Limit: f.limit, Status: status}
	if f.scope != "" {
		q.Scopes = []string{f.scope}
	}
	if f.kind != "" {
		q.Kinds = []string{f.kind}
	}
	q.Tags = f.tags
	hits, err := memory.Search(q)
	if err != nil {
		return err
	}
	if f.json {
		return writeMemoryJSON(hits)
	}
	for _, h := range hits {
		fmt.Printf("%s\t%.2f\t%s\t%s\n", h.ID, h.Score, h.Kind, trunc(oneLine(h.Text), 100))
	}
	return nil
}

func memorySaveCmd(f memoryFlags) error {
	if strings.TrimSpace(f.text) == "" {
		return errors.New("memory save needs --text\n" + memoryUsage)
	}
	kind := f.kind
	if kind == "" {
		kind = memory.Fact
	}
	if !slices.Contains(memory.Kinds, kind) {
		return fmt.Errorf("kind %q isn't one of %s", kind, strings.Join(memory.Kinds, ", "))
	}
	var proj *memory.Project
	if f.dir != "" {
		dir, err := filepath.Abs(f.dir)
		if err != nil {
			return err
		}
		proj = memory.ProjectOf(dir)
	}
	scope := f.scope
	if scope == "" {
		if f.inProj && proj != nil {
			scope = memory.ScopeOf(proj)
		} else {
			scope = memory.DefaultScope(kind, proj)
		}
	}
	text := f.text
	in := memory.Input{Text: &text, Kind: &kind, Scope: &scope}
	if f.why != "" {
		in.Why = &f.why
	}
	if len(f.tags) > 0 {
		in.Tags = &f.tags
	}
	var src *memory.Source
	if f.agent != "" || f.session != "" || f.dir != "" || f.source != "" {
		src = &memory.Source{Agent: f.agent, Session: f.session, Dir: f.dir, File: f.source, At: time.Now().UTC()}
		if proj != nil {
			src.Project = proj.Key
		}
	}
	m, added, err := memory.Save(in, memory.FromAgent, src, proj)
	if err != nil {
		return err
	}
	if m == nil {
		return errors.New("the memory was turned down")
	}
	if f.json {
		return writeMemoryJSON(struct {
			*memory.Memory
			Added bool `json:"added"`
		}{m, added})
	}
	fmt.Printf("%s\t%s\t%s\t%s\n", m.ID, m.Kind, m.Scope, trunc(oneLine(m.Text), 100))
	return nil
}

func memoryUpdateCmd(id string, f memoryFlags) error {
	in := memory.Input{}
	if f.text != "" {
		in.Text = &f.text
	}
	if f.kind != "" {
		in.Kind = &f.kind
	}
	if f.why != "" {
		in.Why = &f.why
	}
	if len(f.tags) > 0 {
		in.Tags = &f.tags
	}
	if f.status != "" {
		if f.status != memory.Active && f.status != memory.Candidate && f.status != memory.Archived {
			return fmt.Errorf("status %q isn't active, candidate or archived", f.status)
		}
		in.Status = &f.status
	}
	m, err := memory.Edit(id, in, false)
	if err != nil {
		return err
	}
	if f.json {
		return writeMemoryJSON(m)
	}
	fmt.Printf("%s\t%s\t%s\t%s\n", m.ID, m.Kind, m.Scope, trunc(oneLine(m.Text), 100))
	return nil
}

func memoryForgetCmd(id string, f memoryFlags) error {
	m, err := memory.Forget(id)
	if err != nil {
		return err
	}
	if m == nil {
		return fmt.Errorf("no memory %q", id)
	}
	if f.json {
		return writeMemoryJSON(m)
	}
	fmt.Printf("forgot %s\t%s\n", m.ID, trunc(oneLine(m.Text), 100))
	return nil
}

func writeMemoryJSON(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(append(b, '\n'))
	return err
}
