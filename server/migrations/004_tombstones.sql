-- What was removed from a computer, so the account's other computers can
-- drop the copies they took. A project goes by its key; a conversation by
-- "agent:key". The row is small and kept: a computer that was away for a
-- while still learns what went.
create table if not exists tombstones (
    id         bigserial primary key,
    account_id uuid not null references accounts (id) on delete cascade,
    device_id  uuid not null,
    kind       text not null, -- project | session
    key        text not null,
    deleted_at timestamptz not null default now()
);

create index if not exists tombstones_account on tombstones (account_id, deleted_at);
