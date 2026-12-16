package manager

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"valheim-easy-server/internal/game"
	"valheim-easy-server/internal/selfupdate"
	"valheim-easy-server/internal/worlds"
)

// fakeReleases is GitHub with build 5 of the app on it; program is that
// build's file.
func fakeReleases(t *testing.T) (srv *httptest.Server, program string) {
	program = selfupdate.ProgramHeader + " build 5"
	h := sha256.Sum256([]byte(program))
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/" + selfupdate.Repo:
			json.NewEncoder(w).Encode(map[string]any{"id": selfupdate.RepoID, "full_name": selfupdate.Repo})
		case "/repos/" + selfupdate.Repo + "/releases":
			asset := func(name string) map[string]string {
				return map[string]string{"name": name, "browser_download_url": srv.URL + "/build-5/" + name}
			}
			json.NewEncoder(w).Encode([]any{map[string]any{
				"tag_name": "build-5", "body": "Remind friends what changed before they join",
				"assets": []any{asset(selfupdate.ExeName), asset(selfupdate.ExeName + ".sha256")},
			}})
		case "/build-5/" + selfupdate.ExeName:
			w.Write([]byte(program))
		case "/build-5/" + selfupdate.ExeName + ".sha256":
			w.Write([]byte(hex.EncodeToString(h[:]) + "  " + selfupdate.ExeName + "\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	return srv, program
}

func TestAppUpdates(t *testing.T) {
	srv, program := fakeReleases(t)
	env := &testEnv{data: t.TempDir()}
	m := newTestManager(t, env.data, env)
	if err := m.CheckForUpdate(false); err == nil {
		t.Fatal("a development build checked for updates")
	}
	// Set up as main does, before the app starts.
	exe := filepath.Join(t.TempDir(), selfupdate.ExeName)
	os.WriteFile(exe, []byte(selfupdate.ProgramHeader+" build 4"), 0o755)
	setUp := func(m *Manager, build int, relaunch func()) {
		m.opt.AppExe, m.opt.AppBuild, m.opt.AppVersion = exe, build, fmt.Sprintf("build-%d", build)
		m.opt.Updater = &selfupdate.Updater{API: srv.URL}
		m.opt.Relaunch = relaunch
	}
	relaunched := make(chan struct{}, 1)
	setUp(m, 4, func() { relaunched <- struct{}{} })
	m.Start()

	// Checking says what's new without installing it.
	if err := m.CheckForUpdate(false); err != nil {
		t.Fatal(err)
	}
	a := m.Status().App
	if a.Build != 4 || a.Latest == nil || a.Latest.Build != 5 || a.CheckedAt == nil || a.Error != "" {
		t.Fatalf("app info = %+v", a)
	}
	if b, _ := os.ReadFile(exe); string(b) != selfupdate.ProgramHeader+" build 4" {
		t.Fatal("checking replaced the program")
	}

	// Not in the middle of something.
	m.mu.Lock()
	m.legacy().uploads["u1"] = &worlds.Upload{Created: time.Now()}
	m.mu.Unlock()
	if err := m.CheckForUpdate(true); !errors.Is(err, errUpdateBusy) {
		t.Fatalf("busy: %v", err)
	}
	m.mu.Lock()
	m.legacy().uploads["u1"].Created = time.Now().Add(-3 * time.Hour) // forgotten about
	m.mu.Unlock()

	if err := m.CheckForUpdate(true); err != nil {
		t.Fatal(err)
	}
	waitRelaunch(t, relaunched)
	if b, _ := os.ReadFile(exe); string(b) != program {
		t.Fatalf("program = %q", b)
	}
	if b, _ := os.ReadFile(exe + ".old"); string(b) != selfupdate.ProgramHeader+" build 4" {
		t.Fatalf("the old copy = %q", b)
	}
	if !hasText(m, "update", "Updating the app to build 5: Remind friends what changed before they join.") || !m.Status().App.Updating {
		t.Fatal("no activity about the update, or not shown as updating")
	}
	// Nothing new starts while the app restarts.
	nothing := func(context.Context, *jobCtl) error { return nil }
	if err := m.runJob("backup", "Backing up", false, nothing); !errors.Is(err, errUpdatingBusy) {
		t.Fatalf("a job started while updating: %v", err)
	}
	if _, err := m.NewUpload(); !errors.Is(err, errUpdatingBusy) {
		t.Fatalf("an upload started while updating: %v", err)
	}
	if rec := readRecord(t, env.data); rec != (updateRecord{From: 4, To: 5, Title: "Remind friends what changed before they join"}) {
		t.Fatalf("update.json = %+v", rec)
	}
	m.Close()

	// The restarted app says it worked.
	m = newTestManager(t, env.data, env)
	setUp(m, 5, func() { t.Error("build 5 restarted") })
	m.Start()
	if !hasText(m, "update", "The app was updated to build 5: Remind friends what changed before they join.") {
		t.Error("no activity about the finished update")
	}
	if !hasText(m, "update", "Updating the app to build 5") {
		t.Error("the activity from before the restart is gone")
	}
	if _, err := os.Stat(filepath.Join(env.data, updateFile)); err == nil {
		t.Error("update.json is still there")
	}
	if err := m.CheckForUpdate(true); err != nil || m.Status().App.Latest != nil {
		t.Fatalf("build 5 is up to date: %v %+v", err, m.Status().App)
	}
	m.Close()

	// When the new build doesn't start, main puts the previous version back
	// and starts that. It says so, and doesn't install that build by itself
	// again.
	os.WriteFile(exe, []byte(selfupdate.ProgramHeader+" build 4"), 0o755)
	data, _ := json.Marshal(updateRecord{From: 4, To: 5})
	os.WriteFile(filepath.Join(env.data, updateFile), data, 0o644)
	m = newTestManager(t, env.data, env)
	setUp(m, 4, func() { relaunched <- struct{}{} })
	m.Start()
	if !hasText(m, "warning", "Build 5 of the app didn't start on this computer, so the app went back to build 4.") || m.Status().App.Failed != 5 {
		t.Fatalf("not reported: %+v", m.Status().App)
	}
	if err := m.checkForUpdate(true, true); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != selfupdate.ProgramHeader+" build 4" || m.Status().App.Latest == nil || m.Status().App.Updating {
		t.Fatalf("installed a build that didn't start: %+v", m.Status().App)
	}
	// Someone can still try it.
	if err := m.CheckForUpdate(true); err != nil {
		t.Fatal(err)
	}
	waitRelaunch(t, relaunched)
	if rec := readRecord(t, env.data); rec.To != 5 || rec.Failed != 5 {
		t.Fatalf("update.json = %+v", rec)
	}
	m.Close()

	// This time it started, so it's no longer remembered as a build that
	// doesn't start.
	m = newTestManager(t, env.data, env)
	setUp(m, 5, func() { t.Error("build 5 restarted") })
	m.Start()
	t.Cleanup(m.Close)
	if f := m.Status().App.Failed; f != 0 || !hasText(m, "update", "The app was updated to build 5") {
		t.Fatalf("failed = %d", f)
	}
}

// The app restarting to update itself doesn't start a server that was
// stopped, even with "Start the server when the app opens" on.
func TestUpdateRestartLeavesServerStopped(t *testing.T) {
	env := setup(t)
	m := env.m
	install(t, m)
	s := m.Settings()
	s.StartWithApp = true
	if err := m.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	m.Close()
	exe := filepath.Join(t.TempDir(), selfupdate.ExeName)
	os.WriteFile(exe, []byte(selfupdate.ProgramHeader+" build 5"), 0o755)
	open := func() *Manager {
		m := newTestManager(t, env.data, env)
		m.opt.AppExe, m.opt.AppBuild, m.opt.AppVersion = exe, 5, "build-5"
		m.opt.Updater = &selfupdate.Updater{API: "http://127.0.0.1:1"}
		m.opt.Relaunch = func() { t.Error("the app restarted") }
		m.Start()
		env.m = m
		return m
	}
	data, _ := json.Marshal(updateRecord{From: 4, To: 5})
	os.WriteFile(filepath.Join(env.data, updateFile), data, 0o644)
	m = open()
	if !hasText(m, "update", "The app was updated to build 5") {
		t.Fatal("no activity about the update")
	}
	if st := m.Status(); st.Job != nil || st.State != StateStopped {
		t.Fatalf("after the update: state %s, job %+v", st.State, st.Job)
	}
	m.Close()

	// Opened by someone, it starts the server.
	m = open()
	if st := m.Status(); st.Job == nil || st.Job.Kind != "start" {
		t.Fatalf("not started when the app opened: %+v", st.Job)
	}
	waitJob(t, m, currentJobID(m))
}

func waitRelaunch(t *testing.T, relaunched chan struct{}) {
	t.Helper()
	select {
	case <-relaunched:
	case <-time.After(5 * time.Second):
		t.Fatal("the app didn't restart")
	}
}

func hasText(m *Manager, kind, prefix string) bool {
	acts, _ := m.Activity(0, 0)
	for _, a := range acts {
		if a.Kind == kind && strings.HasPrefix(a.Text, prefix) {
			return true
		}
	}
	return false
}

func readRecord(t *testing.T, data string) updateRecord {
	t.Helper()
	var rec updateRecord
	b, err := os.ReadFile(filepath.Join(data, updateFile))
	if err != nil || json.Unmarshal(b, &rec) != nil {
		t.Fatalf("update.json: %v %s", err, b)
	}
	return rec
}

// stubWorlds is one world and its backups, for ensureRecentBackup.
type stubWorlds struct {
	game.Worlds
	world  worlds.World
	err    error // from Backup
	backed int
}

func (s *stubWorlds) Get(string) (worlds.World, error) { return s.world, nil }
func (s *stubWorlds) Backup(string, string) (worlds.Backup, error) {
	if s.err != nil {
		return worlds.Backup{}, s.err
	}
	s.backed++
	return worlds.Backup{}, nil
}

// Before the app updates while a game runs, its world has a backup from
// the last hour or from after its last save, or one is made.
func TestEnsureRecentBackup(t *testing.T) {
	now := time.Date(2026, 12, 16, 20, 0, 0, 0, time.Local)
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	for _, c := range []struct {
		name     string
		world    worlds.World
		lastSave time.Time
		backup   bool
	}{
		{"no backup at all", worlds.World{Modified: ago(3 * time.Hour)}, time.Time{}, true},
		{"a backup from 10 minutes ago", worlds.World{Modified: ago(time.Minute), Backups: []worlds.Backup{{Time: ago(10 * time.Minute)}}}, ago(time.Minute), false},
		{"an old backup, saved since", worlds.World{Modified: ago(time.Hour), Backups: []worlds.Backup{{Time: ago(3 * time.Hour)}}}, ago(5 * time.Minute), true},
		{"an old backup, not saved since", worlds.World{Modified: ago(4 * time.Hour), Backups: []worlds.Backup{{Time: ago(3 * time.Hour)}}}, time.Time{}, false},
		{"a world never saved", worlds.World{NeverSaved: true}, time.Time{}, false},
	} {
		w := &stubWorlds{world: c.world}
		made, err := ensureRecentBackup(w, "Midgard", c.lastSave, now)
		if err != nil || made != c.backup || w.backed != map[bool]int{true: 1}[c.backup] {
			t.Errorf("%s: made %v (%d backups), %v; want %v", c.name, made, w.backed, err, c.backup)
		}
	}
	w := &stubWorlds{world: worlds.World{Modified: ago(time.Minute)}, err: errors.New("the disk is full")}
	if _, err := ensureRecentBackup(w, "Midgard", time.Time{}, now); err == nil {
		t.Error("a backup that failed wasn't reported")
	}
}

// An update while a game runs makes a backup of its world first, and is put
// off, saying why, when that backup can't be made.
func TestUpdateBacksUpRunningWorld(t *testing.T) {
	srv, program := fakeReleases(t)
	exe := filepath.Join(t.TempDir(), selfupdate.ExeName)
	os.WriteFile(exe, []byte(selfupdate.ProgramHeader+" build 4"), 0o755)
	relaunched := make(chan struct{}, 1)
	// Set before the app starts: its update loop reads these.
	env := setup(t, func(o *Options) {
		o.AppExe, o.AppBuild, o.AppVersion = exe, 4, "build-4"
		o.Updater = &selfupdate.Updater{API: srv.URL}
		o.Relaunch = func() { relaunched <- struct{}{} }
	})
	m := env.m
	install(t, m)

	if err := m.StartServer(); err != nil {
		t.Fatal(err)
	}
	if job := waitJob(t, m, currentJobID(m)); job.Error != "" {
		t.Fatalf("start: %s", job.Error)
	}
	world := m.Settings().World

	// The backup can't be written: no update, and the owner is told why.
	backups := m.Paths().Backups
	os.RemoveAll(backups)
	os.WriteFile(backups, []byte("in the way"), 0o644)
	if err := m.CheckForUpdate(true); err == nil {
		t.Fatal("updated without a backup")
	}
	if b, _ := os.ReadFile(exe); string(b) != selfupdate.ProgramHeader+" build 4" || m.Status().App.Updating {
		t.Fatalf("the update went ahead: %+v", m.Status().App)
	}
	if !hasText(m, "warning", "The app wasn't updated to build 5 because a backup of the Valheim world") {
		t.Fatal("no activity about the update being put off")
	}

	// Once it can, the backup is made and the update goes ahead.
	os.Remove(backups)
	if err := m.CheckForUpdate(true); err != nil {
		t.Fatal(err)
	}
	waitRelaunch(t, relaunched)
	if b, _ := os.ReadFile(exe); string(b) != program {
		t.Fatalf("program = %q", b)
	}
	if !hasText(m, "backup", fmt.Sprintf("A backup of %q was made before updating the app.", world)) {
		t.Fatal("no activity about the backup")
	}
	w, err := m.legacy().srv.Worlds().Get(world)
	if err != nil || len(w.Backups) == 0 || w.Backups[0].Label != "Automatic copy before an update" {
		t.Fatalf("backups of %q: %+v %v", world, w.Backups, err)
	}
}

// On a Mac the panel reminds the owner to let the app accept incoming
// connections after the first run and after each update, until it is
// dismissed for that build; elsewhere it never does.
func TestFirewallNotice(t *testing.T) {
	asks := macFirewallAsks
	t.Cleanup(func() { macFirewallAsks = asks })
	build := func(n int) func(*Options) { return func(o *Options) { o.AppBuild = n } }
	env := setup(t, build(7))
	m := env.m

	macFirewallAsks = false
	if m.Status().FirewallNotice {
		t.Fatal("shown on a computer that isn't a Mac")
	}
	macFirewallAsks = true
	if !m.Status().FirewallNotice {
		t.Fatal("not shown after the first run")
	}
	if err := m.UpdateAppSettings(AppSettingsChange{DismissFirewallNotice: true}); err != nil {
		t.Fatal(err)
	}
	if m.Status().FirewallNotice {
		t.Fatal("still shown once dismissed")
	}
	m.Close()

	// Dismissed for build 7 in servers.json: not back when the app opens
	// again, but back after an update.
	m = newTestManager(t, env.data, env, build(7))
	m.Start()
	if m.Status().FirewallNotice {
		t.Error("back after the app opened again")
	}
	m.Close()
	m = newTestManager(t, env.data, env, build(8))
	m.Start()
	env.m = m
	if !m.Status().FirewallNotice {
		t.Error("not shown after an update")
	}
}
