// Package store's Postgres implementation: one database, every account's
// rows tagged by account_id, and a transaction per push and share.
package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/agentferry/agentferry/server/internal/proto"
	"github.com/agentferry/agentferry/server/internal/timeline"
)

// PG is the server's Postgres store.
type PG struct {
	pool *pgxpool.Pool
}

// jsonbSafe drops the escaped NUL (U+0000) sequences a session's text can
// carry. Postgres's jsonb cannot store \u0000 and refuses the whole
// transaction otherwise (SQLSTATE 22P05). Only a backslash that itself
// starts an escape is dropped: one preceded by an odd run of backslashes
// is escaped (\\u0000, the text), and stays.
func jsonbSafe(b []byte) []byte {
	if !bytes.Contains(b, []byte(`\u0000`)) {
		return b
	}
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		if b[i] == '\\' && bytes.HasPrefix(b[i:], []byte(`\u0000`)) {
			run := 0
			for j := i - 1; j >= 0 && b[j] == '\\'; j-- {
				run++
			}
			if run%2 == 0 { // an escape, not escaped text
				i += len(`\u0000`) - 1
				continue
			}
		}
		out = append(out, b[i])
	}
	return out
}

// Open connects to url and checks it answers.
func Open(ctx context.Context, url string) (*PG, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("database address: %w", err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect: %w", err)
	}
	return &PG{pool: pool}, nil
}

// Close gives the connections back.
func (p *PG) Close() { p.pool.Close() }

