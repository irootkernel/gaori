//go:build unix

package artifacts

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestObservationRejectsFIFOReplacedAfterLstat(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	const name = "unit.status.json"
	filename := filepath.Join(dir, name)
	writeObservationBytes(t, filename, []byte("{}"))
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	info, err := root.Lstat(name)
	if err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(dir, "replacement")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(fifo, filename); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		file, _, err := openCheckedObservationFile(root, name, info)
		if file != nil {
			_ = file.Close()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "is not a regular file") {
			t.Fatalf("open error=%v, want regular-file rejection", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("observation open blocked on a FIFO without a writer")
	}
}
