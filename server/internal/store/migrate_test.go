package store

import (
	"strings"
	"testing"
)

// The runner splits a migration on its statement semicolons, keeping each
// statement's comments with it and dropping what is only a comment.
func TestStatements(t *testing.T) {
	sql := `-- a comment
create table a (x int);

-- and another
create index b on a (x);

-- just a comment
`
	got := statements(sql)
	if len(got) != 2 {
		t.Fatalf("statements = %d, want 2: %#v", len(got), got)
	}
	if !strings.Contains(got[0], "create table a") || !strings.Contains(got[1], "create index b") {
		t.Fatalf("statements = %#v", got)
	}
}

// A semicolon in a comment or in a string ends nothing: the schema's own
// header comment says "account; no account sees another's", and that split
// the first statement in two.
func TestStatementsKeepsCommentSemicolons(t *testing.T) {
	sql := `-- every row belongs to an account; no account sees another's
create extension if not exists pgcrypto;
create table b (x text default 'a;b', y text default 'it''s; fine');
-- the last note; it is only a note
`
	got := statements(sql)
	if len(got) != 2 {
		t.Fatalf("statements = %d, want 2: %#v", len(got), got)
	}
	if !strings.Contains(got[0], "pgcrypto") || !strings.Contains(got[1], "'it''s; fine'") {
		t.Fatalf("statements = %#v", got)
	}
}
