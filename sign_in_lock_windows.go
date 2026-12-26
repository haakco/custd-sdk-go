package custd

import (
	"errors"
	"math"
	"os"

	"golang.org/x/sys/windows"
)

func tryLockFile(file *os.File) error {
	const flags = windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY
	return windows.LockFileEx(windows.Handle(file.Fd()), flags, 0, math.MaxUint32, math.MaxUint32, new(windows.Overlapped))
}

// lockFileError also counts a sharing violation as held: Node.js locks by opening the file for
// itself alone.
func lockFileError(err error) error {
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) || errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
		return errCredentialLockHeld
	}
	return err
}
