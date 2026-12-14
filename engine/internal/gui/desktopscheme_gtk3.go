//go:build linux && cgo && gtk3 && !nogui

package gui

/*
#cgo pkg-config: gtk+-3.0
#include "desktopscheme_gtk3.h"
*/
import "C"

// gtkPreferDark has GTK prefer the desktop's scheme (agentferry_prefer_dark),
// on its main loop.
func gtkPreferDark(s desktopScheme) { C.agentferry_prefer_dark_later(C.int(s)) }
