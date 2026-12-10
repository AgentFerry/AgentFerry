package settings

import "testing"

// Show window when agentferry opens is this computer's own: a sync or backup
// from a computer where agentferry opens in the tray never hides this one's
// window, nor shows it where this one's is Off.
func TestOpenInTrayIsMachineLocal(t *testing.T) {
	for _, mine := range []bool{false, true} {
		from := Settings{OpenInTray: !mine}
		from.KeepOwn(Settings{OpenInTray: mine})
		if from.OpenInTray != mine {
			t.Fatalf("a sync brought OpenInTray %v over this computer's %v", !mine, mine)
		}
	}
}
