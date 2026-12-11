// Package tasks stores device-agent task definitions. It does not run them.
// Execution stays on the client that has the filesystem and the terminal,
// and that client leaves the agent off until the user turns it on.
package tasks

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// Def is one task. Signature covers Kind and Idempotency.
type Def struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"`
	Idempotency string    `json:"idempotency"`
	Signature   string    `json:"signature"`
	Dangerous   bool      `json:"dangerous,omitempty"`
	Expires     time.Time `json:"expires,omitempty"`
}

// Signature is the HMAC the client checks before it will run a task.
func Signature(secret, kind, idempotency string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(kind + "\n" + idempotency))
	return hex.EncodeToString(mac.Sum(nil))
}

// Store is the server's list of definitions.
type Store struct {
	path string
	defs []Def
}

// Open reads the definitions at path. A missing file is an empty store.
func Open(path string) (*Store, error) {
	s := &Store{path: path}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.defs); err != nil {
		return nil, err
	}
	return s, nil
}

// Save checks the signature and keeps the definition. The same idempotency
// key does not create a second copy. Nothing is executed.
func (s *Store) Save(secret string, d Def) error {
	if d.ID == "" || d.Kind == "" || d.Idempotency == "" {
		return errors.New("a task needs an id, a kind and an idempotency key")
	}
	if !hmac.Equal([]byte(d.Signature), []byte(Signature(secret, d.Kind, d.Idempotency))) {
		return errors.New("the task signature does not match")
	}
	for _, old := range s.defs {
		if old.Idempotency == d.Idempotency {
			return nil
		}
	}
	s.defs = append(s.defs, d)
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s.defs, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, append(b, '\n'), 0o644)
}

// List is the definitions kept, in the order they were saved.
func (s *Store) List() []Def {
	out := make([]Def, len(s.defs))
	copy(out, s.defs)
	return out
}
