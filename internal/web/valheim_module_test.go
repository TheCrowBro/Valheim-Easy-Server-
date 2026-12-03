package web

import (
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// valheimImportRe finds the files a module imports, so the test can check each
// one is really shipped inside the exe (a typo here would only show in the
// browser, where the shell would silently fall back to no Valheim parts).
var valheimImportRe = regexp.MustCompile(`(?m)^import\s[^'"]*['"]([^'"]+)['"]`)

// TestValheimModuleShips: Valheim's panel module and every file it imports
// are embedded, and it exports the id the shell expects.
func TestValheimModuleShips(t *testing.T) {
	root := "ui/assets/games"
	seen := map[string]bool{}
	var walk func(p string)
	walk = func(p string) {
		if seen[p] {
			return
		}
		seen[p] = true
		b, err := fs.ReadFile(uiFiles, p)
		if err != nil {
			t.Errorf("%s is not embedded: %v", p, err)
			return
		}
		for _, m := range valheimImportRe.FindAllStringSubmatch(string(b), -1) {
			if !strings.HasPrefix(m[1], ".") {
				t.Errorf("%s imports %q: only relative files are allowed (script-src 'self')", p, m[1])
				continue
			}
			walk(path.Join(path.Dir(p), m[1]))
		}
	}
	walk(root + "/valheim.js")
	src, _ := fs.ReadFile(uiFiles, root+"/valheim.js")
	if !strings.Contains(string(src), "id: 'valheim'") {
		t.Error("the module must export id 'valheim'")
	}
}

// TestValheimModuleLoads runs the module in Node with a stub page, as the
// shell would load it, and checks its default export. Skipped without Node.
func TestValheimModuleLoads(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	dir := t.TempDir()
	err = fs.WalkDir(uiFiles, "ui/assets", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, _ := fs.ReadFile(uiFiles, p)
		out := filepath.Join(dir, strings.TrimPrefix(p, "ui/"))
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		return os.WriteFile(out, b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"type":"module"}`), 0o644)
	harness := `
const el = () => ({ style: {}, classList: { add() {}, remove() {} }, appendChild() {}, append() {}, setAttribute() {}, addEventListener() {}, querySelector() { return null; }, querySelectorAll() { return []; }, remove() {}, children: [] });
globalThis.document = { createElement: el, createElementNS: el, createTextNode: el, head: el(), body: el(), getElementById: () => null, querySelector: () => null, addEventListener() {} };
globalThis.window = globalThis;
const m = (await import('./assets/games/valheim.js')).default;
if (m.id !== 'valheim') throw new Error('id ' + m.id);
for (const k of ['worlds', 'players', 'mods', 'settings']) {
  if (typeof m.tabs[k].render !== 'function') throw new Error('tab ' + k + ' has no render');
}
if (m.logClass('Got character ZDOID') !== 'join' || m.logClass('plain') !== null) throw new Error('logClass');
`
	os.WriteFile(filepath.Join(dir, "check.mjs"), []byte(harness), 0o644)
	cmd := exec.Command(node, "check.mjs")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("module did not load: %v\n%s", err, out)
	}
}
