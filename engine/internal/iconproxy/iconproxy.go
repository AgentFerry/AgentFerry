// Package iconproxy names where agentferry downloads a remote picture from. A
// plugin's, an import link's or the library's icon sits on a host its author
// picked, and fetching it straight from there would hand that author the
// user's IP each time a page showed it. When the user runs their own image
// proxy, every such fetch goes through it and the host sees the proxy's
// address instead. AgentFerry ships no hosted proxy, so by default the
// picture is fetched straight from the host its author named.
package iconproxy

import (
	"net/url"
	"os"
)

// base is the proxy's endpoint. AGENTFERRY_ICON_PROXY replaces it; empty (the
// default) fetches the picture from its own host.
func base() string {
	return os.Getenv("AGENTFERRY_ICON_PROXY")
}

// URL is the address to fetch the picture at u through. With no proxy
// configured, that is u itself.
func URL(u string) string {
	b := base()
	if b == "" {
		return u
	}
	return b + "?url=" + url.QueryEscape(u)
}
