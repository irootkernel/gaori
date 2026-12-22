package testkit

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type recordingTB struct {
	testing.TB
	name        string
	failed      bool
	artifactDir string
	cleanups    []func()
	logs        []string
}

func (r *recordingTB) Helper() {}

func (r *recordingTB) Name() string {
	if r.name != "" {
		return r.name
	}
	return r.TB.Name()
}

func (r *recordingTB) Failed() bool {
	return r.failed
}

func (r *recordingTB) ArtifactDir() string {
	if r.artifactDir != "" {
		return r.artifactDir
	}
	return r.TB.ArtifactDir()
}

func (r *recordingTB) Cleanup(fn func()) {
	r.cleanups = append(r.cleanups, fn)
}

func (r *recordingTB) Logf(format string, args ...any) {
	r.logs = append(r.logs, fmt.Sprintf(format, args...))
}

func (r *recordingTB) Log(args ...any) {
	r.logs = append(r.logs, fmt.Sprint(args...))
}

func (r *recordingTB) runCleanups() {
	for i := len(r.cleanups) - 1; i >= 0; i-- {
		r.cleanups[i]()
	}
}

func writeRunFixtureFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestNewRepoDirPassingRunLeavesZeroResidue(t *testing.T) {
	fallbackRoot := filepath.Join(t.TempDir(), "fallback")
	t.Setenv(fallbackArtifactEnvVar, fallbackRoot)

	var createdRepo string
	t.Run("passing-subtest", func(t *testing.T) {
		createdRepo = NewRepoDir(t)
		writeRunFixtureFile(t, filepath.Join(createdRepo, ".gaori", "runs", "standalone", "20260101T000000Z", "unit.status.json"),
			`{"command_id":"unit","status":"passed","exit_code":0,"extractor_status":"no_match"}`)
		writeRunFixtureFile(t, filepath.Join(createdRepo, ".gaori", "runs", "standalone", "20260101T000000Z", "unit.raw.log"),
			"pass output\n")
	})

	if _, err := os.Stat(createdRepo); !os.IsNotExist(err) {
		t.Fatalf("expected temp repo dir %q to be removed on pass, stat err=%v", createdRepo, err)
	}
	if _, err := os.Stat(fallbackRoot); !os.IsNotExist(err) {
		t.Fatalf("expected fallback dir %q not to be created on pass, stat err=%v", fallbackRoot, err)
	}
}

func TestPreserveRunsOnFailurePassingAndAbsentRunsLeaveZeroResidue(t *testing.T) {
	t.Parallel()

	t.Run("passing run with runs dir", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		writeRunFixtureFile(t, filepath.Join(repo, ".gaori", "runs", "standalone", "run1", "unit.status.json"),
			`{"command_id":"unit","status":"passed","exit_code":0,"extractor_status":"no_match"}`)
		fallbackRoot := filepath.Join(t.TempDir(), "fallback")
		artifactRoot := filepath.Join(t.TempDir(), "artifacts")

		tb := &recordingTB{TB: t, name: "TestPassing", failed: false, artifactDir: artifactRoot}
		opts := preserveOptions{
			useArtifactDir: func() bool { return false },
			artifactDir:    tb.ArtifactDir,
			fallbackEnv:    func() string { return fallbackRoot },
			tempDir:        func() string { return filepath.Join(t.TempDir(), "unused-tmp") },
			now:            func() time.Time { return time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC) },
		}
		preserveRunsOnFailureWithOptions(tb, repo, opts)

		if _, err := os.Stat(fallbackRoot); !os.IsNotExist(err) {
			t.Fatalf("passing run created fallback dir: %v", err)
		}
		if _, err := os.Stat(artifactRoot); !os.IsNotExist(err) {
			t.Fatalf("passing run created artifact dir: %v", err)
		}
		if len(tb.logs) != 0 {
			t.Fatalf("passing run emitted unexpected logs: %v", tb.logs)
		}
	})

	t.Run("failed run without runs dir", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		fallbackRoot := filepath.Join(t.TempDir(), "fallback")

		tb := &recordingTB{TB: t, name: "TestNoRuns", failed: true}
		opts := preserveOptions{
			useArtifactDir: func() bool { return false },
			fallbackEnv:    func() string { return fallbackRoot },
			tempDir:        func() string { return filepath.Join(t.TempDir(), "unused-tmp") },
			now:            func() time.Time { return time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC) },
		}
		preserveRunsOnFailureWithOptions(tb, repo, opts)

		if _, err := os.Stat(fallbackRoot); !os.IsNotExist(err) {
			t.Fatalf("failed run without .gaori/runs created fallback dir: %v", err)
		}
		if len(tb.logs) != 0 {
			t.Fatalf("failed run without .gaori/runs emitted logs: %v", tb.logs)
		}
	})
}

