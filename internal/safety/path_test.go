package safety

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestValidateArtifactIdentifier(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"unit", "run-001", "rule_v2", "A1"} {
		if err := ValidateArtifactIdentifier("test id", value); err != nil {
			t.Errorf("expected %q to be valid: %v", value, err)
		}
	}
	for _, value := range []string{"", ".", "..", "../unit", "/tmp/unit", "nested/unit", `nested\unit`, "with space", "규칙"} {
		if err := ValidateArtifactIdentifier("test id", value); err == nil {
			t.Errorf("expected %q to be invalid", value)
		}
	}
}

func TestRemoveFileWithinDoesNotFollowFinalSymlink(t *testing.T) {
	t.Parallel()
	root, outside := t.TempDir(), t.TempDir()
	original := filepath.Join(outside, "original")
	if err := os.WriteFile(original, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "scratch")
	if err := os.Symlink(original, link); err != nil {
		t.Fatal(err)
	}
	if err := RemoveFileWithin(root, link); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Fatalf("link remains: %v", err)
	}
	if err := RemoveFileWithin(root, original); err == nil {
		t.Fatal("removed outside evidence")
	}
	parent := filepath.Join(root, "escape")
	if err := os.Symlink(outside, parent); err != nil {
		t.Fatal(err)
	}
	if err := RemoveFileWithin(root, filepath.Join(parent, "original")); err == nil {
		t.Fatal("removed evidence through an escaping parent")
	}
	got, err := os.ReadFile(original)
	if err != nil || string(got) != "keep" {
		t.Fatalf("outside original changed: %q, %v", got, err)
	}
}

