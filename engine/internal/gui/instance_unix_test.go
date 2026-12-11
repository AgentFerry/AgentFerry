//go:build !windows

package gui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A second agentferry on the same config finds the first one's lock held, a
// copy elsewhere (agentferry-dev) has its own, and a lock whose holder ended,
// as when the Mac shuts down with agentferry running, is free again (Crispin
// on Discord: two agentferrys after each boot).
func TestOneAgentFerryAtATime(t *testing.T) {
	dir := t.TempDir()
	if os.Getenv("AGENTFERRY_HOLD_LOCK") != "" {
		if held, err := holdInstance(os.Getenv("AGENTFERRY_HOLD_LOCK")); err != nil || !held {
			os.Exit(3)
		}
		os.Stdout.WriteString("held\n")
		select {}
	}
	lock := instanceLock(dir, "/Applications/AgentFerry.app/Contents/MacOS/agentferry")
	if dev := instanceLock(dir, "/src/agentferry/agentferry-dev"); dev == lock {
		t.Fatal("agentferry-dev shares the app's lock")
	}
	// every installed copy shares the lock: another agentferry.app (one the
	// Mac reopens, one run translocated from Downloads) and Homebrew's of
	// any version (inaction on Discord: two birds after a restart)
	for _, other := range []string{
		"/Users/u/Downloads/agentferry.app/Contents/MacOS/agentferry",
		"/private/var/folders/x/T/AppTranslocation/1F2E/d/agentferry.app/Contents/MacOS/agentferry",
		"/opt/homebrew/Cellar/agentferry/0.1.900/bin/agentferry",
	} {
		if instanceLock(dir, other) != lock {
			t.Errorf("%s has a lock of its own", other)
		}
	}
	if filepath.Dir(lock) != dir {
		t.Fatalf("lock %s not in the config dir", lock)
	}

	// the first agentferry: another process, killed as a shutdown would
	cmd := exec.Command(os.Args[0], "-test.run=^TestOneAgentFerryAtATime$")
	cmd.Env = append(os.Environ(), "AGENTFERRY_HOLD_LOCK="+lock)
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 5)
	if _, err := out.Read(buf); err != nil || string(buf[:4]) != "held" {
		cmd.Process.Kill()
		t.Fatalf("the first agentferry didn't take the lock: %q %v", buf, err)
	}
	if held, err := holdInstance(lock); err != nil || held {
		cmd.Process.Kill()
		t.Fatalf("a second agentferry took the held lock: %v %v", held, err)
	}
	cmd.Process.Kill()
	cmd.Wait()
	if held, err := holdInstance(lock); err != nil || !held {
		t.Fatalf("the lock of a agentferry that was killed stayed held: %v %v", held, err)
	}
	heldInstance.Close()
	heldInstance = nil
}
