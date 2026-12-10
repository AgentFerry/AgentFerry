package gui

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestDockFlapIsTheLogos holds the Dock tile's glide to the header logo's:
// the same keyframes, length and easing as app.css plays, and the mark and
// clip paths read from index.html.
func TestDockFlapIsTheLogos(t *testing.T) {
	css, err := assets.ReadFile("assets/app.css")
	if err != nil {
		t.Fatal(err)
	}
	body := regexp.MustCompile(`@keyframes ferry-glide \{\n((?:  .*\n)+)\}`).FindSubmatch(css)
	if body == nil {
		t.Fatal("no @keyframes ferry-glide in app.css")
	}
	got := []flapKey{{0, 0}}
	for _, m := range regexp.MustCompile(`(?m)^  (\d+)% \{ transform: translateX\((-?[\d.]+)px\); \}$`).FindAllSubmatch(body[1], -1) {
		at, _ := strconv.ParseFloat(string(m[1]), 64)
		dx, _ := strconv.ParseFloat(string(m[2]), 64)
		got = append(got, flapKey{at / 100, dx})
	}
	got = append(got, flapKey{1, 0})
	if fmt.Sprint(got) != fmt.Sprint(glideKeys) {
		t.Errorf("app.css has %v, the Dock plays %v", got, glideKeys)
	}
	anim := fmt.Sprintf(`.logo.wag .arrow { animation: ferry-glide %ss cubic-bezier(.3, 0, .3, 1); }`, strings.TrimPrefix(fmt.Sprint(flapSecs), "0"))
	if !regexp.MustCompile(regexp.QuoteMeta(anim)).Match(css) {
		t.Errorf("app.css has no %q", anim)
	}
	for x, prev := 0.0, -1.0; x <= 1; x += .01 {
		if e := flapEase(x); e < prev || e < -1e-9 || e > 1+1e-9 {
			t.Fatalf("the easing at %v is %v, after %v", x, e, prev)
		} else {
			prev = e
		}
	}
	page, err := assets.ReadFile("assets/index.html")
	if err != nil {
		t.Fatal(err)
	}
	mark, parts, ok := logoPaths(string(page))
	if !ok {
		t.Fatal("index.html's mark or a clip path didn't parse")
	}
	if len(mark.ops) < 10 || mark.ops[0] != 'M' {
		t.Errorf("the mark read as %d ops", len(mark.ops))
	}
	for i, c := range parts {
		if len(c.ops) < 4 {
			t.Errorf("clip %d read as %v", i, c.ops)
		}
	}
	if _, ok := parseFlapPath("M1 2Q3 4 5 6"); ok {
		t.Error("a path with Q read as good")
	}
}
