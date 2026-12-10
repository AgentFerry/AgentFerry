// Package knowledge turns a conversation or document into the pieces the
// knowledge base stores and searches: size-bounded chunks with enough overlap
// that a sentence cut in two is found from either side, and a content hash so
// the same chunk is stored once.
package knowledge

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"unicode"
)

// ChunkSize and ChunkOverlap are the defaults: about 1200 runes, with the
// last 200 of one chunk repeated at the start of the next.
const (
	ChunkSize    = 1200
	ChunkOverlap = 200
)

// Split is text as chunks. Blank runs of space are kept as a single newline,
// so chunks read as they did; a text shorter than size is one chunk. A cut is
// made at a paragraph, a line or a sentence end when one is near the end of
// the window, and in the middle of a run of text when none is.
func Split(text string, size, overlap int) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if size <= 0 {
		size = ChunkSize
	}
	if overlap < 0 || overlap >= size {
		overlap = ChunkOverlap
		if overlap >= size {
			overlap = 0
		}
	}
	r := []rune(text)
	if len(r) <= size {
		return []string{text}
	}
	var out []string
	start := 0
	for start < len(r) {
		end := start + size
		if end >= len(r) {
			end = len(r)
		} else {
			end = cutPoint(r, start, end)
		}
		if chunk := strings.TrimSpace(string(r[start:end])); chunk != "" {
			out = append(out, chunk)
		}
		if end >= len(r) {
			break
		}
		next := end - overlap
		if next <= start {
			next = end
		}
		start = next
	}
	return out
}

// cutPoint moves a window's end back to the nearest paragraph, line or
// sentence end in its last third, or keeps it when there is none (a long run
// of one kind of text is cut where the window ends).
func cutPoint(r []rune, start, end int) int {
	floor := start + (end-start)*2/3
	for i := end; i > floor; i-- {
		switch r[i-1] {
		case '\n':
			return i
		case '。', '！', '？', '；', '」':
			return i // Chinese text has no space after a full stop
		case '.', '!', '?', ';':
			if i < len(r) && !unicode.IsSpace(r[i]) && r[i] != ')' && r[i] != '"' {
				continue // "3.14" and "e.g." are not sentence ends
			}
			return i
		}
	}
	return end
}

// Hash is a chunk's identity: its text with runs of space folded to one
// space, so a reflowed copy is the same chunk.
func Hash(text string) string {
	var b strings.Builder
	space := false
	for _, c := range text {
		if unicode.IsSpace(c) {
			space = true
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteRune(c)
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}
