package game

import (
	"bytes"
	"testing"
)

func TestConsoleLine(t *testing.T) {
	for _, c := range []struct {
		enc, line string
		want      []byte
	}{
		{"", "save", []byte("save\n")},
		{ConsoleUTF16LE, "save", []byte{0x73, 0, 0x61, 0, 0x76, 0, 0x65, 0, 0x0A, 0}},
		{ConsoleUTF16LE, "é😀", []byte{0xE9, 0, 0x3D, 0xD8, 0x00, 0xDE, 0x0A, 0}},
	} {
		got, err := ConsoleLine(c.enc, c.line)
		if err != nil || !bytes.Equal(got, c.want) {
			t.Errorf("ConsoleLine(%q, %q) = % x, %v; want % x", c.enc, c.line, got, err, c.want)
		}
	}
	if _, err := ConsoleLine("utf-32", "save"); err == nil {
		t.Error("an unknown encoding was accepted")
	}
}
