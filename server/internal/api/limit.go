package api

import (
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Sign-in attempts are counted per name and connection: a server reachable by
// others is the target of a password guessing run sooner or later, and the
// account list is not the place to learn that a password was found.
const (
	loginFails  = 5
	loginWindow = 15 * time.Minute
	loginLock   = 10 * time.Minute
)

type loginAttempts struct {
	fails int
	first time.Time // the window's start
	until time.Time // locked until, while it is in the future
}

type loginLimit struct {
	mu  sync.Mutex
	m   map[string]loginAttempts
	now func() time.Time
}

func (l *loginLimit) clock() time.Time {
	if l.now != nil {
		return l.now()
	}
	return time.Now()
}

// blocked says whether this name and connection has failed too often lately.
func (l *loginLimit) blocked(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	a, ok := l.m[key]
	if !ok {
		return false
	}
	now := l.clock()
	if !a.until.IsZero() {
		if now.Before(a.until) {
			return true
		}
		delete(l.m, key)
		return false
	}
	if now.Sub(a.first) > loginWindow {
		delete(l.m, key)
	}
	return false
}

// fail counts one wrong password, locking the key after enough of them.
func (l *loginLimit) fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.m == nil {
		l.m = map[string]loginAttempts{}
	}
	if len(l.m) > 4096 {
		// a password run under many names should not grow this without end
		l.m = map[string]loginAttempts{}
	}
	now := l.clock()
	a, ok := l.m[key]
	if !ok || now.Sub(a.first) > loginWindow {
		a = loginAttempts{first: now}
	}
	a.fails++
	if a.fails >= loginFails {
		a.until = now.Add(loginLock)
	}
	l.m[key] = a
}

// ok forgets the failures: this name and connection signed in.
func (l *loginLimit) ok(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.m, key)
}

func loginKey(r *http.Request, username string) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return strings.ToLower(strings.TrimSpace(username)) + "|" + host
}

// clientTooOld says whether v is below min. Versions that don't parse are not
// refused: the client states its version for the server's information, and a
// strange one is already covered by the protocol handshake (/v2/info).
func clientTooOld(v, min string) bool {
	if strings.TrimSpace(min) == "" || strings.TrimSpace(v) == "" {
		return false
	}
	have, ok := versionParts(v)
	if !ok {
		return false
	}
	need, ok := versionParts(min)
	if !ok {
		return false
	}
	for i := 0; i < 3; i++ {
		if have[i] != need[i] {
			return have[i] < need[i]
		}
	}
	return false
}

func versionParts(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	// a pre-release or build suffix does not change which release it is
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) == 0 || len(parts) > 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
