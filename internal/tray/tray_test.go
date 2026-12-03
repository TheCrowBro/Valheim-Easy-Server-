package tray

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// A tooltip is cut at 120 bytes, and never in the middle of a character:
// the "·" between "online" and "playing" takes two bytes.
func TestCutTooltip(t *testing.T) {
	short := "Easy Game Server: 2 games online · 3 playing"
	if got := CutTooltip(short); got != short {
		t.Fatalf("a short tooltip changed: %q", got)
	}
	for pad := 0; pad < 8; pad++ {
		long := strings.Repeat("a", MaxTooltipBytes-4-pad) + strings.Repeat("·", 20)
		got := CutTooltip(long)
		if len(got) > MaxTooltipBytes || !utf8.ValidString(got) || !strings.HasPrefix(long, got) {
			t.Fatalf("pad %d: %d bytes, valid %v: %q", pad, len(got), utf8.ValidString(got), got)
		}
		if len(got) < MaxTooltipBytes-3 {
			t.Fatalf("pad %d: cut too much (%d bytes)", pad, len(got))
		}
	}
	if got := CutTooltip(strings.Repeat("é", 100)); len(got) != MaxTooltipBytes || !utf8.ValidString(got) {
		t.Fatalf("two-byte characters: %d bytes", len(got))
	}
}
