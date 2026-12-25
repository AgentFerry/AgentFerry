package cli

import (
	"strings"
	"testing"

	"github.com/agentferry/agentferry/engine/internal/gui"
	"github.com/agentferry/agentferry/engine/internal/netfs"
)

// kitemoon_X on X ran the container in Kubernetes with /config on an
// NFS-backed volume, and the SQLite files in it were corrupted with
// nothing said. `agentferry web` (and `agentferry serve --web`, through printWeb)
// says once, as it starts, which folder is on what and what to do; on a
// local disk it says nothing.
func TestWebStartSaysTheFolderIsOnNFS(t *testing.T) {
	old := onNetworkFS
	t.Cleanup(func() { onNetworkFS = old })
	w := &gui.Web{Addr: "127.0.0.1:17630", Link: "http://127.0.0.1:17630/?k=abc"}

	onNetworkFS = func() []netfs.Mount { return []netfs.Mount{{Dir: "/config/agentferry", FS: "NFS"}} }
	out, _ := captureStdout(t, func() error { printWeb(w); return nil })
	if n := strings.Count(out, "/config/agentferry is on NFS"); n != 1 {
		t.Fatalf("said %d times, want once:\n%s", n, out)
	}
	for _, s := range []string{"SQLite", "corrupted", "block storage", "ReadWriteOnce", "useagentferry.ai/docs/docker#block-storage"} {
		if !strings.Contains(out, s) {
			t.Errorf("the line lacks %q:\n%s", s, out)
		}
	}

	onNetworkFS = func() []netfs.Mount { return nil }
	out, _ = captureStdout(t, func() error { printWeb(w); return nil })
	if strings.Contains(out, "network filesystem") {
		t.Errorf("a local disk is warned about:\n%s", out)
	}
	if netfsLine() != "" {
		t.Error("netfsLine says something for a local disk")
	}
}

// `agentferry serve`, the image's own command, says it as it starts too.
func TestServeStartSaysTheFolderIsOnNFS(t *testing.T) {
	old := onNetworkFS
	t.Cleanup(func() { onNetworkFS = old })
	onNetworkFS = func() []netfs.Mount {
		return []netfs.Mount{{Dir: "/config/agentferry", FS: "SMB"}, {Dir: "/config/cache/agentferry", FS: "SMB"}}
	}
	out, _ := captureStdout(t, func() error { printServe(); return nil })
	if n := strings.Count(out, "/config/agentferry and /config/cache/agentferry are on SMB"); n != 1 {
		t.Fatalf("said %d times, want once:\n%s", n, out)
	}
	onNetworkFS = func() []netfs.Mount { return nil }
	out, _ = captureStdout(t, func() error { printServe(); return nil })
	if strings.Contains(out, "network filesystem") {
		t.Errorf("a local disk is warned about:\n%s", out)
	}
}
