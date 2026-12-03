package managertest

import "syscall"

// stillActive is the exit code Windows reports for a process that hasn't
// ended (STILL_ACTIVE).
const stillActive = 259

// processAlive asks the process for its exit code. Merely opening it would
// succeed for a server that has ended but whose parent (the app that
// started it) still holds a handle, which is the case after a stop.
func processAlive(pid int) bool {
	h, err := syscall.OpenProcess(syscall.PROCESS_QUERY_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	var code uint32
	if err := syscall.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == stillActive
}