func TestPreserveRunsOnFailureFallbackRoutingAndLogContract(t *testing.T) {
	t.Parallel()

	const rawSentinel = "RAW_LOG_SENTINEL_NEVER_LOG_9f3c2a1b"
	fixedNow := time.Date(2026, 6, 15, 8, 30, 45, 0, time.UTC)

	t.Run("routes to GAORI_TEST_ARTIFACT_DIR and summarizes without raw log", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		runDir := filepath.Join(repo, ".gaori", "runs", "standalone", "20260615T083045Z")
		writeRunFixtureFile(t, filepath.Join(runDir, "unit.status.json"),
			`{"command_id":"unit","status":"failed","exit_code":7,"extractor_status":"precise"}`)
		writeRunFixtureFile(t, filepath.Join(runDir, "broken.status.json"), `{not-json`)
		writeRunFixtureFile(t, filepath.Join(runDir, "unit.raw.log"), rawSentinel+"\nTypeError: boom\n")
		writeRunFixtureFile(t, filepath.Join(runDir, "excerpts", "F001.log"), "redacted excerpt\n")
		writeRunFixtureFile(t, filepath.Join(runDir, "unit.running.json"), `{"attempt_id":"abc","command_id":"unit"}`)

		fallbackRoot := filepath.Join(t.TempDir(), "custom-fallback")
		tb := &recordingTB{TB: t, name: "TestSuite/sub case:1", failed: true}
		opts := preserveOptions{
			useArtifactDir: func() bool { return false },
			fallbackEnv:    func() string { return fallbackRoot },
			tempDir:        func() string { return filepath.Join(t.TempDir(), "unused-tmp") },
			now:            func() time.Time { return fixedNow },
		}
		preserveRunsOnFailureWithOptions(tb, repo, opts)

		entries, err := os.ReadDir(fallbackRoot)
		if err != nil {
			t.Fatalf("read fallback dir: %v", err)
		}
		if len(entries) != 1 || !entries[0].IsDir() {
			t.Fatalf("expected 1 preserved run dir, got %v", entries)
		}
		destName := entries[0].Name()
		if !strings.HasPrefix(destName, "20260615T083045Z-TestSuite-sub-case-1-") {
			t.Fatalf("unexpected preserved dir name %q", destName)
		}
		destDir := filepath.Join(fallbackRoot, destName)

		copiedRaw, err := os.ReadFile(filepath.Join(destDir, "standalone", "20260615T083045Z", "unit.raw.log"))
		if err != nil || !strings.Contains(string(copiedRaw), rawSentinel) {
			t.Fatalf("expected preserved raw.log copy, err=%v content=%q", err, copiedRaw)
		}
		copiedExcerpt, err := os.ReadFile(filepath.Join(destDir, "standalone", "20260615T083045Z", "excerpts", "F001.log"))
		if err != nil || string(copiedExcerpt) != "redacted excerpt\n" {
			t.Fatalf("expected preserved excerpt copy, err=%v content=%q", err, copiedExcerpt)
		}

		if len(tb.logs) != 1 {
			t.Fatalf("expected 1 compact log entry, got %d: %v", len(tb.logs), tb.logs)
		}
		logged := tb.logs[0]
		for _, want := range []string{
			destDir,
			`standalone/20260615T083045Z/unit.status.json: command_id="unit" status="failed" exit_code=7 extractor_status="precise"`,
			`standalone/20260615T083045Z/broken.status.json: parse error`,
			`.running.json: standalone/20260615T083045Z/unit.running.json`,
		} {
			if !strings.Contains(logged, want) {
				t.Fatalf("log missing %q:\n%s", want, logged)
			}
		}
		if strings.Contains(logged, rawSentinel) {
			t.Fatalf("log leaked raw.log contents:\n%s", logged)
		}
	})

	t.Run("routes to default tempDir/gaori-failed-tests when env unset and reports no running marker", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		runDir := filepath.Join(repo, ".gaori", "runs", "scoped", "run-1", "artifacts", "test")
		writeRunFixtureFile(t, filepath.Join(runDir, "smoke.status.json"),
			`{"command_id":"smoke","status":"timed_out","exit_code":124,"extractor_status":"degraded"}`)
		writeRunFixtureFile(t, filepath.Join(runDir, "smoke.raw.log"), rawSentinel+"\n")

		fakeTemp := t.TempDir()
		tb := &recordingTB{TB: t, name: "TestDefaultFallback", failed: true}
		opts := preserveOptions{
			useArtifactDir: func() bool { return false },
			fallbackEnv:    func() string { return "" },
			tempDir:        func() string { return fakeTemp },
			now:            func() time.Time { return fixedNow },
		}
		preserveRunsOnFailureWithOptions(tb, repo, opts)

		defaultRoot := filepath.Join(fakeTemp, defaultFallbackDirName)
		entries, err := os.ReadDir(defaultRoot)
		if err != nil {
			t.Fatalf("read default fallback dir: %v", err)
		}
		if len(entries) != 1 || !entries[0].IsDir() {
			t.Fatalf("expected 1 dir under %s, got %v", defaultRoot, entries)
		}
		if len(tb.logs) != 1 {
			t.Fatalf("expected 1 log entry, got %v", tb.logs)
		}
		logged := tb.logs[0]
		if !strings.Contains(logged, filepath.Join(defaultRoot, entries[0].Name())) {
			t.Fatalf("log missing default fallback path:\n%s", logged)
		}
		if !strings.Contains(logged, `command_id="smoke" status="timed_out" exit_code=124 extractor_status="degraded"`) {
			t.Fatalf("log missing status summary:\n%s", logged)
		}
		if !strings.Contains(logged, ".running.json: none") {
			t.Fatalf("log missing '.running.json: none':\n%s", logged)
		}
		if strings.Contains(logged, rawSentinel) {
			t.Fatalf("log leaked raw.log contents:\n%s", logged)
		}
	})
}

