//go:build unix

package artifacts

import (
	"errors"
	"syscall"
	"testing"
)

func TestClassifyFlockError(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		err         error
		wantOutcome advisoryLockOutcome
		wantErr     error
	}{
		{name: "nil", err: nil, wantOutcome: advisoryLockAcquired},
		{name: "EWOULDBLOCK", err: syscall.EWOULDBLOCK, wantOutcome: advisoryLockContended},
		{name: "EAGAIN", err: syscall.EAGAIN, wantOutcome: advisoryLockContended},
		{name: "ENOTSUP", err: syscall.ENOTSUP, wantOutcome: advisoryLockUnsupported},
		{name: "EOPNOTSUPP", err: syscall.EOPNOTSUPP, wantOutcome: advisoryLockUnsupported},
		{name: "ENOLCK", err: syscall.ENOLCK, wantOutcome: advisoryLockUnsupported},
		{name: "EIO", err: syscall.EIO, wantOutcome: advisoryLockUnknown, wantErr: syscall.EIO},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotOutcome, gotErr := classifyFlockError(tc.err)
			if gotOutcome != tc.wantOutcome {
				t.Fatalf("classifyFlockError(%v) outcome = %v, want %v", tc.err, gotOutcome, tc.wantOutcome)
			}
			if !errors.Is(gotErr, tc.wantErr) {
				t.Fatalf("classifyFlockError(%v) err = %v, want %v", tc.err, gotErr, tc.wantErr)
			}
		})
	}
}
