package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// The Add sheet's "Become a sponsor" opens a mail to the owner, the same
// one github.com/agentferry/agentferry's link writes; /api/open opens that one mailto: link,
// not any address a page names.
func TestSponsorMailOpensThatAddressOnly(t *testing.T) {
	sandboxHome(t)
	w := &importWindows{}
	mux := http.NewServeMux()
	providerRoutes(mux, w)
	for _, link := range []string{
		sponsorMail,
		"mailto:someone@example.com",
		"mailto:someone-else@example.com",
		sponsorMail + "&body=hello",
		"MAILTO:1027959608@qq.com?subject=agentferry%20%E8%B5%9E%E5%8A%A9%E5%90%88%E4%BD%9C",
	} {
		w.opened = ""
		body, _ := json.Marshal(map[string]string{"url": link})
		mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/api/open", strings.NewReader(string(body))))
		if want := link == sponsorMail; (w.opened == link) != want {
			t.Errorf("%s: opened %q", link, w.opened)
		}
	}

	// the page asks for the same link the server lets through
	app, err := os.ReadFile("assets/app.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(app), `"`+sponsorMail+`"`) {
		t.Errorf("app.js doesn't open %s", sponsorMail)
	}
	site, err := os.ReadFile("../../../site/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(site), `href="`+sponsorMail+`"`) {
		t.Errorf("github.com/agentferry/agentferry's sponsor link is no longer %s", sponsorMail)
	}
}
