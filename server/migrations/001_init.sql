-- The server's own database: accounts, the devices signed in to them, what
-- each device pushed (projects, sessions), what the user shared between
-- devices, and the library the server keeps. Every row belongs to an
-- account; no account sees another's.

create extension if not exists pgcrypto;
create extension if not exists vector;

create table if not exists accounts (
    id            uuid primary key default gen_random_uuid(),
    username      text not null,
    display_name  text not null default '',
    password_hash text not null,
    created_at    timestamptz not null default now(),
    disabled      boolean not null default false
);
create unique index if not exists accounts_username on accounts (lower(username));

create table if not exists devices (
    id           uuid primary key default gen_random_uuid(),
    account_id   uuid not null references accounts (id) on delete cascade,
    name         text not null,
    platform     text not null default '',
    token_hash   bytea not null,
    created_at   timestamptz not null default now(),
    last_seen_at timestamptz not null default now(),
    revoked      boolean not null default false
);
create unique index if not exists devices_token on devices (token_hash);
create index if not exists devices_account on devices (account_id);

create table if not exists projects (
    id         uuid primary key default gen_random_uuid(),
    account_id uuid not null references accounts (id) on delete cascade,
    device_id  uuid not null references devices (id) on delete cascade,
    key        text not null,
    name       text not null default '',
    path       text not null default '',
    sessions   integer not null default 0,
    agents     jsonb not null default '[]'::jsonb,
    last_at    timestamptz,
    updated_at timestamptz not null default now(),
    unique (device_id, key)
);
create index if not exists projects_account on projects (account_id, updated_at desc);

create table if not exists sessions (
    id          uuid primary key default gen_random_uuid(),
    account_id  uuid not null references accounts (id) on delete cascade,
    device_id   uuid not null references devices (id) on delete cascade,
    agent       text not null,
    key         text not null,
    project_key text not null default '',
    title       text not null default '',
    cwd         text not null default '',
    started_at  timestamptz,
    last_at     timestamptz,
    turns       integer not null default 0,
    hash        text not null default '',
    redacted    boolean not null default false,
    source      text not null default '',
    payload     jsonb not null default '{}'::jsonb,
    bytes       bigint not null default 0,
    pushed_at   timestamptz not null default now(),
    unique (device_id, agent, key)
);
create index if not exists sessions_account on sessions (account_id, last_at desc);
create index if not exists sessions_project on sessions (account_id, device_id, project_key);

-- What the user chose to hand from one computer to another. A delivery per
-- target device, acknowledged when that device took it.
create table if not exists distributions (
    id          uuid primary key default gen_random_uuid(),
    account_id  uuid not null references accounts (id) on delete cascade,
    from_device uuid not null references devices (id) on delete cascade,
    kind        text not null, -- project | session | library
    note        text not null default '',
    created_at  timestamptz not null default now()
);
create table if not exists deliveries (
    id              uuid primary key default gen_random_uuid(),
    distribution_id uuid not null references distributions (id) on delete cascade,
    account_id      uuid not null references accounts (id) on delete cascade,
    to_device       uuid not null references devices (id) on delete cascade,
    kind            text not null,
    item_key        text not null, -- project key, agent:key, or library id
    item_device     uuid references devices (id) on delete cascade, -- the source, for project and session
    title           text not null default '',
    created_at      timestamptz not null default now(),
    acked_at        timestamptz
);
create index if not exists deliveries_device on deliveries (to_device, acked_at, created_at desc);

create table if not exists library_items (
    id           uuid primary key default gen_random_uuid(),
    account_id   uuid not null references accounts (id) on delete cascade,
    kind         text not null, -- skill | mcp | prompt | knowledge
    name         text not null,
    version      text not null default '',
    source       text not null default '',
    description  text not null default '',
    payload      jsonb not null default '{}'::jsonb,
    updated_at   timestamptz not null default now(),
    unique (account_id, kind, name, version)
);

-- The second phase's knowledge base: conversations split into documents and
-- embedded, one row per chunk. Kept here so the schema is ready; extraction
-- and search endpoints come with the knowledge module. Dimension is fixed
-- per deployment; 1536 is OpenAI's small embedding size and DeepSeek's.
create table if not exists knowledge_chunks (
    id           uuid primary key default gen_random_uuid(),
    account_id   uuid not null references accounts (id) on delete cascade,
    kind         text not null default 'conversation',
    name         text not null default '',
    source_agent text not null default '',
    source_key   text not null default '',
    text         text not null,
    meta         jsonb not null default '{}'::jsonb,
    embedding    vector(1536),
    created_at   timestamptz not null default now()
);
create index if not exists knowledge_account on knowledge_chunks (account_id, created_at desc);
