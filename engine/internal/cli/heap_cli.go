package cli

// agentferry heap: a Go heap profile of the running agentferry, for a report of it
// holding too much memory. A macOS `sample` of the app shows Go's frames
// as ???, so the profile is asked of the process itself, through the
// gateway it serves on this computer (gateway.HeapPath, loopback only).

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/agentferry/agentferry/engine/internal/gateway"
	"github.com/agentferry/agentferry/engine/internal/ramuse"
	fmt "github.com/agentferry/agentferry/engine/internal/termsafe/termfmt"
)

const heapUsage = `usage: agentferry heap [<file>]
  a Go heap profile of the agentferry serving the gateway on this computer (the app, the
  menu bar, agentferry serve or agentferry web), for a report of agentferry using too much memory.
  It is written to <file>, else to agentferry-heap-<date>-<time>.pb.gz in this folder, and
  never over a file that is there. agentferry then prints the file and the process's memory
  as Go counts it (its heap, what it took from the system, its goroutines): send both.
  The profile holds where memory was allocated (function names, source lines, sizes) and
  the path of the agentferry program, not keys or messages; go tool pprof <file> reads it.
  It asks the gateway at the port in Settings' Gateway address (or AGENTFERRY_ADDR) over loopback.`

// heapWait bounds the ask: the profile runs a collection first, which on a
// heap of gigabytes takes a while.
const heapWait = 2 * time.Minute

// heapCmd: agentferry heap [<file>]
func heapCmd(args []string) error {
	file := ""
	for _, a := range args {
		switch {
		case strings.HasPrefix(a, "-") && a != "-":
			return fmt.Errorf("unknown flag %s: nothing was written (agentferry heap [<file>])", a)
		case a == "-" || strings.TrimSpace(a) == "":
			return fmt.Errorf("%q is not a file name: nothing was written (agentferry heap [<file>])", a)
		case file != "":
			return errors.New("agentferry heap takes one file: nothing was written (agentferry heap [<file>])")
		default:
			file = a
		}
	}
	if file == "" {
		file = "agentferry-heap-" + time.Now().Format("20060102-150405") + ".pb.gz"
	}
	prof, stats, err := fetchHeap(gateway.ClientURL())
	if err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%s is there already: name another file (agentferry heap <file>)", file)
		}
		return err
	}
	if _, err := f.Write(prof); err != nil {
		f.Close()
		os.Remove(file)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(file)
		return err
	}
	if abs, err := filepath.Abs(file); err == nil {
		file = abs
	}
	fmt.Printf("%s %s (%s)\n", green.Render("saved"), file, bytesSize(uint64(len(prof))))
	fmt.Print(heapSummary(stats))
	fmt.Println(muted.Render("Send the file and these lines with the report."))
	return nil
}

// fetchHeap asks the gateway at base for the profile: its bytes, checked
// to be gzip, and the runtime's numbers beside it.
func fetchHeap(base string) ([]byte, gateway.HeapStats, error) {
	var st gateway.HeapStats
	c := gateway.SelfClient(heapWait)
	res, err := c.Get(base + gateway.HeapPath)
	if err != nil {
		return nil, st, fmt.Errorf("no agentferry answers at %s, so there is nothing to profile: is agentferry running? (%v)", base, err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, st, fmt.Errorf("the profile from %s was cut off: %w", base, err)
	}
	if res.StatusCode == http.StatusNotFound {
		return nil, st, fmt.Errorf("the agentferry at %s is older than this one and has no heap profile: update it, then run agentferry heap again", base)
	}
	if res.StatusCode != http.StatusOK {
		var e struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		msg := strings.TrimSpace(string(body))
		if json.Unmarshal(body, &e) == nil && e.Error.Message != "" {
			msg = e.Error.Message
		}
		return nil, st, fmt.Errorf("the agentferry at %s answered %s: %s", base, res.Status, msg)
	}
	if !bytes.HasPrefix(body, []byte{0x1f, 0x8b}) {
		return nil, st, fmt.Errorf("what %s answered is not a heap profile (%d bytes): is it agentferry?", base, len(body))
	}
	if err := json.Unmarshal([]byte(res.Header.Get(gateway.HeapStatsHeader)), &st); err != nil {
		return nil, st, fmt.Errorf("the agentferry at %s sent no memory numbers with its profile: %v", base, err)
	}
	return body, st, nil
}

// heapSummary is the lines agentferry heap prints of st.
func heapSummary(st gateway.HeapStats) string {
	var b strings.Builder
	who := st.Program
	if st.Window {
		who += ", with a window"
	}
	fmt.Fprintf(&b, "  process     %d (%s) agentferry %s, up %s\n", st.PID, who, st.Version, st.Uptime)
	fmt.Fprintf(&b, "  HeapAlloc   %s (live after a collection: %s)\n", bytesSize(st.HeapAlloc), bytesSize(st.LiveHeap))
	fmt.Fprintf(&b, "  HeapInuse   %s\n", bytesSize(st.HeapInuse))
	fmt.Fprintf(&b, "  HeapSys     %s (idle %s, of it returned to the system %s)\n", bytesSize(st.HeapSys), bytesSize(st.HeapIdle), bytesSize(st.HeapReleased))
	fmt.Fprintf(&b, "  StackSys    %s\n", bytesSize(st.StackSys))
	fmt.Fprintf(&b, "  Sys         %s (all Go took from the system; a footprint far above it is outside Go)\n", bytesSize(st.Sys))
	fmt.Fprintf(&b, "  NumGC       %d\n", st.NumGC)
	fmt.Fprintf(&b, "  goroutines  %d\n", st.Goroutines)
	if st.RAM != nil {
		fmt.Fprintf(&b, "  footprint   %s, as Activity Monitor or Task Manager counts it:\n", bytesSize(uint64(st.RAM.Total)))
		for _, p := range st.RAM.Parts {
			fmt.Fprintf(&b, "    %-18s %s\n", ramPartName(p), bytesSize(uint64(p.Bytes)))
		}
		if len(st.RAM.Uses) > 0 {
			fmt.Fprintf(&b, "  Go heap     %s, by the part of agentferry that allocated it:\n", bytesSize(uint64(st.RAM.Heap)))
			for _, p := range st.RAM.Uses {
				fmt.Fprintf(&b, "    %-18s %s\n", ramPartName(p), bytesSize(uint64(p.Bytes)))
			}
		}
	}
	return b.String()
}

// ramPartName is how agentferry heap names a part of ramuse.Use.
func ramPartName(p ramuse.Part) string {
	name := p.Name
	switch p.Kind {
	case "app":
		name = "agentferry"
	case "window":
		name = "window"
	case "plugins":
		name = "plugin host"
	case "rest":
		name = "the rest"
	}
	if p.Count > 1 {
		name = fmt.Sprintf("%s (%d)", name, p.Count)
	}
	return name
}

// bytesSize is n in B, KB, MB or GB (of 1024).
func bytesSize(n uint64) string {
	const k = 1024
	switch {
	case n >= k*k*k:
		return fmt.Sprintf("%.2f GB", float64(n)/(k*k*k))
	case n >= k*k:
		return fmt.Sprintf("%.1f MB", float64(n)/(k*k))
	case n >= k:
		return fmt.Sprintf("%.1f KB", float64(n)/k)
	}
	return fmt.Sprintf("%d B", n)
}
