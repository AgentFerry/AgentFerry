package sessions

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// The Codex app (ChatGPT.app's Codex, 26.x) lists its threads from
// <CODEX_HOME>/sqlite/codex.db, not from the rollout files. Once its first
// sweep is done it only takes in threads newer than its watermark, so a
// rollout another program wrote is not enough for the app to show it.
// CodexFerryThread puts one carried rollout into the app's catalog and into
// the state database the app-server reads thread/list from, with the columns
// and units those two real schemas use. Nothing is invented: a Codex
// without those databases keeps the rollout and the ferry says so.

// CodexFerryMark is put on the rows this package wrote so a later scan can
// tell a ferried thread from one the user made, and Undo can take only its
// own rows out. The app's catalog has no agentferry column of its own: the
// mark lives in source_kind, which the app uses for the thread's origin.
const CodexFerryMark = "agentferry-ferry"

// CodexCatalogRow is one row put into the app's catalog, and the database
// it went into. Undo deletes exactly this (host, thread) pair.
type CodexCatalogRow struct {
	DB     string `json:"db"`
	Host   string `json:"host"`
	Thread string `json:"thread"`
}

// CodexFerryResult says which of Codex's own lists now name a carried
// thread. Catalog is the app's list; State is the app-server's threads
// table. Either can be absent on a Codex that has no desktop app.
type CodexFerryResult struct {
	Catalog []CodexCatalogRow `json:"catalog,omitempty"`
	State   []CodexCatalogRow `json:"state,omitempty"`
}

// CodexFerryThread makes a carried rollout visible in Codex's own lists.
// home is the Codex folder the rollout was written under; path is the
// rollout's file; at is when it was made. Only databases that already exist
// and have the real tables are changed. A version of the app whose schema
// is not known is left alone, and the caller can say so.
func CodexFerryThread(home, id, path, cwd, title string, at time.Time) (CodexFerryResult, error) {
	var out CodexFerryResult
	if home == "" || id == "" || path == "" || cwd == "" || at.IsZero() {
		return out, errors.New("a Codex ferry needs its folder, thread, rollout, cwd and time")
	}
	fi, err := os.Stat(path)
	if err != nil {
		return out, err
	}
	if !fi.Mode().IsRegular() {
		return out, fmt.Errorf("%s is not a rollout file", path)
	}
	var first error
	for _, db := range codexCatalogDBs(home) {
		rows, err := addCodexCatalogRows(db, id, path, cwd, title, at)
		if err != nil && first == nil {
			first = err
		}
		out.Catalog = append(out.Catalog, rows...)
	}
	for _, db := range codexStateDBs(home) {
		rows, err := addCodexStateRows(db, id, path, cwd, title, at)
		if err != nil && first == nil {
			first = err
		}
		out.State = append(out.State, rows...)
	}
	return out, first
}

// CodexListsThread reads the app's catalog and state database independently
// of the ferry's own writer: the answer a ferry's "native visible" check
// needs. home is one Codex folder; "" means every one of the user's, as
// CodexDirs resolves them. A read that fails is unknown, not "not there",
// so the error is returned with the answer.
func CodexListsThread(home, id string) (catalog, state bool, err error) {
	if id == "" {
		return false, false, nil
	}
	dirs := []string{home}
	if home == "" {
		dirs = CodexDirs()
	}
	for _, dir := range dirs {
		for _, p := range codexCatalogDBs(dir) {
			ok, e := codexCatalogHas(p, id)
			if e != nil && err == nil {
				err = e
			}
			catalog = catalog || ok
		}
		for _, p := range codexStateDBs(dir) {
			ok, e := codexStateHas(p, id)
			if e != nil && err == nil {
				err = e
			}
			state = state || ok
		}
	}
	return catalog, state, err
}

