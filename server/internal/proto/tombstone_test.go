package proto

import (
	"testing"
	"time"
)

func TestTombstoneFreshKeepsNinetyDays(t *testing.T) {
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	if !TombstoneFresh(now.Add(-89*24*time.Hour), now) {
		t.Fatal("a removal inside 90 days was dropped")
	}
	if TombstoneFresh(now.Add(-91*24*time.Hour), now) {
		t.Fatal("a removal past 90 days was kept")
	}
	if TombstoneFresh(time.Time{}, now) {
		t.Fatal("a zero time was kept")
	}
}
