package game

import (
	"fmt"
	"unicode/utf16"
)

// ConsoleUTF16LE is Plan.ConsoleEncoding for a game that reads its console
// as UTF-16, little-endian. Terraria's Windows server does: it sets
// Console.InputEncoding to Encoding.Unicode, so a line typed as UTF-8 reaches
// it as meaningless characters and no command is ever recognised.
const ConsoleUTF16LE = "utf-16le"

// ConsoleLine is the bytes to write to a console for line, including the line
// feed, in the encoding the game reads (Plan.ConsoleEncoding). "" is UTF-8.
// An encoding it doesn't know is an error rather than a guess: typing bytes
// the game can't read would look like a game that ignores its console.
func ConsoleLine(encoding, line string) ([]byte, error) {
	switch encoding {
	case "":
		return []byte(line + "\n"), nil
	case ConsoleUTF16LE:
		units := utf16.Encode([]rune(line + "\n"))
		b := make([]byte, 0, 2*len(units))
		for _, u := range units {
			b = append(b, byte(u), byte(u>>8))
		}
		return b, nil
	}
	return nil, fmt.Errorf("unknown console encoding %q", encoding)
}
