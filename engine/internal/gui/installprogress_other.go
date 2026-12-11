//go:build !windows && !nogui

package gui

// installProgress: only Windows installs a download itself, so there is no
// copy to show progress for elsewhere.
func installProgress() func() { return func() {} }