func TestPreserveRunsOnFailureArtifactsFlagRouting(t *testing.T) {
	t.Parallel()

	t.Run("routes into ArtifactDir when test.artifacts is true", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		writeRunFixtureFile(t, filepath.Join(repo, ".gaori", "runs", "standalone", "run1", "unit.status.json"),
			`{"command_id":"unit","status":"failed","exit_code":1,"extractor_status":"precise"}`)
		writeRunFixtureFile(t, filepath.Join(repo, ".gaori", "runs", "standalone", "run1", "unit.raw.log"),
			"RAW_ARTIFACT_SENTINEL_DO_NOT_LOG\n")

		artifactRoot := filepath.Join(t.TempDir(), "t-artifacts")
		fallbackRoot := filepath.Join(t.TempDir(), "should-not-be-used")
		tb := &recordingTB{TB: t, name: "TestArtifactsOn", failed: true, artifactDir: artifactRoot}
		opts := preserveOptions{
			useArtifactDir: func() bool { return true },
			artifactDir:    tb.ArtifactDir,
			fallbackEnv:    func() string { return fallbackRoot },
			tempDir:        func() string { return filepath.Join(t.TempDir(), "unused-tmp") },
			now:            func() time.Time { return time.Date(2026, 6, 15, 8, 30, 45, 0, time.UTC) },
		}
		preserveRunsOnFailureWithOptions(tb, repo, opts)

		if _, err := os.Stat(fallbackRoot); !os.IsNotExist(err) {
			t.Fatalf("expected fallback dir not to be used when -artifacts is active: %v", err)
		}
		entries, err := os.ReadDir(artifactRoot)
		if err != nil {
			t.Fatalf("read artifact dir: %v", err)
		}
		if len(entries) != 1 || !strings.HasPrefix(entries[0].Name(), "gaori-runs-") {
			t.Fatalf("expected gaori-runs-* under %s, got %v", artifactRoot, entries)
		}
		destDir := filepath.Join(artifactRoot, entries[0].Name())
		if _, err := os.Stat(filepath.Join(destDir, "standalone", "run1", "unit.status.json")); err != nil {
			t.Fatalf("expected preserved status.json in artifact dir: %v", err)
		}
		if len(tb.logs) != 1 || !strings.Contains(tb.logs[0], destDir) || strings.Contains(tb.logs[0], "RAW_ARTIFACT_SENTINEL_DO_NOT_LOG") {
			t.Fatalf("unexpected artifact log: %v", tb.logs)
		}
	})

	t.Run("matches live test.artifacts flag state", func(t *testing.T) {
		t.Parallel()
		f := flag.Lookup("test.artifacts")
		wantEnabled := f != nil && f.Value.String() == "true"
		if got := artifactsFlagEnabled(); got != wantEnabled {
			t.Fatalf("artifactsFlagEnabled() = %t, want %t", got, wantEnabled)
		}
		if !wantEnabled {
			return
		}
		repo := t.TempDir()
		writeRunFixtureFile(t, filepath.Join(repo, ".gaori", "runs", "standalone", "live", "unit.status.json"),
			`{"command_id":"unit","status":"failed","exit_code":2,"extractor_status":"partial"}`)
		tb := &recordingTB{TB: t, name: t.Name(), failed: true}
		PreserveRunsOnFailure(tb, repo)
		tb.runCleanups()

		if len(tb.logs) != 1 || !strings.Contains(tb.logs[0], t.ArtifactDir()) {
			t.Fatalf("expected live -artifacts preservation inside %q, got logs: %v", t.ArtifactDir(), tb.logs)
		}
	})
}

