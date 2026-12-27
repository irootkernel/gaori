package artifacts

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/irootkernel/gaori/internal/model"
)

func TestParseStandaloneRunTime(t *testing.T) {
	t.Parallel()
	want := time.Date(2026, time.August, 9, 1, 2, 3, 0, time.UTC)
	for _, name := range []string{"20260809T010203", "20260809T010203-001", "20260809T010203-1000"} {
		got, ok := parseStandaloneRunTime(name)
		if !ok || !got.Equal(want) {
			t.Fatalf("parseStandaloneRunTime(%q) = %v, %t, want %v, true", name, got, ok, want)
		}
	}
	for _, name := range []string{
		"", "20260809", "20260809T010203-000", "20260809T010203-01",
		"20260809T010203-0001", "20260809T010203-extra", "20261309T010203",
	} {
		if _, ok := parseStandaloneRunTime(name); ok {
			t.Fatalf("expected %q to be rejected", name)
		}
	}
}

func TestCleanStandaloneSelectsCompletedRunsAndPreservesOtherState(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	runsDir := filepath.Join(repo, ".gaori", "runs", "standalone")
	writeCleanupRun(t, runsDir, "20260801T000000", map[string]string{
		"unit.status.json":  "status\n",
		"unit.raw.log":      "raw\n",
		"excerpts/F001.log": "failure\n",
	})
	writeCleanupRun(t, runsDir, "20260801T000000-001", map[string]string{
		"adhoc.status.json": "done\n",
	})
	writeCleanupRun(t, runsDir, "20260802T000000", map[string]string{
		"unit.status.json": "cutoff\n",
	})
	writeCleanupRun(t, runsDir, "20260803T000000", map[string]string{
		"unit.status.json": "recent\n",
	})
	writeCleanupRun(t, runsDir, "20260701T000000", map[string]string{
		"unit.raw.log": "incomplete\n",
	})
	writeCleanupRun(t, runsDir, "manual-backup", map[string]string{
		"unit.status.json": "unknown\n",
	})
	if err := os.MkdirAll(filepath.Join(repo, ".gaori", "runs", "scoped", "parent", "artifacts", "test"), 0o755); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(repo, ".gaori", "tester.yaml")
	if err := os.WriteFile(configPath, []byte("version: 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cutoff := time.Date(2026, time.August, 2, 0, 0, 0, 0, time.UTC)
	dryResult, err := CleanStandalone(repo, cutoff, true)
	if err != nil {
		t.Fatal(err)
	}
	const selectedBytes = int64(len("status\n") + len("raw\n") + len("failure\n") + len("done\n"))
	if dryResult != (CleanupResult{DryRun: true, SelectedRuns: 2, SelectedBytes: selectedBytes, SkippedRuns: 4}) {
		t.Fatalf("unexpected dry-run result %+v", dryResult)
	}
	if _, err := os.Stat(filepath.Join(runsDir, "20260801T000000")); err != nil {
		t.Fatalf("dry-run removed selected evidence: %v", err)
	}

	result, err := CleanStandalone(repo, cutoff, false)
	if err != nil {
		t.Fatal(err)
	}
	if result != (CleanupResult{SelectedRuns: 2, SelectedBytes: selectedBytes, RemovedRuns: 2, RemovedBytes: selectedBytes, SkippedRuns: 4}) {
		t.Fatalf("unexpected cleanup result %+v", result)
	}
	for _, name := range []string{"20260801T000000", "20260801T000000-001"} {
		if _, err := os.Stat(filepath.Join(runsDir, name)); !os.IsNotExist(err) {
			t.Fatalf("selected run %q remains, stat error=%v", name, err)
		}
	}
	for _, name := range []string{"20260802T000000", "20260803T000000", "20260701T000000", "manual-backup"} {
		if _, err := os.Stat(filepath.Join(runsDir, name)); err != nil {
			t.Fatalf("preserved run %q is missing: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(repo, ".gaori", "runs", "scoped", "parent")); err != nil {
		t.Fatalf("scoped evidence was removed: %v", err)
	}
	if _, err := os.Stat(configPath); err != nil {
		t.Fatalf("config was removed: %v", err)
	}
}

func TestCleanStandaloneMissingTreeIsEmptySuccess(t *testing.T) {
	t.Parallel()
	result, err := CleanStandalone(t.TempDir(), time.Now().UTC(), false)
	if err != nil {
		t.Fatal(err)
	}
	if result != (CleanupResult{}) {
		t.Fatalf("unexpected cleanup result %+v", result)
	}
}

func TestCleanStandaloneRejectsUnsafeTargetsBeforeDeletion(t *testing.T) {
	t.Parallel()
	t.Run("run symlink", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		runsDir := filepath.Join(repo, ".gaori", "runs", "standalone")
		if err := os.MkdirAll(runsDir, 0o755); err != nil {
			t.Fatal(err)
		}
		external := t.TempDir()
		externalStatus := filepath.Join(external, "unit.status.json")
		if err := os.WriteFile(externalStatus, []byte("outside\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(external, filepath.Join(runsDir, "20260801T000000")); err != nil {
			t.Fatal(err)
		}
		_, err := CleanStandalone(repo, time.Date(2026, time.August, 2, 0, 0, 0, 0, time.UTC), false)
		if model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
			t.Fatalf("expected artifact error, got %v", err)
		}
		if _, err := os.Stat(externalStatus); err != nil {
			t.Fatalf("external target changed: %v", err)
		}
	})

	t.Run("nested symlink unlinked without touching external target", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		runsDir := filepath.Join(repo, ".gaori", "runs", "standalone")
		writeCleanupRun(t, runsDir, "20260701T000000", map[string]string{"unit.status.json": "safe\n"})
		runWithLink := filepath.Join(runsDir, "20260702T000000")
		writeCleanupRun(t, runsDir, "20260702T000000", map[string]string{"unit.status.json": "link\n"})
		externalDir := t.TempDir()
		externalFile := filepath.Join(externalDir, "outside.log")
		if err := os.WriteFile(externalFile, []byte("outside\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(externalFile, filepath.Join(runWithLink, "linked.log")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(externalDir, filepath.Join(runWithLink, "linked-dir")); err != nil {
			t.Fatal(err)
		}
		result, err := CleanStandalone(repo, time.Date(2026, time.August, 2, 0, 0, 0, 0, time.UTC), false)
		if err != nil {
			t.Fatalf("expected nested symlink removal to succeed, got %v", err)
		}
		wantBytes := int64(len("safe\n") + len("link\n"))
		if result != (CleanupResult{SelectedRuns: 2, SelectedBytes: wantBytes, RemovedRuns: 2, RemovedBytes: wantBytes}) {
			t.Fatalf("unexpected cleanup result %+v", result)
		}
		for _, name := range []string{"20260701T000000", "20260702T000000"} {
			if _, err := os.Stat(filepath.Join(runsDir, name)); !os.IsNotExist(err) {
				t.Fatalf("run %q remains, stat err=%v", name, err)
			}
		}
		if data, err := os.ReadFile(externalFile); err != nil || string(data) != "outside\n" {
			t.Fatalf("external target changed: %q, err=%v", data, err)
		}
	})

	t.Run("valid run name is a file", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		runsDir := filepath.Join(repo, ".gaori", "runs", "standalone")
		if err := os.MkdirAll(runsDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(runsDir, "20260801T000000"), []byte("not a run directory\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := CleanStandalone(repo, time.Date(2026, time.August, 2, 0, 0, 0, 0, time.UTC), false)
		if model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
			t.Fatalf("expected artifact error, got %v", err)
		}
	})
}

func TestCleanStandaloneContainsGaoriSymlinks(t *testing.T) {
	t.Parallel()
	t.Run("internal", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		localState := filepath.Join(repo, "local-state")
		runsDir := filepath.Join(localState, "runs", "standalone")
		writeCleanupRun(t, runsDir, "20260801T000000", map[string]string{"unit.status.json": "done\n"})
		if err := os.Symlink(localState, filepath.Join(repo, ".gaori")); err != nil {
			t.Fatal(err)
		}
		result, err := CleanStandalone(repo, time.Date(2026, time.August, 2, 0, 0, 0, 0, time.UTC), false)
		if err != nil {
			t.Fatal(err)
		}
		if result.RemovedRuns != 1 {
			t.Fatalf("unexpected cleanup result %+v", result)
		}
	})

	t.Run("external", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		external := t.TempDir()
		runsDir := filepath.Join(external, "runs", "standalone")
		writeCleanupRun(t, runsDir, "20260801T000000", map[string]string{"unit.status.json": "outside\n"})
		if err := os.Symlink(external, filepath.Join(repo, ".gaori")); err != nil {
			t.Fatal(err)
		}
		_, err := CleanStandalone(repo, time.Date(2026, time.August, 2, 0, 0, 0, 0, time.UTC), false)
		if model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
			t.Fatalf("expected artifact error, got %v", err)
		}
		if _, err := os.Stat(filepath.Join(runsDir, "20260801T000000")); err != nil {
			t.Fatalf("external evidence changed: %v", err)
		}
	})
}

