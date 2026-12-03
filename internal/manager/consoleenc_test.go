package manager

import (
	"bytes"
	"errors"
	"io"
	"os"
	"testing"

	"valheim-easy-server/internal/game"
)

// A console game that reads UTF-16LE (Terraria's Windows server) gets every
// line the app types, the save line and the "console" stop steps alike, as
// UTF-16LE: as UTF-8 bytes it would never read them. Every other game keeps
// getting UTF-8.
func TestTypeLineHonoursConsoleEncoding(t *testing.T) {
	for _, c := range []struct {
		enc  string
		want []byte
	}{
		{"", []byte("save\n")},
		{game.ConsoleUTF16LE, []byte{0x73, 0, 0x61, 0, 0x76, 0, 0x65, 0, 0x0A, 0}},
	} {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		m := &Manager{}
		run := &serverRun{stdin: w, consoleEnc: c.enc}
		if err := m.typeLine(run, "save"); err != nil {
			t.Fatalf("%q: %v", c.enc, err)
		}
		w.Close()
		got, _ := io.ReadAll(r)
		r.Close()
		if !bytes.Equal(got, c.want) {
			t.Errorf("encoding %q: typed % x, want % x", c.enc, got, c.want)
		}
	}

	r, w, _ := os.Pipe()
	defer r.Close()
	defer w.Close()
	if err := (&Manager{}).typeLine(&serverRun{stdin: w, consoleEnc: "utf-32"}, "save"); err == nil {
		t.Error("an unknown encoding was typed anyway")
	}
	if err := (&Manager{}).typeLine(&serverRun{}, "save"); !errors.Is(err, game.ErrNoConsole) {
		t.Errorf("no console: %v", err)
	}
}

// A game that stops only from its console holds automatic updates back for
// as long as it runs, whoever is on it: after the app restarts nothing but
// Force stop could end it.
func TestConsoleOnlyGameHoldsUpdates(t *testing.T) {
	r, w, _ := os.Pipe()
	defer r.Close()
	defer w.Close()
	m := &Manager{}
	inst := &instance{info: game.Info{Presence: game.ByName}, run: &serverRun{stdin: w, consoleOnly: true}}
	if !m.consoleInUseOfLocked(inst) {
		t.Error("a console-only game wasn't counted as in use")
	}
}