func TestPreserveRunsOnFailureSkipsSymlinks(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation requires elevated privileges on Windows")
	}

	externalDir := t.TempDir()
	externalSecret := filepath.Join(externalDir, "secret.txt")
	if err := os.WriteFile(externalSecret, []byte("OUTSIDE_SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	externalSubdir := filepath.Join(externalDir, "nested")
	if err := os.MkdirAll(externalSubdir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(externalSubdir, "leaked.txt"), []byte("LEAKED_DIR"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("skips file and directory symlinks inside runs", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		runDir := filepath.Join(repo, ".gaori", "runs", "standalone", "run1")
		writeRunFixtureFile(t, filepath.Join(runDir, "ok.status.json"),
			`{"command_id":"ok","status":"failed","exit_code":1,"extractor_status":"precise"}`)
		if err := os.Symlink(externalSecret, filepath.Join(runDir, "escape.log")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(externalSubdir, filepath.Join(runDir, "escape-dir")); err != nil {
			t.Fatal(err)
		}

		fallbackRoot := filepath.Join(t.TempDir(), "fallback")
		tb := &recordingTB{TB: t, name: "TestSymlinkInside", failed: true}
		opts := preserveOptions{
			useArtifactDir: func() bool { return false },
			fallbackEnv:    func() string { return fallbackRoot },
			tempDir:        func() string { return filepath.Join(t.TempDir(), "unused-tmp") },
			now:            func() time.Time { return time.Date(2026, 6, 15, 8, 30, 45, 0, time.UTC) },
		}
		preserveRunsOnFailureWithOptions(tb, repo, opts)

		entries, err := os.ReadDir(fallbackRoot)
		if err != nil || len(entries) != 1 {
			t.Fatalf("expected 1 preserved dir, entries=%v err=%v", entries, err)
		}
		destRunDir := filepath.Join(fallbackRoot, entries[0].Name(), "standalone", "run1")
		if _, err := os.Stat(filepath.Join(destRunDir, "ok.status.json")); err != nil {
			t.Fatalf("expected regular status file to be copied: %v", err)
		}
		if _, err := os.Lstat(filepath.Join(destRunDir, "escape.log")); !os.IsNotExist(err) {
			t.Fatalf("file symlink should have been skipped, lstat err=%v", err)
		}
		if _, err := os.Lstat(filepath.Join(destRunDir, "escape-dir")); !os.IsNotExist(err) {
			t.Fatalf("directory symlink should have been skipped, lstat err=%v", err)
		}
	})

	t.Run("refuses symlinked .gaori and symlinked runs directories", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []string{"symlinked-gaori", "symlinked-runs"} {
			t.Run(tc, func(t *testing.T) {
				t.Parallel()
				repo := t.TempDir()
				if tc == "symlinked-gaori" {
					writeRunFixtureFile(t, filepath.Join(externalDir, "runs", "standalone", "run1", "escape.status.json"),
						`{"command_id":"escape","status":"failed","exit_code":1,"extractor_status":"precise"}`)
					if err := os.Symlink(externalDir, filepath.Join(repo, ".gaori")); err != nil {
						t.Fatal(err)
					}
				} else {
					if err := os.MkdirAll(filepath.Join(repo, ".gaori"), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(externalDir, filepath.Join(repo, ".gaori", "runs")); err != nil {
						t.Fatal(err)
					}
				}
				fallbackRoot := filepath.Join(t.TempDir(), "fallback")
				tb := &recordingTB{TB: t, name: "TestSymlinkRoot", failed: true}
				opts := preserveOptions{
					useArtifactDir: func() bool { return false },
					fallbackEnv:    func() string { return fallbackRoot },
					tempDir:        func() string { return filepath.Join(t.TempDir(), "unused-tmp") },
					now:            func() time.Time { return time.Date(2026, 6, 15, 8, 30, 45, 0, time.UTC) },
				}
				preserveRunsOnFailureWithOptions(tb, repo, opts)

				if _, err := os.Stat(fallbackRoot); !os.IsNotExist(err) {
					t.Fatalf("%s should not create fallback dir: %v", tc, err)
				}
				if len(tb.logs) != 0 {
					t.Fatalf("%s emitted unexpected logs: %v", tc, tb.logs)
				}
			})
		}
	})
}

func TestNewRepoDirPreservesOnPublicFailurePath(t *testing.T) {
	if artifactsFlagEnabled() {
		t.Skip("fallback env path is covered when -artifacts is off")
	}
	fallbackRoot := filepath.Join(t.TempDir(), "public-fallback")
	t.Setenv(fallbackArtifactEnvVar, fallbackRoot)

	tb := &recordingTB{TB: t, name: "TestPublicNewRepoDirFailure", failed: true}
	repo := NewRepoDir(tb)
	writeRunFixtureFile(t, filepath.Join(repo, ".gaori", "runs", "standalone", "run1", "unit.status.json"),
		`{"command_id":"unit","status":"failed","exit_code":1,"extractor_status":"precise"}`)
	tb.runCleanups()

	entries, err := os.ReadDir(fallbackRoot)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected 1 preserved dir under %q, entries=%v err=%v", fallbackRoot, entries, err)
	}
	if len(tb.logs) != 1 || !strings.Contains(tb.logs[0], entries[0].Name()) {
		t.Fatalf("expected compact log referencing %q, got %v", entries[0].Name(), tb.logs)
	}
}
