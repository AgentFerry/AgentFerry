package password

import (
	"strings"
	"testing"
)

func TestHashAndCheck(t *testing.T) {
	encoded, err := Hash("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(encoded, "argon2id$v=19$m=65536,t=3,p=2$") {
		t.Fatalf("hash = %q, want the current parameters", encoded)
	}
	if err := Check(encoded, "correct horse battery staple"); err != nil {
		t.Fatalf("the password was not taken: %v", err)
	}
	if err := Check(encoded, "wrong"); err != ErrMismatch {
		t.Fatalf("wrong password: %v, want ErrMismatch", err)
	}
}

func TestHashIsSalted(t *testing.T) {
	a, err := Hash("same")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Hash("same")
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("two hashes of one password are the same: no salt")
	}
}

func TestCheckMalformed(t *testing.T) {
	for _, encoded := range []string{
		"",
		"plain text",
		"argon2id$v=19$m=65536,t=3,p=2$onlyfive",
		"argon2id$v=19$m=x,t=3,p=2$c2FsdA$aGFzaA",
		"bcrypt$v=19$m=1,t=1,p=1$c2FsdA$aGFzaA",
	} {
		if err := Check(encoded, "x"); err == nil || err == ErrMismatch {
			t.Errorf("Check(%q) = %v, want a format error", encoded, err)
		}
	}
}
