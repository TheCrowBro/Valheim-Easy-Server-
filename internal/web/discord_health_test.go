package web

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestWakerHealthLines runs the Discord page's healthLines in Node with a
// stub page: the line about the helper on the JetKVM says what is wrong,
// and, when the helper sent /cmnd sleep and this computer heard nothing,
// points at the firewall. Skipped without Node.
func TestWakerHealthLines(t *testing.T) {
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
const { healthLines } = await import('./assets/app-discord.js');
const now = Date.parse('2026-12-16T12:00:00Z');
const at = (min) => new Date(now - min * 60e3).toISOString();
const check = (got, want) => {
  const text = got.map(([k, t]) => k + ': ' + t).join('\n');
  for (const w of want) if (!text.includes(w)) throw new Error('no ' + JSON.stringify(w) + ' in:\n' + text);
};
if (healthLines({ on: false }, false, now).length) throw new Error('lines without health');
// All well.
check(healthLines({ status: { version: 'build-7' }, health: { running: true, version: 'build-7', want: 'build-7', keyOk: true,
  lastSleep: { at: at(10), result: 'sleep' }, woke: at(3) } }, false, now),
  ['ok: The helper is running, version build-7.', 'ok: Its /cmnd sleep key matches', 'ok: Last /cmnd sleep heard 10 min ago: the computer went to sleep.', 'ok: This computer last woke up 3 min ago.']);
// Out of date, wrong key, a request ignored.
check(healthLines({ health: { running: true, version: 'build-6', want: 'build-7', keyOk: false,
  lastSleep: { at: at(2), result: 'ignored', why: 'it was signed with a different key' } } }, false, now),
  ['warn: The helper is version build-6, and this app has build-7', 'warn: The helper’s /cmnd sleep key doesn’t match', 'warn: Last /cmnd sleep heard 2 min ago: it was ignored: it was signed with a different key.']);
// Not running.
check(healthLines({ health: { running: false, want: 'build-7' } }, false, now), ['warn: The helper on the JetKVM didn’t answer the last check.']);
// Sent, not heard: the firewall.
check(healthLines({ status: { lastSleep: at(1), sleepAnswer: 'none' }, health: { running: true, version: 'build-7', want: 'build-7', lastSleep: { at: at(60 * 24), result: 'sleep' } } }, true, now),
  ['warn: The helper sent /cmnd sleep 1 min ago, but this computer didn’t hear it. Check that the macOS firewall']);
// Heard and ignored around then: the ignore line says why, no firewall line.
const lines = healthLines({ status: { lastSleep: at(1), sleepAnswer: 'none' }, health: { running: true, version: 'build-7', want: 'build-7', lastSleep: { at: at(1), result: 'ignored', why: 'x' } } }, true, now);
if (lines.some(([, t]) => t.includes('firewall'))) throw new Error('blamed the firewall for a request it heard');
`
	os.WriteFile(filepath.Join(dir, "check.mjs"), []byte(harness), 0o644)
	cmd := exec.Command(node, "check.mjs")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("healthLines: %v\n%s", err, out)
	}
}
