// Package appdir decides where agentferry keeps its own files: the one place
// every other package asks (#508).
//
// Installed, that is ~/.config/agentferry ($XDG_CONFIG_HOME/agentferry) for what
// agentferry keeps and ~/.cache/agentferry ($XDG_CACHE_HOME/agentferry) for what it
// can fetch again, as it always was. Portable, when a folder named "data"
// (or a file named ".portable") sits beside agentferry, everything agentferry
// keeps goes into that data folder, its caches into data/cache and the
// Windows webview's profile into data/webview2 (no Start-menu shortcut or
// App Paths entry is made either), and
// nothing of agentferry's own is written to the user's profile, the way VS
// Code's portable mode works. "Beside agentferry" is the folder holding the
// executable, with links followed; for a Mac app it is the folder holding
// AgentFerry.app (a file put inside the bundle would break its signature), and
// for an AppImage the folder holding the .AppImage file, not the folder it
// is mounted at while it runs.
//
// What isn't agentferry's own stays where its owner reads it: the agents'
// configs (~/.claude, ~/.codex…), the sign-ins they keep in the system
// keychain, the folders the OS reads for autostart and link handling, and
// temporary folders.
//
// On an installed Linux the runtimes agentferry downloads (Bun) are kept in
// Config()/runtimes, not the cache: a cleaner that empties ~/.cache took
// the ~100MB Bun with it, and every plugin waited for it again (#8376,
// Runtime).
//
// A data folder in a folder every app or download shares (/Applications on
// a Mac; the home folder, Downloads, Desktop and Documents everywhere) is
// taken for agentferry's own only when it already holds agentferry's files and the
// installed folder doesn't, or with a ".portable" marker: a "data" folder
// there is as likely another app's or the user's own. Taking one showed a
// user who had never asked for portable an empty agentferry (#989), and wrote
// agentferry's files into a Downloads\data folder a Windows user's archiver
// empties, so a provider just added was gone (tangle778 on X). Where the
// system keeps Downloads, Desktop or Documents off home (moved to D:\ or
// OneDrive on Windows, ~/下载 on Linux) only a data folder holding none of
// agentferry's files is passed over: before v0.1.2648 those folders weren't
// judged at all, so a data folder there holding agentferry's files is one this
// user's agentferry has been keeping its files in, and an update never moves
// them back to an installed folder from long ago (jwaitq on Discord).
//
// The decision is made once, from the executable as it was when agentferry
// started: an update moving the running copy aside (into .agentferry-update on
// a Mac, to agentferry.exe.old on Windows) leaves it running from somewhere
// else, and its files must not move with it.
package appdir

