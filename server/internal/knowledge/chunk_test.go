package knowledge

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSplitKeepsChunksBoundedAndOverlapping(t *testing.T) {
	para := strings.Repeat("一条可以复用的结论，带上下文。", 40) // ~600 runes
	text := "第一段。\n\n" + para + "\n\n" + para + "\n\n最后一段。"
	chunks := Split(text, 400, 80)
	if len(chunks) < 3 {
		t.Fatalf("%d chunks for %d runes", len(chunks), utf8.RuneCountInString(text))
	}
	for i, c := range chunks {
		if n := utf8.RuneCountInString(c); n > 400 {
			t.Fatalf("chunk %d is %d runes", i, n)
		}
	}
	for i := 1; i < len(chunks); i++ {
		// the next chunk opens with the previous chunk's tail, as the overlap
		// is cut from the end of the one before
		prev := []rune(chunks[i-1])
		tail := strings.TrimSpace(string(prev[len(prev)-40:]))
		if !strings.Contains(chunks[i], tail) {
			t.Fatalf("chunk %d does not carry the overlap %q:\n%.80s", i, tail, chunks[i])
		}
	}
}

func TestSplitShortTextIsOneChunk(t *testing.T) {
	if got := Split("  one conclusion  ", 1200, 200); len(got) != 1 || got[0] != "one conclusion" {
		t.Fatalf("Split = %q", got)
	}
	if got := Split(" \n\t ", 1200, 200); got != nil {
		t.Fatalf("Split of whitespace = %q", got)
	}
}

func TestSplitCutsAtSentenceEnds(t *testing.T) {
	text := strings.Repeat("这是一个句子。", 100)
	chunks := Split(text, 100, 10)
	for _, c := range chunks {
		if !strings.HasSuffix(c, "。") {
			t.Fatalf("chunk does not end at a sentence: %q", c)
		}
	}
}

func TestHashFoldsSpace(t *testing.T) {
	a := Hash("a  b\n\tc")
	b := Hash("a b c")
	if a != b {
		t.Fatalf("hash folded differently: %s %s", a, b)
	}
	if Hash("a b c") == Hash("a b d") {
		t.Fatal("different text hashed the same")
	}
}
