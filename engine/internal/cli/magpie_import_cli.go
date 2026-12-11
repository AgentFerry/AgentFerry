package cli

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/agentferry/agentferry/engine/internal/magpieimport"
	"github.com/agentferry/agentferry/engine/internal/settings"
)

// magpieImportCmd: `agentferry import magpie [--from <dir>] [--dry-run]
// [--replace] [--plugins] [-y]` — brings a Magpie installation's providers,
// keys, settings, library and memory into AgentFerry's folder. Nothing is
// overwritten unless --replace is asked for, and a merge keeps this
// computer's entries.
func magpieImportCmd(args []string) error {
	var from string
	opts := magpieimport.Options{}
	yes := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			fmt.Print(magpieImportUsage)
			return nil
		case a == "-y" || a == "--yes":
			yes = true
		case a == "--dry-run":
			opts.DryRun = true
		case a == "--replace":
			opts.Replace = true
		case a == "--plugins":
			opts.Plugins = true
		case a == "--from" || strings.HasPrefix(a, "--from="):
			if v, ok := strings.CutPrefix(a, "--from="); ok {
				from = v
			} else if i+1 < len(args) {
				i++
				from = args[i]
			} else {
				return errors.New("--from needs a folder: agentferry import magpie --from <magpie config folder>")
			}
		default:
			if strings.HasPrefix(a, "-") {
				return fmt.Errorf("unknown flag %q\n%s", a, magpieImportUsage)
			}
			if from != "" {
				return fmt.Errorf("unexpected %q\n%s", a, magpieImportUsage)
			}
			from = a
		}
	}
	src, err := magpieimport.Locate(from)
	if err != nil {
		return err
	}
	dst := settings.Dir()
	fmt.Println("from:", src)
	fmt.Println("into:", dst)
	if !opts.DryRun && !yes {
		if st, err := os.Stdin.Stat(); err != nil || st.Mode()&os.ModeCharDevice == 0 {
			return errors.New("not a terminal: add -y to import without asking")
		}
		fmt.Print("Import Magpie's files into AgentFerry? [y/N] ")
		var answer string
		_, _ = fmt.Scanln(&answer)
		if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" {
			return errors.New("nothing imported")
		}
	}
	rep, err := magpieimport.Run(src, dst, opts)
	if err != nil {
		return err
	}
	for _, it := range rep.Items {
		mark, label := "·", string(it.Action)
		switch it.Action {
		case magpieimport.Added:
			mark, label = green.Render("+"), "added"
		case magpieimport.Merged:
			mark, label = green.Render("~"), "merged"
		case magpieimport.Replaced:
			mark, label = amber.Render("!"), "replaced"
		case magpieimport.Skipped:
			mark = amber.Render("!")
		}
		line := fmt.Sprintf("%s %-8s %s", mark, label, it.Path)
		if it.Note != "" {
			line += "  (" + it.Note + ")"
		}
		fmt.Println(line)
	}
	verb := "imported"
	if opts.DryRun {
		verb = "would import"
	}
	fmt.Printf("%s %d added, %d merged, %d replaced, %d kept, %d skipped\n",
		verb, rep.Added(), rep.Merged(), rep.Replaced(), rep.Kept(), rep.Skipped())
	if rep.Backup != "" {
		if opts.DryRun {
			fmt.Println("the files it would change would be backed up in", rep.Backup)
		} else {
			fmt.Println("what changed was backed up in", rep.Backup)
		}
	}
	if opts.DryRun {
		fmt.Println("nothing was written; run it again without --dry-run to import")
		return nil
	}
	if rep.Added()+rep.Merged()+rep.Replaced() == 0 {
		fmt.Println("AgentFerry's folder had everything already")
		return nil
	}
	if opts.Plugins {
		fmt.Println("plugins were included: check them under Library › Plugins before opening any page that uses them")
	}
	fmt.Println("quit and open AgentFerry again so it reads the imported files")
	return nil
}

const magpieImportUsage = `agentferry import magpie [--from <dir>] [--dry-run] [--replace] [--plugins] [-y]
    Bring a Magpie installation's providers, gateway keys, settings, library
    and memory into AgentFerry's own folder.
      --from <dir>   Magpie's config folder (default: ~/.config/magpie)
      --dry-run      say what would be imported, write nothing
      --replace      copy Magpie's file over AgentFerry's where both have one
                     (the replaced file is kept under import-backup-<time>/)
      --plugins      also import the plugin list and its files (plugin code)
      -y, --yes      import without asking

    Providers, gateway keys and settings are merged: Magpie's entries that
    AgentFerry doesn't have are added, and AgentFerry's own are kept.
    Caches, usage history, per-computer ids and downloaded plugin code are
    never imported.
`
