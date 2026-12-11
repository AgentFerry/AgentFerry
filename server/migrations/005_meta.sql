-- A title change is its own row, so another computer can learn the name
-- without taking the conversation again. Tags stay on the computer that
-- set them.
create table if not exists meta_events (
    id         bigserial primary key,
    account_id uuid not null references accounts (id) on delete cascade,
    device_id  uuid not null,
    agent      text not null,
    key        text not null,
    field      text not null,
    value      text not null,
    at         timestamptz not null default now()
);

create index if not exists meta_events_account on meta_events (account_id, at);
