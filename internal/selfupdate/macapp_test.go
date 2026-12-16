package selfupdate

import (
	"archive/zip"
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type zipEntry struct {
	name, body string
	mode       fs.FileMode
}

// makeZip builds a zip as ditto -c -k --keepParent makes the release's.
func makeZip(t *testing.T, entries []zipEntry) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		h.SetMode(e.mode)
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(e.body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

const exeInApp = "ValheimEasyServer"

func appZip(t *testing.T, program string) string {
	top := "Valheim Easy Server/"
	app := top + "Valheim Easy Server.app/Contents/"
	return makeZip(t, []zipEntry{
		{top, "", fs.ModeDir | 0o755},
		{top + "READ-ME-FIRST.txt", "read me", 0o644},
		{app, "", fs.ModeDir | 0o755},
		{app + "Info.plist", "<plist new/>", 0o644},
		{app + "MacOS/" + exeInApp, program, 0o755},
		{app + "Resources/AppIcon.icns", "icon", 0o644},
		{app + "_CodeSignature/CodeResources", "seal", 0o644},
		{"__MACOSX/Valheim Easy Server/._READ-ME-FIRST.txt", "finder info", 0o644},
	})
}

// installedApp makes an installed app in a folder like Applications and
// returns its program.
func installedApp(t *testing.T) (dir, exe string) {
	dir = t.TempDir()
	contents := filepath.Join(dir, "Valheim Easy Server.app", "Contents")
	os.MkdirAll(filepath.Join(contents, "MacOS"), 0o755)
	os.WriteFile(filepath.Join(contents, "Info.plist"), []byte("<plist old/>"), 0o644)
	exe = filepath.Join(contents, "MacOS", exeInApp)
	os.WriteFile(exe, []byte(ProgramHeader+" old"), 0o755)
	return dir, exe
}

func withBundles(t *testing.T) {
	was := bundles
	bundles = true
	t.Cleanup(func() { bundles = was })
}

func TestAppBundle(t *testing.T) {
	withBundles(t)
	for exe, want := range map[string]string{
		"/Applications/Valheim Easy Server.app/Contents/MacOS/ValheimEasyServer": "/Applications/Valheim Easy Server.app",
		"/Users/a/Desktop/X.APP/Contents/MacOS/ValheimEasyServer":                "/Users/a/Desktop/X.APP",
		"/Users/a/Downloads/ValheimEasyServer-mac":                               "",
		"/Users/a/X.app/Contents/Resources/ValheimEasyServer":                    "",
		"/Users/a/X/Contents/MacOS/ValheimEasyServer":                            "",
	} {
		if got := AppBundle(filepath.FromSlash(exe)); got != filepath.FromSlash(want) {
			t.Errorf("AppBundle(%q) = %q, want %q", exe, got, want)
		}
	}
	bundles = false
	if got := AppBundle("/Applications/X.app/Contents/MacOS/ValheimEasyServer"); got != "" {
		t.Errorf("off a Mac: %q", got)
	}
}

func TestUpdateWholeMacApp(t *testing.T) {
	withBundles(t)
	program := ProgramHeader + " new"
	zipped := appZip(t, program)
	files := map[string]string{
		"/build-8/" + ExeName:             program,
		"/build-8/" + ExeName + sumSuffix: sum(program) + "  " + ExeName + "\n",
		"/build-8/" + macZip:              zipped,
		"/build-8/" + macZip + sumSuffix:  sum(zipped) + "  " + macZip + "\n",
		"/build-7/" + ExeName:             program,
		"/build-7/" + ExeName + sumSuffix: sum(program) + "  " + ExeName + "\n",
	}
	srv := fakeGitHub(t, files, func(base string) any {
		return []any{
			release(base, "build-8", "Signed", ExeName, ExeName+sumSuffix, macZip, macZip+sumSuffix),
			release(base, "build-7", "Before the zip had a checksum", ExeName, ExeName+sumSuffix, macZip),
		}
	})
	u := &Updater{API: srv.URL}
	rel, ok, err := u.Latest(context.Background())
	if err != nil || !ok || rel.Build != 8 || !rel.HasApp() {
		t.Fatalf("latest = %+v %v %v, want build 8 with the app", rel, ok, err)
	}

	dir, exe := installedApp(t)
	app := filepath.Join(dir, "Valheim Easy Server.app")
	if !CanReplaceApp(exe) || CanReplaceApp(filepath.Join(dir, ExeName)) {
		t.Fatal("CanReplaceApp is wrong")
	}
	if err := u.DownloadApp(context.Background(), rel, exe); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != ProgramHeader+" old" {
		t.Fatal("the download changed the running app")
	}
	if err := SwapApp(exe); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"Contents/MacOS/" + exeInApp:            program,
		"Contents/Info.plist":                   "<plist new/>",
		"Contents/_CodeSignature/CodeResources": "seal",
		"Contents/Resources/AppIcon.icns":       "icon",
	} {
		if b, err := os.ReadFile(filepath.Join(app, filepath.FromSlash(name))); err != nil || string(b) != want {
			t.Errorf("%s = %q (%v), want %q", name, b, err, want)
		}
	}
	// Windows has no execute bit; the Mac app only ever swaps on a Mac.
	if fi, err := os.Stat(exe); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm()&0o100 == 0) {
		t.Errorf("the new program can't run: %v %v", fi, err)
	}
	// Nothing but the app's own files is inside it (anything else breaks
	// the seal), and only the hidden previous app is next to it.
	var inside []string
	filepath.WalkDir(app, func(p string, d fs.DirEntry, err error) error {
		if !d.IsDir() {
			r, _ := filepath.Rel(app, p)
			inside = append(inside, filepath.ToSlash(r))
		}
		return nil
	})
	if len(inside) != 4 {
		t.Errorf("the app holds %q", inside)
	}
	entries, _ := os.ReadDir(dir)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if strings.Join(names, ",") != ".Valheim Easy Server.app.old,Valheim Easy Server.app" {
		t.Errorf("the folder holds %q", names)
	}

	// An update that doesn't start puts the previous app back.
	CleanUp(exe)
	if err := Restore(exe); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != ProgramHeader+" old" {
		t.Fatalf("restored program = %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(app, "Contents", "Info.plist")); string(b) != "<plist old/>" {
		t.Fatalf("restored Info.plist = %q", b)
	}
	entries, _ = os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("left behind: %v", entries)
	}

	// A download that doesn't match its checksum is removed.
	files["/build-8/"+macZip] = appZip(t, ProgramHeader+" tampered")
	if err := u.DownloadApp(context.Background(), rel, exe); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("a changed zip: %v", err)
	}
	if entries, _ = os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("left behind: %v", entries)
	}

	// A release without the zip's checksum doesn't count as having the app.
	rel7 := rel
	rel7.zipSumURL = ""
	if rel7.HasApp() {
		t.Fatal("HasApp without a checksum")
	}
	if err := u.DownloadApp(context.Background(), rel7, exe); err == nil {
		t.Fatal("downloaded an app without its checksum")
	}
}

