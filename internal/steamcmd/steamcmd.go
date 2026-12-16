// Package steamcmd installs and updates a game's dedicated server with
// Valve's SteamCMD tool, reporting progress as it goes. Valheim's is the
// default: a SteamCMD with no app id, name or size installs exactly what
// this package always has. Every game shares one SteamCMD, so only one
// install runs at a time (lock.go).
package steamcmd

import (
	"archive/zip"
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"valheim-easy-server/internal/platform"
)

// AppID is the Steam app ID of the Valheim dedicated server. It is free and
// can be downloaded with an anonymous login.
const AppID = "896660"

// Valheim's name and download size, used when a SteamCMD leaves Name and
// SizeGB empty, so its texts stay word for word what they always were.
const (
	valheimName   = "Valheim"
	valheimSizeGB = 2
)

// downloads is where SteamCMD comes from on each system.
var downloads = map[string]string{
	"windows": "https://steamcdn-a.akamaihd.net/client/installer/steamcmd.zip",
	"darwin":  "https://steamcdn-a.akamaihd.net/client/installer/steamcmd_osx.tar.gz",
	"linux":   "https://steamcdn-a.akamaihd.net/client/installer/steamcmd_linux.tar.gz",
}

// Progress is reported while installing.
type Progress struct {
	Step    string  // what is happening, in plain words
	Percent float64 // 0..100, or -1 when unknown
}

// Installer installs or updates the server files.
type Installer interface {
	// Install downloads or updates the server. validate re-checks every
	// file, which is slower but repairs a broken install.
	Install(ctx context.Context, validate bool, progress func(Progress)) error
}

// SteamCMD is the real installer.
type SteamCMD struct {
	Dir        string       // where steamcmd lives
	InstallDir string       // where the server goes
	Output     func(string) // receives raw SteamCMD output, may be nil

	// The game's dedicated server; empty means Valheim's (AppID, "Valheim",
	// about 2 GB), so Valheim's install is unchanged.
	AppID  string  // Steam app id, "1169370"
	Branch string  // a Steam beta branch; "" = the public one
	Name   string  // the game's name in texts: "Downloading the Necesse server…"
	SizeGB float64 // for "not enough free disk space … (it needs about 6 GB)"
}

func (s *SteamCMD) appID() string {
	if s.AppID == "" {
		return AppID
	}
	return s.AppID
}

func (s *SteamCMD) name() string {
	if s.Name == "" {
		return valheimName
	}
	return s.Name
}

func (s *SteamCMD) sizeGB() float64 {
	if s.SizeGB <= 0 {
		return valheimSizeGB
	}
	return s.SizeGB
}

// App ids are numbers and branch names are plain words; anything else in
// them would be read by SteamCMD as more of its own commands.
var (
	reAppID  = regexp.MustCompile(`^[0-9]{1,10}$`)
	reBranch = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
)

func (s *SteamCMD) exe() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(s.Dir, "steamcmd.exe")
	}
	return filepath.Join(s.Dir, "steamcmd.sh")
}

