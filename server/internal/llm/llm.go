// Package llm calls an OpenAI-compatible chat endpoint, when the deployment
// configures one. It is used only for the user's own request — turning chosen
// conversations into a knowledge document — and never for telemetry or for
// anything the user did not ask for. Without it, everything else works and
// the knowledge base is filled by importing text.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Client is one configured provider. URL is the whole chat-completions
// endpoint (…/v1/chat/completions or an equivalent).
type Client struct {
	URL, Model, Key string
	HTTP            *http.Client
}

// New makes a client; an empty url or model makes one that is not Enabled.
func New(url, model, key string) *Client {
	return &Client{
		URL:   strings.TrimSpace(url),
		Model: strings.TrimSpace(model),
		Key:   strings.TrimSpace(key),
		HTTP:  &http.Client{Timeout: 3 * time.Minute},
	}
}

// Enabled says whether this deployment configured a model at all.
func (c *Client) Enabled() bool {
	return c != nil && c.URL != "" && c.Model != ""
}

// Chat asks one question and returns the answer's text.
func (c *Client) Chat(ctx context.Context, system, user string) (string, error) {
	if !c.Enabled() {
		return "", fmt.Errorf("no model is configured")
	}
	body, err := json.Marshal(struct {
		Model       string  `json:"model"`
		Temperature float64 `json:"temperature"`
		Messages    []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}{
		Model: c.Model, Temperature: 0.2,
		Messages: []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		}{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		},
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Key != "" {
		req.Header.Set("Authorization", "Bearer "+c.Key)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return "", fmt.Errorf("the model endpoint answered %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	var answer struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&answer); err != nil {
		return "", fmt.Errorf("the model endpoint's answer: %w", err)
	}
	if len(answer.Choices) == 0 || strings.TrimSpace(answer.Choices[0].Message.Content) == "" {
		return "", fmt.Errorf("the model returned no answer")
	}
	return answer.Choices[0].Message.Content, nil
}