func TestPathOperationsWithinRoot(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dir := filepath.Join(root, "nested")
	path := filepath.Join(dir, "evidence.log")
	if err := MkdirAllWithin(root, dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileWithin(root, path, []byte("evidence\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	data, err := ReadFileWithin(root, path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "evidence\n" {
		t.Fatalf("unexpected content %q", data)
	}
	info, err := StatWithin(root, path)
	if err != nil {
		t.Fatal(err)
	}
	if info.IsDir() || info.Size() != int64(len(data)) {
		t.Fatalf("unexpected file info %+v", info)
	}
	entries, err := ReadDirWithin(root, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "evidence.log" {
		t.Fatalf("unexpected directory entries %+v", entries)
	}
}

func TestMkdirWithinCreatesOnlyNewContainedDirectory(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	parent := filepath.Join(root, "runs")
	if err := os.Mkdir(parent, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(parent, "run-001")
	if err := MkdirWithin(root, target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := MkdirWithin(root, target, 0o755); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("expected existing directory error, got %v", err)
	}
}

func TestOpenFileWithinStreamsToContainedPath(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "nested", "evidence.log")
	if err := MkdirAllWithin(root, filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	file, err := OpenFileWithin(root, path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("partial evidence\n"); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "partial evidence\n" {
		t.Fatalf("unexpected content %q", data)
	}
}

func TestPathOperationsAllowInternalSymlink(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	targetDir := filepath.Join(root, "actual")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	linkDir := filepath.Join(root, "linked")
	if err := os.Symlink(targetDir, linkDir); err != nil {
		t.Fatal(err)
	}
	linkedPath := filepath.Join(linkDir, "inside.log")
	if err := WriteFileWithin(root, linkedPath, []byte("inside\n"), 0o644); err != nil {
		t.Fatalf("expected internal symlink write to succeed: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(targetDir, "inside.log"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "inside\n" {
		t.Fatalf("unexpected content %q", data)
	}
}

func TestPathOperationsRejectSymlinkEscape(t *testing.T) {
	t.Parallel()
	t.Run("directory", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		external := t.TempDir()
		link := filepath.Join(root, "escape")
		if err := os.Symlink(external, link); err != nil {
			t.Fatal(err)
		}
		if err := MkdirAllWithin(root, filepath.Join(link, "nested"), 0o755); err == nil {
			t.Fatal("expected external directory symlink to fail closed")
		}
		if _, err := os.Stat(filepath.Join(external, "nested")); !os.IsNotExist(err) {
			t.Fatalf("expected no external directory, stat error=%v", err)
		}
	})

	t.Run("final file", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		externalPath := filepath.Join(t.TempDir(), "outside.log")
		if err := os.WriteFile(externalPath, []byte("unchanged\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(root, "evidence.log")
		if err := os.Symlink(externalPath, link); err != nil {
			t.Fatal(err)
		}
		if err := WriteFileWithin(root, link, []byte("escaped\n"), 0o644); err == nil {
			t.Fatal("expected external file symlink to fail closed")
		}
		data, err := os.ReadFile(externalPath)
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != "unchanged\n" {
			t.Fatalf("external file was modified: %q", data)
		}
	})

	t.Run("dangling", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		link := filepath.Join(root, "dangling.log")
		if err := os.Symlink(filepath.Join(root, "missing.log"), link); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadFileWithin(root, link); err == nil {
			t.Fatal("expected dangling symlink to fail closed")
		}
	})
}

func TestRemoveAllWithinRemovesContainedTreeAndRejectsFinalSymlink(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	target := filepath.Join(root, "runs", "run-001")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "status.json"), []byte("done\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RemoveAllWithin(root, target); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("contained target remains, stat error=%v", err)
	}

	external := t.TempDir()
	link := filepath.Join(root, "runs", "run-002")
	if err := os.Symlink(external, link); err != nil {
		t.Fatal(err)
	}
	if err := RemoveAllWithin(root, link); err == nil {
		t.Fatal("expected final symlink removal to fail closed")
	}
	if _, err := os.Stat(external); err != nil {
		t.Fatalf("external target changed: %v", err)
	}
}

func TestWriteFileAtomicWithinUsesHiddenTempAndCleansUpOnFault(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dir := filepath.Join(root, "run")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "unit.status.json")
	if err := WriteFileAtomicWithin(root, target, []byte("initial\n"), 0o644); err != nil {
		t.Fatalf("initial atomic write failed: %v", err)
	}
	assertNoHiddenTempFiles(t, dir)

	tempPattern := regexp.MustCompile(`^\.unit\.status\.json\.tmp-[0-9a-f]{16}$`)
	var observedTmp string
	err := writeFileAtomicWithin(root, target, []byte("updated\n"), 0o644, func(tmpRel string) error {
		observedTmp = filepath.Base(tmpRel)
		if !tempPattern.MatchString(observedTmp) {
			t.Errorf("unexpected temp file name %q", observedTmp)
		}
		if filepath.Dir(tmpRel) != "run" {
			t.Errorf("temp file created outside target directory: %q", tmpRel)
		}
		// Destination must still hold the previous complete content before rename.
		prior, err := os.ReadFile(target)
		if err != nil || string(prior) != "initial\n" {
			t.Errorf("destination changed before rename: %q, %v", prior, err)
		}
		staged, err := os.ReadFile(filepath.Join(root, tmpRel))
		if err != nil || string(staged) != "updated\n" {
			t.Errorf("staged temp file content = %q, %v", staged, err)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("second atomic write failed: %v", err)
	}
	if observedTmp == "" {
		t.Fatal("beforeRename hook was not called")
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "updated\n" {
		t.Fatalf("target content after rename = %q, %v", got, err)
	}
	assertNoHiddenTempFiles(t, dir)

	// Fault before rename removes the hidden temp file and leaves destination intact.
	injected := errors.New("injected pre-rename fault")
	err = writeFileAtomicWithin(root, target, []byte("aborted\n"), 0o644, func(string) error {
		return injected
	})
	if !errors.Is(err, injected) {
		t.Fatalf("expected injected fault, got %v", err)
	}
	got, err = os.ReadFile(target)
	if err != nil || string(got) != "updated\n" {
		t.Fatalf("destination changed after aborted write: %q, %v", got, err)
	}
	assertNoHiddenTempFiles(t, dir)

	// Rename failure onto an obstructed directory removes the hidden temp file.
	obstructed := filepath.Join(dir, "blocked.json")
	if err := os.Mkdir(obstructed, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomicWithin(root, obstructed, []byte("blocked\n"), 0o644); err == nil {
		t.Fatal("expected directory obstruction to fail atomic write")
	}
	assertNoHiddenTempFiles(t, dir)

	// Internal parent symlink stays within root and writes atomically.
	actualDir := filepath.Join(root, "actual")
	if err := os.MkdirAll(actualDir, 0o755); err != nil {
		t.Fatal(err)
	}
	linkedDir := filepath.Join(root, "linked")
	if err := os.Symlink(actualDir, linkedDir); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomicWithin(root, filepath.Join(linkedDir, "inside.json"), []byte("ok\n"), 0o644); err != nil {
		t.Fatalf("internal parent symlink atomic write failed: %v", err)
	}
	got, err = os.ReadFile(filepath.Join(actualDir, "inside.json"))
	if err != nil || string(got) != "ok\n" {
		t.Fatalf("internal parent symlink content = %q, %v", got, err)
	}
	assertNoHiddenTempFiles(t, actualDir)
}

func TestWriteFileAtomicWithinRejectsSymlinksAndEscapes(t *testing.T) {
	t.Parallel()
	t.Run("external parent symlink", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		external := t.TempDir()
		linkDir := filepath.Join(root, "escape")
		if err := os.Symlink(external, linkDir); err != nil {
			t.Fatal(err)
		}
		if err := WriteFileAtomicWithin(root, filepath.Join(linkDir, "out.json"), []byte("bad\n"), 0o644); err == nil {
			t.Fatal("expected external parent symlink to fail closed")
		}
		entries, err := os.ReadDir(external)
		if err != nil || len(entries) != 0 {
			t.Fatalf("external dir modified: entries=%d err=%v", len(entries), err)
		}
	})

	t.Run("external final symlink", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		external := filepath.Join(t.TempDir(), "outside.json")
		if err := os.WriteFile(external, []byte("keep\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(root, "unit.status.json")
		if err := os.Symlink(external, link); err != nil {
			t.Fatal(err)
		}
		if err := WriteFileAtomicWithin(root, link, []byte("escaped\n"), 0o644); err == nil {
			t.Fatal("expected external final symlink to fail closed")
		}
		if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("final symlink was replaced or removed: info=%v err=%v", info, err)
		}
		got, err := os.ReadFile(external)
		if err != nil || string(got) != "keep\n" {
			t.Fatalf("external target changed: %q, %v", got, err)
		}
		assertNoHiddenTempFiles(t, root)
	})

	t.Run("dangling final symlink", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		link := filepath.Join(root, "dangling.json")
		if err := os.Symlink(filepath.Join(root, "missing.json"), link); err != nil {
			t.Fatal(err)
		}
		if err := WriteFileAtomicWithin(root, link, []byte("bad\n"), 0o644); err == nil {
			t.Fatal("expected dangling final symlink to fail closed")
		}
		if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("dangling symlink was replaced or removed: info=%v err=%v", info, err)
		}
		assertNoHiddenTempFiles(t, root)
	})

	t.Run("internal final symlink", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		actual := filepath.Join(root, "actual.json")
		if err := os.WriteFile(actual, []byte("keep\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(root, "alias.json")
		if err := os.Symlink(actual, link); err != nil {
			t.Fatal(err)
		}
		if err := WriteFileAtomicWithin(root, link, []byte("overwrite\n"), 0o644); err == nil {
			t.Fatal("expected internal final symlink to fail closed")
		}
		if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("internal final symlink was replaced or removed: info=%v err=%v", info, err)
		}
		got, err := os.ReadFile(actual)
		if err != nil || string(got) != "keep\n" {
			t.Fatalf("internal target changed: %q, %v", got, err)
		}
		assertNoHiddenTempFiles(t, root)
	})

	t.Run("path outside root and root itself", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		if err := WriteFileAtomicWithin(root, filepath.Join(root, "..", "outside.json"), []byte("bad\n"), 0o644); err == nil {
			t.Fatal("expected escaping path to fail closed")
		}
		if err := WriteFileAtomicWithin(root, root, []byte("bad\n"), 0o644); err == nil {
			t.Fatal("expected root path itself to fail closed")
		}
	})
}

func assertNoHiddenTempFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") && strings.Contains(entry.Name(), ".tmp-") {
			t.Fatalf("stray hidden temp file remained in %s: %s", dir, entry.Name())
		}
	}
}
