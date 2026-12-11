package update

import "strings"

// ImageRepo is agentferry's Docker image (.github/workflows/release.yml).
const ImageRepo = "ghcr.io/agentferry/agentferry"

// Image is the Docker image of release version: the tag release.yml
// writes, which always has a leading "v" (v0.1.4479). A container names
// it when the update it found is out. Floating tags hold other releases,
// so the hint is never :latest.
func Image(version string) string {
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	return ImageRepo + ":v" + version
}
