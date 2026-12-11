package marks

import (
	"path/filepath"
	"testing"
)

func TestSaveKeepsOneMark(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cfg", "session-marks.json")
	if err := Save(path, Mark{Agent: "claude", ID: "s1", Star: true, Tags: []string{"bug", "bug", " "}}); err != nil {
		t.Fatal(err)
	}
	if err := Save(path, Mark{Agent: "claude", ID: "s1", Star: true, Tags: []string{"bug", "later"}}); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !got[0].Star || len(got[0].Tags) != 2 {
		t.Fatalf("%+v", got)
	}
	if err := Save(path, Mark{Agent: "claude", ID: "s1"}); err != nil {
		t.Fatal(err)
	}
	got, err = Load(path)
	if err != nil || len(got) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
}
