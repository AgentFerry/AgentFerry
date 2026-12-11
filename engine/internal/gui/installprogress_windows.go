//go:build windows && !nogui

package gui

import (
	"encoding/binary"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/agentferry/agentferry/engine/internal/settings"
	"github.com/agentferry/agentferry/engine/internal/update"
)

// installProgress shows Windows' task dialog with an indeterminate progress
// bar while a download installs itself and the installed copy starts. The
// copy is of the whole exe (about a hundred megabytes) and the new process
// has to come up before the old one quits; without this, the app looked gone
// after the folder dialog closed, with nothing to show what it was doing.
func installProgress() func() {
	w := installWordsFor(trayLang(settings.Shared().Lang, systemLang))
	update.OnStage = func(stage string) {
		switch stage {
		case "install":
			installProgressShow(w.title, w.installing)
		case "update":
			installProgressShow(w.title, w.updating)
		case "start":
			installProgressShow(w.title, w.starting)
		}
	}
	return func() {
		update.OnStage = nil
		installProgressStop()
	}
}

// installProgressState is the one dialog a process shows while settling.
var installProgressState = struct {
	mu      sync.Mutex
	started bool
	done    bool
	closed  chan struct{}
	hwnd    uintptr
	text    string
}{}

func installProgressShow(title, text string) {
	st := &installProgressState
	st.mu.Lock()
	st.text = text
	if st.started {
		hwnd := st.hwnd
		st.mu.Unlock()
		if hwnd != 0 {
			installProgressText(hwnd, text)
		}
		return
	}
	st.started = true
	st.closed = make(chan struct{})
	closed := st.closed
	st.mu.Unlock()
	go func() {
		runtime.LockOSThread()
		defer close(closed)
		installProgressDialog(title)
	}()
}

func installProgressStop() {
	st := &installProgressState
	st.mu.Lock()
	started, closed, hwnd := st.started, st.closed, st.hwnd
	st.done = true
	st.mu.Unlock()
	if !started {
		return
	}
	if hwnd != 0 {
		installPostMessage(hwnd, wmClose, 0, 0)
	}
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		// The dialog never came up, or it is not responding; the process is
		// about to quit, which takes it down with it.
	}
}

// installProgressDialog shows the dialog until it is closed, reading the
// latest text when it is created. It runs on a thread of its own, as the
// folder dialog does, because Wails sets up the main thread later.
func installProgressDialog(title string) {
	if err := procTaskDialogIndi.Find(); err != nil {
		return
	}
	keep := [][]uint16{}
	str := func(s string) uintptr {
		u, _ := windows.UTF16FromString(s)
		keep = append(keep, u)
		return uintptr(unsafe.Pointer(&u[0]))
	}
	const (
		tdfAllowCancel   = 0x0008
		tdfShowMarquee   = 0x0400 // TDF_SHOW_MARQUEE_PROGRESS_BAR
		tdfSizeToContent = 0x01000000
		appIcon          = 3 // the exe's icon group (build/windows/winres.json)
		cfgSize          = 160
	)
	var mod windows.Handle
	_ = windows.GetModuleHandleEx(0, nil, &mod)
	installProgressState.mu.Lock()
	text := installProgressState.text
	installProgressState.mu.Unlock()
	cfg := make([]byte, cfgSize)
	le := binary.LittleEndian
	le.PutUint32(cfg[0:], cfgSize)
	le.PutUint64(cfg[12:], uint64(mod))
	le.PutUint32(cfg[20:], tdfAllowCancel|tdfShowMarquee|tdfSizeToContent)
	le.PutUint64(cfg[28:], uint64(str(title)))
	le.PutUint64(cfg[36:], appIcon)
	le.PutUint64(cfg[44:], uint64(str(text)))
	le.PutUint64(cfg[140:], uint64(installProgressCallbackPtr)) // pfCallback
	var pressed int32
	procTaskDialogIndi.Call(uintptr(unsafe.Pointer(&cfg[0])), uintptr(unsafe.Pointer(&pressed)), 0, 0)
	runtime.KeepAlive(cfg)
	runtime.KeepAlive(keep)
}

const (
	tdnCreated               = 0
	tdmSetProgressBarMarquee = 0x0400 + 11 // WM_USER + 11
	tdmSetElementText        = 0x0400 + 12 // WM_USER + 12
	tdeMainInstruction       = 3
	wmClose                  = 0x0010
)

var (
	installUser32          = windows.NewLazySystemDLL("user32.dll")
	procInstallSendMessage = installUser32.NewProc("SendMessageW")
	procInstallPostMessage = installUser32.NewProc("PostMessageW")
)

func installSendMessage(hwnd uintptr, msg uintptr, wParam, lParam uintptr) uintptr {
	r, _, _ := procInstallSendMessage.Call(hwnd, msg, wParam, lParam)
	return r
}

func installPostMessage(hwnd uintptr, msg uintptr, wParam, lParam uintptr) {
	procInstallPostMessage.Call(hwnd, msg, wParam, lParam)
}

var installProgressCallbackPtr = syscall.NewCallback(installProgressCallback)

// installProgressCallback starts the marquee when the dialog is created and
// sets it up to close if the work is already finished.
func installProgressCallback(hwnd, msg, wParam, lParam, data uintptr) uintptr {
	if uint32(msg) != tdnCreated {
		return 0
	}
	st := &installProgressState
	st.mu.Lock()
	st.hwnd = hwnd
	text, done := st.text, st.done
	st.mu.Unlock()
	installSendMessage(hwnd, tdmSetProgressBarMarquee, 1, 0)
	if text != "" {
		installProgressText(hwnd, text)
	}
	if done {
		installPostMessage(hwnd, wmClose, 0, 0)
	}
	return 0
}

func installProgressText(hwnd uintptr, text string) {
	u, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	installSendMessage(hwnd, tdmSetElementText, tdeMainInstruction, uintptr(unsafe.Pointer(u)))
}
