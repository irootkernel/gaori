//go:build !unix

package artifacts

import "testing"

func TestObservationNonUnixLockUnsupported(t *testing.T) {
	repo, id, paths := observationFixture(t, true)
	writeObservationMarker(t, paths.RunningMarker, "pending")
	run, err := ObserveRun(repo, id)
	if err != nil || run.Liveness != "unknown" {
		t.Fatalf("run=%+v err=%v", run, err)
	}
}
