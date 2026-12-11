# Knowledge base: storage choice and plan

The server already collects conversations two ways: the dedicated
[`server/`](../server/README.md) service keeps every device's pushed projects
and conversations in Postgres, and the client's own container keeps a
[conversation archive](../engine/docs/subsystems/conversation-archive.md).
The next step is turning them into a private knowledge base and skill
collection that every computer under the same account can use, without
anything leaving the user's own infrastructure. That code is not written yet;
this page records the storage decision and the shape the feature will take, so
the deployment can be prepared now. The dedicated server's schema already
carries the `knowledge_chunks` table and the `vector` extension.

## Recommendation

**PostgreSQL + pgvector as the default; Qdrant as the alternative.**

Both are in the client's `docker-compose.yml` behind profiles, so the default
`docker compose up -d` starts neither:

```sh
docker compose --profile knowledge up -d   # postgres: pgvector/pgvector:0.8.7-pg17
docker compose --profile qdrant up -d      # qdrant: qdrant/qdrant:v1.20.0
```

The dedicated service in [`server/`](../server/README.md) always runs its own
Postgres with pgvector in the same compose file (no profile), since accounts,
devices, sessions and deliveries live there.

Why pgvector first, for this product:

- **One database, one backup.** Chunks, documents, users, archive manifests,
  extracted skills and their review state live beside each other and are
  backed up with `pg_dump`/`pgBackRest`. This app already tells users to back
  up one folder; one SQL database fits that.
- **Transactions and joins.** A skill draft, its source conversation and its
  review state change together. pgvector keeps that in one ACID database, and
  `WHERE user_id = …` is an ordinary indexed column, so per-user isolation is
  the same row-level rule the archive uses.
- **Small footprint.** It is one extra container, not a separate cluster.
- **Licensing.** PostgreSQL License (BSD-style), no enterprise-only tier.
- **Go side.** `pgx` is a normal Postgres driver; no vector-specific SDK to
  track.

Its limits are real but not near this scale: HNSW indexes vectors up to 2,000
dimensions (4,000 as `halfvec`), and approximate filtering is post-filtering
unless iterative index scans are on (pgvector 0.8+). A single user or family
with hundreds of thousands of chunks is far under either limit.

Qdrant is the right upgrade when vector search becomes the product: it is
one Rust binary, filters during graph traversal (good for per-user payload
filters), supports sparse+dense hybrid search and quantization, and keeps its
data in two folders (`storage`, `snapshots`). Apache-2.0. The compose profile
runs it with no published port and an API key.

Milvus, Weaviate and Chroma were considered and not chosen as the default:
Milvus Standalone is three containers (milvus, etcd, MinIO); Weaviate's
repository mixes BSD-3 code with an enterprise-licensed `wl/` folder;
Chroma has no single-node backup API and its hybrid search is documented for
its hosted product. None is simpler than Postgres for this workload.

## Sizing

A vector costs `vectors × dimensions × bytes per value`:

- 1,000,000 chunks × 1,024 dims × float32 (4 B) ≈ 4.1 GB of raw vectors;
  about 2.0 GB as `halfvec`/float16.
- HNSW links add roughly `2 × M` neighbours per vector on the bottom layer
  (small next to the vector itself), plus working memory for index builds.

The embedding model decides this number. A 1,024-dimension model keeps
pgvector's HNSW limit comfortable; a 4,096-dimension model needs `halfvec`,
binary quantization or a Matryoshka-truncated embedding. That choice is part
of the feature, not of this deployment.

## Planned shape

1. **Ingest.** The server reads archived conversations, splits them into
   chunks, embeds them (a local model, or the user's own provider through the
   gateway), and stores chunks with `user`, `agent`, `session`, turn and time
   metadata. Redaction runs before embedding, as it does before a push.
2. **Extract.** A model on the server's own gateway proposes memory entries
   and skill drafts from selected conversations — user-approved, never
   automatic.
3. **Review.** Drafts land in the web UI with their sources; the user keeps,
   edits or discards each. Accepted items go into the server's Library and
   memory.
4. **Share back.** Desktops pull them through the existing Remote agentferry
   provider (skills, prompts, MCP and memory MCP), so the same account's
   computers share one private platform and nothing is published to the
   internet.

Until this ships, the archive itself is usable with `agentferry archive
push|list|pull`, and the server's Library and memory MCP already flow to
desktops through the Remote agentferry provider. The dedicated server's
Library API and the client's Server page are already in place for the same
account's computers to share items.