// Install implements Installer. It waits while another game's install
// holds SteamCMD, unless ctx is marked with SkipIfBusy: then it returns a
// *BusyError at once.
func (s *SteamCMD) Install(ctx context.Context, validate bool, progress func(Progress)) error {
	if !reAppID.MatchString(s.appID()) {
		return fmt.Errorf("%q isn't a Steam app id", s.appID())
	}
	if s.Branch != "" && !reBranch.MatchString(s.Branch) {
		return fmt.Errorf("%q isn't a Steam branch name", s.Branch)
	}
	unlock, err := lockSteam(ctx, s.name(), !skipsIfBusy(ctx), progress)
	if err != nil {
		if ctx.Err() != nil {
			return errors.New("cancelled")
		}
		return err
	}
	defer unlock()
	fresh, err := s.ensureSteamCMD(ctx, progress)
	if err != nil {
		return err
	}
	if fresh {
		s.warmUp(ctx, progress)
		if ctx.Err() != nil {
			return errors.New("cancelled")
		}
	}
	if err := os.MkdirAll(s.InstallDir, 0o755); err != nil {
		return err
	}
	installDir, err := filepath.Abs(s.InstallDir)
	if err != nil {
		return err
	}
	args := []string{"+force_install_dir", installDir, "+login", "anonymous", "+app_update", s.appID()}
	if s.Branch != "" {
		args = append(args, "-beta", s.Branch)
	}
	if validate {
		args = append(args, "validate")
	}
	args = append(args, "+quit")

	// SteamCMD sometimes needs a second run right after updating itself. The
	// real Windows runs on a fresh folder showed a first run failing with
	// "Missing configuration" and a second with state 0x202 although the
	// disk was fine, so there is a third try, but only for failures that
	// look like that kind of first-run flakiness (see runError.retry): a
	// full disk or a missing Rosetta won't get better by asking again.
	manifest := filepath.Join(installDir, "steamapps", "appmanifest_"+s.appID()+".acf")
	_, statErr := os.Stat(manifest)
	firstInstall := errors.Is(statErr, os.ErrNotExist)
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if attempt > 1 && firstInstall {
			s.forgetFailedTry(manifest)
		}
		progress(Progress{Step: "Connecting to Steam…", Percent: -1})
		lastErr = s.run(ctx, args, progress)
		if lastErr == nil || ctx.Err() != nil {
			break
		}
		if s.Output != nil {
			s.Output(fmt.Sprintf("SteamCMD attempt %d failed: %v", attempt, lastErr))
		}
		if attempt == 2 && !worthAThirdTry(lastErr) {
			break
		}
	}
	if ctx.Err() != nil {
		return errors.New("cancelled")
	}
	return lastErr
}

// forgetFailedTry removes the app's manifest that a failed try of a first
// install left in the install folder, so the next try starts as the first
// did. The real runs show why: on a fresh folder the first try fails with
// "Missing configuration", and the next try then either downloads at once
// ("Update state (0x1) running", Mac run 47723747029) or, when Steam
// finds the app already set up there, goes "(0x3) reconfiguring, progress
// 0.00 (0 / 0)" and ends in state 0x202, as did every try after it (Mac
// run 47722049237, Windows runs 47813293412 and 48846740431). With no game
// files there yet, the manifest is all the failed try leaves to find.
func (s *SteamCMD) forgetFailedTry(manifest string) {
	err := os.Remove(manifest)
	if err == nil && s.Output != nil {
		s.Output("Removed " + filepath.Base(manifest) + ", left by the failed try, so the next try starts afresh.")
	}
}

// maxAttempts is how many times an install runs SteamCMD at most.
const maxAttempts = 3

// warmUp runs SteamCMD once with nothing to do on a folder that was just
// unpacked, so its self-update (which can crash or leave a half-made
// configuration behind) finishes before the real install starts. Whatever
// happens here is not an error: the install's own retries cover the rest.
func (s *SteamCMD) warmUp(ctx context.Context, progress func(Progress)) {
	progress(Progress{Step: "Updating SteamCMD…", Percent: -1})
	err := s.run(ctx, []string{"+quit"}, progress)
	if s.Output != nil && ctx.Err() == nil {
		if err != nil {
			s.Output(fmt.Sprintf("SteamCMD warm-up run ended with: %v (ignored)", err))
		} else {
			s.Output("SteamCMD warm-up run finished.")
		}
	}
}

// runError is a failed SteamCMD run. retry says whether another try might
// help even after two have failed.
type runError struct {
	msg   string
	retry bool
}

func (e *runError) Error() string { return e.msg }

func worthAThirdTry(err error) bool {
	var re *runError
	return errors.As(err, &re) && re.retry
}

// selfUpdateCrashExit is the exit status steamcmd.sh reports on macOS and
// Linux when SteamCMD crashes while updating itself (SIGABRT, 128+6).
const selfUpdateCrashExit = 134

// freeDisk reads the free space for a folder; tests replace it.
var freeDisk = platform.FreeDisk

// diskIsShort reports whether the free space under the install folder was
// really read and is less than the game needs. When it can't be read the
// answer is false: no guess is made.
func (s *SteamCMD) diskIsShort() bool {
	free, ok := freeDisk(s.InstallDir)
	return ok && float64(free) < s.sizeGB()*(1<<30)
}

