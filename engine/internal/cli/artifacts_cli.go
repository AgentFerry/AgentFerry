package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/agentferry/agentferry/engine/internal/agent"
	"github.com/agentferry/agentferry/engine/internal/artifact"
	"github.com/agentferry/agentferry/engine/internal/gateway"
	"github.com/agentferry/agentferry/engine/internal/gui"
	"github.com/agentferry/agentferry/engine/internal/proc"
)

const artifactsUsage = `usage: agentferry artifacts [--json]          the pages agents published (AgentFerry Artifacts), newest first
       agentferry artifacts open <id>[@<n>]    open one in the browser: the newest version, or version n
       agentferry artifacts share <id>         share one on the share server: anyone with its link opens it,
                                           and each new version shows there too
       agentferry artifacts open-shared <id>   open its shared page as its owner
       agentferry artifacts unshare <id>       take its shared link down
       agentferry artifacts delete <id>        delete one with every version, for good`

// artifactsCmd: `agentferry artifacts` — Work › Artifacts in a terminal
// (docs/subsystems/artifacts.md): the list, opening, sharing and deleting
// one.
func artifactsCmd(args []string) error {
	return artifactsTo(os.Stdout, args[1:], time.Now())
}

// openArtifact opens an address in the browser; tests stand in.
var openArtifact = proc.OpenBrowser

func artifactsTo(w io.Writer, args []string, now time.Time) error {
	if len(args) == 0 || args[0] == "list" || args[0] == "ls" || args[0] == "--json" {
		asJSON := false
		for _, a := range args {
			switch a {
			case "list", "ls":
			case "--json":
				asJSON = true
			default:
				return fmt.Errorf("unknown argument %q\n%s", a, artifactsUsage)
			}
		}
		return artifactsListTo(w, asJSON, now)
	}
	switch args[0] {
	case "open", "share", "open-shared", "unshare", "delete", "rm", "remove":
		if len(args) != 2 {
			return fmt.Errorf("%s takes one artifact\n%s", args[0], artifactsUsage)
		}
		id, n, ok := gateway.ArtifactRef(args[1])
		if !ok {
			return fmt.Errorf("%q isn't an artifact: give its id or address, as agentferry artifacts lists it", args[1])
		}
		a, err := artifact.Get(id)
		if errors.Is(err, artifact.ErrNotFound) {
			return fmt.Errorf("no artifact %s", id)
		}
		if err != nil {
			return err
		}
		if args[0] == "open" {
			if a.Version(n) == nil {
				return fmt.Errorf("%s has no version %d: it has 1 to %d", a.Title, n, a.Latest().N)
			}
			url := gateway.ArtifactLocalURL(id, n)
			if err := openArtifact(url); err != nil {
				return fmt.Errorf("couldn't open %s: %w", url, err)
			}
			fmt.Fprintln(w, url)
			return nil
		}
		if n != 0 {
			return fmt.Errorf("%s takes the whole artifact, every version: give %s without @%d", args[0], id, n)
		}
		switch args[0] {
		case "share":
			sh, err := artifact.ShareLatest(context.Background(), id)
			if err != nil {
				return err
			}
			fmt.Fprintf(w, "✓ shared %s: anyone with its link opens it, and each new version shows there too\n%s\n", a.Title, sh.URL)
			if sh.Note != "" {
				fmt.Fprintf(w, "! %s\n", sh.Note)
			}
			return nil
		case "open-shared":
			// a one-time code in the link: the share server trades it for an
			// owner key the browser keeps
			u, err := artifact.OwnerLink(context.Background(), id)
			if errors.Is(err, artifact.ErrSharedGone) {
				return fmt.Errorf("%s's shared link was taken down on the share server", a.Title)
			}
			if err != nil {
				if sh, _ := artifact.Shared(id); sh == nil {
					return fmt.Errorf("%s isn't shared", a.Title)
				}
				return err
			}
			if err := openArtifact(u); err != nil {
				return fmt.Errorf("couldn't open %s: %w", u, err)
			}
			fmt.Fprintf(w, "✓ opened %s's shared page as its owner\n", a.Title)
			return nil
		case "unshare":
			sh, err := artifact.Shared(id)
			if err != nil {
				return err
			}
			if sh == nil {
				return fmt.Errorf("%s isn't shared", a.Title)
			}
			if err := artifact.Unshare(context.Background(), id); err != nil {
				return err
			}
			fmt.Fprintf(w, "✓ %s isn't shared any more: %s no longer opens\n", a.Title, sh.URL)
			return nil
		}
		if err := artifact.Delete(id); err != nil {
			return err
		}
		fmt.Fprintf(w, "✓ deleted %s, with its %s\n", a.Title, plural(len(a.Versions), "version"))
		return nil
	}
	return fmt.Errorf("unknown argument %q\n%s", args[0], artifactsUsage)
}

