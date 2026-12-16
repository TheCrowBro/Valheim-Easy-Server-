package steamcmd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"valheim-easy-server/internal/platform"
	"valheim-easy-server/internal/steamcmd/steamcmdtest"
)

// The lines below are from real first runs (Windows, Necesse): attempt 1 said
// "Missing configuration", attempt 2 said state 0x202 although the disk had
// plenty of room. The names and folders are made up.
const (
	missingConfigScript = "ERROR! Failed to install app '1169370' (Missing configuration)\n"
	state202Script      = "Error! App '1169370' state is 0x202 after update job.\n"
)

// setFreeDisk makes the install see the given free space for this test.
func setFreeDisk(t *testing.T, free uint64, ok bool) {
	t.Helper()
	freeDisk = func(string) (uint64, bool) { return free, ok }
	t.Cleanup(func() { freeDisk = platform.FreeDisk })
}

// necesseInstall sets up an install of a made-up 3 GB game whose n-th run
// follows scripts[n-1].
func necesseInstall(t *testing.T, scripts ...string) (*SteamCMD, string, *recorder) {
	t.Helper()
	dir := t.TempDir()
	steamDir := filepath.Join(dir, "steamcmd")
	steamcmdtest.Put(t, steamDir, scripts[len(scripts)-1])
	for i, sc := range scripts {
		steamcmdtest.SetScriptFor(t, steamDir, i+1, sc)
	}
	rec := &recorder{}
	s := &SteamCMD{Dir: steamDir, InstallDir: filepath.Join(dir, "server"), AppID: "1169370", Name: "Necesse", SizeGB: 3, Output: rec.output}
	return s, steamDir, rec
}

func TestThirdTryAfterMissingConfigurationAndState202(t *testing.T) {
	setFreeDisk(t, 500<<30, true)
	s, steamDir, rec := necesseInstall(t, missingConfigScript, state202Script, "@success\n")
	if err := s.Install(context.Background(), false, rec.progress); err != nil {
		t.Fatalf("Install = %v\n%s", err, rec)
	}
	if n := len(steamcmdtest.Args(t, steamDir)); n != 3 {
		t.Errorf("SteamCMD ran %d times, want 3", n)
	}
}

func TestState202WithRoomOnDiskDoesNotBlameTheDisk(t *testing.T) {
	setFreeDisk(t, 500<<30, true)
	s, steamDir, rec := necesseInstall(t, missingConfigScript, state202Script, state202Script)
	err := s.Install(context.Background(), false, rec.progress)
	if err == nil {
		t.Fatal("Install worked")
	}
	if strings.Contains(err.Error(), "enough free disk space") {
		t.Errorf("the error blames the disk although it has room: %v", err)
	}
	if !strings.Contains(err.Error(), "did not finish") || !strings.Contains(err.Error(), "tried again") {
		t.Errorf("the error doesn't say the download didn't finish and the app tried again: %v", err)
	}
	if n := len(steamcmdtest.Args(t, steamDir)); n != 3 {
		t.Errorf("SteamCMD ran %d times, want 3", n)
	}
}

func TestState202WhenFreeSpaceIsUnknownDoesNotBlameTheDisk(t *testing.T) {
	setFreeDisk(t, 0, false)
	s, _, rec := necesseInstall(t, state202Script)
	err := s.Install(context.Background(), false, rec.progress)
	if err == nil || strings.Contains(err.Error(), "enough free disk space") {
		t.Errorf("Install = %v", err)
	}
}

func TestState202WithShortDiskSaysSoAndStopsAfterTwo(t *testing.T) {
	setFreeDisk(t, 1<<30, true) // 1 GB free, the game needs 3
	s, steamDir, rec := necesseInstall(t, missingConfigScript, state202Script, "@success\n")
	err := s.Install(context.Background(), false, rec.progress)
	want := "There isn't enough free disk space for the Necesse server (it needs about 3 GB)."
	if err == nil || err.Error() != want {
		t.Errorf("Install = %v, want %q", err, want)
	}
	if n := len(steamcmdtest.Args(t, steamDir)); n != 2 {
		t.Errorf("SteamCMD ran %d times, want 2: asking again can't free any space", n)
	}
}

// SteamCMD's self-update crashes now and then (exit status 134 on Mac and
// Linux); the next run starts from the updated copy.
func TestSelfUpdateCrashIsWorthAThirdTry(t *testing.T) {
	s, steamDir, rec := necesseInstall(t,
		"[  0%] Checking for available updates...\n@exit 134\n",
		"[  0%] Checking for available updates...\n@exit 134\n",
		"@success\n")
	if err := s.Install(context.Background(), false, rec.progress); err != nil {
		t.Fatalf("Install = %v\n%s", err, rec)
	}
	if n := len(steamcmdtest.Args(t, steamDir)); n != 3 {
		t.Errorf("SteamCMD ran %d times, want 3", n)
	}
}

