package terraria

import (
	"context"
	"path/filepath"
	"runtime"
	"testing"

	"valheim-easy-server/internal/game"
	"valheim-easy-server/internal/game/gametest"
)

// TestConformanceWindowsConsole runs the same checks against the stand-in
// acting like the real Windows server: it reads only UTF-16LE lines. The save
// line, the "exit" of the stop chain and the takeover all depend on every
// typed line reaching it as UTF-16LE (Plan.ConsoleEncoding); typed as UTF-8
// they would never be read and the conformance run would fail, as the real
// Windows run did.
func TestConformanceWindowsConsole(t *testing.T) {
	t.Setenv(fakeWindowsEnv, "windows")
	gametest.Conformance(t, Game{}, gametest.Options{})
}

// TestPlanConsoleEncoding: only the Windows server (here, the stand-in told
// to act like it) gets UTF-16LE and the "stops only from its console" flag;
// the Mac and Linux servers read UTF-8 and end on Ctrl+C.
func TestPlanConsoleEncoding(t *testing.T) {
	withXNA(t)
	for _, c := range []struct {
		name, env, enc string
		only           bool
	}{
		{"stand-in", "", "", false},
		{"stand-in told to act like Windows", "windows", game.ConsoleUTF16LE, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(fakeWindowsEnv, c.env)
			s, _ := newTestServer(t)
			s.env.Fake = &game.Fake{}
			installProgram(t, s)
			plan, err := s.Plan(context.Background(), game.PlanRequest{World: "Forest", New: true, Saved: testSaved(), LogPath: filepath.Join(s.env.Dirs.Logs, "x.log")})
			if err != nil {
				t.Fatal(err)
			}
			if plan.ConsoleEncoding != c.enc || plan.StopsOnlyFromConsole != c.only {
				t.Errorf("ConsoleEncoding %q, StopsOnlyFromConsole %v; want %q, %v", plan.ConsoleEncoding, plan.StopsOnlyFromConsole, c.enc, c.only)
			}
		})
	}
	// The real server: Windows only, and never because of the variable.
	t.Setenv(fakeWindowsEnv, "windows")
	s, _ := newTestServer(t)
	if got, want := s.windowsConsole(), runtime.GOOS == "windows"; got != want {
		t.Errorf("the real server's windowsConsole = %v on %s", got, runtime.GOOS)
	}
}
