//go:build windows

package instance

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// Lock a 1-byte sentinel past the JSON metadata region so a secondary process
// can read Metadata from offset 0 without hitting a Windows range-lock read conflict.
const winLockSentinelOffset = 0x7FFF0000

func tryLockFile(f *os.File) error {
	var ov windows.Overlapped
	ov.Offset = winLockSentinelOffset
	err := windows.LockFileEx(
		windows.Handle(f.Fd()),
		windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
		0,
		1,
		0,
		&ov,
	)
	if err != nil {
		if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
			return ErrAlreadyRunning
		}
		return err
	}
	return nil
}

func unlockFile(f *os.File) error {
	var ov windows.Overlapped
	ov.Offset = winLockSentinelOffset
	return windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, &ov)
}
