package tasks

import (
	"path/filepath"
	"testing"
	"time"
)

func TestSaveKeepsOneDefinition(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	const secret = "fixture-secret"
	d := Def{
		ID: "t1", Kind: "scan", Idempotency: "once",
		Signature: Signature(secret, "scan", "once"),
		Dangerous: true, Expires: time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC),
	}
	if err := s.Save(secret, d); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(secret, d); err != nil {
		t.Fatal(err)
	}
	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got := again.List()
	if len(got) != 1 || got[0].ID != "t1" || got[0].Signature != d.Signature {
		t.Fatalf("%+v", got)
	}
	bad := d
	bad.ID = "t2"
	bad.Idempotency = "other"
	bad.Signature = "no"
	if err := s.Save(secret, bad); err == nil {
		t.Fatal("a bad signature was stored")
	}
}
