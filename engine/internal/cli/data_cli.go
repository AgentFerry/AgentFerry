package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/agentferry/agentferry/engine/internal/appdir"
	"github.com/agentferry/agentferry/engine/internal/codexrelay"
	"github.com/agentferry/agentferry/engine/internal/gateway"
	fmt "github.com/agentferry/agentferry/engine/internal/termsafe/termfmt"
	"github.com/agentferry/agentferry/engine/internal/update"
)

// agentferry data: where agentferry keeps its files, and moving them to another
// disk (CHENGJIAHEGOXIS and buhaodeshiyehao on X; appdir/move.go). A move
// is made at once when no agentferry serves the gateway, and otherwise at the
// next start of the app, which Settings › Sync's Data folder restarts
// it for.
func dataCmd(args []string) error {
	if len(args) == 0 || args[0] == "where" {
		p := appdir.Where()
		fmt.Println("files:", p.Config)
		if p.ConfigAt != "" {
			fmt.Println("       →", p.ConfigAt)
		}
		fmt.Println("cache:", p.Cache)
		if p.CacheAt != "" {
			fmt.Println("       →", p.CacheAt)
		}
		if p.Portable {
			fmt.Println("portable: they move with agentferry's data folder")
		}
		switch p.Pending {
		case "":
		case "home":
			fmt.Println("moving back to the default folders when agentferry next starts")
		default:
			fmt.Println("moving to", p.Pending, "when agentferry next starts")
		}
		if p.Error != "" {
			fmt.Println("the last move wasn't made:", p.Error)
		}
		return appdir.Unreachable()
	}
	switch args[0] {
	case "move":
		if len(args) != 2 || strings.HasPrefix(args[1], "-") && args[1] != "--home" {
			return errors.New("usage: agentferry data move <folder> | --home")
		}
		dir := args[1]
		if dir == "--home" {
			dir = ""
		} else if a, err := filepath.Abs(dir); err == nil {
			dir = a
		}
		if gatewayUp() {
			root, err := appdir.AskMove(dir)
			if err != nil {
				return err
			}
			fmt.Printf("agentferry is running: its files move to %s when it next starts (quit it and open it again)\n", homeOr(root))
			return nil
		}
		root, err := appdir.Target(dir)
		if err != nil {
			return err
		}
		appdir.CancelMove()
		if err := appdir.Move(root); err != nil {
			return err
		}
		fmt.Println(green.Render("●"), "agentferry's files are in", homeOr(root), "now")
		return nil
	case "cancel":
		return appdir.CancelMove()
	case "-h", "--help", "help":
		fmt.Print(dataUsage)
		return nil
	}
	return fmt.Errorf("unknown data command %q\n%s", args[0], dataUsage)
}

const dataUsage = `agentferry data                     where agentferry keeps its files and its cache
agentferry data move <folder>       move them into <folder>/agentferry (another disk), leaving a link where they were
agentferry data move --home         move them back
agentferry data cancel              forget a move asked for while agentferry was running
`

func homeOr(root string) string {
	if root == "" {
		return appdir.Where().Config
	}
	return root
}

// gatewayUp says whether a agentferry serves the gateway: one running holds
// files in the folders a move would take away.
var gatewayUp = func() bool {
	codexrelay.Leave() // what a quitting agentferry left at the port lets go of it
	return gateway.ServedAt(gateway.ClientURL()).Running
}

// movePending makes the move Settings asked for, as the app starts again
// for it: after the agentferry it replaces has exited, and before anything is
// read or written. With another agentferry still serving the gateway (agentferry
// serve, a launch agent) the move waits for a start without one.
func movePending() {
	if !appdir.MoveAsked() {
		return
	}
	update.AwaitPredecessor()
	if gatewayUp() {
		fmt.Fprintln(os.Stderr, "agentferry: its folders move when no other agentferry is running")
		return
	}
	if _, err := appdir.MovePending(); err != nil {
		fmt.Fprintln(os.Stderr, "agentferry: its folders weren't moved:", err)
	}
}

// unreachableStop ends agentferry when its folders were moved to a disk that
// isn't connected, saying so in a box for the app, which has no terminal.
// agentferry data still answers, to say where they are.
func unreachableStop(args []string) {
	err := appdir.Unreachable()
	if err == nil || len(args) > 0 && args[0] == "data" {
		return
	}
	fmt.Fprintln(os.Stderr, "agentferry:", err)
	if hasGUI && (len(args) == 0 || servesPages(args) && args[0] != "serve" && args[0] != "tui" && args[0] != "web") {
		alert("agentferry", err.Error())
	}
	os.Exit(1)
}
