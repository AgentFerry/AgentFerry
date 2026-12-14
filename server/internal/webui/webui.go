// Package webui is the server's own console: one plain HTML page and two
// static files, compiled into the binary. It reads the same /v2 API the
// clients do, with a token the browser gets by signing in, so it needs no
// second backend and no build step.
package webui

import (
	"embed"
	"net/http"
	"strings"
)

//go:embed index.html app.css app.js mark.svg
var assets embed.FS

// Handler serves the console at / and its files under /ui/. Nothing outside
// this small set is served, and nothing is cached: a new binary's console
// shows up on the next load.
func Handler() http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Content-Security-Policy",
			"default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; "+
				"connect-src 'self'; font-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		rw.Header().Set("X-Content-Type-Options", "nosniff")
		rw.Header().Set("X-Frame-Options", "DENY")
		rw.Header().Set("Referrer-Policy", "no-referrer")
		rw.Header().Set("Cache-Control", "no-cache")

		name := ""
		switch r.URL.Path {
		case "/", "/ui/", "/ui":
			name = "index.html"
		case "/ui/app.css":
			name = "app.css"
		case "/ui/app.js":
			name = "app.js"
		case "/ui/mark.svg":
			name = "mark.svg"
		}
		if name == "" {
			http.NotFound(rw, r)
			return
		}
		data, err := assets.ReadFile(name)
		if err != nil {
			http.NotFound(rw, r)
			return
		}
		rw.Header().Set("Content-Type", contentType(name))
		_, _ = rw.Write(data)
	})
}

func contentType(name string) string {
	switch {
	case strings.HasSuffix(name, ".html"):
		return "text/html; charset=utf-8"
	case strings.HasSuffix(name, ".css"):
		return "text/css; charset=utf-8"
	case strings.HasSuffix(name, ".js"):
		return "text/javascript; charset=utf-8"
	case strings.HasSuffix(name, ".svg"):
		return "image/svg+xml"
	}
	return "application/octet-stream"
}
