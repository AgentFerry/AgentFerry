package update

import "github.com/agentferry/agentferry/engine/internal/settings"

// Source is Settings' update source, "" when it is automatic: the
// github.com/agentferry/agentferry feed, then GitHub when the feed can't be reached
// (fallback.go). settings.UpdateSourceSite never goes to GitHub, and
// settings.UpdateSourceGitHub never to github.com/agentferry/agentferry (RootSir and Sakugar_
// on X: the site's download is slow): not for the release, on any channel
// (coldin04 on X), its files or the notes. Whichever it is, the release goes
// through Release.verify: the same ed25519 signature over SHA256SUMS, the
// version inside it and every file's hash from it. AGENTFERRY_UPDATE_FEED, a
// test's feed, is never overridden by it.
func Source() string {
	switch s := settings.Shared().UpdateSource; s {
	case settings.UpdateSourceSite, settings.UpdateSourceGitHub:
		return s
	}
	return ""
}