func TestOtherCrashesGetTwoTries(t *testing.T) {
	s, steamDir, rec := necesseInstall(t, "@exit 5\n", "@exit 5\n", "@success\n")
	if err := s.Install(context.Background(), false, rec.progress); err == nil {
		t.Fatal("Install worked")
	}
	if n := len(steamcmdtest.Args(t, steamDir)); n != 2 {
		t.Errorf("SteamCMD ran %d times, want 2", n)
	}
}

// The Linux SteamCMD starts its lines with ESC[0m, which hid "Success!".
func TestSuccessBehindColourCodes(t *testing.T) {
	s, _, rec := necesseInstall(t,
		"\"\\x1b[0mLoading Steam API...OK\\n\"\n\"\\x1b[0mSuccess! App '1169370' fully installed.\\n\"\n")
	if err := s.Install(context.Background(), false, rec.progress); err != nil {
		t.Fatalf("Install = %v\n%s", err, rec)
	}
	if strings.Contains(rec.String(), "\x1b") {
		t.Errorf("the output the app keeps still has colour codes: %q", rec.String())
	}
	if !strings.Contains(rec.String(), "progress\tServer files are up to date.\t100") {
		t.Errorf("no up to date step:\n%s", rec)
	}
}

// macOS's SteamCMD prints this over and over; it is not kept or shown.
func TestEOSTypeNoiseIsFilteredOut(t *testing.T) {
	noise := "Missing String for EOSType 7\n"
	s, _, rec := necesseInstall(t, noise+"Loading Steam API...OK\n"+noise, noise+"Loading Steam API...OK\n"+noise)
	err := s.Install(context.Background(), false, rec.progress)
	if err == nil || !strings.Contains(err.Error(), "Last message: Loading Steam API...OK") {
		t.Errorf("Install = %v: the noise must not become the last message", err)
	}
	if strings.Contains(rec.String(), "EOSType") {
		t.Errorf("the noise was kept:\n%s", rec)
	}
}

func TestCleanLine(t *testing.T) {
	for in, want := range map[string]string{
		"\x1b[0mSuccess! App '1' fully installed.": "Success! App '1' fully installed.",
		"\x1b[1;32m OK \x1b[0m":                    "OK",
		"  Update state (0x61) downloading  ":      "Update state (0x61) downloading",
		"Missing String for EOSType 12":            "",
		"\x1b[0m":                                  "",
	} {
		if got := cleanLine(in); got != want {
			t.Errorf("cleanLine(%q) = %q, want %q", in, got, want)
		}
	}
}

// A first install whose first try fails starts the next try afresh: the
// manifest the failed try left would have SteamCMD "reconfigure" an app
// that was never installed, which ended in state 0x202 on the real runs.
func TestFirstInstallRetryRemovesTheFailedTrysManifest(t *testing.T) {
	setFreeDisk(t, 500<<30, true)
	s, steamDir, rec := necesseInstall(t,
		"@touch ../server/steamapps/appmanifest_1169370.acf\n"+missingConfigScript,
		"@success\n")
	if err := os.MkdirAll(filepath.Join(s.InstallDir, "steamapps"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := s.Install(context.Background(), false, rec.progress); err != nil {
		t.Fatalf("Install = %v\n%s", err, rec)
	}
	if n := len(steamcmdtest.Args(t, steamDir)); n != 2 {
		t.Errorf("SteamCMD ran %d times, want 2", n)
	}
	if _, err := os.Stat(filepath.Join(s.InstallDir, "steamapps", "appmanifest_1169370.acf")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the failed try's manifest is still there (%v)\n%s", err, rec)
	}
	if !strings.Contains(rec.String(), "Removed appmanifest_1169370.acf") {
		t.Errorf("the output doesn't say the manifest was removed:\n%s", rec)
	}
}

// An update of an installed game keeps its manifest between tries: it
// belongs to the files that are there.
func TestUpdateRetryKeepsTheManifest(t *testing.T) {
	setFreeDisk(t, 500<<30, true)
	s, _, rec := necesseInstall(t, missingConfigScript, "@success\n")
	manifest := filepath.Join(s.InstallDir, "steamapps", "appmanifest_1169370.acf")
	if err := os.MkdirAll(filepath.Dir(manifest), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, []byte(`"AppState" {}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.Install(context.Background(), false, rec.progress); err != nil {
		t.Fatalf("Install = %v\n%s", err, rec)
	}
	if _, err := os.Stat(manifest); err != nil {
		t.Errorf("the installed game's manifest went: %v", err)
	}
}
