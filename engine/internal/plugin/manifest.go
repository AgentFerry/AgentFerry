package plugin

import (
	"bytes"
	"encoding/json"
)

// withMagpieKey returns package.json bytes whose plugin block is under
// "magpie", which is the key Magpie plugins publish. A package that uses
// "agentferry" for the same block is read the same way. When both are
// present, "magpie" is kept, so a Magpie package is unchanged.
func withMagpieKey(b []byte) []byte {
	var doc map[string]json.RawMessage
	if json.Unmarshal(b, &doc) != nil {
		return b
	}
	if jsonObject(doc["magpie"]) {
		return b
	}
	block := doc["agentferry"]
	if !jsonObject(block) {
		return b
	}
	doc["magpie"] = block
	out, err := json.Marshal(doc)
	if err != nil {
		return b
	}
	return out
}

// jsonObject is a JSON object, not null, a string, or an empty value.
func jsonObject(b json.RawMessage) bool {
	s := bytes.TrimSpace(b)
	return len(s) > 0 && s[0] == '{' && !bytes.Equal(s, []byte("null"))
}

// saysPageKeyword is the keyword a page plugin gives itself. Magpie's
// packages say "magpie-page". "agentferry-page" is the same mark.
func saysPageKeyword(kw any) bool {
	return keyword(kw, "magpie-page") || keyword(kw, "agentferry-page")
}
