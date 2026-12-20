//go:build unix

package instance

import (
	"errors"
	"math"
	"os"
	"syscall"
)

func tryLockFile(f *os.File) error {
	fd := f.Fd()
	if fd > math.MaxInt {
		return errors.New("lock file descriptor out of range")
	}
	err := syscall.Flock(int(fd), syscall.LOCK_EX|syscall.LOCK_NB)
	if err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return ErrAlreadyRunning
		}
		return err
	}
	return nil
}

func unlockFile(f *os.File) error {
	fd := f.Fd()
	if fd > math.MaxInt {
		return nil
	}
	return syscall.Flock(int(fd), syscall.LOCK_UN)
}