// explain turns the text of a SteamCMD "Error!" line into plain words and
// says whether trying again might help. State 0x202 is how SteamCMD
// reports many kinds of unfinished downloads, not only a full disk, so the
// disk is blamed only when it was checked and really is short.
func (s *SteamCMD) explain(raw string) (msg string, retry bool) {
	low := strings.ToLower(raw)
	switch {
	case strings.Contains(low, "disk space"):
		return friendlyError(raw, s.name(), s.sizeGB()), false
	case strings.Contains(low, "0x202"):
		if s.diskIsShort() {
			return friendlyError(raw, s.name(), s.sizeGB()), false
		}
		return "The download of the " + s.name() + " server did not finish, even though the app tried again. " +
			"Check the internet connection and the free disk space, then try again.", true
	case strings.Contains(low, "missing configuration"):
		return friendlyError(raw, s.name(), s.sizeGB()), true
	}
	return friendlyError(raw, s.name(), s.sizeGB()), false
}

// ensureSteamCMD downloads SteamCMD when it isn't there yet. fresh says it
// just did, so it has not updated itself yet.
func (s *SteamCMD) ensureSteamCMD(ctx context.Context, progress func(Progress)) (fresh bool, err error) {
	if _, err := os.Stat(s.exe()); err == nil {
		return false, nil
	}
	return true, s.downloadSteamCMD(ctx, progress)
}

func (s *SteamCMD) downloadSteamCMD(ctx context.Context, progress func(Progress)) error {
	link, ok := downloads[runtime.GOOS]
	if !ok {
		return fmt.Errorf("SteamCMD isn't available for %s", runtime.GOOS)
	}
	progress(Progress{Step: "Downloading SteamCMD…", Percent: 0})
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("couldn't download SteamCMD. Check the internet connection. (%v)", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("couldn't download SteamCMD (server said %s)", resp.Status)
	}
	archive := filepath.Join(s.Dir, filepath.Base(link))
	f, err := os.Create(archive)
	if err != nil {
		return err
	}
	defer os.Remove(archive)
	pr := &progressReader{r: resp.Body, total: resp.ContentLength, report: func(pct float64) {
		progress(Progress{Step: "Downloading SteamCMD…", Percent: pct})
	}}
	if _, err := io.Copy(f, pr); err != nil {
		f.Close()
		return fmt.Errorf("couldn't download SteamCMD: %v", err)
	}
	if err := f.Close(); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		return extractOne(archive, "steamcmd.exe", s.exe())
	}
	// The macOS one has a framework with links inside: the system's tar
	// unpacks it as intended.
	if out, err := exec.CommandContext(ctx, "tar", "-xzf", archive, "-C", s.Dir).CombinedOutput(); err != nil {
		return fmt.Errorf("the SteamCMD download couldn't be unpacked: %v %s", err, strings.TrimSpace(string(out)))
	}
	if _, err := os.Stat(s.exe()); err != nil {
		return errors.New("the SteamCMD download doesn't contain steamcmd.sh")
	}
	return nil
}

// extractOne copies a single named file out of a zip archive.
func extractOne(zipPath, name, dest string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("the SteamCMD download is damaged: %v", err)
	}
	defer zr.Close()
	for _, zf := range zr.File {
		if !strings.EqualFold(filepath.Base(zf.Name), name) || zf.FileInfo().IsDir() {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			return err
		}
		defer rc.Close()
		out, err := os.Create(dest)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, io.LimitReader(rc, 64<<20)); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	}
	return fmt.Errorf("the SteamCMD download doesn't contain %s", name)
}

var (
	reUpdateState = regexp.MustCompile(`Update state \(0x([0-9a-fA-F]+)\) ([^,]+), progress: ([\d.]+)`)
	reSelfUpdate  = regexp.MustCompile(`^\[\s*(\d+)%\]\s*(.*)`)
	reError       = regexp.MustCompile(`(?i)^(?:ERROR!|Error!)\s*(.*)`)
)

