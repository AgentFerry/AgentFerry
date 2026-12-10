package gateway

import (
	"net/http"
	"os"

	"github.com/agentferry/agentferry/engine/internal/omarchy"
	"github.com/agentferry/agentferry/engine/internal/provider"
)

// siteOrigins are the pages that may read the Omarchy theme. AgentFerry has no
// hosted site, so only AGENTFERRY_SITE_ORIGIN names one (a site served locally
// to try it); empty means no web page may read the theme.
var siteOrigins = map[string]bool{}

func siteOrigin(o string) bool {
	return siteOrigins[o] || o != "" && o == os.Getenv("AGENTFERRY_SITE_ORIGIN")
}

// onOmarchy is whether this agentferry runs on Omarchy, asked once.
var onOmarchy = omarchy.Detect()

// omarchyTheme is Omarchy's current theme as agentferry's own windows draw it
// (name, mode, stamp, CSS variables: palette, font, corners, border), for the
// site named by AGENTFERRY_SITE_ORIGIN on the same machine. It answers this
// machine only, and the browser lets only that origin read it; anything else
// says 404.
func (s *Server) omarchyTheme(w http.ResponseWriter, r *http.Request) {
	if o := r.Header.Get("Origin"); siteOrigin(o) {
		w.Header().Set("Access-Control-Allow-Origin", o)
		w.Header().Set("Vary", "Origin")
		if r.Header.Get("Access-Control-Request-Private-Network") == "true" {
			w.Header().Set("Access-Control-Allow-Private-Network", "true")
		}
	}
	if r.Method == http.MethodOptions {
		w.Header().Set("Access-Control-Allow-Methods", "GET")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if !local(r) {
		writeError(w, provider.Chat, http.StatusForbidden, "agentferry tells its Omarchy theme to this machine only")
		return
	}
	th, ok := omarchy.Theme{}, false
	if onOmarchy {
		th, ok = omarchy.Current()
	}
	if !ok {
		writeError(w, provider.Chat, http.StatusNotFound, "agentferry isn't running on Omarchy")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, th)
}
