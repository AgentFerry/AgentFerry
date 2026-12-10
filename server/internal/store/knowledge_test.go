package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

// TestKnowledgeStore is the chunk store on its own: ingest skips a repeated
// hash, gives a chunk stored without a vector its vector on a later ingest,
// and finds chunks lexically and by vector. It needs a real Postgres.
func TestKnowledgeStore(t *testing.T) {
	url := os.Getenv("AGENTFERRY_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set AGENTFERRY_TEST_DATABASE_URL to run against Postgres")
	}
	ctx := context.Background()
	pg, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	if err := pg.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	acct, err := pg.CreateAccount(ctx, "kns"+hex.EncodeToString(b[:]), "", "hash")
	if err != nil {
		t.Fatal(err)
	}

	chunk := KnowledgeChunk{
		Kind: "conversation", Name: "orchard", SourceAgent: "claude", SourceKey: "s1",
		Text: "the apple trees need two varieties", Hash: "hash-" + hex.EncodeToString(b[:]),
	}
	if added, skipped, err := pg.IngestKnowledge(ctx, acct.ID, []KnowledgeChunk{chunk}); err != nil || added != 1 || skipped != 0 {
		t.Fatalf("ingest: %d %d %v", added, skipped, err)
	}
	if added, skipped, err := pg.IngestKnowledge(ctx, acct.ID, []KnowledgeChunk{chunk}); err != nil || added != 0 || skipped != 1 {
		t.Fatalf("second ingest: %d %d %v", added, skipped, err)
	}

	hits, err := pg.SearchKnowledge(ctx, acct.ID, "apple", nil, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || !strings.Contains(hits[0].Text, "apple") || hits[0].Score <= 0 {
		t.Fatalf("lexical hits = %+v", hits)
	}
	if hits[0].Name != "orchard" || hits[0].SourceKey != "s1" {
		t.Fatalf("hit = %+v", hits[0])
	}

	// a vector fills in where there was none, and is searched
	vec := make([]float32, 1536)
	vec[0] = 1
	chunk.Embedding, chunk.EmbeddingModel = vec, "test"
	if added, skipped, err := pg.IngestKnowledge(ctx, acct.ID, []KnowledgeChunk{chunk}); err != nil || added != 0 || skipped != 1 {
		t.Fatalf("embedding ingest: %d %d %v", added, skipped, err)
	}
	hits, err = pg.SearchKnowledge(ctx, acct.ID, "anything", vec, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Score < 0.99 {
		t.Fatalf("vector hits = %+v", hits)
	}
	if hits, err := pg.SearchKnowledge(ctx, acct.ID, "zzz-not-there", nil, 5); err != nil || len(hits) != 0 {
		t.Fatalf("miss = %+v %v", hits, err)
	}
}
