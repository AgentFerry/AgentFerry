package iconproxy

import (
	"net/url"
	"testing"
)

const testProxy = "https://proxy.example/api/icon"

func TestURLCarriesThePictureWhole(t *testing.T) {
	t.Setenv("AGENTFERRY_ICON_PROXY", testProxy)
	pic := "https://github.com/magpie-community.png?size=96&x=a b#c"
	got := URL(pic)
	u, err := url.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme+"://"+u.Host+u.Path != testProxy {
		t.Fatalf("URL(%q) = %q, not on %s", pic, got, testProxy)
	}
	if q := u.Query(); len(q) != 1 || q.Get("url") != pic {
		t.Fatalf("URL(%q) = %q: query %v", pic, got, q)
	}
}

func TestURLWithoutAProxyIsThePicture(t *testing.T) {
	t.Setenv("AGENTFERRY_ICON_PROXY", "")
	for _, u := range []string{
		"https://example.com/icon.png",
		"https://example.com/icon.png?size=96&x=a%20b",
	} {
		if got := URL(u); got != u {
			t.Errorf("URL(%q) = %q, want it unchanged", u, got)
		}
	}
}
