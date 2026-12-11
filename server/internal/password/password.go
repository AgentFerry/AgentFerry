// Package password hashes and checks a server account's password with
// Argon2id, in the PHC string format (argon2id$v=19$m=…,t=…,p=…$salt$hash),
// so the stored form carries its own parameters and can be strengthened
// later without a schema change.
package password

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

// The current cost: 64 MiB, three passes, two lanes. A sign-in runs it once,
// so a server should not raise these without measuring the login path.
const (
	Memory  uint32 = 64 * 1024
	Time    uint32 = 3
	Threads uint8  = 2
	KeyLen  uint32 = 32
	SaltLen        = 16
)

// ErrMismatch is a password that does not match its hash.
var ErrMismatch = errors.New("password does not match")

// Hash is password hashed with a fresh salt, in PHC form.
func Hash(password string) (string, error) {
	salt := make([]byte, SaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, Time, Memory, Threads, KeyLen)
	return fmt.Sprintf("argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, Memory, Time, Threads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key)), nil
}

// Check says whether password is the one encoded holds.
func Check(encoded, password string) error {
	parts := strings.Split(encoded, "$")
	if len(parts) != 5 || parts[0] != "argon2id" || parts[1] != "v=19" {
		return errors.New("password hash is not argon2id v=19")
	}
	var m, t uint32
	var p uint8
	for _, kv := range strings.Split(parts[2], ",") {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			return errors.New("password hash parameters don't parse")
		}
		n, err := strconv.ParseUint(v, 10, 32)
		if err != nil {
			return errors.New("password hash parameters don't parse")
		}
		switch k {
		case "m":
			m = uint32(n)
		case "t":
			t = uint32(n)
		case "p":
			p = uint8(n)
		default:
			return errors.New("password hash parameters don't parse")
		}
	}
	if m == 0 || t == 0 || p == 0 {
		return errors.New("password hash parameters are incomplete")
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil {
		return errors.New("password salt doesn't parse")
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return errors.New("password hash doesn't parse")
	}
	got := argon2.IDKey([]byte(password), salt, t, m, p, uint32(len(want)))
	if subtle.ConstantTimeCompare(got, want) != 1 {
		return ErrMismatch
	}
	return nil
}
