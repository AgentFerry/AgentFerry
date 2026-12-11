//go:build windows

package sessions

import (
	"os"

	"golang.org/x/sys/windows"
)

// FileIdentity is the volume serial and file index Windows reports for
// path. Two names of one file share it.
func FileIdentity(path string) (dev, ino uint64, ok bool) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()
	var fi windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &fi); err != nil {
		return 0, 0, false
	}
	return uint64(fi.VolumeSerialNumber), uint64(fi.FileIndexHigh)<<32 | uint64(fi.FileIndexLow), true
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
