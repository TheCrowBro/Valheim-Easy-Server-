package selfupdate

// Updating the whole Mac app.
//
// Once the Mac app is signed by Apple (docs/mac-signing.md), its signature
// covers the whole .app: the program's own signature also seals the app's
// Info.plist (whose build number changes with every build) and the list of
// its other files (_CodeSignature/CodeResources), and any file added inside
// the app breaks the seal. Putting only a new program into an installed app,
// as on Windows, would leave an app whose signature doesn't match, which
// macOS may refuse to open. So a copy inside an .app replaces the whole app
// with the one in the release's ValheimEasyServer-mac.zip, exactly as Apple
// signed it, and keeps the previous app next to it, hidden, so it can be put
// back. Releases without the zip's checksum, and a bare program outside an
// app, update their program as before.

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// bundles is whether a program inside an .app updates the whole app: on a
// Mac (and in this package's tests).
var bundles = runtime.GOOS == "darwin"

// HasApp reports whether the release has the whole Mac app, with its
// checksum.
func (r Release) HasApp() bool { return r.zipURL != "" && r.zipSumURL != "" }

// AppBundle returns the Mac app (….app) whose program exe is, or "" when
// exe isn't a Mac app's program.
func AppBundle(exe string) string {
	if !bundles {
		return ""
	}
	macos := filepath.Dir(exe)
	contents := filepath.Dir(macos)
	app := filepath.Dir(contents)
	if filepath.Base(macos) != "MacOS" || filepath.Base(contents) != "Contents" ||
		!strings.HasSuffix(strings.ToLower(filepath.Base(app)), ".app") {
		return ""
	}
	return app
}

// CanReplaceApp reports whether the program exe is in a Mac app that can be
// replaced whole: the folder the app is in (such as Applications) takes new
// files. When it doesn't, the app updates just its program, as before.
func CanReplaceApp(exe string) bool {
	app := AppBundle(exe)
	if app == "" {
		return false
	}
	f, err := os.CreateTemp(filepath.Dir(app), ".egs-update-check-*")
	if err != nil {
		return false
	}
	f.Close()
	os.Remove(f.Name())
	return true
}

// appNew and appOld are where the new app is unpacked and where the
// previous one is kept: next to the app, hidden, and not named .app, so
// neither Finder nor macOS takes them for apps.
func appNew(app string) string {
	return filepath.Join(filepath.Dir(app), "."+filepath.Base(app)+".new")
}
func appOld(app string) string {
	return filepath.Join(filepath.Dir(app), "."+filepath.Base(app)+".old")
}

// DownloadApp fetches the release's whole Mac app for the program exe,
// checks it against the published checksum and unpacks it next to the app,
// ready for SwapApp.
func (u *Updater) DownloadApp(ctx context.Context, rel Release, exe string) error {
	app := AppBundle(exe)
	if app == "" || !rel.HasApp() {
		return errors.New("the release doesn't have the Mac app")
	}
	stage := appNew(app)
	os.RemoveAll(stage)
	zipPath := stage + ".zip"
	if err := u.fetch(ctx, rel, rel.zipURL, rel.zipSumURL, zipPath); err != nil {
		return err
	}
	defer os.Remove(zipPath)
	err := extractApp(zipPath, stage, filepath.Base(exe))
	if err == nil && !isProgram(filepath.Join(stage, "Contents", "MacOS", filepath.Base(exe))) {
		err = errors.New("the download isn't a program for this computer")
	}
	if err == nil {
		if _, serr := os.Stat(filepath.Join(stage, "Contents", "Info.plist")); serr != nil {
			err = errors.New("the downloaded app is incomplete")
		}
	}
	if err != nil {
		os.RemoveAll(stage)
	}
	return err
}

// extractApp unpacks the .app in the zip whose program is exeName into dest
// (dest becomes the .app). Only plain files and folders are taken, and
// macOS's extra "._" and __MACOSX files are left out.
func extractApp(zipPath, dest, exeName string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return errors.New("the download isn't a valid zip")
	}
	defer zr.Close()
	suffix := ".app/Contents/MacOS/" + exeName
	prefix := ""
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, suffix) && !macExtra(f.Name) {
			p := strings.TrimSuffix(f.Name, "Contents/MacOS/"+exeName)
			if prefix != "" && p != prefix {
				return errors.New("the download holds more than one app")
			}
			prefix = p
		}
	}
	if prefix == "" {
		return errors.New("the download doesn't hold the app")
	}
	var total uint64
	for _, f := range zr.File {
		name := strings.TrimPrefix(f.Name, prefix)
		if !strings.HasPrefix(f.Name, prefix) || name == "" || macExtra(f.Name) {
			continue
		}
		clean := strings.TrimSuffix(name, "/")
		if strings.Contains(name, `\`) || strings.HasPrefix(name, "/") || path.Clean(clean) != clean ||
			clean == ".." || strings.HasPrefix(clean, "../") {
			return errors.New("the download has a file in an unexpected place")
		}
		target := filepath.Join(dest, filepath.FromSlash(clean))
		mode := f.Mode()
		if mode.IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if !mode.IsRegular() {
			return errors.New("the download holds something other than files and folders")
		}
		if total += f.UncompressedSize64; total > 2*maxExe {
			return errors.New("the download is too big")
		}
		perm := os.FileMode(0o644)
		if mode.Perm()&0o111 != 0 || clean == "Contents/MacOS/"+exeName {
			perm = 0o755
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := unzipFile(f, target, perm); err != nil {
			return err
		}
	}
	return nil
}

func unzipFile(f *zip.File, target string, perm os.FileMode) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(rc, int64(f.UncompressedSize64)+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && uint64(n) != f.UncompressedSize64 {
		err = errors.New("the download's zip is damaged")
	}
	return err
}

// macExtra reports whether a zip entry is one of the extra files macOS adds
// to zips (resource forks and Finder information), which aren't the app's.
func macExtra(name string) bool {
	for _, part := range strings.Split(name, "/") {
		if part == "__MACOSX" || strings.HasPrefix(part, "._") {
			return true
		}
	}
	return false
}

// SwapApp puts the app unpacked by DownloadApp in place of the running one.
// The running program carries on from the previous app, which is kept until
// the next update so it can be put back.
func SwapApp(exe string) error {
	app := AppBundle(exe)
	if app == "" {
		return errors.New("the app isn't in a Mac app")
	}
	old, stage := appOld(app), appNew(app)
	if err := os.RemoveAll(old); err != nil {
		return err
	}
	if err := retry(func() error { return os.Rename(app, old) }); err != nil {
		return err
	}
	if err := retry(func() error { return os.Rename(stage, app) }); err != nil {
		os.Rename(old, app) // put it back
		return err
	}
	return nil
}

// restoreApp puts the previous app back; ok is false when there's none.
func restoreApp(exe string) (ok bool, err error) {
	app := AppBundle(exe)
	if app == "" {
		return false, nil
	}
	old, stage := appOld(app), appNew(app)
	if _, err := os.Stat(old); err != nil {
		return false, nil
	}
	os.RemoveAll(stage)
	if err := retry(func() error { return os.Rename(app, stage) }); err != nil {
		return true, err
	}
	if err := retry(func() error { return os.Rename(old, app) }); err != nil {
		os.Rename(stage, app)
		return true, err
	}
	os.RemoveAll(stage)
	return true, nil
}