func TestCleanStandaloneExcludesHiddenTempFilesFromCompletion(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	runsDir := filepath.Join(repo, ".gaori", "runs", "standalone")
	// Incomplete run containing only hidden temporary files (never a real status artifact).
	writeCleanupRun(t, runsDir, "20260701T000000", map[string]string{
		"unit.raw.log":                           "raw\n",
		"unit.summary.md":                        "md\n",
		"unit.summary.json":                      "{}\n",
		".unit.status.json.tmp-0123456789abcdef": "partial\n",
		".unit.status.json":                      "hidden\n",
	})
	// Completed run containing a valid status artifact alongside stray hidden temp files.
	writeCleanupRun(t, runsDir, "20260702T000000", map[string]string{
		"unit.status.json":                        "done\n",
		".unit.summary.json.tmp-0123456789abcdef": "stray\n",
		"excerpts/.F001.log.tmp-0123456789abcdef": "stray-ex\n",
	})

	cutoff := time.Date(2026, time.August, 1, 0, 0, 0, 0, time.UTC)
	result, err := CleanStandalone(repo, cutoff, false)
	if err != nil {
		t.Fatal(err)
	}
	if result.RemovedRuns != 1 || result.SkippedRuns != 1 {
		t.Fatalf("expected 1 removed and 1 skipped run, got %+v", result)
	}
	if _, err := os.Stat(filepath.Join(runsDir, "20260701T000000")); err != nil {
		t.Fatalf("incomplete run with hidden temp files should be preserved: %v", err)
	}
	if _, err := os.Stat(filepath.Join(runsDir, "20260702T000000")); !os.IsNotExist(err) {
		t.Fatalf("completed run should be removed, stat err=%v", err)
	}
}

