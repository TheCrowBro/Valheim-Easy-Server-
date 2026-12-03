//go:build windows

package tray

import (
	_ "embed"
	"sync"

	"fyne.io/systray"
)

//go:embed icon.ico
var iconICO []byte

// Run shows the tray icon and runs its message loop. Call it from the main
// goroutine: the systray package locks it to the main OS thread, which is
// the thread that must create the tray window and receive its messages.
func Run(o Options, done <-chan struct{}) {
	systray.Run(func() { ready(o, done) }, func() {})
}

func ready(o Options, done <-chan struct{}) {
	systray.SetIcon(iconICO)
	systray.SetTitle("Easy Game Server")
	systray.SetTooltip("Easy Game Server")
	systray.SetOnTapped(func() { go o.Open() }) // left click opens the control panel

	// Exactly these three items (the owner's decision): no entry per game
	// and no Sleep entry; the control panel has those.
	open := systray.AddMenuItem("Open the control panel", "")
	stopAll := systray.AddMenuItem("Stop all games", "Saves each game, then stops it")
	quit := systray.AddMenuItem("Quit", "Closes the app. Games that are running keep running")

	var mu sync.Mutex
	refresh := func() {
		mu.Lock()
		defer mu.Unlock()
		systray.SetTooltip(CutTooltip(o.Tooltip()))
		if o.AnyRunning() {
			stopAll.Enable()
		} else {
			stopAll.Disable()
		}
	}
	refresh()
	o.Changes(refresh)

	go func() {
		for {
			select {
			case <-open.ClickedCh:
				o.Open()
			case <-stopAll.ClickedCh:
				o.StopAll()
			case <-quit.ClickedCh:
				o.Quit()
			case <-done:
				systray.Quit()
				return
			}
		}
	}()
}
