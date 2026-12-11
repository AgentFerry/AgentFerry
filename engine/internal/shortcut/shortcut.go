// Package shortcut puts agentferry in the Start menu on Windows. There it is
// one exe with no installer, so nothing else would: the first start of the
// desktop app makes a AgentFerry shortcut in the user's Start menu opening the
// exe it runs as, and Windows search finds it by that. It is made once:
// agentferry remembers it did, and a shortcut the user deleted stays deleted
// (#508); one still there is pointed at the exe again when that was moved.
// A portable agentferry (a data folder beside it) makes none and registers
// nothing, leaving no trace on the machine. Elsewhere it does nothing —
// the Mac has the app in Applications, Linux its own ways.
package shortcut

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/agentferry/agentferry/engine/internal/appdir"
	"github.com/agentferry/agentferry/engine/internal/lazyre"
)

// Name is what the shortcut is called, and what Windows search finds.
const Name = "AgentFerry"

// StateName is the file in agentferry's folder recording that the shortcut was
// made, and for which exe.
const StateName = "start-menu-shortcut"

// what Ensure asks of the system; the tests put fakes in
var (
	// startMenu is where the shortcut goes (…\Start Menu\Programs\AgentFerry.lnk)
	startMenu = startMenuLink
	// writeLink has the shortcut at lnk open exe, and reports whether it had to
	writeLink = writeShortcut
	// register has Win+R and `start agentferry` find exe
	register = registerAppPath
	// registered reports whether a agentferry registered itself there before
	registered = registeredAppPath
)

// Ensure makes the shortcut on the first start, keeps it pointed at this
// agentferry after that while it is there, and never makes it again once the
// user deleted it. A portable agentferry makes none. It fails quietly — agentferry
// runs the same without one — and is skipped with AGENTFERRY_NO_SHORTCUT=1
// (tests, sandboxes).
func Ensure() {
	if os.Getenv("AGENTFERRY_NO_SHORTCUT") == "1" {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	if err := ensure(Target(exe), appdir.Portable(), filepath.Join(appdir.Config(), StateName)); err != nil {
		log.Println("start menu shortcut:", err)
	}
}

// errNoStartMenu is startMenu's answer where there is none (off Windows).
var errNoStartMenu = errors.New("no Start menu here")

// ensure is Ensure for exe, portable being the data folder of a portable
// agentferry ("" installed) and state the file remembering the shortcut was
// made.
func ensure(exe, portable, state string) error {
	if portable != "" {
		return nil
	}
	lnk, err := startMenu()
	if errors.Is(err, errNoStartMenu) {
		return nil
	}
	// a agentferry from before the state file registered itself at every start
	before := registered()
	register(exe)
	if err != nil {
		return err
	}
	_, gone := os.Stat(lnk)
	if gone != nil {
		if _, err := os.Stat(state); err == nil {
			// made once already: the user deleted it, and it stays deleted
			return nil
		}
		if before {
			// an older agentferry made it at its every start, and it is gone:
			// the user deleted it, so it isn't made again now either
			return remember(state, exe)
		}
	}
	if _, err := writeLink(lnk, exe); err != nil {
		return err
	}
	return remember(state, exe)
}

// remember records in state that the shortcut was made, for exe.
func remember(state, exe string) error {
	if err := os.MkdirAll(filepath.Dir(state), 0o755); err != nil {
		return err
	}
	return os.WriteFile(state, []byte(exe+"\n"), 0o644)
}

// aside is what an update moves the exe it replaces to, or stages the new
// one as: agentferry.exe.old, agentferry.exe.old-2…, agentferry.exe.new
var aside = lazyre.New(`(?i)(\.exe)\.(old(-\d+)?|new)$`)

// Target is what the shortcut opens for exe: exe itself, but for a agentferry
// left running from where an update moved it aside, the exe in its place,
// which is what the next start runs. An update replaces the exe where it
// is, so the shortcut stays good through it.
func Target(exe string) string {
	return aside.ReplaceAllString(exe, "$1")
}

// Stale reports whether a shortcut opening target in dir is not one for
// exe: there is none yet, or the exe was moved. Windows paths are the same
// in any case.
func Stale(target, dir, exe string) bool {
	same := func(a, b string) bool {
		return a != "" && strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return !same(target, exe) || !same(dir, filepath.Dir(exe))
}

// UninstallArgs are what Windows' Installed apps runs agentferry with for its
// Uninstall: the app's window on Settings › Uninstall agentferry, which asks
// first and puts every agent back before agentferry's files go. It is started
// with no console, so the terminal's `agentferry uninstall` couldn't ask.
var UninstallArgs = []string{"uninstall", "--window"}

// UninstallCommand is the command line Installed apps runs for exe.
func UninstallCommand(exe string) string {
	return `"` + exe + `" ` + strings.Join(UninstallArgs, " ")
}

// ProductCode names agentferry's Installed apps entry, the key under
// …\CurrentVersion\Uninstall. winget reads that name as the app's
// product code and takes an entry for the package declaring it. Under
// "agentferry", the name it had before, winget took agentferry for
// newdee.AgentFerry, an unrelated app whose NSIS installer declares product
// code "agentferry" and writes that same key, and `winget upgrade` installed
// it (liushiqi on X). This one is agentferry's own: the app's identity in
// its Windows manifest (build/windows/winres.json).
const ProductCode = "ai.agentferry.agentferry"

// LegacyProductCode is the name the entry had before ProductCode. An
// entry under it is moved, while it is agentferry's (OwnUninstall).
const LegacyProductCode = "agentferry"

// Publisher is the entry's publisher: the one winget's own packages of
// agentferry name (yetone.AgentFerry.CLI). winget also matches an entry to a
// package by its name and publisher, so this one matches agentferry's only.
const Publisher = "yetone"

// OwnUninstall reports whether cmd, an entry's UninstallString, is the
// one agentferry writes (UninstallCommand): the entry is agentferry's. Another
// app's entry under the same name (newdee.AgentFerry's runs its
// uninstall.exe) is not, and stays.
func OwnUninstall(cmd string) bool {
	exe, ok := strings.CutSuffix(cmd, `" `+strings.Join(UninstallArgs, " "))
	return ok && len(exe) > 1 && exe[0] == '"' && !strings.Contains(exe[1:], `"`)
}

// what Remove asks of the system besides startMenu; the tests put fakes in
var unregister = unregisterAppPath

// Remove takes out what Ensure made, for agentferry uninstall: the Start menu
// shortcut, the App Paths and Installed apps entries while they name exe
// (or an exe gone), and
// the record of having made them. A portable agentferry made none, and an
// entry another copy of agentferry registered stays that copy's.
func Remove(exe string) error {
	var errs []error
	if lnk, err := startMenu(); err == nil {
		if err := os.Remove(lnk); err != nil && !os.IsNotExist(err) {
			errs = append(errs, err)
		}
	} else if !errors.Is(err, errNoStartMenu) {
		errs = append(errs, err)
	}
	if err := unregister(Target(exe)); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}
