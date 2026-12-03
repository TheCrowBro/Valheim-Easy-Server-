package managertest

// The R2 to R3 upgrade with a second game (spec 7.3, steps 4 to 6, and the
// R1 to R3 run), as a Go test so one piece of code runs on Windows, on a
// Mac and on Linux, and build.yml only has to download the older release
// and say where it is.
//
// An installed copy of the app (R2, the build every computer has when R3
// comes out) knows one game. R3 adds the others, and must take over what R2
// left: Valheim's world and settings, and a Valheim server still running.
// And a computer that goes back to R2 afterwards must not lose or damage
// anything R3 made. The test plays both:
//
//  1. the old release starts on a new data folder, installs the stand-in
//     Valheim, starts it and leaves it running while it quits;
//  2. this commit's app starts on the same folder: Valheim is taken over
//     (the same process), its world and settings are as they were, and
//     servers.json is made with Valheim starred (spec 8.2);
//  3. a second, fake game (Minecraft, the stand-in fakeserver) is added
//     and started next to Valheim;
//  4. back: the old release starts on the folder again with both servers
//     running: it takes Valheim back, warns about the other game and
//     leaves it alone, and stops and starts Valheim as it always did;
//  5. forward again: this commit's app takes the fake game over (the same
//     process) and stops it through its own stop chain.
//
// It runs only when EGS_UPGRADE_FROM names the older release's program,
// which build.yml downloads (the newest release, or a build-N tag for the
// R3 gate's extra runs from R1's and bed004b's releases), so an ordinary
// "go test ./..." skips it. The programs are the real ones, run as a user
// would run them, bare in a plain folder, only with the developer switches
// that put the stand-in servers in place of the downloads. The app of this
// commit is built here, as build 0, which never updates itself; the older
// release is kept from updating itself too (no GitHub to find a newer build,
// and automatic updates turned off), so the test checks the upgrade it
// means to check and never the release's own.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"valheim-easy-server/internal/game/gametest"
)

const (
	upgradeFromEnv = "EGS_UPGRADE_FROM"
	// preR2Env, when set, says the older release is from before R2 (R1 or
	// bed004b), which can't warn about another game's running server.
	preR2Env = "EGS_UPGRADE_FROM_PRE_R2"
)

