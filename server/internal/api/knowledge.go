package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/agentferry/agentferry/server/internal/knowledge"
	"github.com/agentferry/agentferry/server/internal/proto"
	"github.com/agentferry/agentferry/server/internal/store"
)

const (
	knowledgeDocsPerIngest = 200
	knowledgeSearchDefault = 10
	knowledgeSearchMax     = 50
)

// ingestKnowledge takes conversations or documents from a client, splits them
// into chunks, embeds them when this deployment has a provider, and stores
// them. It is idempotent: a chunk the account already has is skipped, and a
// chunk that was stored before a provider was configured gets its vector on
// a later ingest of the same text.
func (s *Server) ingestKnowledge(rw http.ResponseWriter, r *http.Request) {
	var in proto.KnowledgeIngest
	body := http.MaxBytesReader(rw, r.Body, s.maxPush())
	if err := json.NewDecoder(body).Decode(&in); err != nil {
		writeErr(rw, http.StatusBadRequest, "the request is not a knowledge ingest")
		return
	}
	if len(in.Docs) == 0 {
		writeErr(rw, http.StatusBadRequest, "no documents to ingest")
		return
	}
	if len(in.Docs) > knowledgeDocsPerIngest {
		writeErr(rw, http.StatusBadRequest, "at most "+strconv.Itoa(knowledgeDocsPerIngest)+" documents fit in one ingest")
		return
	}
	seen := map[string]bool{}
	chunks := []store.KnowledgeChunk{}
	for _, d := range in.Docs {
		text := strings.TrimSpace(d.Text)
		if text == "" {
			continue
		}
		kind := d.Kind
		if kind == "" {
			kind = "conversation"
		}
		for _, part := range knowledge.Split(text, knowledge.ChunkSize, knowledge.ChunkOverlap) {
			hash := knowledge.Hash(part)
			if seen[hash] {
				continue
			}
			seen[hash] = true
			chunks = append(chunks, store.KnowledgeChunk{
				Kind: kind, Name: d.Name, SourceAgent: d.SourceAgent, SourceKey: d.SourceKey,
				Text: part, Hash: hash, Meta: d.Meta,
			})
		}
	}
	if len(chunks) == 0 {
		writeErr(rw, http.StatusBadRequest, "the documents are empty")
		return
	}
	out := proto.KnowledgeIngestResult{Docs: len(in.Docs), Chunks: len(chunks)}
	if s.Embedder != nil && s.Embedder.Enabled() {
		texts := make([]string, len(chunks))
		for i, c := range chunks {
			texts[i] = c.Text
		}
		vecs, err := s.Embedder.Embed(r.Context(), texts)
		if err != nil {
			// The chunks are still worth keeping for a lexical search; a
			// second ingest of the same text fills their vectors in.
			out.EmbeddingError = err.Error()
		} else {
			for i := range chunks {
				chunks[i].Embedding = vecs[i]
				chunks[i].EmbeddingModel = s.Embedder.Model
			}
			out.Embedded = len(chunks)
		}
	}
	added, skipped, err := s.Store.IngestKnowledge(r.Context(), callOf(r).Account.ID, chunks)
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the knowledge could not be stored")
		return
	}
	out.Added, out.Skipped = added, skipped
	writeJSON(rw, http.StatusOK, out)
}

// searchKnowledge answers with the chunks that match q, by vector when this
// deployment has an embeddings provider and the chunks were embedded, and by
// words otherwise.
func (s *Server) searchKnowledge(rw http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeErr(rw, http.StatusBadRequest, "q is the text to search for")
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = knowledgeSearchDefault
	}
	if limit > knowledgeSearchMax {
		limit = knowledgeSearchMax
	}
	out := proto.KnowledgeSearch{Query: q, Results: []proto.KnowledgeHit{}}
	var vector []float32
	if s.Embedder != nil && s.Embedder.Enabled() {
		if vecs, err := s.Embedder.Embed(r.Context(), []string{q}); err == nil {
			vector = vecs[0]
			out.Vector = true
		}
	}
	hits, err := s.Store.SearchKnowledge(r.Context(), callOf(r).Account.ID, q, vector, limit)
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the knowledge could not be searched")
		return
	}
	out.Results = hits
	writeJSON(rw, http.StatusOK, out)
}

// maxPush is the body limit: a server built in a test may leave it zero.
func (s *Server) maxPush() int64 {
	if s.MaxPush > 0 {
		return s.MaxPush
	}
	return 64 << 20
}
