-- The knowledge module's own columns: a content hash so the same chunk is
-- stored once, the model that made its vector, and an index for the lexical
-- search that works without any embedding provider.
alter table knowledge_chunks add column if not exists hash text not null default '';
alter table knowledge_chunks add column if not exists embedding_model text not null default '';

create unique index if not exists knowledge_chunk_hash
    on knowledge_chunks (account_id, hash)
    where hash <> '';

create index if not exists knowledge_text
    on knowledge_chunks using gin (to_tsvector('simple', text));

create index if not exists knowledge_source
    on knowledge_chunks (account_id, source_agent, source_key);
