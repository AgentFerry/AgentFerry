//go:build windows

package sessions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An 8.3 name and the long name of the same file are one store path.
// A volume with short names turned off cannot show this, and says so.
func TestShortNamesShareAKey(t *testing.T) {
	dir := t.TempDir()
	long := filepath.Join(dir, "Long File Name.txt")
	if err := os.WriteFile(long, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := shortPathName(long)
	if err != nil || got == "" || strings.EqualFold(got, long) || !strings.Contains(got, "~") {
		t.Skip("this volume has no 8.3 short names")
	}
	if foldKey(got) != foldKey(long) {
		t.Fatalf("short %s and long %s", foldKey(got), foldKey(long))
	}
}