// successLine matches SteamCMD's "Success! App '<id>' fully installed." for
// this app only: another app's success says nothing about ours.
func successLine(appID string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)^Success! App '` + regexp.QuoteMeta(appID) + `'`)
}

// run starts SteamCMD and follows its output. Lines can end in \r or \n.
func (s *SteamCMD) run(ctx context.Context, args []string, progress func(Progress)) error {
	cmd := exec.CommandContext(ctx, s.exe(), args...)
	cmd.Dir = s.Dir
	cmd.SysProcAttr = platform.HiddenProcAttr()
	// On macOS and Linux, steamcmd.sh runs the real SteamCMD as a child: a
	// cancel (or the app quitting) has to stop both.
	platform.KillGroupOnCancel(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout
	if err := platform.StartCmd(cmd); err != nil {
		return fmt.Errorf("couldn't start SteamCMD: %v", err)
	}
	// Stop reading once cancelled, even if something SteamCMD started
	// outside its process group still holds the output open.
	stopClosing := context.AfterFunc(ctx, func() { stdout.Close() })
	defer stopClosing()

	var (
		success  bool
		failMsg  string
		retry    bool
		lastLine string
		reOK     = successLine(s.appID())
	)
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	sc.Split(scanLinesCR)
	for sc.Scan() {
		line := cleanLine(sc.Text())
		if line == "" {
			continue
		}
		if s.Output != nil {
			s.Output(line)
		}
		lastLine = line
		switch {
		case reOK.MatchString(line):
			success = true
			// The manager compares this text (it shows "The server is up to
			// date." instead), so it never changes.
			progress(Progress{Step: "Server files are up to date.", Percent: 100})
		case reError.MatchString(line):
			failMsg, retry = s.explain(reError.FindStringSubmatch(line)[1])
		case strings.Contains(strings.ToLower(line), "bad cpu type"):
			// The shell, not SteamCMD, says when a Mac can't run SteamCMD
			// (Apple silicon without Rosetta), so there's no "Error!".
			failMsg, retry = friendlyError(line, s.name(), s.sizeGB()), false
		default:
			if p, ok := parseProgress(line, s.name()); ok {
				progress(p)
			}
		}
	}
	waitErr := cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if success {
		return nil
	}
	if failMsg != "" {
		return &runError{msg: failMsg, retry: retry}
	}
	if waitErr != nil {
		// A crash while SteamCMD updates itself shows up as exit status 134
		// on macOS and Linux; the next run starts from the updated copy.
		var ee *exec.ExitError
		crashed := errors.As(waitErr, &ee) && ee.ExitCode() == selfUpdateCrashExit
		return &runError{msg: fmt.Sprintf("SteamCMD stopped unexpectedly (%v). Last message: %s", waitErr, lastLine), retry: crashed}
	}
	return errors.New("SteamCMD finished without confirming the install. Last message: " + lastLine)
}

// ansiSeq matches the colour and cursor sequences the Linux SteamCMD wraps
// around its lines (it starts "Success!" with ESC[0m), which would
// otherwise hide the word from every pattern anchored at the line start.
var ansiSeq = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]")

// cleanLine strips colour codes and spaces from one output line. Lines
// holding macOS's "Missing String for EOSType" noise come back empty: it is
// printed over and over and means nothing to the owner.
func cleanLine(raw string) string {
	line := strings.TrimSpace(ansiSeq.ReplaceAllString(raw, ""))
	if strings.Contains(line, "Missing String for EOSType") {
		return ""
	}
	return line
}

// ParseProgress turns one SteamCMD output line into a progress update,
// in Valheim's words.
func ParseProgress(line string) (Progress, bool) {
	return parseProgress(line, valheimName)
}

// parseProgress is ParseProgress for the game called name.
func parseProgress(line, name string) (Progress, bool) {
	if m := reUpdateState.FindStringSubmatch(line); m != nil {
		pct, _ := strconv.ParseFloat(m[3], 64)
		state := strings.ToLower(strings.TrimSpace(m[2]))
		step := "Working…"
		switch {
		case strings.Contains(state, "download"):
			step = "Downloading the " + name + " server…"
		case strings.Contains(state, "verif"):
			step = "Checking the server files…"
		case strings.Contains(state, "prealloc"):
			step = "Making room on the disk…"
		case strings.Contains(state, "commit"):
			step = "Finishing the install…"
		case strings.Contains(state, "reconfig"):
			step = "Configuring…"
		}
		return Progress{Step: step, Percent: pct}, true
	}
	if m := reSelfUpdate.FindStringSubmatch(line); m != nil {
		pct, _ := strconv.ParseFloat(m[1], 64)
		return Progress{Step: "Updating SteamCMD…", Percent: pct}, true
	}
	switch {
	case strings.HasPrefix(line, "Connecting anonymously"), strings.HasPrefix(line, "Logging in"):
		return Progress{Step: "Connecting to Steam…", Percent: -1}, true
	case strings.HasPrefix(line, "Waiting for user info"), strings.HasPrefix(line, "Waiting for client config"):
		return Progress{Step: "Talking to Steam…", Percent: -1}, true
	}
	return Progress{}, false
}

// FriendlyError explains common SteamCMD errors in plain words, in
// Valheim's.
func FriendlyError(msg string) string {
	return friendlyError(msg, valheimName, valheimSizeGB)
}

// friendlyError is FriendlyError for the game called name, whose server
// needs about sizeGB of disk.
func friendlyError(msg, name string, sizeGB float64) string {
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "0x202"), strings.Contains(low, "disk space"):
		return "There isn't enough free disk space for the " + name + " server (it needs about " +
			strconv.FormatFloat(sizeGB, 'f', -1, 64) + " GB)."
	case strings.Contains(low, "disk write"), strings.Contains(low, "0x602"):
		return "SteamCMD couldn't write the server files. Make sure the disk isn't full and the server isn't running."
	case strings.Contains(low, "timeout"), strings.Contains(low, "no connection"), strings.Contains(low, "connect"):
		return "SteamCMD couldn't reach Steam. Check the internet connection and try again."
	case strings.Contains(low, "bad cpu type"):
		return "SteamCMD needs Rosetta on a Mac with Apple silicon. Open Terminal, run: softwareupdate --install-rosetta, then try again."
	case strings.Contains(low, "0x6"):
		return "SteamCMD hit an error while updating (" + msg + "). Try again, or use Repair."
	}
	return "SteamCMD reported an error: " + msg
}

// scanLinesCR splits on \n, \r\n or a bare \r (SteamCMD redraws lines).
func scanLinesCR(data []byte, atEOF bool) (advance int, token []byte, err error) {
	for i, b := range data {
		if b == '\n' || b == '\r' {
			j := i + 1
			if b == '\r' && j < len(data) && data[j] == '\n' {
				j++
			}
			return j, data[:i], nil
		}
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

type progressReader struct {
	r       io.Reader
	total   int64
	read    int64
	lastPct float64
	report  func(float64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.read += int64(n)
	if p.total > 0 {
		pct := float64(p.read) * 100 / float64(p.total)
		if pct-p.lastPct >= 2 || pct >= 100 {
			p.lastPct = pct
			p.report(pct)
		}
	}
	return n, err
}

var reBuildID = regexp.MustCompile(`"buildid"\s+"(\d+)"`)
var reLastUpdated = regexp.MustCompile(`"LastUpdated"\s+"(\d+)"`)

// InstalledBuild reads the Steam build ID and update time of the Valheim
// server.
func InstalledBuild(installDir string) (buildID string, updated time.Time, ok bool) {
	return InstalledBuildFor(installDir, AppID)
}

// InstalledBuildFor reads the Steam build ID and update time of the app
// installed in installDir, from SteamCMD's steamapps/appmanifest_<id>.acf.
func InstalledBuildFor(installDir, appID string) (buildID string, updated time.Time, ok bool) {
	if !reAppID.MatchString(appID) {
		return "", time.Time{}, false
	}
	b, err := os.ReadFile(filepath.Join(installDir, "steamapps", "appmanifest_"+appID+".acf"))
	if err != nil {
		return "", time.Time{}, false
	}
	if m := reBuildID.FindSubmatch(b); m != nil {
		buildID = string(m[1])
	}
	if m := reLastUpdated.FindSubmatch(b); m != nil {
		if sec, err := strconv.ParseInt(string(m[1]), 10, 64); err == nil {
			updated = time.Unix(sec, 0)
		}
	}
	return buildID, updated, buildID != ""
}

// SetInstallDir changes where the server is installed.
func (s *SteamCMD) SetInstallDir(dir string) { s.InstallDir = dir }
