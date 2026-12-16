package manager

import (
	"context"
	"fmt"
	"math/rand"
	"net/http/httptest"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"valheim-easy-server/internal/config"
	"valheim-easy-server/internal/game"
	"valheim-easy-server/internal/games/valheim"
	"valheim-easy-server/internal/mods"
	"valheim-easy-server/internal/mods/modstest"
	"valheim-easy-server/internal/platform"
	"valheim-easy-server/internal/steamcmd"
	"valheim-easy-server/internal/worlds"
)

var fakeServer string

func TestMain(m *testing.M) {
	// Like the real app: never let a Ctrl+C meant for the server stop us.
	signal.Notify(make(chan os.Signal, 1), os.Interrupt)

	dir, err := os.MkdirTemp("", "fakevalheim")
	if err != nil {
		panic(err)
	}
	fakeServer = filepath.Join(dir, "fakevalheim")
	if runtime.GOOS == "windows" {
		fakeServer += ".exe"
	}
	out, err := exec.Command("go", "build", "-o", fakeServer, "../../cmd/fakevalheim").CombinedOutput()
	if err != nil {
		fmt.Fprintf(os.Stderr, "building fake server: %v\n%s", err, out)
		os.Exit(1)
	}
	// The fake loads its world in a fifth of the time. Tests that need a
	// slow load set FAKE_VALHEIM_SPEED, which wins over this.
	if os.Getenv("FAKE_VALHEIM_LOAD") == "" {
		os.Setenv("FAKE_VALHEIM_LOAD", "200ms")
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type testEnv struct {
	m          *Manager
	data       string
	hibernated atomic.Int32
	slept      atomic.Int32
}

func newTestManager(t *testing.T, data string, env *testEnv, change ...func(*Options)) *Manager {
	t.Helper()
	opt := Options{
		DataDir:         data,
		NoPublicIP:      true,
		SampleInterval:  200 * time.Millisecond,
		RestartDelay:    500 * time.Millisecond,
		HibernateStatus: func() (bool, string) { return true, "" },
		Hibernate: func() error {
			env.hibernated.Add(1)
			return nil
		},
		SleepStatus: func() (bool, string) { return true, "" },
		Sleep: func() error {
			env.slept.Add(1)
			return nil
		},
	}
	for _, c := range change {
		c(&opt)
	}
	m, err := New(opt)
	if err != nil {
		t.Fatal(err)
	}
	m.opt.Installer = &steamcmd.Fake{Source: fakeServer, InstallDir: m.Paths().Server,
		ExeName: config.ServerExeName(), Duration: 300 * time.Millisecond}
	return m
}

// setup starts a manager for a test; change sets options before it starts.
func setup(t *testing.T, change ...func(*Options)) *testEnv {
	t.Helper()
	env := &testEnv{data: t.TempDir()}
	env.m = newTestManager(t, env.data, env, change...)
	s := env.m.Settings()
	s.Port = 20000 + rand.Intn(20000)
	s.SaveIntervalMinutes = 1
	s.UpdateOnStart = false
	if err := env.m.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	env.m.Start()
	t.Cleanup(func() {
		if env.m.ForceStop() == nil {
			// Until the process has exited and its exit is wrapped up, not
			// only until it stops showing as online: a server still starting
			// would otherwise outlive the test and write into its folder.
			waitFor(t, "forced stop", 20*time.Second, func() bool {
				m := env.m
				m.mu.Lock()
				defer m.mu.Unlock()
				return m.legacy().run == nil
			})
		}
		env.m.Close()
	})
	return env
}

func waitFor(t *testing.T, what string, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func waitJob(t *testing.T, m *Manager, id int) *Job {
	t.Helper()
	var job *Job
	waitFor(t, "job to finish", 60*time.Second, func() bool {
		st := m.Status()
		if st.Job != nil && st.Job.ID >= id && st.Job.Finished != nil {
			job = st.Job
			return true
		}
		return false
	})
	return job
}

func currentJobID(m *Manager) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.jobSeq
}

func install(t *testing.T, m *Manager) {
	t.Helper()
	if m.Status().State != StateNotInstalled {
		t.Fatalf("state = %s, want not_installed", m.Status().State)
	}
	if err := m.InstallServer(false); err != nil {
		t.Fatal(err)
	}
	if job := waitJob(t, m, currentJobID(m)); job.Error != "" {
		t.Fatalf("install failed: %s", job.Error)
	}
	if st := m.Status(); st.State != StateStopped || st.Build == "" {
		t.Fatalf("after install: state=%s build=%q", st.State, st.Build)
	}
}

func hasActivity(m *Manager, kind, name string) bool {
	acts, _ := m.Activity(0, 0)
	for _, a := range acts {
		if a.Kind == kind && (name == "" || a.Name == name) {
			return true
		}
	}
	return false
}

func TestLifecycleWithFakeServer(t *testing.T) {
	t.Setenv("FAKE_VALHEIM_SCRIPT", "join:Astrid@0.3,join:Bjorn@0.6,die:Bjorn@0.9,leave:Astrid@1.5")
	env := setup(t)
	m := env.m
	install(t, m)

	if err := m.StartServer(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "server online", 20*time.Second, func() bool { return m.Status().State == StateOnline })
	if job := waitJob(t, m, currentJobID(m)); job.Error != "" {
		t.Fatalf("start job: %s", job.Error)
	}
	waitFor(t, "join code", 10*time.Second, func() bool { return m.Status().Join.Code != "" })

	waitFor(t, "players to join and leave", 15*time.Second, func() bool {
		st := m.Status()
		return len(st.Players) == 1 && st.Players[0].Name == "Bjorn" && hasActivity(m, "leave", "Astrid")
	})
	if !hasActivity(m, "death", "Bjorn") || !hasActivity(m, "join", "Astrid") {
		t.Fatal("missing join or death activity")
	}
	if p := m.Status().Players[0]; !strings.HasPrefix(p.PlatformID, "Steam_7656") {
		t.Fatalf("platform id = %q", p.PlatformID)
	}
	known := m.KnownPlayers()
	if len(known) != 2 {
		t.Fatalf("known players = %+v", known)
	}
	waitFor(t, "a usage sample", 5*time.Second, func() bool { return m.Status().Live.Mem > 0 })

	// Settings changes while running should ask for a restart.
	s := m.Settings()
	s.ServerName = "Renamed Server"
	if err := m.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if !m.Status().NeedsRestart {
		t.Fatal("NeedsRestart should be true after changing the server name")
	}

	if err := m.StopServer(); err != nil {
		t.Fatal(err)
	}
	job := waitJob(t, m, currentJobID(m))
	if job.Error != "" {
		t.Fatalf("stop failed: %s", job.Error)
	}
	st := m.Status()
	if st.State != StateStopped || st.LastExit == nil || !st.LastExit.Expected {
		t.Fatalf("after stop: state=%s exit=%+v", st.State, st.LastExit)
	}
	lines, _ := m.Logs(0, 0)
	sawQuit := false
	for _, l := range lines {
		if strings.Contains(l.Text, "OnApplicationQuit") {
			sawQuit = true
		}
	}
	if !sawQuit {
		t.Fatal("the server didn't get the save-and-quit signal")
	}
	if len(st.Players) != 0 {
		t.Fatalf("players after stop: %+v", st.Players)
	}

	w, err := m.Worlds()
	if err != nil {
		t.Fatal(err)
	}
	if len(w.Worlds) != 1 || w.Worlds[0].Name != "Midgard" || w.Worlds[0].Format != "folder" || w.Worlds[0].Seed == "" {
		t.Fatalf("worlds = %+v", w.Worlds)
	}
	if _, err := os.Stat(filepath.Join(env.data, "runtime.json")); err == nil {
		t.Fatal("runtime.json left behind after stop")
	}
}

func TestModsAtStart(t *testing.T) {
	store := httptest.NewServer(modstest.New())
	defer store.Close()
	env := setup(t)
	m := env.m
	m.opt.ModsURL = store.URL
	install(t, m)

	world := m.Settings().World
	if err := m.SetWorldMods(world, []string{"advancedportals"}); err != nil {
		t.Fatal(err)
	}
	// Saving the world's difficulty keeps its mods.
	if err := m.SetWorldOptions(world, config.WorldOptions{Keys: []string{"fire"}}); err != nil {
		t.Fatal(err)
	}
	if o := m.Settings().WorldOptions[world]; len(o.Mods) != 1 || len(o.Keys) != 1 {
		t.Fatalf("world options = %+v", o)
	}
	if st := m.Status(); len(st.Mods) != 1 || st.Mods[0].Name != "Advanced Portals" || st.Mods[0].URL == "" || st.Mods[0].Version != "" {
		t.Fatalf("status mods = %+v", st.Mods)
	}
	if err := m.SetWorldMods(world, []string{"nope"}); err == nil {
		t.Fatal("an unknown mod was accepted")
	}
	if err := m.StartServer(); err != nil {
		t.Fatal(err)
	}
	if job := waitJob(t, m, currentJobID(m)); job.Error != "" {
		t.Fatalf("start: %s", job.Error)
	}
	dir := m.Paths().Server
	exists := func(rel ...string) bool {
		_, err := os.Stat(filepath.Join(append([]string{dir}, rel...)...))
		return err == nil
	}
	if !exists("BepInEx", "plugins", "RandyKnapp-AdvancedPortals", "AdvancedPortals.dll") || !exists("winhttp.dll") {
		t.Fatal("the mod wasn't installed and switched on")
	}
	acts, _ := m.Activity(0, 0)
	installed := false
	for _, a := range acts {
		installed = installed || a.Text == "Installed Advanced Portals 1.2.0."
	}
	if !installed {
		t.Fatalf("no activity about the install: %+v", acts)
	}
	if st := m.Status(); len(st.Mods) != 1 || st.Mods[0].Version != "1.2.0" {
		t.Fatalf("status mods after install = %+v", st.Mods)
	}

	// Turning it off while the server runs needs a restart, which switches
	// the mod loader off.
	if err := m.SetWorldMods(world, nil); err != nil {
		t.Fatal(err)
	}
	if !m.Status().NeedsRestart {
		t.Fatal("NeedsRestart should be true after turning a mod off")
	}
	// Until then the server still has it, so players still need it.
	if st := m.Status(); len(st.Mods) != 1 || st.Mods[0].Name != "Advanced Portals" || st.Mods[0].Version != "1.2.0" {
		t.Fatalf("status mods before restarting = %+v", st.Mods)
	}
	if err := m.RestartServer(); err != nil {
		t.Fatal(err)
	}
	if job := waitJob(t, m, currentJobID(m)); job.Error != "" {
		t.Fatalf("restart: %s", job.Error)
	}
	if exists("winhttp.dll") || !exists("winhttp.dll.off") {
		t.Fatal("the mod loader is still on")
	}

	// Another mod for the world: only that one is loaded.
	if err := m.SetWorldMods(world, []string{"seasonality"}); err != nil {
		t.Fatal(err)
	}
	if err := m.RestartServer(); err != nil {
		t.Fatal(err)
	}
	if job := waitJob(t, m, currentJobID(m)); job.Error != "" {
		t.Fatalf("restart with seasonality: %s", job.Error)
	}
	if !exists("winhttp.dll") || !exists("BepInEx", "plugins", "RustyMods-Seasonality", "Seasonality.dll") ||
		!exists("BepInEx", "plugins-off", "RandyKnapp-AdvancedPortals") || exists("BepInEx", "plugins", "RandyKnapp-AdvancedPortals") {
		t.Fatal("the world's mods weren't the only ones switched on")
	}
	if st := m.Status(); len(st.Mods) != 1 || st.Mods[0].Name != "Seasonality" || st.Mods[0].Version != "3.8.4" {
		t.Fatalf("status mods = %+v", st.Mods)
	}

	// A mod just for players' own games needs no restart, and the server
	// never downloads it (the stand-in Thunderstore doesn't have it).
	if err := m.SetWorldMods(world, []string{"seasonality", "farlands"}); err != nil {
		t.Fatal(err)
	}
	if st := m.Status(); st.NeedsRestart || len(st.Mods) != 2 || st.Mods[0].Name != "Seasonality" || st.Mods[1].Name != "FarLands" {
		t.Fatalf("a mod only players use: restart needed %v, mods %+v", st.NeedsRestart, st.Mods)
	}
	if err := m.SetWorldMods(world, []string{"farlands"}); err != nil {
		t.Fatal(err)
	}
	if st := m.Status(); len(st.Mods) != 2 || st.Mods[0].Name != "Seasonality" {
		t.Fatalf("a mod the server still has was dropped: %+v", st.Mods)
	}
	if err := m.RestartServer(); err != nil {
		t.Fatal(err)
	}
	if job := waitJob(t, m, currentJobID(m)); job.Error != "" {
		t.Fatalf("restart with only FarLands: %s", job.Error)
	}
	if exists("winhttp.dll") || exists("BepInEx", "plugins", "Ivvty-FarLands") {
		t.Fatal("the server loads mods for a world with only a players' mod")
	}
	if st := m.Status(); len(st.Mods) != 1 || st.Mods[0].Name != "FarLands" || st.Mods[0].Players != mods.PlayersOnly {
		t.Fatalf("status mods = %+v", st.Mods)
	}
}

func TestCrashRestartsAutomatically(t *testing.T) {
	t.Setenv("FAKE_VALHEIM_CRASH", "3")
	env := setup(t)
	m := env.m
	install(t, m)
	if err := m.StartServer(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "server online", 20*time.Second, func() bool { return m.Status().State == StateOnline })
	waitFor(t, "crash", 15*time.Second, func() bool { return hasActivity(m, "crashed", "") })
	st := m.Status()
	if st.LastExit == nil || st.LastExit.Expected || st.LastExit.Code != 3 {
		t.Fatalf("last exit = %+v", st.LastExit)
	}
	os.Unsetenv("FAKE_VALHEIM_CRASH")
	waitFor(t, "automatic restart", 20*time.Second, func() bool { return m.Status().State == StateOnline })
	if err := m.StopServer(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "stop", 20*time.Second, func() bool { return m.Status().State == StateStopped })
}

// The first start of a world makes it, which takes a few minutes with the
// real server: the panel says so.
func TestSaysWhenMakingANewWorld(t *testing.T) {
	env := setup(t)
	m := env.m
	install(t, m)
	start := func() string {
		if err := m.StartServer(); err != nil {
			t.Fatal(err)
		}
		msg := ""
		waitFor(t, "the server to be online", 20*time.Second, func() bool {
			if j := m.Status().Job; j != nil && (strings.HasPrefix(j.Message, "Making") || strings.HasPrefix(j.Message, "Loading")) {
				msg = j.Message
			}
			return m.Status().State == StateOnline
		})
		if err := m.StopServer(); err != nil {
			t.Fatal(err)
		}
		waitJob(t, m, currentJobID(m))
		return msg
	}
	if msg := start(); !strings.HasPrefix(msg, "Making the new world") {
		t.Fatalf("first start: %q", msg)
	}
	if msg := start(); !strings.HasPrefix(msg, "Loading the world") {
		t.Fatalf("second start: %q", msg)
	}
}

// A server that logged in to Steam but never says it opened, as if a
// Valheim update had worded that line differently, counts as online after a
// while instead of starting forever.
func TestOnlineWhenOpeningIsNeverSaid(t *testing.T) {
	old := valheim.ReadyWait
	valheim.ReadyWait = 3 * time.Second
	t.Cleanup(func() { valheim.ReadyWait = old })
	t.Setenv("FAKE_VALHEIM_OPEN", "quiet")
	env := setup(t)
	m := env.m
	s := m.Settings()
	s.Crossplay = false // a join code would say it's open
	if err := m.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	install(t, m)
	if err := m.StartServer(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the world to load", 15*time.Second, func() bool {
		b, _ := os.ReadFile(m.CurrentLogPath())
		return strings.Contains(string(b), "DungeonDB Start")
	})
	if st := m.Status().State; st != StateStarting {
		t.Fatalf("state %s before the server said it opened", st)
	}
	waitFor(t, "online after all", 20*time.Second, func() bool { return m.Status().State == StateOnline })
	if !hasActivity(m, "online", "") {
		t.Fatal(`no "online" activity`)
	}
	if err := m.StopServer(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "stop", 20*time.Second, func() bool { return m.Status().State == StateStopped })
}

// Stop works while a restart, or an import that replaced the running
// world, waits for the world to load, which can take many minutes: it
// doesn't have to wait for that.
func TestStopWhileTheWorldLoads(t *testing.T) {
	env := setup(t)
	m := env.m
	s := m.Settings()
	s.Crossplay = false // a join code would say it's open
	if err := m.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	install(t, m)
	start := func() {
		t.Helper()
		t.Setenv("FAKE_VALHEIM_OPEN", "")
		if err := m.StartServer(); err != nil {
			t.Fatal(err)
		}
		waitFor(t, "server online", 20*time.Second, func() bool { return m.Status().State == StateOnline })
		waitJob(t, m, currentJobID(m))
		t.Setenv("FAKE_VALHEIM_OPEN", "quiet") // the next start never says it's open
	}
	stop := func(what string) {
		t.Helper()
		waitFor(t, what+" to wait for the world to load", 20*time.Second, func() bool {
			st := m.Status()
			return st.State == StateStarting && st.Job != nil && st.Job.Finished == nil &&
				(strings.HasPrefix(st.Job.Message, "Loading the world") || strings.HasPrefix(st.Job.Message, "Making the new world"))
		})
		if err := m.StopServer(); err != nil {
			t.Fatalf("stop while %s waits for the world: %v", what, err)
		}
		// The stop job finishes a moment after the server has stopped, and
		// the next start has to wait for it.
		if job := waitJob(t, m, currentJobID(m)); job.Error != "" {
			t.Fatalf("stop while %s waits for the world: %s", what, job.Error)
		}
		waitFor(t, "stop", 20*time.Second, func() bool { return m.Status().State == StateStopped })
	}

	start()
	if err := m.RestartServer(); err != nil {
		t.Fatal(err)
	}
	stop("a restart")

	start()
	u, cands := friendsCopy(t, m, "Midgard")
	if _, err := m.ImportUpload(u, []worlds.Choice{{ID: cands[0].ID, Action: "replace"}}); err != nil {
		t.Fatal(err)
	}
	stop("replacing the world")
	if w, err := m.library().Get("Midgard"); err != nil || w.Seed != "FromFriend" {
		t.Fatalf("Midgard = %+v, %v", w, err)
	}
}

// friendsCopy uploads a friend's copy of a world and returns the upload's
// ID and what was found in it.
func friendsCopy(t *testing.T, m *Manager, name string) (string, []worlds.Candidate) {
	t.Helper()
	u, err := m.NewUpload()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(u.Content, name)
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "_main.7.fwl2"), worlds.BuildMeta(worlds.Meta{Version: 37, Name: name, SeedName: "FromFriend", Seed: 5, UID: 6}, true), 0o644)
	os.WriteFile(filepath.Join(dir, "_main.7.db2"), []byte("friend's world"), 0o644)
	cands, err := m.FinishUpload(u.ID)
	if err != nil || len(cands) != 1 {
		t.Fatalf("candidates = %+v, %v", cands, err)
	}
	return u.ID, cands
}

