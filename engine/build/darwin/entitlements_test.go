package darwin

import (
	"encoding/xml"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

// plistDict reads a plist file's top-level dict: each key and its value,
// a bool as "true"/"false" and anything else as its text.
func plistDict(t *testing.T, name string) map[string]string {
	t.Helper()
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	d := xml.NewDecoder(f)
	d.Strict = false
	out := map[string]string{}
	depth, key := 0, ""
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		switch e := tok.(type) {
		case xml.StartElement:
			depth++
			// plist > dict > key or value
			if depth != 3 {
				continue
			}
			switch e.Name.Local {
			case "true", "false":
				out[key] = e.Name.Local
				continue
			}
			var s string
			if err := d.DecodeElement(&s, &e); err != nil && e.Name.Local == "key" {
				t.Fatalf("%s: %v", name, err)
			}
			depth--
			if e.Name.Local == "key" {
				key = s
			} else {
				out[key] = s
			}
		case xml.EndElement:
			depth--
		}
	}
}

// An MCP server, agent or tool agentferry starts is agentferry's child, so macOS
// asks about its Apple Events on agentferry's behalf. Under the hardened
// runtime a signed app sends them only with the apple-events entitlement
// and an NSAppleEventsUsageDescription; without either, every event fails
// with -1743 (errAEEventNotPermitted) and no prompt is shown (ppt-mcp
// driving PowerPoint on v0.1.5326). agentferry/agentferry-releases signs
// agentferry.app with agentferry.entitlements.
func TestAppSendsAppleEvents(t *testing.T) {
	ent := plistDict(t, "agentferry.entitlements")
	if ent["com.apple.security.automation.apple-events"] != "true" {
		t.Errorf("agentferry.entitlements: com.apple.security.automation.apple-events = %q, want true (%v)", ent["com.apple.security.automation.apple-events"], ent)
	}
	info := plistDict(t, "Info.plist")
	if info["CFBundleIdentifier"] != "com.yetone.agentferry" {
		t.Fatalf("Info.plist read wrong: CFBundleIdentifier = %q (%v)", info["CFBundleIdentifier"], info)
	}
	if strings.TrimSpace(info["NSAppleEventsUsageDescription"]) == "" {
		t.Errorf("Info.plist has no NSAppleEventsUsageDescription (%v)", info)
	}
}

// Skydive is talked to: under the hardened runtime a signed app gets the
// microphone only with the audio-input entitlement, and one that asks for it
// with no NSMicrophoneUsageDescription is ended by macOS.
func TestAppHearsSkydive(t *testing.T) {
	if ent := plistDict(t, "agentferry.entitlements"); ent["com.apple.security.device.audio-input"] != "true" {
		t.Errorf("agentferry.entitlements: com.apple.security.device.audio-input = %q, want true (%v)", ent["com.apple.security.device.audio-input"], ent)
	}
	info := plistDict(t, "Info.plist")
	if info["CFBundleIdentifier"] != "com.yetone.agentferry" {
		t.Fatalf("Info.plist read wrong: CFBundleIdentifier = %q (%v)", info["CFBundleIdentifier"], info)
	}
	if strings.TrimSpace(info["NSMicrophoneUsageDescription"]) == "" {
		t.Errorf("Info.plist has no NSMicrophoneUsageDescription (%v)", info)
	}
}

// macOS asks to let agentferry find devices on the local network when it, or
// a program it starts, first reaches one: a Remote agentferry, a model served
// on the network. The ask says why only with an
// NSLocalNetworkUsageDescription (Apple's TN3179), which agentferry didn't
// have (dannisun0412, #8280).
func TestAppSaysWhyItUsesTheLocalNetwork(t *testing.T) {
	info := plistDict(t, "Info.plist")
	if info["CFBundleIdentifier"] != "com.yetone.agentferry" {
		t.Fatalf("Info.plist read wrong: CFBundleIdentifier = %q (%v)", info["CFBundleIdentifier"], info)
	}
	if strings.TrimSpace(info["NSLocalNetworkUsageDescription"]) == "" {
		t.Errorf("Info.plist has no NSLocalNetworkUsageDescription (%v)", info)
	}
}

// Each entitlement was added on purpose: a new key changes what macOS
// lets agentferry, and everything it starts, do.
func TestEntitlementsKnown(t *testing.T) {
	known := map[string]bool{
		"com.apple.security.automation.apple-events": true,
		"com.apple.security.device.audio-input":      true, // Skydive's voice
	}
	for k := range plistDict(t, "agentferry.entitlements") {
		if !known[k] {
			t.Errorf("agentferry.entitlements has %s: add it to known here, with why", k)
		}
	}
}
