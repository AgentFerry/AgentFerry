package sessions

// Codex keeps a long thread's history in more than one rollout. A rollout
// whose session_meta says history_mode "paginated" names the rollout its
// earlier turns are in, and where in it that history ends
// (payload.history_base: thread_id and end_byte_offset). Reading only the
// named file showed the turns after that place and none before it, so a
// session's transcript, and a conversation carried to another agent, began
// in the middle. codexHistoryParts walks that chain, oldest first, and the
// readers take it in order.

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// codexHistoryPart is one rollout of a session's history, and where in it
// the history this session keeps ends. math.MaxInt64 is the session's own
// file, read to its end.
type codexHistoryPart struct {
	file string
	to   int64
}

// codexHistoryParts are the rollouts a Codex session's history is in,
// oldest first. A rollout that says its history is paginated names its
// parent by the parent's rollout id and the byte where the parent's part
// ends; that parent is prepended, and its own base, if any, after it. A
// parent that is not on this computer, or a chain that leads back to a file
// already in it, is an error: the history is unknown, not short.
func codexHistoryParts(path string) ([]codexHistoryPart, error) {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		if twin := rolloutTwin(path); twin != path {
			if _, err := os.Stat(twin); err == nil {
				path = twin
			}
		}
	}
	parts := []codexHistoryPart{{file: path, to: math.MaxInt64}}
	seen := map[string]bool{codexHistoryKey(path): true}
	for {
		base, err := codexHistoryLinkOf(parts[0].file)
		if err != nil {
			return nil, err
		}
		if base == nil {
			return parts, nil
		}
		if len(parts) >= 64 {
			return nil, fmt.Errorf("this Codex session's history is more than 64 rollouts deep")
		}
		parent, err := codexRolloutFile(path, base.thread)
		if err != nil {
			return nil, err
		}
		if parent == "" {
			return nil, fmt.Errorf("this Codex session's earlier history (%s) is not in its folder", base.thread)
		}
		key := codexHistoryKey(parent)
		if seen[key] {
			return nil, fmt.Errorf("this Codex session's history leads back to %s", filepath.Base(parent))
		}
		seen[key] = true
		parts = append([]codexHistoryPart{{file: parent, to: base.end}}, parts...)
	}
}

// codexHistoryKey is a rollout's path as one rollout names another: Windows'
// paths compare without case.
func codexHistoryKey(path string) string {
	path = filepath.Clean(path)
	if filepath.Separator == '\\' {
		path = strings.ToLower(path)
	}
	return path
}

type codexHistoryLink struct {
	thread string
	end    int64
}

// codexHistoryBase is where a rollout's earlier history is, when its
// session_meta says its history is paginated and names a parent. A first
// line that cannot be read or parsed is an error: this file's place in the
// chain is unknown.
func codexHistoryLinkOf(file string) (*codexHistoryLink, error) {
	f, err := openLines(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	line, err := bufio.NewReaderSize(f, 64<<10).ReadBytes('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if len(line) == 0 {
		return nil, fmt.Errorf("%s has no first line", filepath.Base(file))
	}
	var l struct {
		Type    string `json:"type"`
		Payload struct {
			HistoryMode string `json:"history_mode"`
			HistoryBase *struct {
				ThreadID      string `json:"thread_id"`
				EndByteOffset int64  `json:"end_byte_offset"`
			} `json:"history_base"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(line, &l); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(file), err)
	}
	if l.Type != "session_meta" || l.Payload.HistoryMode != "paginated" || l.Payload.HistoryBase == nil {
		return nil, nil
	}
	b := l.Payload.HistoryBase
	if strings.TrimSpace(b.ThreadID) == "" || b.EndByteOffset <= 0 {
		return nil, nil
	}
	return &codexHistoryLink{thread: strings.ToLower(b.ThreadID), end: b.EndByteOffset}, nil
}

// codexRolloutFile is the rollout named id in the Codex home from's rollout
// is in, preferring the unpacked file when Codex kept both forms. It is ""
// when no rollout of that id is there. A home that cannot be listed is an
// error: the answer is unknown.
func codexRolloutFile(from, id string) (string, error) {
	home := codexHomeOf(from)
	if home == "" {
		return "", nil
	}
	var best string
	var bestMod int64
	for _, dir := range []string{"sessions", "archived_sessions"} {
		err := filepath.WalkDir(filepath.Join(home, dir), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					return nil
				}
				return err
			}
			if d.IsDir() || codexRolloutID(d.Name()) != id {
				return nil
			}
			st, err := d.Info()
			if err != nil {
				return nil // another rollout of the id may still be read
			}
			unpacked := !packed(p)
			if best == "" || (unpacked && packed(best)) || (unpacked == !packed(best) && st.ModTime().UnixNano() > bestMod) {
				best, bestMod = p, st.ModTime().UnixNano()
			}
			return nil
		})
		if err != nil {
			return "", err
		}
	}
	return best, nil
}

// eachLineTo tells fn each whole line of a session file, a packed one
// unpacked, until the bytes read reach to (exclusive). A line that crosses
// to is not read: Codex's places are line boundaries.
func eachLineTo(path string, to int64, fn func([]byte)) error {
	f, err := openLines(path)
	if err != nil {
		return err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<16)
	var n int64
	for {
		b, err := r.ReadBytes('\n')
		if len(b) > 0 {
			if to != math.MaxInt64 && n+int64(len(b)) > to {
				return nil
			}
			fn(b)
			n += int64(len(b))
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