func TestCleanScopesRunIDIncompleteAndLockProtection(t *testing.T) {
	t.Parallel()

	t.Run("unrecognized top-level standalone symlink fails closed", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		runsDir := filepath.Join(repo, ".gaori", "runs", "standalone")
		writeCleanupRun(t, runsDir, "20260701T000000", map[string]string{"unit.status.json": "done\n"})
		external := t.TempDir()
		if err := os.Symlink(external, filepath.Join(runsDir, "latest")); err != nil {
			t.Fatal(err)
		}
		_, err := Clean(repo, CleanOptions{Scope: CleanScopeStandalone})
		if model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
			t.Fatalf("expected artifact error for top-level symlink, got %v", err)
		}
		if _, err := os.Stat(filepath.Join(runsDir, "20260701T000000")); err != nil {
			t.Fatalf("preflight allowed partial deletion: %v", err)
		}
	})

	t.Run("redirected scope root symlink fails closed", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		standaloneDir := filepath.Join(repo, ".gaori", "runs", "standalone")
		liveRun := writeCleanupRunPath(t, standaloneDir, "20260701T000000", map[string]string{"unit.status.json": "keep\n"})
		scopedLink := filepath.Join(repo, ".gaori", "runs", "scoped")
		if err := os.Symlink(standaloneDir, scopedLink); err != nil {
			t.Fatal(err)
		}
		_, err := Clean(repo, CleanOptions{Scope: CleanScopeScoped})
		if model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
			t.Fatalf("expected artifact error for redirected scoped root symlink, got %v", err)
		}
		if _, err := os.Stat(liveRun); err != nil {
			t.Fatalf("standalone run removed through redirected scoped symlink: %v", err)
		}
	})

	t.Run("redirected runs root symlink fails closed", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		alt := filepath.Join(repo, "alt-runs")
		writeCleanupRun(t, filepath.Join(alt, "standalone"), "20260701T000000", map[string]string{"unit.status.json": "keep\n"})
		if err := os.MkdirAll(filepath.Join(repo, ".gaori"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(alt, filepath.Join(repo, ".gaori", "runs")); err != nil {
			t.Fatal(err)
		}
		_, err := Clean(repo, CleanOptions{Scope: CleanScopeStandalone})
		if model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
			t.Fatalf("expected artifact error for redirected runs root symlink, got %v", err)
		}
		if _, err := os.Stat(filepath.Join(alt, "standalone", "20260701T000000")); err != nil {
			t.Fatalf("target run removed through redirected runs symlink: %v", err)
		}
	})

	t.Run("standalone lock symlink fails closed", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		standaloneDir := filepath.Join(repo, ".gaori", "runs", "standalone")
		runDir := writeCleanupRunPath(t, standaloneDir, "20260701T000000", map[string]string{"unit.status.json": "done\n"})
		outside := filepath.Join(t.TempDir(), "lock")
		if err := os.WriteFile(outside, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(runDir, ".unit.running.lock")); err != nil {
			t.Fatal(err)
		}
		_, err := Clean(repo, CleanOptions{Scope: CleanScopeStandalone})
		if model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
			t.Fatalf("expected artifact error for standalone lock symlink, got %v", err)
		}
		if _, err := os.Stat(runDir); err != nil {
			t.Fatalf("run with symlinked lock removed: %v", err)
		}
	})

	t.Run("validation rejects unsupported scope run-id and age combinations", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		for _, tc := range []struct {
			name string
			opts CleanOptions
		}{
			{name: "unknown scope", opts: CleanOptions{Scope: "bogus"}},
			{name: "run-id default scope", opts: CleanOptions{RunID: "slot"}},
			{name: "run-id standalone scope", opts: CleanOptions{Scope: CleanScopeStandalone, RunID: "slot"}},
			{name: "invalid run-id", opts: CleanOptions{Scope: CleanScopeScoped, RunID: "bad.id"}},
			{name: "cutoff scoped", opts: CleanOptions{Scope: CleanScopeScoped, HasCutoff: true}},
			{name: "cutoff all", opts: CleanOptions{Scope: CleanScopeAll, HasCutoff: true}},
		} {
			if _, err := Clean(repo, tc.opts); model.ExitCodeFor(err) != int(model.ExitCodeConfigError) {
				t.Errorf("%s: expected config error, got %v", tc.name, err)
			}
		}
	})

	t.Run("scoped and all scopes with run-id and absent trees", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		standaloneDir := filepath.Join(repo, ".gaori", "runs", "standalone")
		writeCleanupRun(t, standaloneDir, "20260701T000000", map[string]string{"unit.status.json": "s\n"})

		// Absent scoped tree must not suppress standalone cleanup under --scope all.
		dryMissingScoped, err := Clean(repo, CleanOptions{Scope: CleanScopeAll, DryRun: true})
		if err != nil {
			t.Fatal(err)
		}
		if dryMissingScoped != (CleanupResult{DryRun: true, SelectedRuns: 1, SelectedBytes: 2}) {
			t.Fatalf("scope all with missing scoped dir = %+v", dryMissingScoped)
		}

		// Absent targeted run-id under --scope all also leaves standalone eligible.
		scopedRoot := filepath.Join(repo, ".gaori", "runs", "scoped")
		writeCleanupRun(t, scopedRoot, "slot-a/artifacts/test", map[string]string{"unit.status.json": "a\n"})
		writeCleanupRun(t, scopedRoot, "slot-b/artifacts/test", map[string]string{"unit.status.json": "b\n"})
		writeCleanupRun(t, scopedRoot, "bad.dir/artifacts/test", map[string]string{"unit.status.json": "bad\n"})
		if err := os.MkdirAll(filepath.Join(scopedRoot, "empty-slot", "artifacts"), 0o755); err != nil {
			t.Fatal(err)
		}

		dryMissingRunID, err := Clean(repo, CleanOptions{Scope: CleanScopeAll, RunID: "missing", DryRun: true})
		if err != nil {
			t.Fatal(err)
		}
		if dryMissingRunID != (CleanupResult{DryRun: true, SelectedRuns: 1, SelectedBytes: 2}) {
			t.Fatalf("scope all with missing run-id = %+v", dryMissingRunID)
		}

		// --scope scoped skips unrecognized bad.dir and missing artifacts/test empty-slot.
		dryScoped, err := Clean(repo, CleanOptions{Scope: CleanScopeScoped, DryRun: true})
		if err != nil {
			t.Fatal(err)
		}
		if dryScoped != (CleanupResult{DryRun: true, SelectedRuns: 2, SelectedBytes: 4, SkippedRuns: 2}) {
			t.Fatalf("scope scoped dry-run = %+v", dryScoped)
		}

		// --scope all --run-id slot-a removes standalone + full slot-a dir, preserving slot-b, bad.dir, and empty-slot.
		res, err := Clean(repo, CleanOptions{Scope: CleanScopeAll, RunID: "slot-a"})
		if err != nil {
			t.Fatal(err)
		}
		if res != (CleanupResult{SelectedRuns: 2, SelectedBytes: 4, RemovedRuns: 2, RemovedBytes: 4}) {
			t.Fatalf("scope all --run-id slot-a = %+v", res)
		}
		for _, removed := range []string{
			filepath.Join(standaloneDir, "20260701T000000"),
			filepath.Join(scopedRoot, "slot-a"),
		} {
			if _, err := os.Stat(removed); !os.IsNotExist(err) {
				t.Fatalf("expected %q removed, err=%v", removed, err)
			}
		}
		for _, kept := range []string{
			filepath.Join(scopedRoot, "slot-b"),
			filepath.Join(scopedRoot, "bad.dir"),
			filepath.Join(scopedRoot, "empty-slot"),
		} {
			if _, err := os.Stat(kept); err != nil {
				t.Fatalf("expected %q preserved, err=%v", kept, err)
			}
		}

		// --include-incomplete removes empty-slot (missing artifacts/test).
		inc, err := Clean(repo, CleanOptions{Scope: CleanScopeScoped, IncludeIncomplete: true})
		if err != nil {
			t.Fatal(err)
		}
		if inc.RemovedRuns != 2 || inc.SkippedRuns != 1 {
			t.Fatalf("scope scoped --include-incomplete = %+v", inc)
		}
	})

	t.Run("scoped structural symlinks and state-file symlinks fail closed", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name  string
			setup func(t *testing.T, repo, external string)
		}{
			{
				name: "artifacts symlink",
				setup: func(t *testing.T, repo, external string) {
					slot := filepath.Join(repo, ".gaori", "runs", "scoped", "slot")
					if err := os.MkdirAll(slot, 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(external, filepath.Join(slot, "artifacts")); err != nil {
						t.Fatal(err)
					}
				},
			},
			{
				name: "artifacts/test symlink",
				setup: func(t *testing.T, repo, external string) {
					artifactsDir := filepath.Join(repo, ".gaori", "runs", "scoped", "slot", "artifacts")
					if err := os.MkdirAll(artifactsDir, 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(external, filepath.Join(artifactsDir, "test")); err != nil {
						t.Fatal(err)
					}
				},
			},
			{
				name: "status symlink",
				setup: func(t *testing.T, repo, external string) {
					target := filepath.Join(external, "status.json")
					if err := os.WriteFile(target, []byte("{}"), 0o644); err != nil {
						t.Fatal(err)
					}
					testDir := filepath.Join(repo, ".gaori", "runs", "scoped", "slot", "artifacts", "test")
					if err := os.MkdirAll(testDir, 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(target, filepath.Join(testDir, "unit.status.json")); err != nil {
						t.Fatal(err)
					}
				},
			},
			{
				name: "running marker symlink",
				setup: func(t *testing.T, repo, external string) {
					target := filepath.Join(external, "running.json")
					if err := os.WriteFile(target, []byte("{}"), 0o644); err != nil {
						t.Fatal(err)
					}
					testDir := filepath.Join(repo, ".gaori", "runs", "scoped", "slot", "artifacts", "test")
					if err := os.MkdirAll(testDir, 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(target, filepath.Join(testDir, "unit.running.json")); err != nil {
						t.Fatal(err)
					}
				},
			},
			{
				name: "lock symlink",
				setup: func(t *testing.T, repo, external string) {
					target := filepath.Join(external, "lock")
					if err := os.WriteFile(target, nil, 0o644); err != nil {
						t.Fatal(err)
					}
					testDir := filepath.Join(repo, ".gaori", "runs", "scoped", "slot", "artifacts", "test")
					if err := os.MkdirAll(testDir, 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(target, filepath.Join(testDir, ".unit.running.lock")); err != nil {
						t.Fatal(err)
					}
				},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				repo := t.TempDir()
				external := t.TempDir()
				// Healthy sibling must survive preflight failure.
				writeCleanupRun(t, filepath.Join(repo, ".gaori", "runs", "scoped"), "aaa-safe/artifacts/test", map[string]string{"unit.status.json": "ok\n"})
				tc.setup(t, repo, external)
				_, err := Clean(repo, CleanOptions{Scope: CleanScopeScoped, IncludeIncomplete: true})
				if model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
					t.Fatalf("%s: expected exit 3, got %v", tc.name, err)
				}
				if _, err := os.Stat(filepath.Join(repo, ".gaori", "runs", "scoped", "aaa-safe")); err != nil {
					t.Fatalf("preflight allowed partial deletion: %v", err)
				}
			})
		}
	})

	t.Run("mixed states and advisory lock protection", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		scopedRoot := filepath.Join(repo, ".gaori", "runs", "scoped")

		// Mixed completed + unlocked abandoned slot.
		writeCleanupRun(t, scopedRoot, "mixed/artifacts/test", map[string]string{
			"unit.status.json":  `{"attempt_id":"a1"}`,
			"lint.running.json": `{"attempt_id":"l1"}`,
		})
		// Rerun with newer unlocked marker alongside older status.
		writeCleanupRun(t, scopedRoot, "rerun/artifacts/test", map[string]string{
			"unit.status.json":  `{"attempt_id":"old"}`,
			"unit.running.json": `{"attempt_id":"new"}`,
		})
		// Malformed running marker alongside status.
		writeCleanupRun(t, scopedRoot, "malformed/artifacts/test", map[string]string{
			"unit.status.json":  `{"attempt_id":"a1"}`,
			"unit.running.json": `{not json`,
		})
		// Terminal superseded marker (matching attempt_id).
		writeCleanupRun(t, scopedRoot, "terminal/artifacts/test", map[string]string{
			"unit.status.json":  `{"attempt_id":"same"}`,
			"unit.running.json": `{"attempt_id":"same"}`,
		})
		// Completed run with persistent .unit.running.lock only.
		writeCleanupRun(t, scopedRoot, "locked-done/artifacts/test", map[string]string{
			"unit.status.json":   `{"attempt_id":"done"}`,
			".unit.running.lock": "",
		})

		// Default clean selects only terminal + locked-done (skipping mixed, rerun, malformed).
		dryDefault, err := cleanWithLocker(repo, CleanOptions{Scope: CleanScopeScoped, DryRun: true}, func(*os.File, bool) (advisoryLockOutcome, error) {
			return advisoryLockAcquired, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if dryDefault.SelectedRuns != 2 || dryDefault.SkippedRuns != 3 {
			t.Fatalf("default dry-run = %+v, want 2 selected / 3 skipped", dryDefault)
		}

		// With advisoryLockUnsupported:
		// - non-terminal markers (mixed, rerun, malformed) are PROTECTED even with --include-incomplete
		// - terminal marker (terminal) and completed run with lock file only (locked-done) are ALLOWED
		unsupRes, err := cleanWithLocker(repo, CleanOptions{Scope: CleanScopeScoped, IncludeIncomplete: true, DryRun: true}, func(*os.File, bool) (advisoryLockOutcome, error) {
			return advisoryLockUnsupported, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if unsupRes.SelectedRuns != 2 || unsupRes.SkippedRuns != 3 {
			t.Fatalf("unsupported locker dry-run = %+v, want 2 selected / 3 skipped", unsupRes)
		}

		// With advisoryLockContended on .unit.running.lock only, locked-done is PROTECTED even with --include-incomplete.
		contendLockRes, err := cleanWithLocker(repo, CleanOptions{Scope: CleanScopeScoped, RunID: "locked-done", IncludeIncomplete: true}, func(f *os.File, _ bool) (advisoryLockOutcome, error) {
			if filepath.Base(f.Name()) == ".unit.running.lock" {
				return advisoryLockContended, nil
			}
			return advisoryLockAcquired, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if contendLockRes.RemovedRuns != 0 || contendLockRes.SkippedRuns != 1 {
			t.Fatalf("contended lock file = %+v, want 0 removed / 1 skipped", contendLockRes)
		}

		// With advisoryLockContended on unit.running.json, terminal is PROTECTED even with --include-incomplete.
		contendMarkerRes, err := cleanWithLocker(repo, CleanOptions{Scope: CleanScopeScoped, RunID: "terminal", IncludeIncomplete: true}, func(f *os.File, _ bool) (advisoryLockOutcome, error) {
			if filepath.Base(f.Name()) == "unit.running.json" {
				return advisoryLockContended, nil
			}
			return advisoryLockAcquired, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if contendMarkerRes.RemovedRuns != 0 || contendMarkerRes.SkippedRuns != 1 {
			t.Fatalf("contended running marker = %+v, want 0 removed / 1 skipped", contendMarkerRes)
		}

		// With advisoryLockAcquired and --include-incomplete, all 5 are removed.
		allRes, err := cleanWithLocker(repo, CleanOptions{Scope: CleanScopeScoped, IncludeIncomplete: true}, func(*os.File, bool) (advisoryLockOutcome, error) {
			return advisoryLockAcquired, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if allRes.RemovedRuns != 5 || allRes.SkippedRuns != 0 {
			t.Fatalf("acquired --include-incomplete = %+v, want 5 removed / 0 skipped", allRes)
		}
	})
}

func writeCleanupRunPath(t *testing.T, runsDir, name string, files map[string]string) string {
	t.Helper()
	writeCleanupRun(t, runsDir, name, files)
	return filepath.Join(runsDir, name)
}

func writeCleanupRun(t *testing.T, runsDir, name string, files map[string]string) {
	t.Helper()
	runDir := filepath.Join(runsDir, name)
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		path := filepath.Join(runDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
