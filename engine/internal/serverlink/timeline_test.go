package serverlink

// The client's half of the merged timeline: the path it asks, and the parts,
// branch labels and copy list it reads back.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTimelineReadsEveryCopy(t *testing.T) {
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.EscapedPath()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"timeline":{
			"agent":"claude","key":"a b","title":"Both",
			"parts":[
				{"role":"user","text":"shared"},
				{"role":"user","text":"laptop only","device":"dev-a"},
				{"role":"user","text":"desktop only","device":"dev-b"}
			],
			"copies":[
				{"device":"dev-a","device_name":"laptop","parts":2,"cut":false},
				{"device":"dev-b","device_name":"desktop","parts":2}
			],
			"shared":1,"diverged":true,"complete":true}}`))
	}))
	defer srv.Close()

	c := &Client{URL: srv.URL, HTTP: &http.Client{}}
	tl, err := c.Timeline(context.Background(), "claude", "a b")
	if err != nil {
		t.Fatal(err)
	}
	if want := "/v2/sync/sessions/claude/a%20b/timeline"; path != want {
		t.Fatalf("path = %q, want %q", path, want)
	}
	if tl.Title != "Both" || tl.Shared != 1 || !tl.Diverged || !tl.Complete {
		t.Fatalf("timeline: %+v", tl)
	}
	if len(tl.Parts) != 3 || tl.Parts[0].Device != "" || tl.Parts[1].Device != "dev-a" || tl.Parts[2].Text != "desktop only" {
		t.Fatalf("parts: %+v", tl.Parts)
	}
	if len(tl.Copies) != 2 || tl.Copies[0].DeviceName != "laptop" || tl.Copies[0].Parts != 2 {
		t.Fatalf("copies: %+v", tl.Copies)
	}
}
