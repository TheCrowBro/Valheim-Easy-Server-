// Package managertest runs games through the manager, the way the panel
// does, for tests that must see the whole path: Add a game, the install
// job, a start, the stop chain, a removal (spec 7.4 and 9.3, stream CR).
//
// The same checks run twice. Locally and in build.yml they use the
// stand-in server (cmd/fakeserver), which any computer can run; in
// real-server.yml they use the real server, with the same code, so what
// the stand-in proves about the manager is proved again with the real
// game. A test of a single adapter without the manager is
// internal/game/gametest's job, not this package's.
//
// This package imports the games (internal/games/all), which the manager
// itself must never do (TestImportRules): it is only ever linked into
// tests.
package managertest

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"valheim-easy-server/internal/game"
	"valheim-easy-server/internal/game/gametest"
	_ "valheim-easy-server/internal/games/all"
	"valheim-easy-server/internal/manager"
)

// Options says how New builds the manager.
type Options struct {
	// Data is the data folder. When empty, a new one is made through
	// gametest.DataDir, so a failed real-server cell keeps its logs where
	// real-server.yml collects them from.
	Data string
	// Script is the stand-in's scripted players ("join:Alex@1,leave:Alex@9"),
	// used only with Fake.
	Script string
	// Fake installs and runs every game but Valheim as the stand-in
	// server. Without it the real servers are downloaded.
	Fake bool
}

// New makes a manager on a new data folder, starts it, and closes it when
// the test ends. With Fake it also sets EGS_DEV_FAKE_SERVERS for the test
// (the manager's Add a game reads it to let a stand-in run on every
// system), so such a test can't run in parallel with another.
//
// Nothing here touches Valheim: the legacy game stays not installed, as on
// a new computer.
func New(t *testing.T, o Options) *manager.Manager {
	t.Helper()
	if o.Data == "" {
		o.Data = gametest.DataDir(t)
	}
	opt := manager.Options{
		DataDir:    o.Data,
		NoPublicIP: true, // no look-up from a runner; the join card then has the LAN address only
		Logger:     log.New(os.Stdout, "app: ", log.Ltime),
		// Short, so a test doesn't wait on the app's own pace.
		SampleInterval: 500 * time.Millisecond,
		RestartDelay:   time.Second,
		// A computer must never be put to sleep by a test.
		HibernateStatus: func() (bool, string) { return false, "off in tests" },
		Hibernate:       func() error { return fmt.Errorf("a test never hibernates") },
		SleepStatus:     func() (bool, string) { return false, "off in tests" },
		Sleep:           func() error { return fmt.Errorf("a test never sleeps") },
	}
	if o.Fake {
		prog := gametest.BuildFakeserver(t)
		t.Setenv("EGS_DEV_FAKE_SERVERS", prog)
		opt.Fake = &game.Fake{Program: prog, Script: o.Script, Speed: 60, Delay: 200 * time.Millisecond}
	}
	m, err := manager.New(opt)
	if err != nil {
		t.Fatal(err)
	}
	m.Start()
	t.Cleanup(m.Close)
	return m
}

// Game returns one game's part of the manager's status, or nil when it
// isn't in the list of games.
func Game(m *manager.Manager, id string) *manager.GameStatus {
	for _, g := range m.Status().Games {
		if g.ID == id {
			g := g
			return &g
		}
	}
	return nil
}

// LastJobID is the newest job id the manager shows, so a wait can tell the
// job it just started from an earlier one still shown as finished.
func LastJobID(m *manager.Manager) int {
	last := 0
	for _, j := range m.Status().Jobs {
		last = max(last, j.ID)
	}
	return last
}

