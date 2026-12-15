package plugin

import (
	"strings"
	"testing"
)

func TestParseLink(t *testing.T) {
	good := map[string]string{
		"agentferry://plugin?name=%40agentferry-community%2Fopencode-zed-auth":     "@agentferry-community/opencode-zed-auth",
		"agentferry://plugin?name=@agentferry-community/opencode-zed-auth":         "@agentferry-community/opencode-zed-auth",
		"AGENTFERRY://Plugin?name=opencode-foo":                                    "opencode-foo",
		"agentferry:plugin?name=opencode-foo":                                      "opencode-foo",
		"agentferry:///plugin?name=opencode-foo":                                   "opencode-foo",
		"  agentferry://plugin/?name=a.b_c~d-e  ":                                  "a.b_c~d-e",
		"agentferry://plugin?name=github%3Amiaocell%2Fagentferry-doubao-work-auth": "github:miaocell/agentferry-doubao-work-auth",
		"agentferry://plugin?name=github:Owner/My.Plugin_1":                        "github:Owner/My.Plugin_1",
	}
	for link, want := range good {
		got, err := ParseLink(link)
		if err != nil || got != want {
			t.Errorf("ParseLink(%q) = %q, %v; want %q", link, got, err, want)
		}
		if !IsLink(link) {
			t.Errorf("IsLink(%q) = false", link)
		}
	}
	// a link names an npm package or github:owner/repo and nothing else:
	// no version, ref, path, other git host, URL, upper-case npm name or
	// anything npm or GitHub wouldn't take
	bad := []string{
		"agentferry://plugin",
		"agentferry://plugin?name=",
		"agentferry://plugin?name=opencode-foo@1.2.3",
		"agentferry://plugin?name=opencode-foo%40latest",
		"agentferry://plugin?name=..%2F..%2Fetc",
		"agentferry://plugin?name=%2Ftmp%2Fevil",
		"agentferry://plugin?name=.%2Fevil",
		"agentferry://plugin?name=C%3A%5Cevil",
		"agentferry://plugin?name=github%3Aowner%2Frepo%23main",
		"agentferry://plugin?name=github%3Aowner%2Frepo%401.0.0",
		"agentferry://plugin?name=github%3Aowner%2Frepo.git",
		"agentferry://plugin?name=github%3Aowner%2Frepo%2Fsub",
		"agentferry://plugin?name=github%3A..%2Frepo",
		"agentferry://plugin?name=github%3Aowner%2F..",
		"agentferry://plugin?name=github%3Aowner%2F.",
		"agentferry://plugin?name=github%3Aowner",
		"agentferry://plugin?name=GITHUB%3Aowner%2Frepo",
		"agentferry://plugin?name=gitlab%3Aowner%2Frepo",
		"agentferry://plugin?name=owner%2Frepo",
		"agentferry://plugin?name=https%3A%2F%2Fevil.example%2Fx.tgz",
		"agentferry://plugin?name=file%3A%2F%2F%2Ftmp%2Fx",
		"agentferry://plugin?name=OpenCode-Foo",
		"agentferry://plugin?name=.hidden",
		"agentferry://plugin?name=_under",
		"agentferry://plugin?name=%40scope%2F",
		"agentferry://plugin?name=%40%2Fx",
		"agentferry://plugin?name=a%20b",
		"agentferry://plugin?name=a%0Ab",
		"agentferry://plugin?name=" + strings.Repeat("a", 215),
	}
	for _, link := range bad {
		if got, err := ParseLink(link); err == nil {
			t.Errorf("ParseLink(%q) = %q, want an error", link, got)
		}
		if !IsLink(link) {
			t.Errorf("IsLink(%q) = false: a bad plugin link is still one, for the dialog to say why", link)
		}
	}
	for _, link := range []string{"agentferry://import?preset=deepseek", "https://plugin?name=x", "agentferry://plugins?name=x", "ccswitch://plugin?name=x"} {
		if IsLink(link) {
			t.Errorf("IsLink(%q) = true", link)
		}
		if _, err := ParseLink(link); err == nil {
			t.Errorf("ParseLink(%q) took it", link)
		}
	}
	if !NPMName(strings.Repeat("a", 214)) || NPMName(strings.Repeat("a", 215)) {
		t.Error("npm's 214-character limit")
	}
	if !GitHubSpec("github:miaocell/agentferry-doubao-work-auth") || GitHubSpec("github:miaocell/agentferry-doubao-work-auth#main") {
		t.Error("GitHubSpec check")
	}
	if !LinkName("@agentferry-community/opencode-zed-auth") || !LinkName("github:miaocell/agentferry-doubao-work-auth") || LinkName("gitlab:a/b") {
		t.Error("LinkName check")
	}
}
