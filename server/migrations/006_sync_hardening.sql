-- Sync hardening, on the server side.
--
-- A push is safe to repeat: the same request id gets the first answer back
-- instead of a second push (a laptop that slept through the answer finishes
-- on wake). A request id is kept for a window, then forgotten.
create table if not exists idempotent_pushes (
    account_id  uuid not null references accounts (id) on delete cascade,
    key         text not null,
    fingerprint text not null,
    status      integer not null,
    body        jsonb not null,
    created_at  timestamptz not null default now(),
    primary key (account_id, key)
);
create index if not exists idempotent_pushes_created on idempotent_pushes (created_at);

-- One bad item no longer fails a whole push: it is dropped from the batch,
-- the reason is written here, and the client is told. The table is for
-- looking at after the fact; it holds no payload, only what was wrong.
create table if not exists push_failures (
    id         bigserial primary key,
    account_id uuid not null references accounts (id) on delete cascade,
    device_id  uuid not null references devices (id) on delete cascade,
    kind       text not null, -- project | session | removal
    agent      text not null default '',
    key        text not null default '',
    reason     text not null,
    detail     text not null default '',
    created_at timestamptz not null default now()
);
create index if not exists push_failures_account on push_failures (account_id, created_at desc);