// WaitJob waits for the job a call just started for the game id (after is
// LastJobID from before the call) and returns it finished.
func WaitJob(t *testing.T, m *manager.Manager, id string, after int, limit time.Duration) manager.Job {
	t.Helper()
	deadline := time.Now().Add(limit)
	var seen string
	for time.Now().Before(deadline) {
		for _, j := range m.Status().Jobs {
			if j.Game == id && j.ID > after {
				if line := fmt.Sprintf("%s: %s %.0f%%", j.Kind, j.Message, j.Percent); line != seen {
					seen = line
					t.Logf("  %s", line)
				}
				if j.Finished != nil {
					return j
				}
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatalf("%s: the job didn't finish within %v (last: %s)", id, limit, seen)
	return manager.Job{}
}

// WaitState waits until the game's state is want.
func WaitState(t *testing.T, m *manager.Manager, id string, want manager.State, limit time.Duration) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		if g := Game(m, id); g != nil && g.State == want {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	got := manager.State("(not in the list)")
	if g := Game(m, id); g != nil {
		got = g.State
	}
	t.Fatalf("%s: still %s after %v, wanted %s", id, got, limit, want)
}

// Limits says how long each step may take. A stand-in needs seconds; a real
// server downloads gigabytes and builds its world.
type Limits struct {
	Install, Online, Stop time.Duration
}

// StandIn and Real are the limits of the two kinds of run.
var (
	StandIn = Limits{Install: time.Minute, Online: time.Minute, Stop: time.Minute}
	Real    = Limits{Install: 30 * time.Minute, Online: 12 * time.Minute, Stop: 5 * time.Minute}
)

// Lifecycle adds a game through the manager and takes it through its life,
// as the owner does in the panel (spec 7.4): Add a game (with its first
// world, the licence accepted when it has one) and the install job; a
// start until online; its join card and ports; a stop that saves the
// world; a start again that loads the same world; and Remove, which keeps
// the world. It fails the test at the first thing that is wrong, after
// showing what the game's own log says.
func Lifecycle(t *testing.T, m *manager.Manager, req manager.AddGameRequest, lim Limits) {
	t.Helper()
	id := req.Game
	step := func(what string) { t.Logf("=== %s (%s)", what, time.Now().Format(time.TimeOnly)) }
	dumpLog := func() {
		if p, err := m.CurrentLogPathGame(id); err == nil {
			if b, err := os.ReadFile(p); err == nil {
				lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
				t.Logf("%s's log (last 80 lines):\n%s", id, strings.Join(lines[max(0, len(lines)-80):], "\n"))
				return
			}
		}
		t.Logf("%s has no log to show", id)
	}
	t.Cleanup(func() { // whatever happened, no server is left running
		if g := Game(m, id); g != nil && g.State != manager.StateStopped && g.State != manager.StateNotInstalled {
			m.ForceStopGame(id)
		}
	})

	step("Add a game: " + id)
	var cat *manager.CatalogGame
	for _, c := range m.Catalog() {
		if c.ID == id {
			c := c
			cat = &c
		}
	}
	if cat == nil || cat.CanRun != game.Runs || cat.Added {
		t.Fatalf("the catalog's entry for %s = %+v: it should be offered, runnable here and not added", id, cat)
	}
	after := LastJobID(m)
	added, err := m.AddGame(req)
	if err != nil {
		t.Fatalf("AddGame: %v", err)
	}
	if added.ID != id {
		t.Fatalf("AddGame answered the instance %q, want %q", added.ID, id)
	}
	if j := WaitJob(t, m, id, after, lim.Install); j.Error != "" {
		t.Fatalf("the install job: %s", j.Error)
	}
	g := Game(m, id)
	if g == nil || !g.Installed || g.Build == nil || g.Build.Version == "" || g.State != manager.StateStopped {
		t.Fatalf("after the install: %+v", g)
	}
	if g.World != req.World.Name {
		t.Fatalf("the game's world is %q, want %q", g.World, req.World.Name)
	}
	t.Logf("installed %s %s", id, g.Build.Version)

	start := func(what string) {
		step(what)
		after := LastJobID(m)
		if err := m.StartGame(id, manager.StartOptions{Source: manager.SourcePanel}); err != nil {
			t.Fatalf("StartGame: %v", err)
		}
		if j := WaitJob(t, m, id, after, lim.Online); j.Error != "" {
			dumpLog()
			t.Fatalf("the start job: %s", j.Error)
		}
		WaitState(t, m, id, manager.StateOnline, lim.Online)
	}
	stop := func() {
		step("stop (the world is saved first)")
		after := LastJobID(m)
		if err := m.StopGame(id); err != nil {
			t.Fatalf("StopGame: %v", err)
		}
		if j := WaitJob(t, m, id, after, lim.Stop); j.Error != "" {
			dumpLog()
			t.Fatalf("the stop job: %s", j.Error)
		}
		g := Game(m, id)
		if g == nil || g.State != manager.StateStopped || g.LastExit == nil || !g.LastExit.Expected {
			dumpLog()
			t.Fatalf("after the stop: %+v", g)
		}
	}
	// worldTime is when the world was last saved, from the game's own
	// world list.
	worldTime := func() time.Time {
		v, err := m.WorldsGame(id)
		if err != nil {
			t.Fatalf("WorldsGame: %v", err)
		}
		for _, w := range v.Worlds {
			if w.Name == req.World.Name {
				return w.Modified
			}
		}
		t.Fatalf("the world %q isn't listed: %+v", req.World.Name, v.Worlds)
		return time.Time{}
	}

	start("first start")
	g = Game(m, id)
	if g.RunningWorld != req.World.Name || len(g.Ports) == 0 || len(g.Join.Steps) == 0 {
		dumpLog()
		t.Fatalf("online, but the game says: world %q, ports %+v, join %+v", g.RunningWorld, g.Ports, g.Join)
	}
	for _, p := range g.Ports {
		if p.Port == 0 {
			t.Errorf("port %s has no number", p.Role)
		}
	}
	before := worldTime()
	// File times can be a second apart on some systems, so a save shows.
	time.Sleep(1100 * time.Millisecond)
	stop()
	if saved := worldTime(); !saved.After(before) {
		t.Errorf("stopping didn't save the world (modified %v before, %v after)", before, saved)
	}

	start("second start, the same world")
	if rw := Game(m, id).RunningWorld; rw != req.World.Name {
		t.Errorf("the second start ran %q, want %q", rw, req.World.Name)
	}
	stop()

	step("Remove")
	if _, err := m.RemoveGame(id); err != nil {
		t.Fatalf("RemoveGame: %v", err)
	}
	// The game leaves the list while its job is still deleting files, and
	// its job goes with it, so the end of the job is seen in the files: the
	// server's folder is gone.
	root := filepath.Join(m.Paths().Data, "games", id)
	deadline := time.Now().Add(lim.Stop)
	for time.Now().Before(deadline) {
		_, err := os.Stat(filepath.Join(root, "server"))
		if Game(m, id) == nil && errors.Is(err, fs.ErrNotExist) {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if Game(m, id) != nil {
		t.Fatalf("%s is still in the list of games after Remove", id)
	}
	if _, err := os.Stat(filepath.Join(root, "server")); err == nil {
		t.Errorf("Remove left the server's files in %s", root)
	}
	// Removing keeps the worlds (and their backups), so adding the game
	// again brings them back.
	if _, err := os.Stat(filepath.Join(root, "saves", req.World.Name)); err != nil {
		t.Errorf("Remove took the world with it: %v", err)
	}
}