func artifactsListTo(w io.Writer, asJSON bool, now time.Time) error {
	list, err := artifact.List()
	if list == nil {
		return err
	}
	if err != nil {
		// one that can't be read is named, and the rest still listed
		fmt.Fprintln(os.Stderr, "!", err)
	}
	names := map[string]string{}
	for _, g := range agent.All() {
		names[g.ID] = g.Name
	}
	if asJSON {
		type ver struct {
			N     int       `json:"n"`
			At    time.Time `json:"at"`
			Label string    `json:"label,omitempty"`
			Agent string    `json:"agent,omitempty"`
			URL   string    `json:"url"`
		}
		type row struct {
			ID          string    `json:"id"`
			Title       string    `json:"title"`
			Description string    `json:"description,omitempty"`
			Updated     time.Time `json:"updated"`
			URL         string    `json:"url"`
			Versions    []ver     `json:"versions"` // newest first
			// Shared is its link on the share server, at SharedVersion
			Shared        string `json:"shared,omitempty"`
			SharedVersion int    `json:"sharedVersion,omitempty"`
		}
		out := make([]row, 0, len(list))
		for _, a := range list {
			r := row{ID: a.ID, Title: a.Title, Description: a.Description, Updated: a.Updated, URL: artifactLink(a.ID, 0)}
			if sh, err := artifact.Shared(a.ID); err == nil && sh != nil {
				r.Shared, r.SharedVersion = sh.URL, sh.Version
			}
			for i := len(a.Versions) - 1; i >= 0; i-- {
				v := a.Versions[i]
				r.Versions = append(r.Versions, ver{N: v.N, At: v.At, Label: v.Label, Agent: v.Agent, URL: artifactLink(a.ID, v.N)})
			}
			out = append(out, r)
		}
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(out)
	}
	if len(list) == 0 {
		fmt.Fprintln(w, "Nothing published yet: an agent with AgentFerry Artifacts publishes a page when one says it better than text.")
		return nil
	}
	for _, a := range list {
		v := a.Latest()
		bits := []string{}
		if v != nil && v.Agent != "" {
			bits = append(bits, nameOf(names, v.Agent))
		}
		bits = append(bits, agoAt(a.Updated, now))
		if len(a.Versions) > 1 {
			bits = append(bits, plural(len(a.Versions), "version"))
		}
		fmt.Fprintf(w, "%s  %s\n  %s\n", a.Title, strings.Join(bits, " · "), artifactLink(a.ID, 0))
		if sh, err := artifact.Shared(a.ID); err == nil && sh != nil {
			fmt.Fprintf(w, "  shared: %s\n", sh.URL)
		}
	}
	return nil
}

// artifactLink is the address `agentferry artifacts` lists artifact id's
// page at (version 0: the newest): AGENTFERRY_WEB_URL's or AGENTFERRY_PUBLIC_URL's
// as given, as agentferry web's answers to agents name it (gui.ArtifactsAt),
// so `docker exec agentferry agentferry artifacts` lists the addresses a browser
// away opens (#8014); else this computer's. open opens this computer's
// browser, so it keeps this computer's address (ArtifactLocalURL).
func artifactLink(id string, version int) string {
	if at := gui.ArtifactsAt(); at != "" {
		return at + gateway.ArtifactPath(id, version)
	}
	return gateway.ArtifactLocalURL(id, version)
}
