//go:build unix

package artifacts

import (
	"errors"
	"os"
	"syscall"
)

const advisoryLockingSupported = true

func defaultTryAdvisoryLock(file *os.File, exclusive bool) (advisoryLockOutcome, error) {
	rawConn, err := file.SyscallConn()
	if err != nil {
		return advisoryLockUnknown, err
	}
	how := syscall.LOCK_SH | syscall.LOCK_NB
	if exclusive {
		how = syscall.LOCK_EX | syscall.LOCK_NB
	}
	var flockErr error
	ctrlErr := rawConn.Control(func(fd uintptr) {
		for {
			flockErr = syscall.Flock(int(fd), how)
			if !errors.Is(flockErr, syscall.EINTR) {
				return
			}
		}
	})
	if ctrlErr != nil {
		return advisoryLockUnknown, ctrlErr
	}
	return classifyFlockError(flockErr)
}

func classifyFlockError(flockErr error) (advisoryLockOutcome, error) {
	if flockErr == nil {
		return advisoryLockAcquired, nil
	}
	if errors.Is(flockErr, syscall.EWOULDBLOCK) || errors.Is(flockErr, syscall.EAGAIN) {
		return advisoryLockContended, nil
	}
	if errors.Is(flockErr, syscall.ENOTSUP) || errors.Is(flockErr, syscall.EOPNOTSUPP) || errors.Is(flockErr, syscall.ENOLCK) {
		return advisoryLockUnsupported, nil
	}
	return advisoryLockUnknown, flockErr
}

func unlockAdvisoryLock(file *os.File) {
	if file == nil {
		return
	}
	rawConn, err := file.SyscallConn()
	if err != nil {
		return
	}
	_ = rawConn.Control(func(fd uintptr) {
		for {
			if err := syscall.Flock(int(fd), syscall.LOCK_UN); !errors.Is(err, syscall.EINTR) {
				return
			}
		}
	})
}