func TestUpgradeFromOlderRelease(t *testing.T) {
	older := os.Getenv(upgradeFromEnv)
	if older == "" {
		t.Skipf("set %s to the older release's program to run the upgrade steps (build.yml does)", upgradeFromEnv)
	}
	older, err := filepath.Abs(older)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(older); err != nil {
		t.Fatalf("%s: %v", upgradeFromEnv, err)
	}

	bin := t.TempDir()
	exe := func(name string) string {
		if runtime.GOOS == "windows" {
			return filepath.Join(bin, name+".exe")
		}
		return filepath.Join(bin, name)
	}
	repo := repoRoot(t)
	current := exe("app-new")
	fakeValheim := exe("fakevalheim")
	goBuild(t, repo, current, ".", "-trimpath", "-ldflags", "-X main.version=build-test -X main.build=0")
	goBuild(t, repo, fakeValheim, "./cmd/fakevalheim")
	fakeserver := gametest.BuildFakeserver(t)

	data := gametest.DataDir(t)
	h := &upgrade{t: t, data: data, fakeValheim: fakeValheim, fakeserver: fakeserver, port: freePort(t)}
	t.Cleanup(h.cleanup)

	// --- 1. the old release installs and starts Valheim, then quits -----
	h.step("1. the older release starts Valheim and quits, leaving it running")
	h.start(older, false)
	oldBuild := h.status().App.Build
	t.Logf("the older release says it is build %d", oldBuild)
	// Never update itself: nothing is offered (the address answers
	// nothing), and the setting is off from the start.
	settings := h.settings()
	valheimPort := freePort(t)
	settings["autoUpdate"] = false
	settings["port"] = valheimPort
	settings["password"] = "upgrade-1234"
	settings["world"] = "UpgradeWorld"
	h.post("/api/settings", settings)
	h.post("/api/server/install", map[string]any{"repair": false})
	h.waitJob("the stand-in Valheim to install")
	h.post("/api/server/start", nil)
	h.waitFor("Valheim to be online", 3*time.Minute, func(s *status) bool { return s.State == "online" })
	pid := h.valheimPID()
	worldFiles := h.worldFiles()
	if len(worldFiles) == 0 {
		t.Fatalf("Valheim made no world files in %s", filepath.Join(data, "saves"))
	}
	before := h.settingsSnapshot()
	t.Logf("Valheim (PID %d) is online with the world %s: %d world files", pid, before["world"], len(worldFiles))
	if _, err := os.Stat(filepath.Join(data, "servers.json")); err == nil {
		t.Fatalf("the older release made servers.json, which only R3 knows (spec 3.2)")
	}
	h.quit(false)
	h.mustBeAlive(pid, "Valheim after the older release quit")

	// --- 2. this commit takes Valheim over -------------------------------
	h.step("2. this commit's app takes Valheim over")
	h.start(current, true)
	h.waitFor("Valheim to be taken over", 2*time.Minute, func(s *status) bool { return s.State == "online" })
	h.checkValheim("after the upgrade", pid, before, worldFiles)
	if got := h.status().App.Build; got != 0 {
		t.Fatalf("the app of this commit says it is build %d, want 0", got)
	}
	servers := h.serversJSON()
	if !slices.Equal(servers.App.Stars, []string{"valheim"}) {
		t.Errorf("servers.json's stars = %v, want just valheim (spec 8.2)", servers.App.Stars)
	}
	if len(servers.Instances) != 1 || servers.Instances[0].ID != "valheim" || !servers.Instances[0].Legacy {
		t.Errorf("servers.json's games = %+v, want only the legacy Valheim", servers.Instances)
	}

	// --- 3. a second, fake game next to it --------------------------------
	h.step("3. Minecraft (the stand-in) is added and started next to Valheim")
	h.post("/api/games", map[string]any{
		"game": "minecraft", "serverName": "Upgrade Test", "eula": true,
		"world": map[string]any{"mode": "new", "name": "Second"},
	})
	h.waitFor("Minecraft to install", 2*time.Minute, func(s *status) bool {
		g := s.game("minecraft")
		return g != nil && g.Installed && (g.Job == nil || g.Job.Finished != nil)
	})
	if g := h.status().game("minecraft"); g.Job != nil && g.Job.Error != "" {
		t.Fatalf("Minecraft's install failed: %s", g.Job.Error)
	}
	h.post("/api/games/minecraft/start", map[string]any{})
	h.waitFor("Minecraft to be online", 2*time.Minute, func(s *status) bool {
		g := s.game("minecraft")
		return g != nil && g.State == "online"
	})
	mcPID := h.minecraftPID()
	h.checkValheim("with Minecraft running beside it", pid, before, worldFiles)
	h.mustBeAlive(mcPID, "Minecraft")
	t.Logf("Minecraft (PID %d) is online beside Valheim (PID %d)", mcPID, pid)

	// --- 4. back to the older release with both running --------------------
	h.step("4. back to the older release: Valheim taken back, Minecraft warned about and left alone")
	h.quit(false)
	h.mustBeAlive(pid, "Valheim after this commit's app quit")
	h.mustBeAlive(mcPID, "Minecraft after this commit's app quit")
	h.start(older, false)
	h.waitFor("Valheim to be online in the older release", 2*time.Minute, func(s *status) bool { return s.State == "online" })
	h.checkValheim("back on the older release", pid, before, worldFiles)
	if got := h.status().App.Build; got != oldBuild {
		t.Fatalf("the older release says it is build %d, was %d", got, oldBuild)
	}
	// Only R2 and later read other games' run files (spec 3.5): R1 and
	// bed004b know nothing of games/, so they can't warn, and a run from
	// them (the R3 gate's extra runs) checks only that they leave it alone.
	if os.Getenv(preR2Env) == "" {
		h.waitFor("the older release to warn about Minecraft", time.Minute, func(s *status) bool {
			return slices.ContainsFunc(s.Warnings, func(w string) bool { return strings.Contains(w, "Minecraft") })
		})
	}
	h.mustBeAlive(mcPID, "Minecraft in the older release")

	// It stops and starts Valheim as it always did, saving the world.
	if runtime.GOOS == "windows" {
		// On Windows a program taken over after an app restart can't be
		// sent Ctrl+C (the app is no longer attached to its console), so
		// the older release too stops it only with Force stop; the real
		// run showed its plain Stop waiting the full two minutes. That is
		// the older release's own behaviour for any restart, nothing this
		// commit changed, so the test uses Force stop there.
		t.Logf("FACTS: on Windows the older release stops a taken-over Valheim with Force stop")
		h.post("/api/server/force-stop", nil)
		h.waitFor("the older release to force-stop Valheim", 2*time.Minute, func(s *status) bool { return s.State == "stopped" })
	} else {
		h.post("/api/server/stop", nil)
		h.waitFor("the older release to stop Valheim", 2*time.Minute, func(s *status) bool { return s.State == "stopped" })
		if s := h.status(); s.LastExit == nil || !s.LastExit.Expected {
			t.Fatalf("the older release didn't stop Valheim cleanly: %+v", s.LastExit)
		}
	}
	h.mustBeGone(pid, "Valheim after the older release stopped it")
	h.mustBeAlive(mcPID, "Minecraft after the older release stopped Valheim")
	// "stopped" shows a moment before the stop job is cleared, and a start
	// asked for in between is refused (the Mac run hit that).
	h.waitFor("the stop job to finish", time.Minute, func(s *status) bool { return s.Job == nil || s.Job.Finished != nil })
	h.post("/api/server/start", nil)
	h.waitFor("the older release to start Valheim again", 3*time.Minute, func(s *status) bool { return s.State == "online" })
	pid = h.valheimPID() // a new process: the old one was stopped
	if got := h.settingsSnapshot(); !mapsEqual(got, before) {
		t.Fatalf("the older release changed the settings: %v, were %v", got, before)
	}
	h.quit(false)
	h.mustBeAlive(pid, "Valheim after the older release quit")
	h.mustBeAlive(mcPID, "Minecraft after the older release quit")

	// --- 5. forward again: Minecraft taken over and stopped ----------------
	h.step("5. forward again: this commit's app takes Minecraft over and stops it")
	h.start(current, true)
	h.waitFor("both games to be taken over", 2*time.Minute, func(s *status) bool {
		g := s.game("minecraft")
		return s.State == "online" && g != nil && g.State == "online"
	})
	if got := h.minecraftPID(); got != mcPID {
		t.Fatalf("Minecraft's record names process %d after the takeover, want %d", got, mcPID)
	}
	h.checkValheim("after the second upgrade", pid, before, nil)
	h.post("/api/games/minecraft/stop", nil)
	h.waitFor("Minecraft to stop", 2*time.Minute, func(s *status) bool {
		g := s.game("minecraft")
		return g != nil && g.State == "stopped"
	})
	if g := h.status().game("minecraft"); g.LastExit == nil || !g.LastExit.Expected {
		t.Fatalf("Minecraft didn't stop cleanly: %+v", g.LastExit)
	}
	h.mustBeGone(mcPID, "Minecraft after its stop")
	h.mustBeAlive(pid, "Valheim after Minecraft stopped")
	if runtime.GOOS == "windows" {
		// As in step 4: a Valheim that an app restart took over can't be
		// sent Ctrl+C on Windows with this stand-in (the real-server cell
		// proves the real Valheim's takeover stop), so end it first.
		h.post("/api/server/force-stop", nil)
		h.waitFor("Valheim to be force-stopped", 2*time.Minute, func(s *status) bool { return s.State == "stopped" })
		h.post("/api/system/quit", map[string]any{"stopServer": true})
	} else {
		h.post("/api/system/quit", map[string]any{"stopServer": true})
	}
	h.waitExit()
	h.mustBeGone(pid, "Valheim after quitting with stopServer")
	if damaged := h.damaged(); len(damaged) > 0 {
		t.Errorf("files were found damaged and set aside: %v", damaged)
	}
}

