// The program of "agentferry Skydive", the app inside agentferry.app that is
// Skydive's engine there (skydive.OwnApp): the engine and nothing else of
// agentferry, no gateway and nothing that starts another program, since macOS
// gives this one the screen and the keys.
package main

import (
	"os"
	"runtime"

	"github.com/agentferry/agentferry/engine/internal/skydive"
)

func init() { runtime.LockOSThread() } // the app's events are the main thread's

func main() { os.Exit(skydive.Own()) }
