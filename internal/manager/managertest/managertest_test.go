package managertest

import (
	"testing"

	"valheim-easy-server/internal/game"
	"valheim-easy-server/internal/manager"
)

// minecraftRequest is Add a game for Minecraft as the panel sends it: the
// licence ticked, a new world, and the other settings left to their
// defaults. The stand-in and the real server get the same request.
func minecraftRequest() manager.AddGameRequest {
	return manager.AddGameRequest{
		Game:       "minecraft",
		ServerName: "Easy Game Server CI",
		EULA:       true,
		World:      manager.AddWorld{Mode: "new", Name: "Real"},
	}
}

// TestStandInMinecraft is the real-server check's twin with the stand-in:
// Add a game, install, start, stop, start again and remove, through the
// manager. It proves the helpers and the manager's path on every system,
// so a failing real cell points at the real server, not at the test.
func TestStandInMinecraft(t *testing.T) {
	m := New(t, Options{Fake: true, Script: "join:Alex@1,leave:Alex@3"})
	Lifecycle(t, m, minecraftRequest(), StandIn)
}

// The licence is asked for: without it nothing is added or written.
func TestMinecraftNeedsTheLicence(t *testing.T) {
	m := New(t, Options{Fake: true})
	req := minecraftRequest()
	req.EULA = false
	if _, err := m.AddGame(req); err == nil {
		t.Fatal("Minecraft was added without the licence")
	}
	if g := Game(m, "minecraft"); g != nil {
		t.Fatalf("a refused add left the game in the list: %+v", g)
	}
}

// New leaves Valheim alone: not installed, not running.
func TestValheimUntouched(t *testing.T) {
	m := New(t, Options{Fake: true})
	g := Game(m, "valheim")
	if g == nil || g.State != manager.StateNotInstalled || g.Stage != game.Ready {
		t.Fatalf("Valheim in a new manager = %+v", g)
	}
}