// --- the harness -----------------------------------------------------------

// status is the part of /api/status the steps read. The older release has
// no "games"; every field here is one it answers, or is optional.
type status struct {
	State     string              `json:"state"`
	Installed bool                `json:"installed"`
	Warnings  []string            `json:"warnings"`
	LastExit  *exitInfo           `json:"lastExit"`
	Job       *jobInfo            `json:"job"`
	App       struct{ Build int } `json:"app"`
	Games     []gameState         `json:"games"`
}

type exitInfo struct {
	Expected bool `json:"expected"`
}

type jobInfo struct {
	Finished *time.Time `json:"finished"`
	Error    string     `json:"error"`
}

type gameState struct {
	ID        string    `json:"id"`
	State     string    `json:"state"`
	Installed bool      `json:"installed"`
	Job       *jobInfo  `json:"job"`
	LastExit  *exitInfo `json:"lastExit"`
}

func (s *status) game(id string) *gameState {
	for i := range s.Games {
		if s.Games[i].ID == id {
			return &s.Games[i]
		}
	}
	return nil
}

type serversFile struct {
	App struct {
		Stars []string `json:"stars"`
	} `json:"app"`
	Instances []struct {
		ID     string `json:"id"`
		Legacy bool   `json:"legacy"`
	} `json:"instances"`
}

