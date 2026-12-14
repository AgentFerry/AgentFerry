package projectfork

// The ChatGPT desktop app — the Codex app — does not read the
// [projects."folder"] tables in ~/.codex/config.toml that the codex CLI
// trusts. Its Projects page is served by the Codex app-server, which keeps
// projects and their roots in ~/.codex/state_5.sqlite and only writes them
// through the project/* JSON-RPC methods. A ferry to codex must add the
// folder there as well, or the CLI knows the project while the app's
// Projects page never shows it.
//
// Every call here starts a short-lived `codex app-server` on stdio, sends
// initialize and one request, and reads the answer. The app-server is the
// same one the desktop app runs, so the write lands in the store the app
// reads, and the idempotency key keeps a repeated ferry on one project.

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// errCodexAppUnavailable means no codex executable could be run, so the
// app's project list was not checked or written. A ferry still succeeds: a
// user who only runs the codex CLI has no app project store to update.
var errCodexAppUnavailable = errors.New("the Codex app-server is not available")

// codexAppFerryMark is the metadata key that says agentferry created this
// app project. Undo removes only projects carrying it, never one the user
// made in the app with the same folder.
const codexAppFerryMark = "agentferry"

// codexAppRequest is one JSON-RPC call after initialize.
type codexAppRequest struct {
	Method string
	Params any
}

// codexAppRun answers one request through a fresh app-server. It is a
// variable so tests can answer without the real Codex app.
var codexAppRun = runCodexAppServer

type codexAppProject struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Roots    []codexAppRoot    `json:"roots"`
	Metadata map[string]string `json:"metadata"`
}

type codexAppRoot struct {
	Path string `json:"path"`
}

func (p codexAppProject) hasRoot(dir string) bool {
	for _, r := range p.Roots {
		if sameProjectPath(r.Path, dir) {
			return true
		}
	}
	return false
}

