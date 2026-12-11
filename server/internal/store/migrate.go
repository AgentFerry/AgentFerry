package store

import (
	"context"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/agentferry/agentferry/server/migrations"
)

// Migrate applies migrations/*.sql that this database has not had yet, in
// file order, each in one transaction with its name recorded. The runner
// keeps no state of its own: schema_migrations is the record, so a container
// started again is a no-op. A Postgres advisory lock serialises the runners:
// two servers (or two test packages) starting at once cannot apply the same
// CREATE TABLE twice between each other's checks.
func (p *PG) Migrate(ctx context.Context) error {
	conn, err := p.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	// 0x61666572 is "afer": the migration lock of this application.
	const lockKey = 0x61666572
	if _, err := conn.Exec(ctx, `select pg_advisory_lock($1)`, int64(lockKey)); err != nil {
		return fmt.Errorf("migration lock: %w", err)
	}
	defer conn.Exec(context.Background(), `select pg_advisory_unlock($1)`, int64(lockKey))

	if _, err := conn.Exec(ctx,
		`create table if not exists schema_migrations (
		   version text primary key, applied_at timestamptz not null default now()
		 )`); err != nil {
		return fmt.Errorf("migrations table: %w", err)
	}
	names, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		return err
	}
	sort.Strings(names)
	if len(names) > 0 {
		// A database some newer server migrated is not read by an older one:
		// half-understanding a newer schema is how data is silently damaged.
		// The operator upgrades the server instead.
		var newest string
		if err := conn.QueryRow(ctx,
			`select coalesce(max(version), '') from schema_migrations`).Scan(&newest); err != nil {
			return fmt.Errorf("migrations table: %w", err)
		}
		if newest > names[len(names)-1] {
			return fmt.Errorf("database schema %s is newer than this server knows (%s): upgrade the server",
				newest, names[len(names)-1])
		}
	}
	for _, name := range names {
		var done bool
		if err := conn.QueryRow(ctx,
			`select exists (select 1 from schema_migrations where version = $1)`, name).Scan(&done); err != nil {
			return err
		}
		if done {
			continue
		}
		body, err := fs.ReadFile(migrations.FS, name)
		if err != nil {
			return err
		}
		tx, err := conn.Begin(ctx)
		if err != nil {
			return err
		}
		for _, stmt := range statements(string(body)) {
			if _, err := tx.Exec(ctx, stmt); err != nil {
				tx.Rollback(ctx)
				return fmt.Errorf("%s: %w", name, err)
			}
		}
		if _, err := tx.Exec(ctx,
			`insert into schema_migrations (version) values ($1)`, name); err != nil {
			tx.Rollback(ctx)
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

// statements splits a migration on its statement-ending semicolons. A
// semicolon inside a -- comment or a 'string' is not one: this file's own
// comments have them. The schema is plain DDL, with no functions or
// dollar-quoted bodies, so nothing else needs quoting rules; comments are
// kept with the statement they precede.
func statements(sql string) []string {
	var out []string
	start := 0
	inQuote, inComment := false, false
	for i := 0; i < len(sql); i++ {
		c := sql[i]
		switch {
		case inComment:
			if c == '\n' {
				inComment = false
			}
		case inQuote:
			if c == '\'' {
				if i+1 < len(sql) && sql[i+1] == '\'' {
					i++ // '' is a quote inside the string
					continue
				}
				inQuote = false
			}
		case c == '\'':
			inQuote = true
		case c == '-' && i+1 < len(sql) && sql[i+1] == '-':
			inComment = true
			i++
		case c == ';':
			if part := sql[start:i]; strings.TrimSpace(stripComments(part)) != "" {
				out = append(out, part)
			}
			start = i + 1
		}
	}
	if part := sql[start:]; strings.TrimSpace(stripComments(part)) != "" {
		out = append(out, part)
	}
	return out
}

// stripComments is sql with its -- comments removed, for the emptiness test.
func stripComments(sql string) string {
	var b strings.Builder
	for _, line := range strings.Split(sql, "\n") {
		if i := strings.Index(line, "--"); i >= 0 {
			line = line[:i]
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}