import (
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

const (
	// DataName is the folder beside agentferry that makes it portable and
	// holds its files.
	DataName = "data"
	// MarkerName is a file beside agentferry that makes it portable too, its
	// files then going into a data folder made beside it.
	MarkerName = ".portable"
)

var (
	once     sync.Once
	portable string // the data folder, or "" when installed
)

// Portable is the data folder agentferry keeps everything in, or "" when it
// isn't portable.
func Portable() string {
	once.Do(func() {
		exe, err := os.Executable()
		if err != nil {
			return
		}
		portable = Resolve(exe)
		if portable == "" {
			if data := Passed(exe); data != "" {
				log.Printf("appdir: %s is beside agentferry but not taken for its portable data: it is in a shared folder and %s has agentferry's files too; a .portable file beside agentferry makes it portable", data, installed())
			}
		}
	})
	return portable
}

// UseExecutable decides again as if agentferry ran from exe ("" for an
// installed agentferry, whatever runs): for tests.
func UseExecutable(exe string) {
	once.Do(func() {})
	portable = ""
	if exe != "" {
		portable = Resolve(exe)
	}
}

// Resolve is the data folder of a agentferry run from exe, or "" when it isn't
// portable.
func Resolve(exe string) string {
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	base := Beside(exe)
	data := filepath.Join(base, DataName)
	if fi, err := os.Stat(filepath.Join(base, MarkerName)); err == nil && !fi.IsDir() {
		return absolute(data)
	}
	if fi, err := os.Stat(data); err == nil && fi.IsDir() && !shared(base, data) {
		return absolute(data)
	}
	return ""
}

// Passed is the data folder beside a agentferry run from exe that holds
// agentferry's files but that Resolve doesn't take for its own, because it is
// in a shared folder while the installed folder has agentferry's files too, or
// "". A data folder holding none of them is someone else's and isn't named.
func Passed(exe string) string {
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	base := Beside(exe)
	data := filepath.Join(base, DataName)
	if fi, err := os.Stat(data); err == nil && fi.IsDir() && hasFiles(data) && Resolve(exe) == "" {
		return absolute(data)
	}
	return ""
}

// shared says whether the data folder in dir can't be taken for agentferry's:
// dir is a folder every app or download shares, where a folder named data
// is as likely another app's or the user's own, and either data holds none
// of agentferry's files or the installed folder holds them too. One who keeps
// agentferry portable there has its files in data and never ran it installed,
// and keeps it portable; a ".portable" marker beside it makes it portable
// whatever is there.
//
// A data folder in the place the system keeps a user folder moved off home
// (movedFolder) is passed over only when it holds none of agentferry's files.
// Releases before v0.1.2648 took any data folder there, so one holding
// agentferry's files is where this agentferry has kept them, maybe for months,
// while an installed folder with files of its own is from before then:
// judging it as in home\Downloads moved a user back to that old setup on
// updating (jwaitq on Discord).
func shared(dir, data string) bool {
	switch {
	case sharedFolder(dir):
		if !hasFiles(data) {
			return true
		}
		in := installed()
		return in != "" && hasFiles(in)
	case movedFolder(dir):
		return !hasFiles(data)
	}
	return false
}

// hasFiles says whether dir holds agentferry's own files.
func hasFiles(dir string) bool {
	for _, f := range []string{"providers.json", "logins.json", "settings.json"} {
		if fi, err := os.Stat(filepath.Join(dir, f)); err == nil && !fi.IsDir() {
			return true
		}
	}
	return false
}

// sharedFolder says whether dir is a folder every app or download shares:
// /Applications and ~/Applications on a Mac, and the home folder, its
// Downloads, Desktop and Documents everywhere, under home. Tests change it.
var sharedFolder = func(dir string) bool {
	var dirs []string
	if runtime.GOOS == "darwin" {
		dirs = append(dirs, "/Applications")
	}
	if h, err := Home(); err == nil {
		dirs = append(dirs, h)
		for _, d := range []string{DownloadsFolder, DesktopFolder, DocumentsFolder} {
			dirs = append(dirs, filepath.Join(h, d))
		}
		if runtime.GOOS == "darwin" {
			dirs = append(dirs, filepath.Join(h, "Applications"))
		}
	}
	return sameAny(dir, dirs)
}

// movedFolder says whether dir is where the system keeps the user's
// Downloads, Desktop or Documents (userFolder), moved off home or not.
var movedFolder = func(dir string) bool {
	var dirs []string
	for _, d := range []string{DownloadsFolder, DesktopFolder, DocumentsFolder} {
		if p := userFolder(d); p != "" {
			dirs = append(dirs, p)
		}
	}
	return sameAny(dir, dirs)
}

// userFolder is UserFolder; tests change it.
var userFolder = UserFolder

func sameAny(dir string, dirs []string) bool {
	for _, d := range dirs {
		if strings.EqualFold(filepath.Clean(dir), filepath.Clean(d)) {
			return true
		}
	}
	return false
}

// installed is the folder an installed agentferry keeps its files in, or ""
// with no home folder.
func installed() string {
	if x := os.Getenv("XDG_CONFIG_HOME"); rooted(x) {
		return filepath.Join(x, "agentferry")
	}
	h, err := Home()
	if err != nil {
		return ""
	}
	return filepath.Join(h, ".config", "agentferry")
}

// Beside is the folder a portable agentferry run from exe keeps its data folder
// in: the executable's own, the one holding the .app on a Mac, the one
// holding the .AppImage on Linux. APPIMAGE counts only for the AppImage
// agentferry runs from (exe under its mount, APPDIR): every program an
// AppImage starts inherits both, a agentferry started from an AppImage
// terminal too.
func Beside(exe string) string {
	if img := os.Getenv("APPIMAGE"); img != "" && runtime.GOOS == "linux" && within(exe, os.Getenv("APPDIR")) {
		return filepath.Dir(img)
	}
	dir := filepath.Dir(exe)
	// …/AgentFerry.app/Contents/MacOS/agentferry
	if filepath.Base(dir) == "MacOS" && filepath.Base(filepath.Dir(dir)) == "Contents" {
		if app := filepath.Dir(filepath.Dir(dir)); strings.EqualFold(filepath.Ext(app), ".app") {
			return filepath.Dir(app)
		}
	}
	return dir
}

// within says whether path lies in the absolute folder dir.
func within(path, dir string) bool {
	if !filepath.IsAbs(dir) {
		return false
	}
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func absolute(p string) string {
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}

// Config is the folder agentferry keeps its settings, providers, usage and the
// rest of its own state in.
func Config() string {
	if p := Portable(); p != "" {
		return p
	}
	if x := os.Getenv("XDG_CONFIG_HOME"); rooted(x) {
		return Join(x, "agentferry")
	}
	return Join(Join(mustHome(), ".config"), "agentferry")
}

// Redirected is the folder agentferry keeps its files in when it is opened
// from the Dock, the Start menu or a desktop launcher (~/.config/agentferry),
// while this agentferry reads them from another that XDG_CONFIG_HOME, set in
// the shell it was run from, names; "" when they are the same, or agentferry
// is portable. A agentferry run in such a shell sees none of what the app's
// window shows.
func Redirected() string {
	if Portable() != "" || os.Getenv("XDG_CONFIG_HOME") == "" {
		return ""
	}
	h, err := Home()
	if err != nil {
		return ""
	}
	if def := filepath.Join(h, ".config", "agentferry"); filepath.Clean(def) != filepath.Clean(Config()) {
		return def
	}
	return ""
}

// Cache is the folder for what agentferry can fetch again (the models.dev
// catalog, exchange rates, market lists).
func Cache() string {
	if p := Portable(); p != "" {
		return Join(p, "cache")
	}
	if x := os.Getenv("XDG_CACHE_HOME"); rooted(x) {
		return Join(x, "agentferry")
	}
	return Join(Join(mustHome(), ".cache"), "agentferry")
}

// Logs is the folder the desktop app writes its log in, where each system
// keeps an app's logs: ~/Library/Logs/agentferry on a Mac (beside the launch
// agent's serve.log, `agentferry daemon install`), %LOCALAPPDATA%\agentferry\logs
// on Windows, and $XDG_STATE_HOME/agentferry (~/.local/state/agentferry) elsewhere;
// portable, data/logs. A user asked for agentferry's log finds it there
// (rayem1w on X: the app opened from the Finder had written none).
func Logs() string {
	return logsOn(runtime.GOOS)
}

// logsOn is Logs as it is on goos, for tests of every system's folder.
func logsOn(goos string) string {
	if p := Portable(); p != "" {
		return filepath.Join(p, "logs")
	}
	switch goos {
	case "darwin":
		return filepath.Join(mustHome(), "Library", "Logs", "agentferry")
	case "windows":
		local := os.Getenv("LOCALAPPDATA")
		if !rooted(local) {
			local = filepath.Join(mustHome(), "AppData", "Local")
		}
		return filepath.Join(local, "agentferry", "logs")
	}
	if x := os.Getenv("XDG_STATE_HOME"); rooted(x) {
		return filepath.Join(x, "agentferry")
	}
	return filepath.Join(mustHome(), ".local", "state", "agentferry")
}

// WebView is the folder the Windows webview (WebView2) keeps its profile
// in — its cache, cookies and the pages' storage — or "" for its own
// default. Installed, that default is %APPDATA%\<exe name>, as it always
// was, so nothing kept there is lost; portable, it is data\webview2, so a
// portable agentferry leaves no agentferry.exe folder in the user's AppData (#508).
// A Windows agentferry installed from a download under another name
// (update.Settle) keeps the profile it had there: the WebViewNote beside
// it names that folder.
func WebView() string {
	if p := Portable(); p != "" {
		return filepath.Join(p, "webview2")
	}
	if runtime.GOOS != "windows" {
		return ""
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return noted(filepath.Join(filepath.Dir(exe), WebViewNote))
}

// WebViewNote is the file beside an installed Windows agentferry naming the
// webview profile it keeps, the one it had where it was downloaded.
const WebViewNote = "webview-profile"

// noted is the absolute folder the note at path names, "" when there is
// no such note.
func noted(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	if p := strings.TrimSpace(string(b)); filepath.IsAbs(p) {
		return p
	}
	return ""
}

// SystemCache is the cache folder the OS names for agentferry
// (~/Library/Caches/agentferry on a Mac, %LocalAppData%\agentferry on Windows),
// which a few caches have always used; portable, it is Cache.
func SystemCache() (string, error) {
	if p := Portable(); p != "" {
		return filepath.Join(p, "cache"), nil
	}
	d, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "agentferry"), nil
}
