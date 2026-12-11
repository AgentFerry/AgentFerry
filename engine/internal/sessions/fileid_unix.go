//go:build unix

package sessions

import "golang.org/x/sys/unix"

// FileIdentity is the device and inode of path. Two names of one file,
// a hard link included, share it. A path that cannot be stated is not
// an identity.
func FileIdentity(path string) (dev, ino uint64, ok bool) {
	var st unix.Stat_t
	if err := unix.Stat(path, &st); err != nil {
		return 0, 0, false
	}
	return uint64(st.Dev), uint64(st.Ino), true
}

// SameFile says a and b are one file on this system.
func SameFile(a, b string) bool {
	da, ia, oka := FileIdentity(a)
	db, ib, okb := FileIdentity(b)
	if !oka || !okb {
		return false
	}
	return da == db && ia == ib
}
