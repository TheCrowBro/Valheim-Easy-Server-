package minecraft

import (
	"testing"

	"valheim-easy-server/internal/game"
)

// Minecraft must ask for its licence: Add a game shows the box only for a
// game that is Licensed, and the server won't start without it.
func TestMinecraftIsLicensed(t *testing.T) {
	var g game.Game = Game{}
	l, ok := g.(game.Licensed)
	if !ok || l.EULA() == "" {
		t.Fatal("Minecraft doesn't implement game.Licensed with a link")
	}
}
