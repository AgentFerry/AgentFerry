package timeline

import (
	"encoding/json"
	"testing"
	"time"
)

func part(role, text string) json.RawMessage {
	b, _ := json.Marshal(map[string]any{"role": role, "kind": "text", "text": text})
	return b
}

func payloadOf(title string, cut bool, parts ...json.RawMessage) json.RawMessage {
	b, _ := json.Marshal(map[string]any{"title": title, "cut": cut, "parts": parts})
	return b
}

func copyOf(device string, pushed time.Time, title string, cut bool, parts ...json.RawMessage) Copy {
	return Copy{Device: device, DeviceName: device, Title: title, Pushed: pushed, Payload: payloadOf(title, cut, parts...)}
}

func TestOneCopyIsItself(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	c := copyOf("laptop", t0, "Fix the build", false, part("user", "hello"), part("assistant", "hi"))
	c.Last = t0
	tl := Merge("claude", "s1", []Copy{c})
	if len(tl.Parts) != 2 || tl.Shared != 2 || tl.Diverged || !tl.Complete {
		t.Fatalf("got %+v", tl)
	}
	if tl.Parts[0].Text != "hello" || tl.Parts[0].Device != "" {
		t.Fatalf("a single copy's parts must not be labelled: %+v", tl.Parts)
	}
	if tl.Title != "Fix the build" || len(tl.Copies) != 1 {
		t.Fatalf("got %+v", tl)
	}
}

func TestSharedPrefixThenBranches(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	a := copyOf("alpha", t0, "A", false, part("user", "one"), part("assistant", "two"), part("user", "alpha only"))
	b := copyOf("beta", t0, "B", false, part("user", "one"), part("assistant", "two"), part("user", "beta only"))
	tl := Merge("claude", "s1", []Copy{a, b})
	if tl.Shared != 2 {
		t.Fatalf("shared = %d, want 2", tl.Shared)
	}
	if len(tl.Parts) != 4 {
		t.Fatalf("parts = %d, want 4: %+v", len(tl.Parts), tl.Parts)
	}
	if tl.Parts[0].Device != "" || tl.Parts[1].Device != "" {
		t.Fatalf("the shared prefix must not be labelled: %+v", tl.Parts)
	}
	if tl.Parts[2].Text != "alpha only" || tl.Parts[2].Device != "alpha" {
		t.Fatalf("first tail: %+v", tl.Parts[2])
	}
	if tl.Parts[3].Text != "beta only" || tl.Parts[3].Device != "beta" {
		t.Fatalf("second tail: %+v", tl.Parts[3])
	}
	if !tl.Diverged || !tl.Complete {
		t.Fatalf("diverged=%v complete=%v", tl.Diverged, tl.Complete)
	}
}

func TestSamePrefixDifferentOrderIsShared(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	a := copyOf("a", t0, "", false, json.RawMessage(`{"role":"user","text":"hi"}`))
	b := copyOf("b", t0, "", false, json.RawMessage(`{"text":"hi","role":"user"}`))
	tl := Merge("claude", "s1", []Copy{a, b})
	if tl.Shared != 1 || tl.Diverged || len(tl.Parts) != 1 {
		t.Fatalf("key order must not make copies different: %+v", tl)
	}
}

func TestThreeCopiesAndNewestTitle(t *testing.T) {
	old := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	newer := old.Add(time.Hour)
	one := copyOf("one", old, "old title", false, part("user", "shared"), part("user", "one tail"))
	two := copyOf("two", old, "", false, part("user", "shared"), part("user", "two tail"))
	three := copyOf("three", newer, "new title", false, part("user", "shared"))
	tl := Merge("claude", "s1", []Copy{three, one, two})
	if tl.Title != "new title" {
		t.Fatalf("title = %q, want the latest push's", tl.Title)
	}
	if tl.Shared != 1 || len(tl.Parts) != 3 {
		t.Fatalf("shared=%d parts=%d: %+v", tl.Shared, len(tl.Parts), tl.Parts)
	}
	if tl.Parts[1].Device != "one" || tl.Parts[2].Device != "two" {
		t.Fatalf("tails must be in computer order and labelled: %+v", tl.Parts)
	}
	if !tl.Complete {
		t.Fatalf("copies were not cut")
	}
}

func TestCutCopyIsNotComplete(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	c := copyOf("a", t0, "", true, part("user", "only some"))
	tl := Merge("claude", "s1", []Copy{c})
	if tl.Complete {
		t.Fatalf("a cut payload cannot be complete: %+v", tl)
	}
	if len(tl.Copies) != 1 || !tl.Copies[0].Cut {
		t.Fatalf("copy must report its cut: %+v", tl.Copies)
	}
}

func TestUnreadablePayloadIsNotComplete(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	c := Copy{Device: "a", DeviceName: "a", Pushed: t0, Payload: json.RawMessage(`{"parts":`)}
	tl := Merge("claude", "s1", []Copy{c})
	if tl.Complete {
		t.Fatalf("a payload the server cannot read must not claim completeness")
	}
	if tl.Diverged {
		t.Fatalf("one copy cannot be diverged")
	}
}

func TestNoCopies(t *testing.T) {
	tl := Merge("claude", "s1", nil)
	if tl.Parts == nil || tl.Copies == nil {
		t.Fatalf("empty lists must be [] in JSON, not null: %+v", tl)
	}
	if len(tl.Parts) != 0 || len(tl.Copies) != 0 {
		t.Fatalf("got %+v", tl)
	}
}
