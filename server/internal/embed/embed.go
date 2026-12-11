// Package embed calls an OpenAI-compatible embeddings endpoint, when the
// deployment configures one. Without it the knowledge base still works: chunks
// are stored and searched lexically, and only the vectors are missing.
package embed

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// Dim is the vector width knowledge_chunks stores (vector(1536)). A provider
// returning another size is not used, and the chunks stay lexical.
const Dim = 1536

// batch is how many texts one request carries; providers cap inputs per call
// and this stays well under the common limits.
const batch = 64

// Client is one configured provider. URL is the whole endpoint (…/v1/embeddings
// or an equivalent); Key may be empty for a local provider.
type Client struct {
	URL, Model, Key string
	HTTP            *http.Client
}

// New makes a client; an empty url makes one that is not Enabled.
func New(url, model, key string) *Client {
	return &Client{
		URL:   strings.TrimSpace(url),
		Model: strings.TrimSpace(model),
		Key:   strings.TrimSpace(key),
		HTTP:  &http.Client{Timeout: 90 * time.Second},
	}
}

// Enabled says whether this deployment configured a provider at all.
func (c *Client) Enabled() bool { return c != nil && c.URL != "" }

// Embed returns one vector per text, in the texts' order. The first text
// whose vector is not Dim wide is an error: storing it would not be readable
// by the vector index.
func (c *Client) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if !c.Enabled() {
		return nil, fmt.Errorf("no embeddings endpoint is configured")
	}
	out := make([][]float32, 0, len(texts))
	for start := 0; start < len(texts); start += batch {
		end := start + batch
		if end > len(texts) {
			end = len(texts)
		}
		part, err := c.one(ctx, texts[start:end])
		if err != nil {
			return nil, err
		}
		out = append(out, part...)
	}
	if len(out) != len(texts) {
		return nil, fmt.Errorf("the embeddings endpoint returned %d vectors for %d texts", len(out), len(texts))
	}
	return out, nil
}

func (c *Client) one(ctx context.Context, texts []string) ([][]float32, error) {
	body, err := json.Marshal(struct {
		Model string   `json:"model"`
		Input []string `json:"input"`
	}{Model: c.Model, Input: texts})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Key != "" {
		req.Header.Set("Authorization", "Bearer "+c.Key)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, fmt.Errorf("the embeddings endpoint answered %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	var answer struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(&answer); err != nil {
		return nil, fmt.Errorf("the embeddings endpoint's answer: %w", err)
	}
	if len(answer.Data) != len(texts) {
		return nil, fmt.Errorf("the embeddings endpoint returned %d vectors for %d texts", len(answer.Data), len(texts))
	}
	sort.Slice(answer.Data, func(i, j int) bool { return answer.Data[i].Index < answer.Data[j].Index })
	out := make([][]float32, len(texts))
	for _, d := range answer.Data {
		if d.Index < 0 || d.Index >= len(out) {
			return nil, fmt.Errorf("the embeddings endpoint numbered a vector %d of %d", d.Index, len(texts))
		}
		if len(d.Embedding) != Dim {
			return nil, fmt.Errorf("the embeddings model %q returned %d dimensions, not %d", c.Model, len(d.Embedding), Dim)
		}
		out[d.Index] = d.Embedding
	}
	return out, nil
}
