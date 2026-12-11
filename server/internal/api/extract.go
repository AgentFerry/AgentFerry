package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/agentferry/agentferry/server/internal/proto"
)

const (
	extractSourcesMax = 50
	extractTextMax    = 400_000 // runes across all sources
)

// extractKnowledge turns chosen conversations into one document with the
// model the deployment configured. It stores nothing: the user reads the
// result, edits it, and saves it to the library themselves.
func (s *Server) extractKnowledge(rw http.ResponseWriter, r *http.Request) {
	var in proto.KnowledgeExtract
	body := http.MaxBytesReader(rw, r.Body, s.maxPush())
	if err := json.NewDecoder(body).Decode(&in); err != nil {
		writeErr(rw, http.StatusBadRequest, "the request is not an extraction")
		return
	}
	switch in.Kind {
	case "", "knowledge", "skill", "prompt":
	default:
		writeErr(rw, http.StatusBadRequest, "kind is knowledge, skill or prompt")
		return
	}
	if len(in.Sources) == 0 {
		writeErr(rw, http.StatusBadRequest, "there is nothing to extract from")
		return
	}
	if len(in.Sources) > extractSourcesMax {
		writeErr(rw, http.StatusBadRequest, "at most "+fmt.Sprint(extractSourcesMax)+" conversations fit in one extraction")
		return
	}
	total := 0
	for _, src := range in.Sources {
		total += len([]rune(src.Text))
	}
	if total > extractTextMax {
		writeErr(rw, http.StatusBadRequest, "the conversations are longer than one extraction takes; choose fewer")
		return
	}
	if s.Model == nil || !s.Model.Enabled() {
		writeErr(rw, http.StatusServiceUnavailable,
			"this server has no model configured for extraction; set AGENTFERRY_LLM_URL and AGENTFERRY_LLM_MODEL")
		return
	}

	kind := in.Kind
	if kind == "" {
		kind = "knowledge"
	}
	system := "You are a knowledge curator for one user's own agents. From the conversations you are given, " +
		"write one organized document that keeps the conclusions, decisions, pitfalls and reusable steps. " +
		"Merge things that are the same, even when several conversations repeat them, and say where each " +
		"item came from as agent:key. Do not invent anything the conversations do not say. " +
		"Answer with only a JSON object, no prose and no code fence, with these keys: " +
		`"name" (a short title), "description" (one sentence), "text" (Markdown).`
	var b strings.Builder
	b.WriteString("Kind of document: " + kind + "\n")
	if in.Name != "" {
		b.WriteString("The user calls it: " + in.Name + "\n")
	}
	if in.Instructions != "" {
		b.WriteString("The user asks: " + in.Instructions + "\n")
	}
	b.WriteString("\nThe conversations:\n")
	for i, src := range in.Sources {
		b.WriteString("\n--- conversation " + fmt.Sprint(i+1))
		if src.Agent != "" || src.Key != "" {
			b.WriteString(" (" + src.Agent + ":" + src.Key + ")")
		}
		if src.Title != "" {
			b.WriteString(" — " + src.Title)
		}
		b.WriteString(" ---\n")
		b.WriteString(strings.TrimSpace(src.Text))
		b.WriteString("\n")
	}
	answer, err := s.Model.Chat(r.Context(), system, b.String())
	if err != nil {
		writeErr(rw, http.StatusBadGateway, "the model could not be reached")
		return
	}
	out := proto.KnowledgeExtracted{Kind: kind, Name: in.Name, Text: answer, Sources: in.Sources}
	var parsed struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Text        string `json:"text"`
	}
	if err := json.Unmarshal([]byte(jsonObject(answer)), &parsed); err == nil && strings.TrimSpace(parsed.Text) != "" {
		out.Text = parsed.Text
		if parsed.Name != "" {
			out.Name = parsed.Name
		}
		out.Description = parsed.Description
	}
	if out.Name == "" {
		out.Name = "Knowledge"
	}
	writeJSON(rw, http.StatusOK, out)
}

// jsonObject is the JSON object inside a model's answer: it strips a code
// fence and any prose around the outermost braces, which models add even when
// asked for an object alone.
func jsonObject(answer string) string {
	answer = strings.TrimSpace(answer)
	answer = strings.TrimPrefix(answer, "```json")
	answer = strings.TrimPrefix(answer, "```")
	answer = strings.TrimSuffix(answer, "```")
	start := strings.Index(answer, "{")
	end := strings.LastIndex(answer, "}")
	if start >= 0 && end > start {
		return answer[start : end+1]
	}
	return answer
}
