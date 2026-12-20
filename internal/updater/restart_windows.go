//go:build windows

package updater

// CanRestart reports whether the process can replace itself in place.
func CanRestart() bool { return false }

// Restart is not supported on Windows: a running executable cannot be
// re-executed in place. The admin page disables the one-click update there.
func Restart(string) error { return ErrUnsupportedPlatform }