// When the server can't be forced to stop (Windows refuses for a server
// started by a copy of the app run as administrator), it isn't shown as
// stopping from then on, and a later crash still counts as one.
func TestForceStopThatFails(t *testing.T) {
	env := &testEnv{data: t.TempDir()}
	m := newTestManager(t, env.data, env)
	// A process that has ended can't be killed either.
	proc, err := platform.StartDetached(fakeServer, []string{"-logfile", filepath.Join(t.TempDir(), "missing", "x.log")}, t.TempDir(), os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	proc.Wait()
	run := &serverRun{proc: proc, done: make(chan struct{}), readyCh: make(chan struct{}), ready: true}
	m.mu.Lock()
	m.legacy().run = run
	m.mu.Unlock()
	check := func(wantStopping bool) {
		t.Helper()
		if err := m.ForceStop(); err == nil {
			t.Fatal("killing an ended process worked")
		}
		m.mu.Lock()
		stopping, forced := run.stopping, run.forced
		m.mu.Unlock()
		if stopping != wantStopping || forced {
			t.Fatalf("after a force stop that failed: stopping %v, forced %v", stopping, forced)
		}
		if hasActivity(m, "warning", "") {
			t.Fatal("the feed says the server was forced to stop")
		}
	}
	check(false)
	if st := m.Status().State; st != StateOnline {
		t.Fatalf("state %s", st)
	}
	// While a stop is in progress, it stays one.
	m.mu.Lock()
	run.stopping = true
	m.mu.Unlock()
	check(true)
	m.mu.Lock()
	m.legacy().run = nil
	m.mu.Unlock()
}

// Friends are told the password, port and crossplay the running server
// uses: changed settings only apply after a restart.
func TestJoinInfoIsTheRunningServers(t *testing.T) {
	env := setup(t)
	m := env.m
	install(t, m)
	s := m.Settings()
	s.Crossplay = false
	if err := m.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if err := m.StartServer(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "server online", 20*time.Second, func() bool { return m.Status().State == StateOnline })
	waitJob(t, m, currentJobID(m))
	// runtime.json now holds the password, so it's private like settings.json.
	if fi, err := os.Stat(filepath.Join(env.data, "runtime.json")); err != nil {
		t.Fatal(err)
	} else if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("runtime.json mode = %v, want 0600", fi.Mode().Perm())
	}
	old := m.Settings()
	s.Password, s.Port, s.Crossplay = "newsecret77", old.Port+2, true
	if err := m.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if st := m.Status(); !st.NeedsRestart || st.Join.Password != old.Password || st.Join.Port != old.Port || st.Join.Crossplay {
		t.Fatalf("join info before restarting: %+v (restart needed: %v)", st.Join, st.NeedsRestart)
	}
	if err := m.RestartServer(); err != nil {
		t.Fatal(err)
	}
	if job := waitJob(t, m, currentJobID(m)); job.Error != "" {
		t.Fatalf("restart: %s", job.Error)
	}
	if st := m.Status(); st.Join.Password != "newsecret77" || st.Join.Port != old.Port+2 || !st.Join.Crossplay {
		t.Fatalf("join info after restarting: %+v", st.Join)
	}
}

