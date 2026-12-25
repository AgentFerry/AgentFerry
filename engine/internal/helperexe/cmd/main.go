// The small program agentferry's tui-helper and mcp-helper run as
// (internal/helperexe): the two helpers and nothing else of agentferry.
package main

import (
	"errors"
	"fmt"
	"os"

	// on one P before the other inits, as in agentferry
	_ "github.com/agentferry/agentferry/engine/internal/onep"

	"github.com/agentferry/agentferry/engine/internal/termsafe"
	"github.com/agentferry/agentferry/engine/internal/tuihelper"
	"github.com/agentferry/agentferry/engine/internal/tuitools"
)

func main() {
	err := errors.New("agentferry's helper program runs tui-helper and mcp-helper only")
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case tuihelper.Command:
			err = tuihelper.Run(os.Args[2:])
		case tuitools.Command:
			err = tuitools.RunMCP(os.Args[2:])
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "agentferry:", termsafe.Text(err.Error()))
		os.Exit(1)
	}
}
