//go:build unix

package e2e

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/irootkernel/gaori/internal/artifacts"
)

func TestBinaryCleanProtectsLiveFlockRuns(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	bin := buildBinary(t, root)
	repo := t.TempDir()

	// 1. Live *.running.json holding LOCK_EX in standalone dir.
	liveStandalone := filepath.Join(repo, ".gaori", "runs", "standalone", "20000101T000000")
	if err := os.MkdirAll(liveStandalone, 0o755); err != nil {
		t.Fatal(err)
	}
	markerPath := filepath.Join(liveStandalone, "unit.running.json")
	if err := os.WriteFile(markerPath, []byte(`{"attempt_id":"live-1"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	markerLock := holdExclusiveFlock(t, markerPath)
	defer func() { _ = markerLock.Close() }()

	// 2. Live scoped summarize holding LOCK_EX on .summary.running.lock with no running marker.
	liveSummarize := filepath.Join(repo, ".gaori", "runs", "scoped", "live-sum", "artifacts", "test")
	if err := os.MkdirAll(liveSummarize, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(liveSummarize, "sum.status.json"), []byte(`{"attempt_id":"prev"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	sumLockPath := filepath.Join(liveSummarize, ".sum.running.lock")
	if err := os.WriteFile(sumLockPath, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	sumLock := holdExclusiveFlock(t, sumLockPath)
	defer func() { _ = sumLock.Close() }()

	// 3. Abandoned (unlocked) standalone run eligible with --include-incomplete.
	abandoned := filepath.Join(repo, ".gaori", "runs", "standalone", "20000102T000000")
	if err := os.MkdirAll(abandoned, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(abandoned, "unit.running.json"), []byte(`{"attempt_id":"dead-1"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	cmd := exec.Command(bin, "--repo", repo, "--json", "clean", "--scope", "all", "--all", "--include-incomplete")
	cmd.Dir = repo
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("clean failed: %v stdout=%s stderr=%s", err, stdout.String(), stderr.String())
	}
	var res artifacts.CleanupResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("decode cleanup json %q: %v", stdout.String(), err)
	}
	if res.RemovedRuns != 1 || res.SkippedRuns != 2 {
		t.Fatalf("expected 1 removed (abandoned) and 2 skipped (live marker + live summarize), got %+v", res)
	}
	if _, err := os.Stat(abandoned); !os.IsNotExist(err) {
		t.Fatalf("abandoned run remains, err=%v", err)
	}
	for _, kept := range []string{liveStandalone, liveSummarize} {
		if _, err := os.Stat(kept); err != nil {
			t.Fatalf("live locked run %q was deleted: %v", kept, err)
		}
	}

	// Releasing both locks makes both runs cleanable.
	_ = markerLock.Close()
	_ = sumLock.Close()
	cmdAfter := exec.Command(bin, "--repo", repo, "--json", "clean", "--scope", "all", "--all", "--include-incomplete")
	cmdAfter.Dir = repo
	out, err := cmdAfter.CombinedOutput()
	if err != nil {
		t.Fatalf("clean after unlock failed: %v output=%s", err, out)
	}
	var after artifacts.CleanupResult
	if err := json.Unmarshal(out, &after); err != nil {
		t.Fatalf("decode after json %q: %v", string(out), err)
	}
	if after.RemovedRuns != 2 || after.SkippedRuns != 0 {
		t.Fatalf("after unlock expected 2 removed, got %+v", after)
	}
}

func holdExclusiveFlock(t *testing.T, path string) *os.File {
	t.Helper()
	f, err := os.OpenFile(path, os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		t.Fatalf("flock %q: %v", path, err)
	}
	return f
}
