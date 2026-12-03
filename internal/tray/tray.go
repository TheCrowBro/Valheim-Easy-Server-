// Package tray shows the app's icon in the Windows notification area, with
// a menu of exactly three items: open the control panel, stop all games, and
// quit. There are no entries for single games: the control panel does that.
package tray

import "unicode/utf8"

// Options connect the tray menu to the app.
type Options struct {
	Tooltip    func() string // short status, e.g. "Easy Game Server: 2 games online · 3 playing"
	AnyRunning func() bool   // a game is starting or online: "Stop all games" has something to do
	Open       func()
	StopAll    func()       // stops every game (the app asks first when anyone is playing)
	Quit       func()       // closes the app; running games keep running
	Changes    func(func()) // registers a callback for status changes
}

// MaxTooltipBytes is how much of a tooltip is shown. Windows cuts tooltips
// at 127 characters; counting bytes keeps well inside that whatever the
// characters are.
const MaxTooltipBytes = 120

// CutTooltip shortens s to at most MaxTooltipBytes bytes without splitting a
// character: a cut in the middle of a multi-byte character such as the "·" in
// the tooltip would leave broken text.
func CutTooltip(s string) string {
	if len(s) <= MaxTooltipBytes {
		return s
	}
	cut := MaxTooltipBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}