// CodexDropFerryThread takes a ferry's rows out of both lists. A row the
// app wrote again in the meantime is recognised by the ferry mark and left.
func CodexDropFerryThread(rows []CodexCatalogRow) error {
	var first error
	for _, r := range rows {
		if r.DB == "" || r.Thread == "" {
			continue
		}
		if err := dropCodexFerryRow(r); err != nil && first == nil {
			first = err
		}
	}
	return first
}

func dropCodexFerryRow(r CodexCatalogRow) error {
	if fi, err := os.Stat(r.DB); err != nil || !fi.Mode().IsRegular() {
		return nil
	}
	db, err := sql.Open("sqlite", sqliteURL(r.DB, "_pragma=busy_timeout(5000)"))
	if err != nil {
		return err
	}
	defer db.Close()
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		return err
	}
	done := false
	defer func() {
		if !done {
			conn.ExecContext(ctx, `ROLLBACK`)
		}
	}()
	var res sql.Result
	if codexIsCatalog(ctx, conn) {
		// AddCodexCarryToCatalog writes a carried thread as "cli" before
		// CodexFerryThread sees it; its row is this ferry's as much as
		// one carrying CodexFerryMark. Undo takes either out, and still
		// leaves a row the app itself made for this thread alone.
		res, err = conn.ExecContext(ctx, `DELETE FROM local_thread_catalog WHERE host_id = ? AND thread_id = ? AND source_kind IN (?, 'cli')`, r.Host, r.Thread, CodexFerryMark)
	} else if codexIsState(ctx, conn) {
		res, err = conn.ExecContext(ctx, `DELETE FROM threads WHERE id = ? AND source = ?`, r.Thread, CodexFerryMark)
	} else {
		return nil
	}
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n > 0 && codexIsCatalog(ctx, conn) {
		bumpCatalogRevision(ctx, conn)
	}
	if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
		return err
	}
	done = true
	return nil
}

func codexIsCatalog(ctx context.Context, conn *sql.Conn) bool {
	var n int
	if conn.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'local_thread_catalog'`).Scan(&n) != nil {
		return false
	}
	return n == 1
}

func codexIsState(ctx context.Context, conn *sql.Conn) bool {
	var n int
	if conn.QueryRowContext(ctx, `SELECT count(*) FROM pragma_table_info('threads') WHERE name IN ('id','rollout_path','source')`).Scan(&n) != nil {
		return false
	}
	return n == 3
}

// codexTableCols are a table's column names, so a column a newer app added
// is used when it is there and skipped when it is not. A failed read is an
// error, never an empty set.
func codexTableCols(ctx context.Context, conn *sql.Conn, table string) (map[string]bool, error) {
	rs, err := conn.QueryContext(ctx, `SELECT name FROM pragma_table_info(`+strconvQuoteSQL(table)+`)`)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	out := map[string]bool{}
	for rs.Next() {
		var n string
		if err := rs.Scan(&n); err != nil {
			return nil, err
		}
		out[n] = true
	}
	return out, rs.Err()
}

func strconvQuoteSQL(s string) string {
	return `'` + strings.ReplaceAll(s, `'`, `''`) + `'`
}

