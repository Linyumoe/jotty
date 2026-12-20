//go:build !windows

package updater

import (
	"os"
	"syscall"
)

// CanRestart reports whether the process can replace itself in place.
func CanRestart() bool { return true }

// Restart re-executes the binary at exe with the original arguments and
// environment. It only returns on failure.
func Restart(exe string) error {
	argv := make([]string, len(os.Args))
	copy(argv, os.Args)
	argv[0] = exe
	return syscall.Exec(exe, argv, os.Environ())
}