// codexAppEnsure adds dir to the Codex app's project list when it is not
// there, and returns the project id and whether this call created it.
// A project whose root already is dir is left alone.
func codexAppEnsure(dir string) (id string, created bool, err error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", false, err
	}
	projects, err := codexAppProjects()
	if err != nil {
		return "", false, err
	}
	for _, p := range projects {
		if p.hasRoot(abs) {
			return p.ID, false, nil
		}
	}
	params := map[string]any{
		"name":           filepath.Base(abs),
		"roots":          []codexAppRoot{{Path: abs}},
		"metadata":       map[string]string{codexAppFerryMark: "ferried"},
		"idempotencyKey": codexAppKey(abs),
	}
	raw, err := codexAppRun(codexAppRequest{Method: "project/create", Params: params})
	if err != nil && strings.Contains(err.Error(), "idempotency key refers to deleted project") {
		// The project this ferry made was deleted in the app. A new key
		// makes a new one instead of failing the ferry forever.
		params["idempotencyKey"] = codexAppKey(abs) + "-" + hex.EncodeToString([]byte(time.Now().UTC().Format("20060102150405")))
		raw, err = codexAppRun(codexAppRequest{Method: "project/create", Params: params})
	}
	if err != nil {
		return "", false, err
	}
	var got struct {
		Project codexAppProject `json:"project"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		return "", false, err
	}
	if got.Project.ID == "" {
		return "", false, errors.New("the Codex app did not return the project it made")
	}
	if !got.Project.hasRoot(abs) {
		return "", false, errors.New("the Codex app's project list does not show this folder")
	}
	return got.Project.ID, true, nil
}

// codexAppForget removes the app projects this ferry created for dir. A
// project the app made for the same folder has no ferry mark and stays.
func codexAppForget(dir string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	projects, err := codexAppProjects()
	if err != nil {
		return err
	}
	var first error
	for _, p := range projects {
		if p.Metadata[codexAppFerryMark] != "ferried" || !p.hasRoot(abs) {
			continue
		}
		if _, err := codexAppRun(codexAppRequest{Method: "project/delete", Params: map[string]any{"projectId": p.ID}}); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// codexAppProjects reads the app's project list, following its cursor.
func codexAppProjects() ([]codexAppProject, error) {
	var out []codexAppProject
	cursor := any(nil)
	for page := 0; page < 20; page++ {
		params := map[string]any{"limit": 100}
		if cursor != nil {
			params["cursor"] = cursor
		}
		raw, err := codexAppRun(codexAppRequest{Method: "project/list", Params: params})
		if err != nil {
			return nil, err
		}
		var got struct {
			Data       []codexAppProject `json:"data"`
			NextCursor *string           `json:"nextCursor"`
		}
		if err := json.Unmarshal(raw, &got); err != nil {
			return nil, err
		}
		out = append(out, got.Data...)
		if got.NextCursor == nil || *got.NextCursor == "" {
			break
		}
		cursor = *got.NextCursor
	}
	return out, nil
}

// codexAppKey is a stable UUID for a folder, so ferrying to the same folder
// again asks the app-server for the same project rather than a second one.
func codexAppKey(dir string) string {
	sum := sha256.Sum256([]byte("agentferry\x00" + strings.ToLower(filepath.Clean(dir))))
	sum[6] = sum[6]&0x0f | 0x40
	sum[8] = sum[8]&0x3f | 0x80
	h := hex.EncodeToString(sum[:16])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// runCodexAppServer sends initialize and req to `codex app-server` and
// returns the answer to req.
func runCodexAppServer(req codexAppRequest) (json.RawMessage, error) {
	bin, ok := codexExecutable()
	if !ok {
		return nil, errCodexAppUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "app-server")
	cmd.Stderr = io.Discard
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("%w: %v", errCodexAppUnavailable, err)
	}
	defer func() {
		_ = stdin.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	enc := json.NewEncoder(stdin)
	if err := enc.Encode(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize",
		"params": map[string]any{
			"clientInfo":   map[string]any{"name": "agentferry", "version": "1"},
			"capabilities": map[string]any{"experimentalApi": true},
		},
	}); err != nil {
		return nil, err
	}
	if err := enc.Encode(map[string]any{"jsonrpc": "2.0", "id": 2, "method": req.Method, "params": req.Params}); err != nil {
		return nil, err
	}
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		var msg struct {
			ID     *int            `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(sc.Bytes(), &msg) != nil || msg.ID == nil || *msg.ID != 2 {
			continue
		}
		if msg.Error != nil {
			return nil, fmt.Errorf("codex app-server: %s", msg.Error.Message)
		}
		return msg.Result, nil
	}
	if ctx.Err() != nil {
		return nil, fmt.Errorf("%w: %v", errCodexAppUnavailable, ctx.Err())
	}
	return nil, fmt.Errorf("%w: it stopped before answering", errCodexAppUnavailable)
}

// codexExecutable finds the codex CLI that runs the app server. The desktop
// app keeps a versioned copy under LocalAppData; the VS Code extension
// carries its own. A codex in PATH wins only when it is a real executable.
func codexExecutable() (string, bool) {
	if p, err := exec.LookPath("codex"); err == nil && (runtime.GOOS != "windows" || strings.HasSuffix(strings.ToLower(p), ".exe")) {
		return p, true
	}
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "windows" {
		var patterns []string
		if la := os.Getenv("LOCALAPPDATA"); la != "" {
			patterns = append(patterns, filepath.Join(la, "OpenAI", "Codex", "bin", "*", "codex.exe"))
		}
		if home != "" {
			patterns = append(patterns, filepath.Join(home, ".vscode", "extensions", "openai.chatgpt-*", "bin", "windows-x86_64", "codex.exe"))
		}
		best := ""
		var bestAt time.Time
		for _, pat := range patterns {
			matches, _ := filepath.Glob(pat)
			for _, p := range matches {
				fi, err := os.Stat(p)
				if err != nil || fi.IsDir() {
					continue
				}
				if best == "" || fi.ModTime().After(bestAt) {
					best, bestAt = p, fi.ModTime()
				}
			}
		}
		return best, best != ""
	}
	if home != "" {
		for _, p := range []string{
			filepath.Join(home, ".local", "bin", "codex"),
			filepath.Join(home, ".codex", "bin", "codex"),
		} {
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
				return p, true
			}
		}
	}
	return "", false
}