// codexInsert builds an INSERT OR IGNORE for the columns the real table has,
// in a fixed order so the values line up.
func codexInsert(ctx context.Context, conn *sql.Conn, table string, values map[string]any, cols map[string]bool) (int64, error) {
	names := make([]string, 0, len(values))
	for k := range values {
		names = append(names, k)
	}
	sort.Strings(names)
	var qs []string
	var args []any
	for _, n := range names {
		if !cols[n] {
			continue
		}
		qs = append(qs, `"`+strings.ReplaceAll(n, `"`, `""`)+`"`)
		args = append(args, values[n])
	}
	if len(qs) == 0 {
		return 0, nil
	}
	marks := make([]string, len(qs))
	for i := range marks {
		marks[i] = "?"
	}
	res, err := conn.ExecContext(ctx, `INSERT OR IGNORE INTO "`+table+`" (`+strings.Join(qs, ", ")+`) VALUES (`+strings.Join(marks, ", ")+`)`, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// addCodexCatalogRows adds the local host's row of a carried thread. The
// app's catalog keeps epoch seconds as REAL for its times and raises
// catalog_revision on each change; source_kind marks the row as ferried so
// Undo can tell its own row from one of the app's.
func addCodexCatalogRows(path, id, rollout, cwd, title string, at time.Time) ([]CodexCatalogRow, error) {
	db, err := sql.Open("sqlite", sqliteURL(path, "_pragma=busy_timeout(5000)"))
	if err != nil {
		return nil, err
	}
	defer db.Close()
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	cols, err := codexTableCols(ctx, conn, "local_thread_catalog")
	if err != nil {
		return nil, err
	}
	if !cols["host_id"] || !cols["thread_id"] || !cols["display_title"] || !cols["source_kind"] || !cols["source_created_at"] {
		return nil, nil // another version of the app: leave it alone
	}
	var hosts []string
	rs, err := conn.QueryContext(ctx, `SELECT host_id FROM local_thread_catalog_hosts WHERE host_kind = 'local'`)
	if err == nil {
		for rs.Next() {
			var h string
			if rs.Scan(&h) == nil && h != "" {
				hosts = append(hosts, h)
			}
		}
		err = rs.Err()
		rs.Close()
	}
	if err != nil || len(hosts) == 0 {
		if err != nil {
			return nil, err
		}
		return nil, nil
	}
	if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		return nil, err
	}
	done := false
	defer func() {
		if !done {
			conn.ExecContext(ctx, `ROLLBACK`)
		}
	}()
	secs := float64(at.UnixNano()) / 1e9
	if title == "" {
		title = filepath.Base(cwd)
	}
	var out []CodexCatalogRow
	added := int64(0)
	var seq int64
	_ = conn.QueryRowContext(ctx, `SELECT COALESCE(MAX(observation_sequence), 0) + 1 FROM local_thread_catalog`).Scan(&seq)
	for _, host := range hosts {
		// A carry into Codex already wrote this thread's catalog row
		// through AddCodexCarryToCatalog. Its INSERT OR IGNORE below
		// then inserts nothing, but the row is still this ferry's and
		// Undo must take it out, so claim it here instead of leaving
		// the manifest without it.
		var present int
		if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM local_thread_catalog WHERE host_id = ? AND thread_id = ?`, host, id).Scan(&present); err != nil {
			return nil, err
		}
		if present > 0 {
			out = append(out, CodexCatalogRow{DB: path, Host: host, Thread: id})
			continue
		}
		values := map[string]any{
			"host_id":                 host,
			"thread_id":               id,
			"display_title":           title,
			"source_created_at":       secs,
			"source_updated_at":       secs,
			"cwd":                     cwd,
			"source_kind":             CodexFerryMark,
			"source_detail":           rollout,
			"model_provider":          "openai",
			"observation_sequence":    seq,
			"missing_candidate":       int64(0),
			"thread_source":           "cli",
			"source_recency_at":       secs,
			"pending_observed_title":  int64(0),
			"conversation_origin":     CodexFerryMark,
			"trial_conversation_type": nil,
			"chatgpt_async_status":    nil,
			"git_branch":              nil,
			"project_id":              nil,
		}
		n, err := codexInsert(ctx, conn, "local_thread_catalog", values, cols)
		if err != nil {
			return nil, err
		}
		added += n
		if n > 0 {
			out = append(out, CodexCatalogRow{DB: path, Host: host, Thread: id})
		}
	}
	if added > 0 {
		bumpCatalogRevision(ctx, conn)
	}
	if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
		return nil, err
	}
	done = true
	return out, nil
}

// addCodexStateRows adds the thread to the app-server's threads table. Its
// times are INTEGER epoch seconds (the *_ms columns are filled by its own
// triggers), preview is the first line the list shows, and source marks the
// row as ferried. An inserted row is counted even if a trigger filled more.
func addCodexStateRows(path, id, rollout, cwd, title string, at time.Time) ([]CodexCatalogRow, error) {
	db, err := sql.Open("sqlite", sqliteURL(path, "_pragma=busy_timeout(5000)"))
	if err != nil {
		return nil, err
	}
	defer db.Close()
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	cols, err := codexTableCols(ctx, conn, "threads")
	if err != nil {
		return nil, err
	}
	for _, c := range []string{"id", "rollout_path", "created_at", "updated_at", "source", "model_provider", "cwd", "title", "sandbox_policy", "approval_mode"} {
		if !cols[c] {
			return nil, nil // another version of the app-server
		}
	}
	if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		return nil, err
	}
	done := false
	defer func() {
		if !done {
			conn.ExecContext(ctx, `ROLLBACK`)
		}
	}()
	epoch := at.Unix()
	if title == "" {
		title = filepath.Base(cwd)
	}
	policy, _ := json.Marshal(map[string]any{"type": "workspace-write"})
	values := map[string]any{
		"id":                 id,
		"rollout_path":       rollout,
		"created_at":         epoch,
		"updated_at":         epoch,
		"source":             CodexFerryMark,
		"model_provider":     "openai",
		"cwd":                cwd,
		"title":              title,
		"sandbox_policy":     string(policy),
		"approval_mode":      "on-request",
		"tokens_used":        int64(0),
		"has_user_event":     int64(1),
		"archived":           int64(0),
		"archived_at":        nil,
		"git_sha":            nil,
		"git_branch":         nil,
		"git_origin_url":     nil,
		"cli_version":        agentVersion("codex"),
		"first_user_message": title,
		"preview":            title,
		"recency_at":         epoch,
		"history_mode":       "legacy",
		"thread_source":      "cli",
		"created_at_ms":      at.UnixMilli(),
		"updated_at_ms":      at.UnixMilli(),
		"recency_at_ms":      at.UnixMilli(),
		"is_pinned":          int64(0),
	}
	n, err := codexInsert(ctx, conn, "threads", values, cols)
	if err != nil {
		return nil, err
	}
	if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
		return nil, err
	}
	done = true
	if n == 0 {
		return nil, nil
	}
	return []CodexCatalogRow{{DB: path, Thread: id}}, nil
}

func codexCatalogHas(path, id string) (bool, error) {
	db, err := sql.Open("sqlite", sqliteURL(path, "mode=ro&_pragma=busy_timeout(2000)"))
	if err != nil {
		return false, err
	}
	defer db.Close()
	var n int
	err = db.QueryRow(`SELECT count(*) FROM local_thread_catalog
		WHERE thread_id = ? AND host_id IN (SELECT host_id FROM local_thread_catalog_hosts WHERE host_kind = 'local')`, id).Scan(&n)
	if err != nil && !codexNoTable(err) {
		return false, err
	}
	return n > 0, nil
}

func codexStateHas(path, id string) (bool, error) {
	db, err := sql.Open("sqlite", sqliteURL(path, "mode=ro&_pragma=busy_timeout(2000)"))
	if err != nil {
		return false, err
	}
	defer db.Close()
	var n int
	err = db.QueryRow(`SELECT count(*) FROM threads WHERE id = ?`, id).Scan(&n)
	if err != nil && !codexNoTable(err) {
		return false, err
	}
	return n > 0, nil
}

func codexNoTable(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "no such table") || strings.Contains(s, "no such column")
}

// CodexNativeLists says where Codex's own lists are on this computer. An
// empty answer means Codex's desktop app has no database here: the CLI's
// rollout files are still read by agentferry, but there is no app list to
// write into. Used by the ferry's preview so a downgrade is named.
func CodexNativeLists() (catalog, state []string) {
	for _, home := range CodexDirs() {
		catalog = append(catalog, codexCatalogDBs(home)...)
		state = append(state, codexStateDBs(home)...)
	}
	return catalog, state
}
