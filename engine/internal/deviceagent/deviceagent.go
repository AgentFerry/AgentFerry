// Package deviceagent is the client side of a device agent. It is off
// unless the user turns it on. The server only stores task definitions;
// this package is what would run one, on the computer that has the files
// and the terminal. A dangerous task runs only after this computer confirms
// it.
package deviceagent

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"
)

// Enabled is whether this computer will run device-agent tasks. It starts
// off. Turning it on is the user's choice, not the default.
var Enabled = false

// Task is a definition the server stored.
type Task struct {
	ID          string
	Kind        string
	Idempotency string
	Signature   string
	Dangerous   bool
	Confirm     string
	Expires     time.Time
}

// Signature is the HMAC the server stored over the kind and the idempotency key.
func Signature(secret, kind, idempotency string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(kind + "\n" + idempotency))
	return hex.EncodeToString(mac.Sum(nil))
}

// Runner is this computer's gate. seen remembers idempotency keys that
// already ran, so a repeat does not run again.
type Runner struct {
	Secret  string
	Machine string
	seen    map[string]bool
}

// Run calls act only when the agent is on, the signature matches, the task
// has not expired, and a dangerous task names this machine. A repeated
// idempotency key does not call act again.
func (r *Runner) Run(t Task, now time.Time, act func() error) error {
	if !Enabled {
		return errors.New("the device agent is off")
	}
	if t.Kind == "" || t.Idempotency == "" {
		return errors.New("a task needs a kind and an idempotency key")
	}
	if !hmac.Equal([]byte(t.Signature), []byte(Signature(r.Secret, t.Kind, t.Idempotency))) {
		return errors.New("the task signature does not match")
	}
	if !t.Expires.IsZero() && !now.Before(t.Expires) {
		return errors.New("the task has expired")
	}
	if t.Dangerous && t.Confirm != r.Machine {
		return errors.New("confirm this dangerous action on this computer")
	}
	if r.seen[t.Idempotency] {
		return nil
	}
	if act != nil {
		if err := act(); err != nil {
			return err
		}
	}
	if r.seen == nil {
		r.seen = map[string]bool{}
	}
	r.seen[t.Idempotency] = true
	return nil
}