// isTaken says whether err is a unique violation (SQLSTATE 23505).
func isTaken(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

func (p *PG) CreateAccount(ctx context.Context, username, display, passwordHash string) (proto.Account, error) {
	var a proto.Account
	err := p.pool.QueryRow(ctx,
		`insert into accounts (username, display_name, password_hash) values ($1, $2, $3)
		 returning id::text, username, display_name, created_at, updated_at`,
		username, display, passwordHash).
		Scan(&a.ID, &a.Username, &a.DisplayName, &a.CreatedAt, &a.Updated)
	if isTaken(err) {
		return a, ErrTaken
	}
	return a, err
}

func (p *PG) AccountByUsername(ctx context.Context, username string) (proto.Account, string, error) {
	var a proto.Account
	var hash string
	err := p.pool.QueryRow(ctx,
		`select id::text, username, display_name, created_at, is_admin, disabled, updated_at, password_hash
		 from accounts where lower(username) = lower($1) and not disabled`, username).
		Scan(&a.ID, &a.Username, &a.DisplayName, &a.CreatedAt, &a.Admin, &a.Disabled, &a.Updated, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, "", ErrNotFound
	}
	return a, hash, err
}

func (p *PG) AccountByID(ctx context.Context, id string) (proto.Account, error) {
	var a proto.Account
	err := p.pool.QueryRow(ctx,
		`select id::text, username, display_name, created_at, is_admin, disabled, updated_at
		 from accounts where id = $1`, id).
		Scan(&a.ID, &a.Username, &a.DisplayName, &a.CreatedAt, &a.Admin, &a.Disabled, &a.Updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ErrNotFound
	}
	return a, err
}

func (p *PG) Accounts(ctx context.Context) ([]proto.Account, error) {
	rows, err := p.pool.Query(ctx,
		`select id::text, username, display_name, created_at, is_admin, disabled, updated_at
		 from accounts order by created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []proto.Account{}
	for rows.Next() {
		var a proto.Account
		if err := rows.Scan(&a.ID, &a.Username, &a.DisplayName, &a.CreatedAt, &a.Admin, &a.Disabled, &a.Updated); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (p *PG) SetAccountPassword(ctx context.Context, id, passwordHash string) error {
	tag, err := p.pool.Exec(ctx,
		`update accounts set password_hash = $2, updated_at = now() where id = $1`, id, passwordHash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *PG) SetAccountAdmin(ctx context.Context, id string, admin bool) error {
	tag, err := p.pool.Exec(ctx,
		`update accounts set is_admin = $2, updated_at = now() where id = $1`, id, admin)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *PG) SetAccountDisabled(ctx context.Context, id string, disabled bool) error {
	tag, err := p.pool.Exec(ctx,
		`update accounts set disabled = $2, updated_at = now() where id = $1`, id, disabled)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *PG) EnsureAdmin(ctx context.Context, username, display, passwordHash string) (bool, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var has bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from accounts where is_admin)`).Scan(&has); err != nil {
		return false, err
	}
	if has {
		return false, nil
	}
	// An account of that name may have been made before an administrator
	// existed: make it the administrator, with the password the operator
	// named, instead of failing on the name.
	var id string
	err = tx.QueryRow(ctx,
		`select id::text from accounts where lower(username) = lower($1)`, username).Scan(&id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if err := tx.QueryRow(ctx,
			`insert into accounts (username, display_name, password_hash, is_admin)
			 values ($1, $2, $3, true) returning id::text`, username, display, passwordHash).Scan(&id); err != nil {
			return false, err
		}
	case err != nil:
		return false, err
	default:
		if _, err := tx.Exec(ctx,
			`update accounts set display_name = $2, password_hash = $3, is_admin = true,
			        disabled = false, updated_at = now() where id = $1`,
			id, display, passwordHash); err != nil {
			return false, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

func (p *PG) Audit(ctx context.Context, accountID, actorID, actorName, action, target, detail string) error {
	_, err := p.pool.Exec(ctx,
		`insert into audit_events (account_id, actor_id, actor_name, action, target, detail)
		 values ($1, nullif($2, '')::uuid, $3, $4, $5, $6)`,
		accountID, actorID, actorName, action, target, detail)
	return err
}

func (p *PG) AuditEvents(ctx context.Context, accountID string, limit int) ([]proto.AuditEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := p.pool.Query(ctx,
		`select id, actor_name, action, target, detail, at
		 from audit_events where account_id = $1 order by at desc, id desc limit $2`,
		accountID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []proto.AuditEvent{}
	for rows.Next() {
		var e proto.AuditEvent
		if err := rows.Scan(&e.ID, &e.Actor, &e.Action, &e.Target, &e.Detail, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (p *PG) CreateDevice(ctx context.Context, accountID, name, platform string, tokenHash []byte) (proto.Device, error) {
	d := proto.Device{Name: name, Platform: platform}
	err := p.pool.QueryRow(ctx,
		`insert into devices (account_id, name, platform, token_hash) values ($1, $2, $3, $4)
		 returning id::text, account_id::text, name, platform, created_at, last_seen_at`,
		accountID, name, platform, tokenHash).
		Scan(&d.ID, &d.AccountID, &d.Name, &d.Platform, &d.CreatedAt, &d.LastSeenAt)
	if isTaken(err) {
		return d, ErrTaken
	}
	return d, err
}

func (p *PG) DeviceByToken(ctx context.Context, tokenHash []byte) (proto.Device, proto.Account, error) {
	var d proto.Device
	var a proto.Account
	err := p.pool.QueryRow(ctx,
		`select d.id::text, d.account_id::text, d.name, d.platform, d.created_at, d.last_seen_at,
		        a.username, a.display_name, a.created_at, a.is_admin, a.disabled, a.updated_at
		 from devices d join accounts a on a.id = d.account_id
		 where d.token_hash = $1 and not d.revoked and not a.disabled`, tokenHash).
		Scan(&d.ID, &d.AccountID, &d.Name, &d.Platform, &d.CreatedAt, &d.LastSeenAt,
			&a.Username, &a.DisplayName, &a.CreatedAt, &a.Admin, &a.Disabled, &a.Updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, a, ErrNotFound
	}
	a.ID = d.AccountID
	return d, a, err
}

func (p *PG) TouchDevice(ctx context.Context, deviceID string) error {
	_, err := p.pool.Exec(ctx, `update devices set last_seen_at = now() where id = $1`, deviceID)
	return err
}

func (p *PG) Devices(ctx context.Context, accountID string) ([]proto.Device, error) {
	// What each computer pushed is counted here, so the client's device list
	// says which computer is behind without a second call.
	rows, err := p.pool.Query(ctx,
		`select d.id::text, d.name, d.platform, d.created_at, d.last_seen_at, d.revoked,
		        (select count(*) from sessions s where s.account_id = d.account_id and s.device_id = d.id),
		        (select count(*) from projects pr where pr.account_id = d.account_id and pr.device_id = d.id),
		        (select coalesce(sum(s.bytes), 0) from sessions s where s.account_id = d.account_id and s.device_id = d.id),
		        (select max(s.pushed_at) from sessions s where s.account_id = d.account_id and s.device_id = d.id),
		        (select max(s.last_at) from sessions s where s.account_id = d.account_id and s.device_id = d.id)
		 from devices d where d.account_id = $1 order by d.created_at`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []proto.Device{}
	for rows.Next() {
		var d proto.Device
		var lastPush, lastSession *time.Time
		if err := rows.Scan(&d.ID, &d.Name, &d.Platform, &d.CreatedAt, &d.LastSeenAt, &d.Revoked,
			&d.Sessions, &d.Projects, &d.Bytes, &lastPush, &lastSession); err != nil {
			return nil, err
		}
		if lastPush != nil {
			d.LastPush = *lastPush
		}
		if lastSession != nil {
			d.LastSession = *lastSession
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (p *PG) RevokeDevice(ctx context.Context, accountID, deviceID string) error {
	tag, err := p.pool.Exec(ctx,
		`update devices set revoked = true where id = $1 and account_id = $2`, deviceID, accountID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *PG) Push(ctx context.Context, accountID, deviceID string, in proto.Push) (proto.PushResult, error) {
	var out proto.PushResult
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)

	for _, pr := range in.Projects {
		agents, err := json.Marshal(stringsOrEmpty(pr.Agents))
		if err != nil {
			return out, err
		}
		if _, err := tx.Exec(ctx,
			`insert into projects (account_id, device_id, key, name, path, sessions, agents, last_at, updated_at)
			 values ($1, $2, $3, $4, $5, $6, $7, $8, now())
			 on conflict (device_id, key) do update set
			   account_id = excluded.account_id, name = excluded.name, path = excluded.path,
			   sessions = excluded.sessions, agents = excluded.agents, last_at = excluded.last_at,
			   updated_at = now()`,
			accountID, deviceID, pr.Key, pr.Name, pr.Path, pr.Sessions, agents, nullTime(pr.Last)); err != nil {
			return out, err
		}
		out.Projects++
	}

	for _, s := range in.Sessions {
		payload := s.Payload
		if len(payload) == 0 {
			payload = json.RawMessage(`{}`)
		}
		if s.PartsFrom > 0 {
			merged, ok, err := mergeParts(ctx, tx, accountID, deviceID, s)
			if err != nil {
				return out, err
			}
			if !ok {
				// the version this continues is not the one held here: the
				// client is asked for the whole conversation instead
				out.Stale = append(out.Stale, s.Agent+":"+s.Key)
				continue
			}
			payload = merged
		}
		payload = jsonbSafe(payload)
		if s.Tags != nil {
			raw, err := json.Marshal(s.Tags)
			if err != nil {
				return out, err
			}
			if _, err := tx.Exec(ctx,
				`insert into meta_events (account_id, device_id, agent, key, field, value)
				 select $1, $2, $3, $4, 'tags', $5
				 where not exists (
				   select 1 from meta_events e
				   where e.account_id = $1 and e.agent = $3 and e.key = $4 and e.field = 'tags'
				     and e.value = $5
				     and e.id = (
				       select max(id) from meta_events
				       where account_id = $1 and agent = $3 and key = $4 and field = 'tags'
				     )
				 )`,
				accountID, deviceID, s.Agent, s.Key, string(raw)); err != nil {
				return out, err
			}
		}
		if s.Starred != nil {
			val := "0"
			if *s.Starred {
				val = "1"
			}
			if _, err := tx.Exec(ctx,
				`insert into meta_events (account_id, device_id, agent, key, field, value)
				 select $1, $2, $3, $4, 'star', $5
				 where not exists (
				   select 1 from meta_events e
				   where e.account_id = $1 and e.agent = $3 and e.key = $4 and e.field = 'star'
				     and e.value = $5
				     and e.id = (
				       select max(id) from meta_events
				       where account_id = $1 and agent = $3 and key = $4 and field = 'star'
				     )
				 )`,
				accountID, deviceID, s.Agent, s.Key, val); err != nil {
				return out, err
			}
		}
		if s.Title != "" {
			if _, err := tx.Exec(ctx,
				`insert into meta_events (account_id, device_id, agent, key, field, value)
				 select $1, $2, $3, $4, 'title', $5
				 where exists (
				   select 1 from sessions
				   where account_id = $1 and device_id = $2 and agent = $3 and key = $4
				     and title is distinct from $5
				 )`,
				accountID, deviceID, s.Agent, s.Key, s.Title); err != nil {
				return out, err
			}
		}
		if _, err := tx.Exec(ctx,
			`insert into sessions (account_id, device_id, agent, key, project_key, title, cwd,
			   started_at, last_at, turns, hash, redacted, source, payload, bytes, pushed_at)
			 values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, now())
			 on conflict (device_id, agent, key) do update set
			   account_id = excluded.account_id, project_key = excluded.project_key,
			   title = excluded.title, cwd = excluded.cwd, started_at = excluded.started_at,
			   last_at = excluded.last_at, turns = excluded.turns, hash = excluded.hash,
			   redacted = excluded.redacted, source = excluded.source, payload = excluded.payload,
			   bytes = excluded.bytes, pushed_at = now()`,
			accountID, deviceID, s.Agent, s.Key, s.Project, s.Title, s.Cwd,
			nullTime(s.Start), nullTime(s.Last), s.Turns, s.Hash, s.Redacted, s.Source,
			[]byte(payload), int64(len(payload))); err != nil {
			return out, err
		}
		out.Sessions++
	}

	for _, rm := range in.Removed {
		switch rm.Kind {
		case "project":
			if _, err := tx.Exec(ctx,
				`delete from projects where account_id = $1 and device_id = $2 and key = $3`,
				accountID, deviceID, rm.Key); err != nil {
				return out, err
			}
		case "session":
			agent, key, ok := strings.Cut(rm.Key, ":")
			if !ok || agent == "" || key == "" {
				continue // not an "agent:key", nothing to remove
			}
			if _, err := tx.Exec(ctx,
				`delete from sessions where account_id = $1 and device_id = $2 and agent = $3 and key = $4`,
				accountID, deviceID, agent, key); err != nil {
				return out, err
			}
		default:
			continue
		}
		if _, err := tx.Exec(ctx,
			`insert into tombstones (account_id, device_id, kind, key) values ($1, $2, $3, $4)`,
			accountID, deviceID, rm.Kind, rm.Key); err != nil {
			return out, err
		}
		out.Removed++
	}
	return out, tx.Commit(ctx)
}

// IdempotentPush is the answer kept for a request id: the fingerprint of the
// request that made it, its status and its body. A row older than the
// retention window is not an answer any more.
func (p *PG) IdempotentPush(ctx context.Context, accountID, key string) (IdempotentPush, bool, error) {
	var out IdempotentPush
	var body []byte
	err := p.pool.QueryRow(ctx,
		`select fingerprint, status, body from idempotent_pushes
		 where account_id = $1 and key = $2 and created_at > $3`,
		accountID, key, time.Now().Add(-proto.IdempotencyRetention)).
		Scan(&out.Fingerprint, &out.Status, &body)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, false, nil
	}
	if err != nil {
		return out, false, err
	}
	out.Body = body
	return out, true, nil
}

// SaveIdempotentPush keeps a push's answer under its request id. The first
// answer for an id stays: two requests racing with one id cannot overwrite
// each other's answer. Answers past their window are pruned here, so the
// table does not grow forever.
func (p *PG) SaveIdempotentPush(ctx context.Context, accountID, key string, out IdempotentPush) error {
	body := out.Body
	if len(body) == 0 {
		body = []byte(`{}`)
	}
	// An answer past its window is no longer an answer: its row would also
	// keep the same request id from being answered again, so prune first.
	if _, err := p.pool.Exec(ctx,
		`delete from idempotent_pushes where account_id = $1 and created_at < $2`,
		accountID, time.Now().Add(-proto.IdempotencyRetention)); err != nil {
		return err
	}
	if _, err := p.pool.Exec(ctx,
		`insert into idempotent_pushes (account_id, key, fingerprint, status, body)
		 values ($1, $2, $3, $4, $5)
		 on conflict (account_id, key) do nothing`,
		accountID, key, out.Fingerprint, out.Status, body); err != nil {
		return err
	}
	return nil
}

// RecordPushFailures keeps the items a push carried that were not valid.
// Only the metadata and the reason are kept, never the payload; the client
// still has that, and the copy here must not become a second archive of
// something the user was told was not stored.
func (p *PG) RecordPushFailures(ctx context.Context, accountID, deviceID string, failures []proto.PushFailure) error {
	if len(failures) == 0 {
		return nil
	}
	if len(failures) > 500 {
		failures = failures[:500]
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx,
		`delete from push_failures where account_id = $1 and created_at < $2`,
		accountID, time.Now().Add(-proto.PushFailureRetention)); err != nil {
		return err
	}
	for _, f := range failures {
		detail := f.Detail
		if len(detail) > 2000 {
			detail = detail[:2000]
		}
		if _, err := tx.Exec(ctx,
			`insert into push_failures (account_id, device_id, kind, agent, key, reason, detail)
			 values ($1, $2, $3, $4, $5, $6, $7)`,
			accountID, deviceID, f.Kind, f.Agent, f.Key, f.Reason, detail); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// PushFailures is what a push carried and this server would not store,
// newest first. device is the computer that sent it.
func (p *PG) PushFailures(ctx context.Context, accountID string, limit int) ([]proto.PushFailureRecord, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := p.pool.Query(ctx,
		`select kind, agent, key, reason, detail, device_id::text, created_at
		 from push_failures where account_id = $1
		 order by created_at desc, id desc limit $2`, accountID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []proto.PushFailureRecord{}
	for rows.Next() {
		var r proto.PushFailureRecord
		if err := rows.Scan(&r.Kind, &r.Agent, &r.Key, &r.Reason, &r.Detail, &r.Device, &r.At); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// mergeParts appends a continuation's parts to the payload the server holds:
// the stored version must be the one the client built on (BaseHash), with
// exactly PartsFrom parts. The stored payload's other fields (a title that
// changed, the last time, the turns) are replaced by the continuation's; its
// parts are the stored ones followed by the new. ok is false when the stored
// version isn't the base named, and the client must send the whole.
func mergeParts(ctx context.Context, tx pgx.Tx, accountID, deviceID string, s proto.Session) (json.RawMessage, bool, error) {
	var stored []byte
	var hash string
	err := tx.QueryRow(ctx,
		`select payload, coalesce(hash, '') from sessions
		 where account_id = $1 and device_id = $2 and agent = $3 and key = $4`,
		accountID, deviceID, s.Agent, s.Key).Scan(&stored, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if s.BaseHash == "" || hash != s.BaseHash {
		return nil, false, nil
	}
	var oldDoc, newDoc map[string]json.RawMessage
	if json.Unmarshal(stored, &oldDoc) != nil || json.Unmarshal(s.Payload, &newDoc) != nil {
		return nil, false, nil
	}
	var oldParts, newParts []json.RawMessage
	if json.Unmarshal(oldDoc["parts"], &oldParts) != nil || len(oldParts) != s.PartsFrom {
		return nil, false, nil
	}
	if json.Unmarshal(newDoc["parts"], &newParts) != nil {
		return nil, false, nil
	}
	merged := make([]json.RawMessage, 0, len(oldParts)+len(newParts))
	merged = append(merged, oldParts...)
	merged = append(merged, newParts...)
	parts, err := json.Marshal(merged)
	if err != nil {
		return nil, false, err
	}
	newDoc["parts"] = parts
	out, err := json.Marshal(newDoc)
	if err != nil {
		return nil, false, err
	}
	return out, true, nil
}

// Tombstones is what was removed from this account's computers after since.
func (p *PG) Tombstones(ctx context.Context, accountID string, since time.Time) ([]proto.Tombstone, error) {
	q := `select t.kind, t.key, coalesce(d.name, ''), t.deleted_at
	      from tombstones t left join devices d on d.id = t.device_id
	      where t.account_id = $1`
	args := []any{accountID}
	if !since.IsZero() {
		args = append(args, since)
		q += ` and t.deleted_at > $2`
	}
	q += ` order by t.deleted_at, t.id limit 2000`
	rows, err := p.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []proto.Tombstone{}
	for rows.Next() {
		var t proto.Tombstone
		if err := rows.Scan(&t.Kind, &t.Key, &t.Device, &t.DeletedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ExpireTombstones deletes removals of this account from before the time.
func (p *PG) ExpireTombstones(ctx context.Context, accountID string, before time.Time) (int, error) {
	tag, err := p.pool.Exec(ctx,
		`delete from tombstones where account_id = $1 and deleted_at < $2`, accountID, before)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// MetaEvents are title changes after since.
func (p *PG) MetaEvents(ctx context.Context, accountID string, since time.Time) ([]proto.MetaEvent, error) {
	q := `select e.agent, e.key, e.field, e.value, coalesce(d.name, ''), e.at
	      from meta_events e left join devices d on d.id = e.device_id
	      where e.account_id = $1`
	args := []any{accountID}
	if !since.IsZero() {
		args = append(args, since)
		q += ` and e.at > $2`
	}
	q += ` order by e.at, e.id limit 2000`
	rows, err := p.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []proto.MetaEvent{}
	for rows.Next() {
		var e proto.MetaEvent
		if err := rows.Scan(&e.Agent, &e.Key, &e.Field, &e.Value, &e.Device, &e.At); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Conflicts are the same conversation on two computers with different hashes.
func (p *PG) Conflicts(ctx context.Context, accountID string) ([]proto.Conflict, error) {
	rows, err := p.pool.Query(ctx,
		`select a.agent, a.key, coalesce(da.name, ''), coalesce(db.name, ''), a.hash, b.hash,
		        a.title, b.title, left(a.payload::text, 240), left(b.payload::text, 240),
		        a.payload::text, b.payload::text
		 from sessions a
		 join sessions b
		   on b.account_id = a.account_id and b.agent = a.agent and b.key = a.key
		  and a.device_id < b.device_id
		 left join devices da on da.id = a.device_id
		 left join devices db on db.id = b.device_id
		 where a.account_id = $1 and a.hash <> '' and b.hash <> '' and a.hash <> b.hash
		 order by a.agent, a.key
		 limit 500`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []proto.Conflict{}
	for rows.Next() {
		var c proto.Conflict
		if err := rows.Scan(&c.Agent, &c.Key, &c.DeviceA, &c.DeviceB, &c.HashA, &c.HashB, &c.TitleA, &c.TitleB, &c.ExcerptA, &c.ExcerptB, &c.BodyA, &c.BodyB); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Watermark is the latest push time for this account. Zero when nothing
// has been pushed.
func (p *PG) Watermark(ctx context.Context, accountID string) (time.Time, error) {
	var t *time.Time
	err := p.pool.QueryRow(ctx, `select max(pushed_at) from sessions where account_id = $1`, accountID).Scan(&t)
	if err != nil || t == nil {
		return time.Time{}, err
	}
	return t.UTC(), nil
}

func (p *PG) Projects(ctx context.Context, accountID, deviceID string) ([]proto.Project, error) {
	q := `select p.key, p.name, p.path, p.sessions, p.agents, p.last_at, p.updated_at,
	             d.id::text, d.name
	      from projects p join devices d on d.id = p.device_id
	      where p.account_id = $1`
	args := []any{accountID}
	if deviceID != "" {
		q += ` and p.device_id = $2`
		args = append(args, deviceID)
	}
	q += ` order by p.updated_at desc`
	rows, err := p.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []proto.Project{}
	for rows.Next() {
		var pr proto.Project
		var agents []byte
		var last *time.Time
		var devID, devName string
		if err := rows.Scan(&pr.Key, &pr.Name, &pr.Path, &pr.Sessions, &agents, &last, &pr.Updated, &devID, &devName); err != nil {
			return nil, err
		}
		pr.Last = deref(last)
		pr.Device = devID
		_ = json.Unmarshal(agents, &pr.Agents)
		out = append(out, pr)
	}
	return out, rows.Err()
}

func (p *PG) Sessions(ctx context.Context, accountID string, f proto.SessionFilter) ([]proto.Session, error) {
	limit := f.Limit
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	q := `select id::text, device_id::text, agent, key, project_key, title, cwd,
	             started_at, last_at, turns, hash, redacted, source, bytes, pushed_at
	      from sessions where account_id = $1`
	args := []any{accountID}
	if f.Device != "" {
		args = append(args, f.Device)
		q += fmt.Sprintf(" and device_id = $%d", len(args))
	}
	if f.Agent != "" {
		args = append(args, f.Agent)
		q += fmt.Sprintf(" and agent = $%d", len(args))
	}
	if f.Project != "" {
		args = append(args, f.Project)
		q += fmt.Sprintf(" and project_key = $%d", len(args))
	}
	args = append(args, limit)
	q += fmt.Sprintf(" order by last_at desc nulls last, pushed_at desc limit $%d", len(args))
	rows, err := p.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []proto.Session{}
	for rows.Next() {
		var s proto.Session
		var start, last *time.Time
		if err := rows.Scan(&s.ID, &s.Device, &s.Agent, &s.Key, &s.Project, &s.Title, &s.Cwd,
			&start, &last, &s.Turns, &s.Hash, &s.Redacted, &s.Source, &s.Bytes, &s.Pushed); err != nil {
			return nil, err
		}
		s.Start, s.Last = deref(start), deref(last)
		out = append(out, s)
	}
	return out, rows.Err()
}

// sessionCols is what a session's row is read as, its payload left for the
// calls that hand one out whole.
const sessionCols = `id::text, device_id::text, agent, key, project_key, title, cwd,
	started_at, last_at, turns, hash, redacted, source, bytes, pushed_at`

func scanSession(row pgx.Row, withPayload bool) (proto.Session, error) {
	var s proto.Session
	var start, last *time.Time
	var payload []byte
	dst := []any{&s.ID, &s.Device, &s.Agent, &s.Key, &s.Project, &s.Title, &s.Cwd,
		&start, &last, &s.Turns, &s.Hash, &s.Redacted, &s.Source, &s.Bytes, &s.Pushed}
	if withPayload {
		dst = append(dst, &payload)
	}
	if err := row.Scan(dst...); err != nil {
		return s, err
	}
	s.Start, s.Last = deref(start), deref(last)
	if withPayload && len(payload) > 0 {
		s.Payload = payload
	}
	return s, nil
}

func (p *PG) Session(ctx context.Context, accountID, deviceID, agent, key string) (proto.Session, error) {
	s, err := scanSession(p.pool.QueryRow(ctx,
		`select `+sessionCols+`, payload from sessions
		 where account_id = $1 and device_id = $2 and agent = $3 and key = $4`,
		accountID, deviceID, agent, key), true)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, ErrNotFound
	}
	return s, err
}

func (p *PG) SessionByID(ctx context.Context, accountID, id string) (proto.Session, error) {
	s, err := scanSession(p.pool.QueryRow(ctx,
		`select `+sessionCols+`, payload from sessions where account_id = $1 and id = $2`,
		accountID, id), true)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, ErrNotFound
	}
	return s, err
}

// Timeline reads every computer's copy of one conversation and merges them
// for display. The copies stay as they were pushed; the merge is an answer,
// not a row.
func (p *PG) Timeline(ctx context.Context, accountID, agent, key string) (proto.Timeline, error) {
	rows, err := p.pool.Query(ctx,
		`select s.device_id::text, coalesce(d.name, ''), s.title, coalesce(s.hash, ''),
		        s.last_at, s.pushed_at, s.payload
		 from sessions s left join devices d on d.id = s.device_id
		 where s.account_id = $1 and s.agent = $2 and s.key = $3
		 order by d.name, s.device_id`, accountID, agent, key)
	if err != nil {
		return proto.Timeline{}, err
	}
	defer rows.Close()
	copies := []timeline.Copy{}
	for rows.Next() {
		var c timeline.Copy
		var last *time.Time
		var payload []byte
		if err := rows.Scan(&c.Device, &c.DeviceName, &c.Title, &c.Hash, &last, &c.Pushed, &payload); err != nil {
			return proto.Timeline{}, err
		}
		c.Last = deref(last)
		c.Payload = payload
		copies = append(copies, c)
	}
	if err := rows.Err(); err != nil {
		return proto.Timeline{}, err
	}
	if len(copies) == 0 {
		return proto.Timeline{}, ErrNotFound
	}
	return timeline.Merge(agent, key, copies), nil
}

func (p *PG) Share(ctx context.Context, accountID, fromDevice string, in proto.Share) (int, error) {
	switch in.Kind {
	case "project", "session", "library":
	default:
		return 0, fmt.Errorf("unknown share kind %q", in.Kind)
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	targets, err := shareTargets(ctx, tx, accountID, in.TargetDevices)
	if err != nil {
		return 0, err
	}
	if len(targets) == 0 {
		return 0, errors.New("no device of this account to share to")
	}

	var distID string
	if err := tx.QueryRow(ctx,
		`insert into distributions (account_id, from_device, kind, note) values ($1, $2, $3, $4)
		 returning id::text`, accountID, fromDevice, in.Kind, in.Note).Scan(&distID); err != nil {
		return 0, err
	}

	n := 0
	for _, item := range in.Items {
		device := item.Device
		if device == "" {
			device = fromDevice
		}
		key, title, err := shareItem(ctx, tx, accountID, in.Kind, device, item.Key)
		if err != nil {
			return 0, err
		}
		// the source device is only a target when the user named it
		for _, target := range targets {
			itemDevice := any(nil)
			if in.Kind != "library" {
				itemDevice = device
			}
			if _, err := tx.Exec(ctx,
				`insert into deliveries (distribution_id, account_id, to_device, kind, item_key, item_device, title)
				 values ($1, $2, $3, $4, $5, $6, $7)`,
				distID, accountID, target, in.Kind, key, itemDevice, title); err != nil {
				return 0, err
			}
			n++
		}
	}
	return n, tx.Commit(ctx)
}

// PreviewShare says what a share would hand each target and what it would
// meet there; nothing is written.
func (p *PG) PreviewShare(ctx context.Context, accountID, fromDevice string, in proto.Preview) ([]proto.PreviewDevice, error) {
	switch in.Kind {
	case "project", "session", "library":
	default:
		return nil, fmt.Errorf("unknown share kind %q", in.Kind)
	}
	targets, err := p.previewTargets(ctx, accountID, in.TargetDevices)
	if err != nil {
		return nil, err
	}
	out := make([]proto.PreviewDevice, 0, len(targets))
	for _, t := range targets {
		d := proto.PreviewDevice{DeviceID: t.id, Name: t.name}
		for _, item := range in.Items {
			device := item.Device
			if device == "" {
				device = fromDevice
			}
			pi, err := p.previewItem(ctx, accountID, in.Kind, device, item.Key, t.id)
			if err != nil {
				return nil, err
			}
			d.Items = append(d.Items, pi)
			d.Sessions += pi.Sessions
			d.Bytes += pi.Bytes
			d.Conflict += len(pi.Conflicts)
		}
		out = append(out, d)
	}
	return out, nil
}

// PreviewDelivery is one delivery as its target would take it now.
func (p *PG) PreviewDelivery(ctx context.Context, accountID, deviceID, deliveryID string) (proto.PreviewDevice, error) {
	var (
		kind, itemKey, itemDevice, toDevice, name string
	)
	err := p.pool.QueryRow(ctx,
		`select dl.kind, dl.item_key, coalesce(dl.item_device::text, ''), dl.to_device::text, coalesce(d.name, '')
		 from deliveries dl join devices d on d.id = dl.to_device
		 where dl.id = $1 and dl.account_id = $2 and dl.to_device = $3`,
		deliveryID, accountID, deviceID).Scan(&kind, &itemKey, &itemDevice, &toDevice, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return proto.PreviewDevice{}, ErrNotFound
	}
	if err != nil {
		return proto.PreviewDevice{}, err
	}
	pi, err := p.previewItem(ctx, accountID, kind, itemDevice, itemKey, toDevice)
	if err != nil {
		return proto.PreviewDevice{}, err
	}
	return proto.PreviewDevice{
		DeviceID: toDevice, Name: name,
		Items: []proto.PreviewItem{pi}, Sessions: pi.Sessions, Bytes: pi.Bytes, Conflict: len(pi.Conflicts),
	}, nil
}

// previewTarget is a live device a preview goes to.
type previewTarget struct{ id, name string }

// previewTargets is what a share would target: the devices named, checked
// to be the account's and live, or every live device when none are.
func (p *PG) previewTargets(ctx context.Context, accountID string, named []string) ([]previewTarget, error) {
	if len(named) == 0 {
		rows, err := p.pool.Query(ctx,
			`select id::text, coalesce(name, '') from devices where account_id = $1 and not revoked order by created_at`,
			accountID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []previewTarget
		for rows.Next() {
			var t previewTarget
			if err := rows.Scan(&t.id, &t.name); err != nil {
				return nil, err
			}
			out = append(out, t)
		}
		return out, rows.Err()
	}
	out := make([]previewTarget, 0, len(named))
	for _, id := range named {
		var t previewTarget
		err := p.pool.QueryRow(ctx,
			`select id::text, coalesce(name, '') from devices where id = $1 and account_id = $2 and not revoked`,
			id, accountID).Scan(&t.id, &t.name)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("device %s is not this account's", id)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

// previewItem is one item as targetDevice would take it: what it carries,
// and what the target already has under the same name.
func (p *PG) previewItem(ctx context.Context, accountID, kind, sourceDevice, key, targetDevice string) (proto.PreviewItem, error) {
	pi := proto.PreviewItem{Kind: kind, Key: key}
	switch kind {
	case "project":
		var name string
		err := p.pool.QueryRow(ctx,
			`select key, coalesce(name, '') from projects where account_id = $1 and device_id = $2 and key = $3`,
			accountID, sourceDevice, key).Scan(&pi.Key, &name)
		if errors.Is(err, pgx.ErrNoRows) {
			return pi, fmt.Errorf("project %q of device %s is not here", key, sourceDevice)
		}
		if err != nil {
			return pi, err
		}
		pi.Title = name
		if err := p.pool.QueryRow(ctx,
			`select count(*), coalesce(sum(bytes), 0) from sessions
			 where account_id = $1 and device_id = $2 and project_key = $3`,
			accountID, sourceDevice, pi.Key).Scan(&pi.Sessions, &pi.Bytes); err != nil {
			return pi, err
		}
		rows, err := p.pool.Query(ctx,
			`select key, coalesce(name, '') from projects
			 where account_id = $1 and device_id = $2 and (key = $3 or (coalesce(name, '') <> '' and name = $4))`,
			accountID, targetDevice, pi.Key, name)
		if err != nil {
			return pi, err
		}
		for rows.Next() {
			var k, n string
			if err := rows.Scan(&k, &n); err != nil {
				rows.Close()
				return pi, err
			}
			detail := "same folder"
			if k != pi.Key {
				detail = "same name"
			}
			pi.Conflicts = append(pi.Conflicts, proto.PreviewConflict{What: "project", Key: k, Detail: detail})
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return pi, err
		}
		if err := p.pool.QueryRow(ctx,
			`select count(*) from sessions s join sessions t
			   on t.account_id = s.account_id and t.device_id = $4 and t.agent = s.agent and t.key = s.key
			 where s.account_id = $1 and s.device_id = $2 and s.project_key = $3`,
			accountID, sourceDevice, pi.Key, targetDevice).Scan(&pi.Replace); err != nil {
			return pi, err
		}
	case "session":
		agent, session, ok := strings.Cut(key, ":")
		if !ok || agent == "" || session == "" {
			return pi, fmt.Errorf("a session is shared as agent:key, not %q", key)
		}
		var title string
		err := p.pool.QueryRow(ctx,
			`select coalesce(title, ''), bytes from sessions
			 where account_id = $1 and device_id = $2 and agent = $3 and key = $4`,
			accountID, sourceDevice, agent, session).Scan(&title, &pi.Bytes)
		if errors.Is(err, pgx.ErrNoRows) {
			return pi, fmt.Errorf("session %q of device %s is not here", key, sourceDevice)
		}
		if err != nil {
			return pi, err
		}
		pi.Title, pi.Sessions = title, 1
		var there string
		err = p.pool.QueryRow(ctx,
			`select coalesce(title, '') from sessions
			 where account_id = $1 and device_id = $2 and agent = $3 and key = $4`,
			accountID, targetDevice, agent, session).Scan(&there)
		switch {
		case err == nil:
			pi.Replace = 1
			pi.Conflicts = append(pi.Conflicts, proto.PreviewConflict{What: "session", Key: agent + ":" + session, Detail: "same key: " + there})
		case errors.Is(err, pgx.ErrNoRows):
		default:
			return pi, err
		}
	case "library":
		var name, version string
		err := p.pool.QueryRow(ctx,
			`select kind, name, coalesce(version, ''), coalesce(octet_length(payload::text), 0)
			 from library_items where account_id = $1 and id = $2`,
			accountID, key).Scan(&pi.Kind, &name, &version, &pi.Bytes)
		if errors.Is(err, pgx.ErrNoRows) {
			return pi, fmt.Errorf("library item %s is not here", key)
		}
		if err != nil {
			return pi, err
		}
		pi.Title = name
		if version != "" {
			pi.Title += " " + version
		}
	}
	return pi, nil
}

func shareTargets(ctx context.Context, tx pgx.Tx, accountID string, named []string) ([]string, error) {
	if len(named) == 0 {
		rows, err := tx.Query(ctx,
			`select id::text from devices where account_id = $1 and not revoked`, accountID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return nil, err
			}
			out = append(out, id)
		}
		return out, rows.Err()
	}
	out := make([]string, 0, len(named))
	for _, id := range named {
		var one string
		err := tx.QueryRow(ctx,
			`select id::text from devices where id = $1 and account_id = $2 and not revoked`,
			id, accountID).Scan(&one)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("device %s is not this account's", id)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, one)
	}
	return out, nil
}

// shareItem checks that what is shared is there, and gives its key and title.
func shareItem(ctx context.Context, tx pgx.Tx, accountID, kind, device, key string) (string, string, error) {
	switch kind {
	case "project":
		var stored, name string
		err := tx.QueryRow(ctx,
			`select key, name from projects where account_id = $1 and device_id = $2 and key = $3`,
			accountID, device, key).Scan(&stored, &name)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", fmt.Errorf("project %q of device %s is not here", key, device)
		}
		if name == "" {
			name = stored
		}
		return stored, name, err
	case "session":
		agent, session, ok := strings.Cut(key, ":")
		if !ok || agent == "" || session == "" {
			return "", "", fmt.Errorf("a session is shared as agent:key, not %q", key)
		}
		var title string
		err := tx.QueryRow(ctx,
			`select title from sessions where account_id = $1 and device_id = $2 and agent = $3 and key = $4`,
			accountID, device, agent, session).Scan(&title)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", fmt.Errorf("session %q of device %s is not here", key, device)
		}
		return agent + ":" + session, title, err
	case "library":
		var name string
		err := tx.QueryRow(ctx,
			`select name from library_items where account_id = $1 and id = $2`, accountID, key).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", fmt.Errorf("library item %s is not here", key)
		}
		return key, name, err
	}
	return "", "", fmt.Errorf("unknown share kind %q", kind)
}

func (p *PG) Inbox(ctx context.Context, accountID, deviceID string, includeAcked bool) ([]proto.Delivery, error) {
	rows, err := p.pool.Query(ctx,
		`select dl.id::text, dl.distribution_id::text, dl.kind, dl.item_key, dl.title,
		        coalesce(dl.item_device::text, ''), dl.created_at, dl.acked_at,
		        dist.from_device::text, fd.name, dist.note, dl.to_device::text
		 from deliveries dl
		 join distributions dist on dist.id = dl.distribution_id
		 join devices fd on fd.id = dist.from_device
		 where dl.account_id = $1 and dl.to_device = $2`+
			ackedClause(includeAcked)+`
		 order by dl.created_at desc limit 200`, accountID, deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []proto.Delivery{}
	for rows.Next() {
		var d proto.Delivery
		if err := rows.Scan(&d.ID, &d.DistributionID, &d.Kind, &d.ItemKey, &d.Title,
			&d.ItemDevice, &d.CreatedAt, &d.AckedAt, &d.FromDevice, &d.FromName, &d.Note, &d.ToDevice); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Fill each with what the device takes: kept as a second pass so a
	// listing of the inbox never holds the transaction open.
	for i := range out {
		if err := p.fillDelivery(ctx, accountID, &out[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func ackedClause(includeAcked bool) string {
	if includeAcked {
		return ""
	}
	return " and dl.acked_at is null"
}

func (p *PG) fillDelivery(ctx context.Context, accountID string, d *proto.Delivery) error {
	switch d.Kind {
	case "project":
		pr, err := p.project(ctx, accountID, d.ItemDevice, d.ItemKey)
		if err != nil {
			return err
		}
		d.Project = &pr
		ss, err := p.projectSessions(ctx, accountID, d.ItemDevice, pr.Key)
		if err != nil {
			return err
		}
		d.Sessions = ss
	case "session":
		agent, key, _ := strings.Cut(d.ItemKey, ":")
		s, err := p.Session(ctx, accountID, d.ItemDevice, agent, key)
		if err != nil {
			return err
		}
		d.Sessions = []proto.Session{s}
	case "library":
		it, err := p.LibraryItem(ctx, accountID, d.ItemKey)
		if err != nil {
			return err
		}
		d.Library = &it
	}
	return nil
}

// project is one project row of a device.
func (p *PG) project(ctx context.Context, accountID, deviceID, key string) (proto.Project, error) {
	var pr proto.Project
	var agents []byte
	var last *time.Time
	err := p.pool.QueryRow(ctx,
		`select key, name, path, sessions, agents, last_at, updated_at
		 from projects where account_id = $1 and device_id = $2 and key = $3`,
		accountID, deviceID, key).
		Scan(&pr.Key, &pr.Name, &pr.Path, &pr.Sessions, &agents, &last, &pr.Updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return pr, ErrNotFound
	}
	if err != nil {
		return pr, err
	}
	pr.Last = deref(last)
	pr.Device = deviceID
	_ = json.Unmarshal(agents, &pr.Agents)
	return pr, nil
}

// projectSessions is a project's sessions, payloads included, for a delivery.
func (p *PG) projectSessions(ctx context.Context, accountID, deviceID, project string) ([]proto.Session, error) {
	rows, err := p.pool.Query(ctx,
		`select `+sessionCols+`, payload from sessions
		 where account_id = $1 and device_id = $2 and project_key = $3
		 order by last_at desc nulls last limit 500`, accountID, deviceID, project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []proto.Session{}
	for rows.Next() {
		s, err := scanSession(rows, true)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (p *PG) Ack(ctx context.Context, accountID, deviceID, deliveryID string) error {
	tag, err := p.pool.Exec(ctx,
		`update deliveries set acked_at = now()
		 where id = $1 and account_id = $2 and to_device = $3 and acked_at is null`,
		deliveryID, accountID, deviceID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *PG) PutLibrary(ctx context.Context, accountID string, item proto.LibraryItem) (proto.LibraryItem, error) {
	payload := item.Payload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	payload = jsonbSafe(payload)
	err := p.pool.QueryRow(ctx,
		`insert into library_items (account_id, kind, name, version, source, description, payload)
		 values ($1, $2, $3, $4, $5, $6, $7)
		 on conflict (account_id, kind, name, version) do update set
		   source = excluded.source, description = excluded.description,
		   payload = excluded.payload, updated_at = now()
		 returning id::text, kind, name, version, source, description, updated_at`,
		accountID, item.Kind, item.Name, item.Version, item.Source, item.Description, []byte(payload)).
		Scan(&item.ID, &item.Kind, &item.Name, &item.Version, &item.Source, &item.Description, &item.Updated)
	item.Payload = payload
	return item, err
}

func (p *PG) Library(ctx context.Context, accountID, kind string) ([]proto.LibraryItem, error) {
	q := `select id::text, kind, name, version, source, description, updated_at
	      from library_items where account_id = $1`
	args := []any{accountID}
	if kind != "" {
		args = append(args, kind)
		q += ` and kind = $2`
	}
	q += ` order by kind, name, version`
	rows, err := p.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []proto.LibraryItem{}
	for rows.Next() {
		var it proto.LibraryItem
		if err := rows.Scan(&it.ID, &it.Kind, &it.Name, &it.Version, &it.Source, &it.Description, &it.Updated); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (p *PG) LibraryItem(ctx context.Context, accountID, id string) (proto.LibraryItem, error) {
	var it proto.LibraryItem
	var payload []byte
	err := p.pool.QueryRow(ctx,
		`select id::text, kind, name, version, source, description, payload, updated_at
		 from library_items where account_id = $1 and id = $2`, accountID, id).
		Scan(&it.ID, &it.Kind, &it.Name, &it.Version, &it.Source, &it.Description, &payload, &it.Updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return it, ErrNotFound
	}
	it.Payload = payload
	return it, err
}

func (p *PG) DeleteLibrary(ctx context.Context, accountID, id string) error {
	tag, err := p.pool.Exec(ctx,
		`delete from library_items where account_id = $1 and id = $2`, accountID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

func deref(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func stringsOrEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func (p *PG) IngestKnowledge(ctx context.Context, accountID string, chunks []KnowledgeChunk) (int, int, error) {
	if len(chunks) == 0 {
		return 0, 0, nil
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback(ctx)
	added, skipped := 0, 0
	for _, c := range chunks {
		meta := c.Meta
		if len(meta) == 0 {
			meta = json.RawMessage(`{}`)
		}
		var embedding any
		if len(c.Embedding) > 0 {
			embedding = vectorText(c.Embedding)
		}
		tag, err := tx.Exec(ctx,
			`insert into knowledge_chunks
			   (account_id, kind, name, source_agent, source_key, text, meta, embedding, hash, embedding_model)
			 values ($1, $2, $3, $4, $5, $6, $7, $8::vector, $9, $10)
			 on conflict do nothing`,
			accountID, c.Kind, c.Name, c.SourceAgent, c.SourceKey, c.Text,
			[]byte(jsonbSafe(meta)), embedding, c.Hash, c.EmbeddingModel)
		if err != nil {
			return added, skipped, err
		}
		if tag.RowsAffected() > 0 {
			added++
		} else {
			skipped++
			// A chunk stored before a provider was configured gets its
			// vector now; one that has one keeps it.
			if len(c.Embedding) > 0 {
				if _, err := tx.Exec(ctx,
					`update knowledge_chunks
					 set embedding = $3::vector, embedding_model = $4
					 where account_id = $1 and hash = $2 and embedding is null`,
					accountID, c.Hash, embedding, c.EmbeddingModel); err != nil {
					return added, skipped, err
				}
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, 0, err
	}
	return added, skipped, nil
}

func (p *PG) SearchKnowledge(ctx context.Context, accountID, query string, vector []float32, limit int) ([]proto.KnowledgeHit, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []proto.KnowledgeHit{}, nil
	}
	out := []proto.KnowledgeHit{}
	if len(vector) > 0 {
		rows, err := p.pool.Query(ctx,
			`select id::text, kind, name, source_agent, source_key, text, meta::text, created_at,
			        (1 - (embedding <=> $2::vector))::float8
			 from knowledge_chunks
			 where account_id = $1 and embedding is not null
			 order by embedding <=> $2::vector
			 limit $3`,
			accountID, vectorText(vector), limit)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var h proto.KnowledgeHit
			if err := rows.Scan(&h.ID, &h.Kind, &h.Name, &h.SourceAgent, &h.SourceKey, &h.Text, &h.Meta, &h.CreatedAt, &h.Score); err != nil {
				rows.Close()
				return nil, err
			}
			out = append(out, h)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		if len(out) > 0 {
			return out, nil
		}
		// No vector was ever stored (the provider was added later): fall
		// through to the lexical search rather than answer nothing.
	}
	rows, err := p.pool.Query(ctx,
		`with q as (select plainto_tsquery('simple', $2) as ts)
		 select id::text, kind, name, source_agent, source_key, text, meta::text, created_at,
		        ((case when position(lower($2) in lower(text)) > 0 then 1 else 0 end)::float8
		          + ts_rank(to_tsvector('simple', text), q.ts)::float8)
		 from knowledge_chunks, q
		 where account_id = $1
		   and (to_tsvector('simple', text) @@ q.ts
		        or position(lower($2) in lower(text)) > 0)
		 order by 9 desc, created_at desc
		 limit $3`,
		accountID, query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var h proto.KnowledgeHit
		if err := rows.Scan(&h.ID, &h.Kind, &h.Name, &h.SourceAgent, &h.SourceKey, &h.Text, &h.Meta, &h.CreatedAt, &h.Score); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// vectorText is a vector as pgvector's text input, "[1,2,3]", so a float
// slice goes in without a driver extension for the type.
func vectorText(v []float32) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, x := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(float64(x), 'g', -1, 32))
	}
	b.WriteByte(']')
	return b.String()
}
