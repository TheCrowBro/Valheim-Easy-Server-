package main

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

// utf16le is what the app types for a UTF-16LE console game.
func utf16le(s string) []byte {
	var b []byte
	for _, r := range s {
		b = append(b, byte(r), 0)
	}
	return b
}

func TestConsoleReaders(t *testing.T) {
	collect := func(wide bool, in []byte) []string {
		var got []string
		add := func(l string) { got = append(got, l) }
		if wide {
			readConsoleLinesUTF16(bytes.NewReader(in), add)
		} else {
			readConsoleLines(bytes.NewReader(in), add)
		}
		return got
	}

	if got := collect(false, []byte("save\r\nexit\n")); !reflect.DeepEqual(got, []string{"save", "exit"}) {
		t.Errorf("UTF-8 reader: %q", got)
	}
	if got := collect(true, utf16le("save\nexit\r\nlast")); !reflect.DeepEqual(got, []string{"save", "exit"}) {
		t.Errorf("UTF-16LE reader: %q (an unfinished line must be dropped)", got)
	}
	// UTF-8 bytes read as UTF-16LE never make the word "save".
	for _, l := range collect(true, []byte("save\nsave\n")) {
		if strings.EqualFold(l, "save") {
			t.Errorf("UTF-8 bytes were taken as the command %q", l)
		}
	}
}
