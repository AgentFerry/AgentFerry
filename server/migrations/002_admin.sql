-- Server administration: an account can be an administrator, and every
-- administrative action is written down. The first administrator comes from
-- AGENTFERRY_ADMIN_USER/AGENTFERRY_ADMIN_PASSWORD on the first start; after
-- that, administrators are made from the admin API.

alter table accounts add column if not exists is_admin boolean not null default false;

-- The account's own last change (name, password, flags), so a client can tell
-- a stale list from a current one.
alter table accounts add column if not exists updated_at timestamptz not null default now();

-- One row per administrative action: who did what, to which account, when.
-- account_id is the account the action was about; actor_id/actor_name say who
-- did it, and survive the actor's deletion.
create table if not exists audit_events (
    id         bigint generated always as identity primary key,
    account_id uuid not null references accounts (id) on delete cascade,
    actor_id   uuid,
    actor_name text not null default '',
    action     text not null,
    target     text not null default '',
    detail     text not null default '',
    at         timestamptz not null default now()
);
create index if not exists audit_events_account on audit_events (account_id, at desc);
create index if not exists audit_events_actor on audit_events (actor_id, at desc);
