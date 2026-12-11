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

func init() {
	expandShort = func(p string) string {
		long, err := longPath(p)
		if err != nil || long == "" {
			return p
		}
		return long
	}
}

func shortPathName(p string) (string, error) {
	p16, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return "", err
	}
	n, err := windows.GetShortPathName(p16, nil, 0)
	if err != nil || n == 0 {
		return "", err
	}
	buf := make([]uint16, n)
	n, err = windows.GetShortPathName(p16, &buf[0], n)
	if err != nil || n == 0 {
		return "", err
	}
	return windows.UTF16ToString(buf[:n]), nil
}

func longPath(p string) (string, error) {
	p16, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return "", err
	}
	n, err := windows.GetLongPathName(p16, nil, 0)
	if err != nil || n == 0 {
		return "", err
	}
	buf := make([]uint16, n)
	n, err = windows.GetLongPathName(p16, &buf[0], n)
	if err != nil || n == 0 {
		return "", err
	}
	return windows.UTF16ToString(buf[:n]), nil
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