type upgrade struct {
	t           *testing.T
	data        string
	fakeValheim string
	fakeserver  string
	port        int // the control panel's
	cmd         *exec.Cmd
	done        chan struct{}
	log         *os.File
	pids        []int // every server process seen, to end whatever is left
}

func (h *upgrade) step(what string) { h.t.Logf("=== %s (%s)", what, time.Now().Format(time.TimeOnly)) }

func (h *upgrade) url(path string) string { return fmt.Sprintf("http://127.0.0.1:%d%s", h.port, path) }

// start runs an app bare, as a user would: from a plain folder, with the
// switches that put the stand-in Valheim and a GitHub that offers nothing in
// place of the real ones. withFakes also tells this build where the other
// games' stand-in is (the older release ignores it).
func (h *upgrade) start(program string, withFakes bool) {
	h.t.Helper()
	if h.log == nil {
		f, err := os.Create(filepath.Join(h.t.TempDir(), "app-output.log"))
		if err != nil {
			h.t.Fatal(err)
		}
		h.log = f
		// Windows can't delete a file that is still open: close it before
		// the temporary folder is removed (cleanups run last-in first).
		h.t.Cleanup(func() { f.Close() })
	}
	// A closed port: the update check finds nothing, quickly.
	closed := freePort(h.t)
	cmd := exec.Command(program, "--no-window", "--data", h.data, "--port", fmt.Sprint(h.port),
		"--dev-fake-server", h.fakeValheim, "--dev-fake-github", fmt.Sprintf("http://127.0.0.1:%d", closed))
	cmd.Env = append(os.Environ(), "EGS_DEV_FAKE_SERVERS=")
	if withFakes {
		cmd.Env = append(os.Environ(), "EGS_DEV_FAKE_SERVERS="+h.fakeserver)
	}
	cmd.Stdout, cmd.Stderr = h.log, h.log
	if err := cmd.Start(); err != nil {
		h.t.Fatalf("starting %s: %v", program, err)
	}
	h.cmd, h.done = cmd, make(chan struct{})
	go func() { cmd.Wait(); close(h.done) }()
	h.waitFor("the app to answer", time.Minute, func(s *status) bool { return true })
}

