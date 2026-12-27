//go:build unix

package artifacts

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/irootkernel/gaori/internal/model"
)

func TestCleanRejectsTopLevelStateFIFOAndRemovesNestedFIFO(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"unit.status.json", "unit.running.json", ".unit.running.lock"} {
		t.Run("state-fifo-"+name, func(t *testing.T) {
			t.Parallel()
			repo := t.TempDir()
			slotDir := filepath.Join(repo, ".gaori", "runs", "scoped", "slot", "artifacts", "test")
			if err := os.MkdirAll(slotDir, 0o755); err != nil {
				t.Fatal(err)
			}
			fifo := filepath.Join(slotDir, name)
			if err := syscall.Mkfifo(fifo, 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := Clean(repo, CleanOptions{Scope: CleanScopeScoped, IncludeIncomplete: true})
			if model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
				t.Fatalf("FIFO state file %q: expected exit 3, got %v", name, err)
			}
			if _, err := os.Lstat(fifo); err != nil {
				t.Fatalf("FIFO state file %q changed: %v", name, err)
			}
		})
	}

	t.Run("standalone lock fifo rejected without blocking", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		runDir := writeCleanupRunPath(t, filepath.Join(repo, ".gaori", "runs", "standalone"), "20260701T000000", map[string]string{"unit.status.json": "done\n"})
		fifo := filepath.Join(runDir, ".unit.running.lock")
		if err := syscall.Mkfifo(fifo, 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := Clean(repo, CleanOptions{Scope: CleanScopeStandalone, IncludeIncomplete: true})
		if model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
			t.Fatalf("standalone FIFO lock: expected exit 3, got %v", err)
		}
		if _, err := os.Lstat(fifo); err != nil {
			t.Fatalf("standalone FIFO lock changed: %v", err)
		}
	})

	t.Run("nested non-state fifo unlinked without blocking", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		runsDir := filepath.Join(repo, ".gaori", "runs", "standalone")
		writeCleanupRun(t, runsDir, "20260701T000000", map[string]string{"unit.status.json": "done\n"})
		fifo := filepath.Join(runsDir, "20260701T000000", "nested.pipe")
		if err := syscall.Mkfifo(fifo, 0o600); err != nil {
			t.Fatal(err)
		}
		res, err := CleanStandalone(repo, time.Date(2026, time.August, 1, 0, 0, 0, 0, time.UTC), false)
		if err != nil {
			t.Fatalf("expected nested FIFO removal to succeed, got %v", err)
		}
		if res.RemovedRuns != 1 || res.RemovedBytes != int64(len("done\n")) {
			t.Fatalf("unexpected cleanup result %+v", res)
		}
	})
}
