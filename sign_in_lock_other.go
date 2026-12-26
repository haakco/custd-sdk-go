//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd && !windows

package custd

import (
	"errors"
	"os"
)

func tryLockFile(*os.File) error { return errors.ErrUnsupported }

func lockFileError(err error) error { return err }