// quit asks the app to close, as Quit in the panel does.
func (h *upgrade) quit(stopServers bool) {
	h.t.Helper()
	h.post("/api/system/quit", map[string]any{"stopServer": stopServers})
	h.waitExit()
}

func (h *upgrade) waitExit() {
	h.t.Helper()
	select {
	case <-h.done:
	case <-time.After(90 * time.Second):
		h.t.Fatal("the app didn't close")
	}
}

func (h *upgrade) cleanup() {
	if h.cmd != nil && h.cmd.Process != nil {
		select {
		case <-h.done:
		default:
			h.cmd.Process.Kill()
		}
	}
	for _, pid := range h.pids {
		if p, err := os.FindProcess(pid); err == nil {
			p.Kill()
		}
	}
	if h.t.Failed() && h.log != nil {
		if b, err := os.ReadFile(h.log.Name()); err == nil {
			h.t.Logf("the app's output:\n%s", b)
		}
		if b, err := os.ReadFile(filepath.Join(h.data, "logs", "app.log")); err == nil {
			h.t.Logf("app.log:\n%s", b)
		}
	}
}

// call makes one request to the panel's API as the panel does.
func (h *upgrade) call(method, path string, body any) ([]byte, int, error) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else if method == "POST" {
		rd = strings.NewReader("{}")
	}
	req, err := http.NewRequest(method, h.url(path), rd)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("X-VES", "1")
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return out, resp.StatusCode, nil
}

func (h *upgrade) post(path string, body any) {
	h.t.Helper()
	out, code, err := h.call("POST", path, body)
	if err != nil || code >= 300 {
		h.t.Fatalf("POST %s: %d %s %v", path, code, out, err)
	}
}

func (h *upgrade) status() *status {
	h.t.Helper()
	s, err := h.tryStatus()
	if err != nil {
		h.t.Fatalf("status: %v", err)
	}
	return s
}

