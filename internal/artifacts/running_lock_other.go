//go:build !unix

package artifacts

import "os"

const advisoryLockingSupported = false

func defaultTryAdvisoryLock(_ *os.File, _ bool) (advisoryLockOutcome, error) {
	return advisoryLockUnsupported, nil
}

func unlockAdvisoryLock(_ *os.File) {}
