package web

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// otherGameModules are the panel modules of every game except Valheim
// (whose own test is valheim_module_test.go). Palworld is not listed: it
// runs on the shell's defaults, which a missing module must keep working.
var otherGameModules = []string{
	"minecraft", "terraria", "necesse", "vintagestory", "zomboid",
	"enshrouded", "corekeeper", "satisfactory", "windrose",
}

// TestGameModulesShip: each game's module is embedded, names its own game
// (the shell ignores a module whose id differs from its file) and imports
// only relative files, so the panel's script-src 'self' allows it.
func TestGameModulesShip(t *testing.T) {
	for _, id := range otherGameModules {
		p := "ui/assets/games/" + id + ".js"
		b, err := fs.ReadFile(uiFiles, p)
		if err != nil {
			t.Errorf("%s is not embedded: %v", id, err)
			continue
		}
		if !strings.Contains(string(b), "id: '"+id+"'") {
			t.Errorf("%s must export id %q", p, id)
		}
		for _, m := range valheimImportRe.FindAllStringSubmatch(string(b), -1) {
			if !strings.HasPrefix(m[1], ".") {
				t.Errorf("%s imports %q: only relative files are allowed", p, m[1])
			}
		}
	}
}

// TestGameModulesLoad runs each module in Node with a stub page, the way
// the shell loads it, and calls every hook it has with a typical game, so
// a typo or a hook that throws shows here and not as a blank card in the
// browser. Skipped without Node.
func TestGameModulesLoad(t *testing.T) {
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
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"type":"module"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	harness := `
const el = () => ({ content: { firstChild: { cloneNode: () => el() } }, style: {}, classList: { add() {}, remove() {} }, appendChild() {}, append() {}, setAttribute() {}, addEventListener() {}, querySelector() { return null; }, querySelectorAll() { return []; }, remove() {}, children: [] });
globalThis.document = { createElement: el, createElementNS: el, createTextNode: el, head: el(), body: el(), getElementById: () => null, querySelector: () => null, addEventListener() {} };
globalThis.window = globalThis;
globalThis.Node = class {};
const ids = ` + jsList(otherGameModules) + `;
const used = new Set();
for (const id of ids) {
  const m = (await import('./assets/games/' + id + '.js')).default;
  if (m.id !== id) throw new Error(id + ': id ' + m.id);
  const game = { id, game: id, state: 'online', join: { how: 'address', password: 'pw', manual: 'm', router: false, lan: [] } };
  for (const k of ['joinExtras', 'checklist']) if (m[k]) m[k](game);
  for (const k of ['joinExtras', 'checklist']) if (m[k] && m[k](null) != null) throw new Error(id + ': ' + k + ' of nothing');
  if (m.logClass) {
    if (m.logClass('') !== null && m.logClass('') !== undefined) throw new Error(id + ': logClass of an empty line');
    m.logClass('some line with error in it');
  }
  for (const v of Object.values(m.feedIcons || {})) used.add(Array.isArray(v) ? v[0] : v);
  if (m.uploadAccept && !/^(\.\w+)(,\.\w+)*$/.test(m.uploadAccept)) throw new Error(id + ': uploadAccept ' + m.uploadAccept);
}
console.log([...used].join(' '));
`
	if err := os.WriteFile(filepath.Join(dir, "check.mjs"), []byte(harness), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, "check.mjs")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("a module did not load: %v\n%s", err, out)
	}
	// An icon the shell doesn't have draws as an empty square, so every
	// icon a module names must be one of dom.js's.
	dom, _ := fs.ReadFile(uiFiles, "ui/assets/dom.js")
	for _, name := range strings.Fields(string(out)) {
		if !strings.Contains(string(dom), "\n  "+name+": '<") {
			t.Errorf("a module names the icon %q, which dom.js doesn't have", name)
		}
	}
}

func jsList(s []string) string {
	return `["` + strings.Join(s, `","`) + `"]`
}