func TestExtractAppRefusesOddZips(t *testing.T) {
	app := "A/X.app/Contents/"
	good := []zipEntry{{app + "Info.plist", "p", 0o644}, {app + "MacOS/" + exeInApp, ProgramHeader, 0o755}}
	for what, entries := range map[string][]zipEntry{
		"no app":       {{"A/readme.txt", "x", 0o644}},
		"two apps":     append(append([]zipEntry{}, good...), zipEntry{"A/Y.app/Contents/MacOS/" + exeInApp, "x", 0o755}),
		"a way out":    append(append([]zipEntry{}, good...), zipEntry{app + "../../../evil", "x", 0o644}),
		"a backslash":  append(append([]zipEntry{}, good...), zipEntry{app + `..\evil`, "x", 0o644}),
		"a symlink":    append(append([]zipEntry{}, good...), zipEntry{app + "MacOS/link", "/etc/passwd", fs.ModeSymlink | 0o777}),
		"an odd entry": append(append([]zipEntry{}, good...), zipEntry{app + "./x", "x", 0o644}),
	} {
		zipPath := filepath.Join(t.TempDir(), "a.zip")
		os.WriteFile(zipPath, []byte(makeZip(t, entries)), 0o644)
		dest := filepath.Join(t.TempDir(), "out")
		if err := extractApp(zipPath, dest, exeInApp); err == nil {
			t.Errorf("%s: unpacked", what)
		}
	}
	// macOS's extra files never count, even one named like the program.
	zipPath := filepath.Join(t.TempDir(), "a.zip")
	os.WriteFile(zipPath, []byte(makeZip(t, append(append([]zipEntry{}, good...),
		zipEntry{"__MACOSX/" + app + "MacOS/" + exeInApp, "x", 0o644},
		zipEntry{app + "MacOS/._" + exeInApp, "x", 0o644}))), 0o644)
	dest := filepath.Join(t.TempDir(), "out")
	if err := extractApp(zipPath, dest, exeInApp); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "Contents", "MacOS", "._"+exeInApp)); err == nil {
		t.Error("unpacked macOS's extra file")
	}
}

// After an update that replaced only the program, putting the previous
// version back restores the program, not an older whole app.
func TestSwapProgramInMacApp(t *testing.T) {
	withBundles(t)
	dir, exe := installedApp(t)
	stale := filepath.Join(dir, ".Valheim Easy Server.app.old", "Contents", "MacOS")
	os.MkdirAll(stale, 0o755)
	os.WriteFile(filepath.Join(stale, exeInApp), []byte("much older"), 0o755)
	os.WriteFile(exe+".new", []byte("new"), 0o755)
	if err := Swap(exe, exe+".new"); err != nil {
		t.Fatal(err)
	}
	if err := Restore(exe); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != ProgramHeader+" old" {
		t.Fatalf("restored = %q", b)
	}
}
