//go:build !windows

package managertest

import (
	"os"
	"syscall"
)

// processAlive: a signal 0 asks whether the process exists without sending
// anything. The servers the upgrade test looks at are children of an app
// that is running, which reaps them when they end, or of init once it has
// quit, so an ended one is never left as a zombie that still answers.
func processAlive(pid int) bool {
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return p.Signal(syscall.Signal(0)) == nil
}
