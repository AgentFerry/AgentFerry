package api

import (
	"testing"
	"time"
)

func TestClientTooOld(t *testing.T) {
	cases := []struct {
		v, min string
		old    bool
	}{
		{"0.1.0", "0.1.0", false},
		{"0.1.1", "0.1.0", false},
		{"1.0.0", "0.9.9", false},
		{"0.0.9", "0.1.0", true},
		{"0.1.0-beta.1", "0.1.0", false},
		{"v0.1.0", "0.1.0", false},
		{"0.1", "0.1.0", false},
		{"", "0.1.0", false},
		{"0.1.0", "", false},
		{"nightly", "0.1.0", false},
	}
	for _, c := range cases {
		if got := clientTooOld(c.v, c.min); got != c.old {
			t.Errorf("clientTooOld(%q, %q) = %v, want %v", c.v, c.min, got, c.old)
		}
	}
}

func TestLoginLimitLocksAndForgets(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	l := &loginLimit{now: func() time.Time { return now }}
	const key = "ann|127.0.0.1"

	for i := 0; i < loginFails-1; i++ {
		l.fail(key)
	}
	if l.blocked(key) {
		t.Fatal("locked before the fifth wrong password")
	}
	l.fail(key)
	if !l.blocked(key) {
		t.Fatal("not locked after the fifth wrong password")
	}
	now = now.Add(loginLock - time.Minute)
	if !l.blocked(key) {
		t.Fatal("unlocked before the lock ran out")
	}
	now = now.Add(2 * time.Minute)
	if l.blocked(key) {
		t.Fatal("still locked after the lock ran out")
	}
	l.fail(key)
	l.ok(key)
	if l.blocked(key) {
		t.Fatal("a successful sign-in did not forget the failures")
	}
}

func TestLoginLimitWindowExpires(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	l := &loginLimit{now: func() time.Time { return now }}
	const key = "bob|127.0.0.1"
	for i := 0; i < loginFails-1; i++ {
		l.fail(key)
	}
	now = now.Add(loginWindow + time.Minute)
	l.fail(key)
	if l.blocked(key) {
		t.Fatal("failures older than the window still counted")
	}
}
