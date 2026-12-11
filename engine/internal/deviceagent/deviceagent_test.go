package deviceagent

import (
	"testing"
	"time"
)

func TestRunStaysOffUntilThisComputerAllowsIt(t *testing.T) {
	Enabled = false
	t.Cleanup(func() { Enabled = false })
	const secret = "fixture-secret"
	r := &Runner{Secret: secret, Machine: "this-pc"}
	task := Task{
		ID: "t1", Kind: "scan", Idempotency: "once", Dangerous: true,
		Signature: Signature(secret, "scan", "once"),
		Confirm:   "this-pc",
		Expires:   time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC),
	}
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	ran := 0
	act := func() error { ran++; return nil }
	if err := r.Run(task, now, act); err == nil || ran != 0 {
		t.Fatalf("off: err %v ran %d", err, ran)
	}
	Enabled = true
	task.Confirm = "other-pc"
	if err := r.Run(task, now, act); err == nil || ran != 0 {
		t.Fatalf("unconfirmed: err %v ran %d", err, ran)
	}
	task.Confirm = "this-pc"
	if err := r.Run(task, task.Expires, act); err == nil || ran != 0 {
		t.Fatalf("expired: err %v ran %d", err, ran)
	}
	if err := r.Run(task, now, act); err != nil || ran != 1 {
		t.Fatalf("run: err %v ran %d", err, ran)
	}
	if err := r.Run(task, now, act); err != nil || ran != 1 {
		t.Fatalf("repeat: err %v ran %d", err, ran)
	}
	task.Signature = "no"
	task.Idempotency = "other"
	if err := r.Run(task, now, act); err == nil || ran != 1 {
		t.Fatalf("bad signature ran: %v %d", err, ran)
	}
}
