//go:build !darwin && !windows

package secrets

// OS is this computer's secret store: none on this system, so secrets stay
// in the app's files, as before.
func OS(dataDir string) Store { return nil }
