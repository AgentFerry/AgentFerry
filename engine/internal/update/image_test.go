package update

import (
	"os"
	"regexp"
	"testing"
)

// The image a agentferry in a container names for a release is that
// release's own tag, the one docker.yml writes, never a floating tag
// (latest, daily, stable) that may hold another release (fishmagic80 on
// X: Daily found 0.1.4479 and the hint said :latest).
func TestImageIsTheReleasesOwnTag(t *testing.T) {
	for in, want := range map[string]string{
		"0.1.4479":  "ghcr.io/agentferry/agentferry:v0.1.4479",
		"v0.1.4479": "ghcr.io/agentferry/agentferry:v0.1.4479",
	} {
		if got := Image(in); got != want {
			t.Errorf("Image(%q) = %q, want %q", in, got, want)
		}
	}
	// release.yml tags a release's image with a leading v, which is what Image names.
	y, err := os.ReadFile("../../../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`version_tag="v\$\{\{ needs\.meta\.outputs\.version \}\}"`).Match(y) || !regexp.MustCompile(`\$\{image\}:\$\{version_tag\}`).Match(y) {
		t.Error("release.yml no longer tags each release's image as v<version>; Image names a tag that isn't written")
	}
	if !regexp.MustCompile(`image="ghcr\.io/\$\{GITHUB_REPOSITORY,,\}"`).Match(y) || ImageRepo != "ghcr.io/agentferry/agentferry" {
		t.Error("the image release.yml pushes isn't ImageRepo")
	}
}