func (h *upgrade) tryStatus() (*status, error) {
	out, code, err := h.call("GET", "/api/status", nil)
	if err != nil {
		return nil, err
	}
	if code != 200 {
		return nil, fmt.Errorf("%d %s", code, out)
	}
	var s status
	if err := json.Unmarshal(out, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

func (h *upgrade) waitFor(what string, limit time.Duration, cond func(*status) bool) {
	h.t.Helper()
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		if s, err := h.tryStatus(); err == nil && cond(s) {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	s, err := h.tryStatus()
	h.t.Fatalf("timed out after %v waiting for %s (last status: %+v, %v)", limit, what, s, err)
}

// waitJob waits for the legacy game's current job to finish, and fails on
// its error.
func (h *upgrade) waitJob(what string) {
	h.t.Helper()
	h.waitFor(what, 2*time.Minute, func(s *status) bool { return s.Installed && (s.Job == nil || s.Job.Finished != nil) })
	if s := h.status(); s.Job != nil && s.Job.Error != "" {
		h.t.Fatalf("%s: %s", what, s.Job.Error)
	}
}

func (h *upgrade) settings() map[string]any {
	h.t.Helper()
	out, code, err := h.call("GET", "/api/settings", nil)
	if err != nil || code != 200 {
		h.t.Fatalf("GET /api/settings: %d %s %v", code, out, err)
	}
	var v struct {
		Settings map[string]any `json:"settings"`
	}
	if err := json.Unmarshal(out, &v); err != nil || v.Settings == nil {
		h.t.Fatalf("settings: %s %v", out, err)
	}
	return v.Settings
}

// settingsSnapshot is what an upgrade must never change: the password,
// the world and the port, read from settings.json itself.
func (h *upgrade) settingsSnapshot() map[string]any {
	h.t.Helper()
	b, err := os.ReadFile(filepath.Join(h.data, "settings.json"))
	if err != nil {
		h.t.Fatal(err)
	}
	var all map[string]any
	if err := json.Unmarshal(b, &all); err != nil {
		h.t.Fatal(err)
	}
	return map[string]any{"password": all["password"], "world": all["world"], "port": all["port"]}
}

func mapsEqual(a, b map[string]any) bool { return fmt.Sprint(a) == fmt.Sprint(b) }

func (h *upgrade) runRecord(path string) int {
	h.t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		h.t.Fatalf("reading %s: %v", path, err)
	}
	var rec struct {
		PID int `json:"pid"`
	}
	if err := json.Unmarshal(b, &rec); err != nil || rec.PID == 0 {
		h.t.Fatalf("%s names no process: %s %v", path, b, err)
	}
	h.pids = append(h.pids, rec.PID)
	return rec.PID
}

func (h *upgrade) valheimPID() int { return h.runRecord(filepath.Join(h.data, "runtime.json")) }
func (h *upgrade) minecraftPID() int {
	return h.runRecord(filepath.Join(h.data, "games", "minecraft", "run.json"))
}

func (h *upgrade) serversJSON() serversFile {
	h.t.Helper()
	b, err := os.ReadFile(filepath.Join(h.data, "servers.json"))
	if err != nil {
		h.t.Fatalf("this commit's app made no servers.json: %v", err)
	}
	var f serversFile
	if err := json.Unmarshal(b, &f); err != nil {
		h.t.Fatalf("servers.json: %v", err)
	}
	return f
}

// worldFiles lists Valheim's saved files under the data folder, by path.
func (h *upgrade) worldFiles() []string {
	var out []string
	root := filepath.Join(h.data, "saves")
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(root, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	slices.Sort(out)
	return out
}

func (h *upgrade) damaged() []string {
	var out []string
	filepath.WalkDir(h.data, func(p string, d os.DirEntry, err error) error {
		if err == nil && strings.Contains(d.Name(), ".damaged-") {
			out = append(out, p)
		}
		return nil
	})
	return out
}

// checkValheim is what must hold whenever Valheim has been handed from one
// build to another: it is the same server process, still online, its
// settings are as they were, none of its world files is gone (when files is
// given), and nothing was found damaged.
func (h *upgrade) checkValheim(when string, pid int, settings map[string]any, files []string) {
	h.t.Helper()
	if s := h.status(); s.State != "online" {
		h.t.Fatalf("%s: Valheim is %s, not online", when, s.State)
	}
	if got := h.valheimPID(); got != pid {
		h.t.Fatalf("%s: runtime.json names process %d, not the server started before (%d)", when, got, pid)
	}
	h.mustBeAlive(pid, "Valheim "+when)
	if got := h.settingsSnapshot(); !mapsEqual(got, settings) {
		h.t.Fatalf("%s: settings.json's password, world or port changed: %v, was %v", when, got, settings)
	}
	if files != nil {
		now := h.worldFiles()
		for _, f := range files {
			if !slices.Contains(now, f) {
				h.t.Fatalf("%s: the world file %s is gone", when, f)
			}
		}
	}
	if d := h.damaged(); len(d) > 0 {
		h.t.Fatalf("%s: files were found damaged and set aside: %v", when, d)
	}
	h.t.Logf("%s: the same Valheim (PID %d) is online, its settings and world files are as they were", when, pid)
}

func (h *upgrade) mustBeAlive(pid int, what string) {
	h.t.Helper()
	if !processAlive(pid) {
		h.t.Fatalf("%s: process %d isn't running", what, pid)
	}
}

func (h *upgrade) mustBeGone(pid int, what string) {
	h.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if !processAlive(pid) {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	h.t.Fatalf("%s: process %d still runs", what, pid)
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// repoRoot finds the repository from this file's place in it.
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd() // the package's folder during go test
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Clean(filepath.Join(dir, "..", "..", ".."))
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("no go.mod at %s: %v", root, err)
	}
	return root
}

func goBuild(t *testing.T, dir, out, pkg string, flags ...string) {
	t.Helper()
	args := append([]string{"build"}, flags...)
	args = append(args, "-o", out, pkg)
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, b)
	}
}
