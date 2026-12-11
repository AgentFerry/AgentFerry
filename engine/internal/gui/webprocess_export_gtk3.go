//go:build linux && cgo && gtk3 && !nogui

package gui

import "C"

// The export lives apart from webprocess_gtk3.go, whose cgo preamble
// defines functions.
//
//export agentferryWebProcessGone
func agentferryWebProcessGone(id C.uint, reason C.int) {
	if f, ok := webProcessGone.Load(uint(id)); ok {
		f.(func(int))(int(reason))
	}
}

//export agentferryWebViewGone
func agentferryWebViewGone(id C.uint) {
	webProcessGone.Delete(uint(id))
}