// runtime.json holds the running server's password, so it's readable only
// by the user running the app, even where an older version left a
// world-readable copy.
func TestRuntimeFileIsPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows doesn't use these permission bits")
	}
	path := filepath.Join(t.TempDir(), "runtime.json")
	if err := os.WriteFile(path, []byte(`{"pid":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	saveRuntime(path, game.Record{PID: 42, Password: "secret123"})
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("runtime.json mode = %v, want 0600", fi.Mode().Perm())
	}
	if info, err := loadRuntime(path); err != nil || info.PID != 42 || info.Password != "secret123" {
		t.Fatalf("read back %+v, %v", info, err)
	}
}

// Job numbers don't start again when the app restarts: an open control
// panel would take the new jobs for ones it has already shown.
func TestJobNumbersDontRepeat(t *testing.T) {
	env := &testEnv{data: t.TempDir()}
	nothing := func(context.Context, *jobCtl) error { return nil }
	run := func(m *Manager) int {
		t.Helper()
		id, err := m.startJob("backup", "Backing up", false, nothing)
		if err != nil {
			t.Fatal(err)
		}
		waitFor(t, "the job", 5*time.Second, func() bool {
			m.mu.Lock()
			defer m.mu.Unlock()
			return m.legacy().job.Finished != nil
		})
		return id
	}
	first := run(newTestManager(t, env.data, env))
	if again := run(newTestManager(t, env.data, env)); again <= first {
		t.Fatalf("job %d after the app restarted, %d before", again, first)
	}
}

// Two friends who played before connect at the same time, and the one who
// connected second finishes loading first. Each still gets their own
// account, and the right one is shown leaving.
func TestFriendsConnectingTogether(t *testing.T) {
	env := setup(t)
	m := env.m
	install(t, m)
	if err := m.StartServer(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "server online", 20*time.Second, func() bool { return m.Status().State == StateOnline })
	const astrid, bjorn = "Steam_76561198000000001", "Steam_76561198000000002"
	m.mu.Lock()
	m.legacy().known["Astrid"] = &KnownPlayer{Name: "Astrid", PlatformID: astrid}
	m.legacy().known["Bjorn"] = &KnownPlayer{Name: "Bjorn", PlatformID: bjorn}
	run := m.legacy().run
	m.mu.Unlock()
	for _, line := range []string{
		"Got connection SteamID 76561198000000001",
		"Got handshake from client 76561198000000001",
		"Got connection SteamID 76561198000000002",
		"Got handshake from client 76561198000000002",
		"Got character ZDOID from Bjorn : -123:1",
		"Got character ZDOID from Astrid : -456:1",
	} {
		m.handleLine(run, line)
	}
	ids := map[string]string{}
	for _, p := range m.Status().Players {
		ids[p.Name] = p.PlatformID
	}
	if len(ids) != 2 || ids["Astrid"] != astrid || ids["Bjorn"] != bjorn {
		t.Fatalf("players = %v", ids)
	}

	m.handleLine(run, "Closing socket 76561198000000001") // Astrid leaves
	if st := m.Status(); len(st.Players) != 1 || st.Players[0].Name != "Bjorn" {
		t.Fatalf("after Astrid left: %+v", st.Players)
	}
	if !hasActivity(m, "leave", "Astrid") || hasActivity(m, "leave", "Bjorn") {
		t.Fatal("the wrong player was shown leaving")
	}
	if hasActivity(m, "warning", "Astrid") || hasActivity(m, "warning", "Bjorn") {
		t.Fatal("warned about a different account")
	}
}

// When the player list was emptied while friends are still connected, as
// lines a player makes up can do, the server's own count keeps the
// computer awake, even with the shortest idle time.
func TestServerCountKeepsAwake(t *testing.T) {
	env := setup(t)
	m := env.m
	s := m.Settings()
	s.IdleHibernate, s.IdleMinutes = true, 10
	if err := m.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	install(t, m)
	if err := m.StartServer(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "server online", 20*time.Second, func() bool { return m.Status().State == StateOnline })
	deadline := func() time.Duration {
		m.mu.Lock()
		defer m.mu.Unlock()
		return time.Until(m.idleDeadlineLocked())
	}
	m.mu.Lock()
	run := m.legacy().run
	m.machineIdleSince, m.keepAwakeUntil = time.Now().Add(-8*time.Minute), time.Time{}
	m.mu.Unlock()

	// Nobody connected, or a session line without the server's address:
	// still idle.
	m.handleLine(run, "Connections 0 ZDOS:1000  sent:0 recv:0")
	m.handleLine(run, `New session server "`+s.ServerName+`" that has join code , now 2 player(s)`)
	if d := deadline(); d > 3*time.Minute {
		t.Fatalf("sleeps in %s", d.Round(time.Second))
	}

	m.handleLine(run, "Connections 2 ZDOS:1000  sent:0 recv:0")
	if d := deadline(); d < 14*time.Minute {
		t.Fatalf("sleeps in %s with 2 connected", d.Round(time.Second))
	}

	m.mu.Lock()
	m.machineIdleSince, m.keepAwakeUntil = time.Now().Add(-8*time.Minute), time.Time{}
	m.mu.Unlock()
	m.handleLine(run, `Session "`+s.ServerName+`" with join code 123456 and IP 203.0.113.7:2456 is active with 1 player(s)`)
	if d := deadline(); d < 14*time.Minute {
		t.Fatalf("sleeps in %s with 1 in the session", d.Round(time.Second))
	}
}

func TestTakesOverRunningServer(t *testing.T) {
	t.Setenv("FAKE_VALHEIM_SCRIPT", "join:Gunnar@2")
	env := setup(t)
	m := env.m
	install(t, m)
	if err := m.StartServer(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "server online", 20*time.Second, func() bool { return m.Status().State == StateOnline })
	pid := m.legacy().run.proc.PID()
	m.Close()                   // the app closes; the server keeps running
	time.Sleep(3 * time.Second) // Gunnar joins while the app is closed

	m2 := newTestManager(t, env.data, env)
	m2.Start()
	env.m = m2
	waitFor(t, "takeover", 10*time.Second, func() bool {
		st := m2.Status()
		return st.State == StateOnline && m2.legacy().run != nil && m2.legacy().run.proc.PID() == pid
	})
	if !hasActivity(m2, "info", "") {
		t.Fatal("no activity about taking over")
	}
	waitFor(t, "the player who joined meanwhile to be remembered", 10*time.Second, func() bool {
		for _, p := range m2.KnownPlayers() {
			if p.Name == "Gunnar" && p.PlatformID != "" {
				return true
			}
		}
		return false
	})
	if err := m2.StopServer(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "stop", 20*time.Second, func() bool { return m2.Status().State == StateStopped })
	if st := m2.Status(); st.LastExit == nil || !st.LastExit.Expected {
		t.Fatalf("exit after takeover = %+v", st.LastExit)
	}
}

func TestHibernateStopsServerFirst(t *testing.T) {
	env := setup(t)
	m := env.m
	install(t, m)
	if err := m.StartServer(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "server online", 20*time.Second, func() bool { return m.Status().State == StateOnline })
	if err := m.Hibernate(""); err != nil {
		t.Fatal(err)
	}
	job := waitJob(t, m, currentJobID(m))
	if job.Error != "" {
		t.Fatalf("hibernate: %s", job.Error)
	}
	rested := &env.slept // only sleep is offered for now
	if config.CanHibernate() {
		rested = &env.hibernated
	}
	if rested.Load() != 1 {
		t.Fatalf("rested %d times", rested.Load())
	}
	st := m.Status()
	if st.State != StateStopped || st.LastExit == nil || !st.LastExit.Expected {
		t.Fatalf("server not stopped cleanly before hibernating: %s %+v", st.State, st.LastExit)
	}
	m.mu.Lock()
	resume := len(m.resumeSet) == 1 && m.resumeSet[0] == m.legacyID
	m.mu.Unlock()
	if !resume {
		t.Fatal("should restart the server after waking up")
	}
}

// After someone wakes the computer up, it stays awake for a while even with
// nobody on and the shortest idle time: friends need time to join.
func TestWakeKeepsAwake(t *testing.T) {
	env := setup(t)
	m := env.m
	s := m.Settings()
	s.IdleHibernate, s.IdleMinutes = true, 10
	if err := m.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	m.onWake(8 * time.Hour)
	m.wokenOnPurpose() // see TestWakeWaitsForSomeone
	now := time.Now()
	m.mu.Lock()
	deadline := m.idleDeadlineLocked()
	awake, later := m.wantAwakeLocked(now), m.wantAwakeLocked(now.Add(wakeGrace+time.Minute))
	m.mu.Unlock()
	if deadline.Before(now.Add(wakeGrace - time.Second)) {
		t.Fatalf("rests %s after waking", deadline.Sub(now).Round(time.Second))
	}
	if !awake || later {
		t.Fatalf("Windows kept awake: %v now, %v after %s", awake, later, wakeGrace)
	}
	if !hasText(m, "wake", "The computer woke up. It stays awake for at least 15 minutes") {
		t.Fatal("no activity about staying awake")
	}
	// A job in progress keeps it awake too, unless it's going to rest.
	m.mu.Lock()
	m.legacy().job = &Job{Kind: "install"}
	busy := m.wantAwakeLocked(now.Add(wakeGrace + time.Minute))
	m.legacy().job.Kind = "hibernate"
	resting := m.wantAwakeLocked(now.Add(wakeGrace + time.Minute))
	m.legacy().job = nil
	m.mu.Unlock()
	if !busy || resting {
		t.Fatalf("awake for a job %v, while resting %v", busy, resting)
	}
}

func TestSleepInsteadOfHibernate(t *testing.T) {
	env := setup(t)
	m := env.m
	s := m.Settings()
	s.RestMode = config.RestSleep
	if err := m.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if st := m.Status(); st.RestMode != config.RestSleep {
		t.Fatalf("status rest mode = %q", st.RestMode)
	}
	if err := m.Hibernate(""); err != nil {
		t.Fatal(err)
	}
	job := waitJob(t, m, currentJobID(m))
	if job.Error != "" || env.slept.Load() != 1 || env.hibernated.Load() != 0 {
		t.Fatalf("job %+v, slept %d, hibernated %d", job, env.slept.Load(), env.hibernated.Load())
	}
	s.RestMode = "nap"
	if err := m.UpdateSettings(s); err == nil {
		t.Fatal("an unknown rest mode was accepted")
	}

	// Hibernation isn't offered for now: a setting that asks for it sleeps,
	// and it can't be turned on.
	if !config.CanHibernate() {
		s.RestMode = config.RestHibernate
		if err := m.UpdateSettings(s); err != nil {
			t.Fatal(err)
		}
		if st := m.Status(); st.RestMode != config.RestSleep || st.CanHibernate {
			t.Fatalf("rest mode %q, can hibernate %v", st.RestMode, st.CanHibernate)
		}
		if err := m.EnableHibernation(); err == nil {
			t.Fatal("hibernation was turned on")
		}
	}
}

func TestWorldSwitchAndCreate(t *testing.T) {
	env := setup(t)
	m := env.m
	install(t, m)
	if err := m.CreateWorld("Second World", config.WorldOptions{Preset: "hard"}, false); err != nil {
		t.Fatal(err)
	}
	if got := m.Settings().World; got != "Second World" {
		t.Fatalf("selected = %q", got)
	}
	args, _ := m.Settings().ServerArgs("x", "y")
	if !strings.Contains(strings.Join(args, " "), "-preset hard") {
		t.Fatalf("args = %v", args)
	}
	if err := m.CreateWorld("bad/name", config.WorldOptions{}, false); err == nil {
		t.Fatal("invalid world name accepted")
	}
	if err := m.DeleteWorld("Second World"); err == nil {
		t.Fatal("deleting the selected world should be refused")
	}
}

func TestReplaceRunningWorld(t *testing.T) {
	env := setup(t)
	m := env.m
	install(t, m)
	if err := m.StartServer(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "server online", 30*time.Second, func() bool { return m.Status().State == StateOnline })
	waitJob(t, m, currentJobID(m))
	// Another world is picked for next time, and the world keeps its
	// difficulty when it's replaced.
	if err := m.SelectWorld("Later", false); err != nil {
		t.Fatal(err)
	}
	if err := m.SetWorldOptions("Midgard", config.WorldOptions{Preset: "hard"}); err != nil {
		t.Fatal(err)
	}

	// A friend brings their own copy of the world the server is playing.
	u, err := m.NewUpload()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(u.Content, "Midgard")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "_main.7.fwl2"), worlds.BuildMeta(worlds.Meta{Version: 37, Name: "Midgard", SeedName: "FromFriend", Seed: 5, UID: 6}, true), 0o644)
	os.WriteFile(filepath.Join(dir, "_main.7.db2"), []byte("friend's world"), 0o644)
	os.WriteFile(filepath.Join(dir, "00_00__0_7.chunk"), []byte("chunk"), 0o644)
	cands, err := m.FinishUpload(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(cands) != 1 || !cands[0].Exists || !cands[0].InUse {
		t.Fatalf("candidates = %+v", cands)
	}
	id, err := m.ImportUpload(u.ID, []worlds.Choice{{ID: cands[0].ID, Action: "replace"}})
	if err != nil {
		t.Fatal(err)
	}
	job := waitJob(t, m, id)
	if job.Error != "" || !strings.Contains(job.Result, "restarted") {
		t.Fatalf("job = %+v", job)
	}
	st := m.Status()
	if st.State != StateOnline || st.RunningWorld != "Midgard" || st.World != "Later" {
		t.Fatalf("after replacing: state=%s world=%q, selected %q", st.State, st.RunningWorld, st.World)
	}
	if o := m.Settings().WorldOptions["Midgard"]; o.Preset != "hard" {
		t.Fatalf("the replaced world's options = %+v", o)
	}
	w, err := m.library().Get("Midgard")
	if err != nil || w.Seed != "FromFriend" {
		t.Fatalf("Midgard = %+v, %v", w, err)
	}
	kept := false
	for _, b := range w.Backups {
		if b.Kind == worlds.KindApp && strings.Contains(b.Label, "replac") {
			kept = true
		}
	}
	if !kept {
		t.Fatalf("no backup of the replaced world: %+v", w.Backups)
	}
	if _, err := m.Upload(u.ID); err == nil {
		t.Fatal("the upload should be cleaned up")
	}
}

func TestFirstWorldAddedIsPlayed(t *testing.T) {
	env := setup(t)
	m := env.m
	add := func(name string) *Job {
		t.Helper()
		u, err := m.NewUpload()
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(u.Content, name)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "_main.1.fwl2"), worlds.BuildMeta(worlds.Meta{Version: 37, Name: name, SeedName: "S", Seed: 1, UID: 2}, true), 0o644)
		os.WriteFile(filepath.Join(dir, "_main.1.db2"), []byte("db"), 0o644)
		cands, err := m.FinishUpload(u.ID)
		if err != nil || len(cands) != 1 || cands[0].Exists {
			t.Fatalf("scan %s: %+v %v", name, cands, err)
		}
		id, err := m.ImportUpload(u.ID, []worlds.Choice{{ID: cands[0].ID, Action: "import"}})
		if err != nil {
			t.Fatal(err)
		}
		return waitJob(t, m, id)
	}
	if job := add("Our World"); job.Error != "" || !strings.Contains(job.Result, "now the world the server plays") {
		t.Fatalf("first world: %+v", job)
	}
	if got := m.Settings().World; got != "Our World" {
		t.Fatalf("selected = %q", got)
	}
	if job := add("Another"); job.Error != "" || strings.Contains(job.Result, "plays") {
		t.Fatalf("second world: %+v", job)
	}
	if got := m.Settings().World; got != "Our World" {
		t.Fatalf("a second world changed the selection to %q", got)
	}

	// A world added under the name of one that was deleted doesn't get the
	// old one's difficulty and mods.
	if err := m.SetWorldOptions("Another", config.WorldOptions{Preset: "hard"}); err != nil {
		t.Fatal(err)
	}
	if err := m.SetWorldMods("Another", []string{"advancedportals"}); err != nil {
		t.Fatal(err)
	}
	if err := m.DeleteWorld("Another"); err != nil {
		t.Fatal(err)
	}
	if job := waitJob(t, m, currentJobID(m)); job.Error != "" {
		t.Fatalf("delete: %s", job.Error)
	}
	if job := add("Another"); job.Error != "" {
		t.Fatalf("adding it again: %+v", job)
	}
	if o, ok := m.Settings().WorldOptions["Another"]; ok {
		t.Fatalf("the new world has the deleted one's options: %+v", o)
	}
}

// A log read back when the app takes over a running server is timed by its
// own lines: a player the server's counts say left long ago isn't listed.
func TestReplayedCountsUseTheirOwnTimes(t *testing.T) {
	env := setup(t)
	m := env.m
	install(t, m)
	if err := m.StartServer(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "server online", 20*time.Second, func() bool { return m.Status().State == StateOnline })
	m.mu.Lock()
	run := m.legacy().run
	run.replaying = true
	m.mu.Unlock()
	at := func(d time.Duration) string {
		return time.Now().Add(-3*time.Hour+d).Format("01/02/2006 15:04:05") + ": "
	}
	for _, line := range []string{
		at(0) + "Got connection SteamID 76561198000000001",
		at(time.Second) + "Got character ZDOID from Astrid : -111:1",
		at(30*time.Minute) + "Connections 0 ZDOS:1  sent:0 recv:0",
		at(50*time.Minute) + "Connections 0 ZDOS:1  sent:0 recv:0",
	} {
		m.handleLine(run, line)
	}
	m.mu.Lock()
	n := run.mon.(*valheim.Monitor).Count()
	run.replaying = false
	m.mu.Unlock()
	if n != 0 {
		t.Fatalf("%d players listed after the server counted none for 20 minutes", n)
	}
}

// When a world's saved name changes (a replace in other letter case), the
// selection and its options follow.
func TestMoveWorldSettings(t *testing.T) {
	env := setup(t)
	m := env.m
	s := m.Settings()
	s.World = "Midgard"
	if err := m.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if err := m.SetWorldMods("Midgard", []string{"planteverything"}); err != nil {
		t.Fatal(err)
	}
	if err := m.moveWorldSettings("Midgard", "midgard"); err != nil {
		t.Fatal(err)
	}
	s = m.Settings()
	if s.World != "midgard" || len(s.WorldOptions["midgard"].Mods) != 1 || len(s.WorldOptions["Midgard"].Mods) != 0 {
		t.Fatalf("world %q, options %+v", s.World, s.WorldOptions)
	}
}
