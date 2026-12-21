package artifacts

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irootkernel/gaori/internal/model"
	"github.com/irootkernel/gaori/internal/safety"
)

func TestRunningMarkerRedactionAndBounds(t *testing.T) {
	t.Parallel()
	redactor, err := safety.NewRedactor([]model.RedactionPattern{
		{Name: "secret", Regex: `secret_[A-Za-z0-9]+`, Replace: "<redacted>"},
	})
	if err != nil {
		t.Fatal(err)
	}
	started := time.Date(2026, 12, 5, 15, 30, 0, 123000000, time.FixedZone("KST", 9*3600))
	dirty := true
	prepared, data, err := PrepareRunningMarker(model.RunningMarker{
		AttemptID:   "550e8400-e29b-41d4-a716-446655440000",
		CommandID:   "unit-secret_abc123",
		Tags:        []string{"z-tag", "secret_xyz", "a-tag", "secret_xyz"},
		Mode:        model.RunModeConfigured,
		StartedAt:   started,
		TimeoutSec:  600,
		GitRevision: strings.Repeat("a", 40),
		GitDirty:    &dirty,
	}, redactor)
	if err != nil {
		t.Fatalf("PrepareRunningMarker: %v", err)
	}
	if prepared.CommandID != "unit-<redacted>" {
		t.Fatalf("redacted command_id = %q", prepared.CommandID)
	}
	if !slices.Equal(prepared.Tags, []string{"<redacted>", "a-tag", "z-tag"}) {
		t.Fatalf("redacted tags = %v", prepared.Tags)
	}
	if !prepared.StartedAt.Equal(started.UTC()) || prepared.StartedAt.Location() != time.UTC {
		t.Fatalf("started_at = %v, want UTC %v", prepared.StartedAt, started.UTC())
	}
	rawJSON := string(data)
	for _, forbidden := range []string{"secret_abc123", "secret_xyz", "invocation_id", "command_argv", "eta", "estimated"} {
		if strings.Contains(rawJSON, forbidden) {
			t.Fatalf("running marker JSON unexpectedly contained %q:\n%s", forbidden, rawJSON)
		}
	}

	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal marker: %v", err)
	}
	wantKeys := []string{"attempt_id", "command_id", "git_dirty", "git_revision", "mode", "started_at", "tags", "timeout_sec"}
	gotKeys := make([]string, 0, len(decoded))
	for key := range decoded {
		gotKeys = append(gotKeys, key)
	}
	slices.Sort(gotKeys)
	if !slices.Equal(gotKeys, wantKeys) {
		t.Fatalf("marker keys = %v, want %v", gotKeys, wantKeys)
	}

	// Enforce bounded size <= safety.MaxRunningMarkerBytes.
	oversizedTags := make([]string, 0, 2000)
	for i := range 2000 {
		oversizedTags = append(oversizedTags, fmt.Sprintf("tag-%05d-%s", i, strings.Repeat("t", 40)))
	}
	_, _, err = PrepareRunningMarker(model.RunningMarker{
		AttemptID:  "550e8400-e29b-41d4-a716-446655440000",
		CommandID:  "unit",
		Tags:       oversizedTags,
		Mode:       model.RunModeAdHoc,
		StartedAt:  started,
		TimeoutSec: 30,
	}, safety.Redactor{})
	if model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
		t.Fatalf("oversized marker err = %v, want exit 3", err)
	}

	// Standalone and --output-dir markers are ignored by clean and runs list.
	repo := t.TempDir()
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	standalonePaths, err := preparePathsAt(repo, "", "", "unit", now)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := StartRunningMarker(standalonePaths, false, model.RunningMarker{
		AttemptID:  "11111111-1111-4111-8111-111111111111",
		CommandID:  "unit",
		Tags:       []string{"unit"},
		Mode:       model.RunModeConfigured,
		StartedAt:  now,
		TimeoutSec: 60,
	}, safety.Redactor{})
	if err != nil {
		t.Fatalf("standalone StartRunningMarker: %v", err)
	}
	// Standalone runs do NOT create .<command-id>.running.lock.
	if _, err := os.Stat(standalonePaths.RunningLock); !os.IsNotExist(err) {
		t.Fatalf("standalone run unexpectedly created %s: %v", standalonePaths.RunningLock, err)
	}
	// Close without FinishPublished leaves abandoned marker on disk.
	if err := handle.Close(); err != nil {
		t.Fatalf("close standalone marker: %v", err)
	}
	listed, err := ListStandalone(repo)
	if err != nil {
		t.Fatalf("ListStandalone: %v", err)
	}
	if len(listed.Runs) != 0 || listed.SkippedRuns != 1 {
		t.Fatalf("ListStandalone = %+v, want 0 runs and 1 skipped", listed)
	}
	cleaned, err := CleanStandalone(repo, now.Add(48*time.Hour), false)
	if err != nil {
		t.Fatalf("CleanStandalone: %v", err)
	}
	if cleaned.RemovedRuns != 0 || cleaned.SkippedRuns != 1 {
		t.Fatalf("CleanStandalone = %+v, want 0 removed and 1 skipped", cleaned)
	}
	if _, err := os.Stat(standalonePaths.RunningMarker); err != nil {
		t.Fatalf("CleanStandalone unexpectedly removed abandoned marker: %v", err)
	}

	// --output-dir marker also succeeds without creating .running.lock.
	extOut := t.TempDir()
	outPaths, err := preparePathsAt(repo, extOut, "", "unit", now)
	if err != nil {
		t.Fatal(err)
	}
	outHandle, err := StartRunningMarker(outPaths, false, model.RunningMarker{
		AttemptID:  "22222222-2222-4222-8222-222222222222",
		CommandID:  "unit",
		Tags:       []string{"unit"},
		Mode:       model.RunModeAdHoc,
		StartedAt:  now,
		TimeoutSec: 60,
	}, safety.Redactor{})
	if err != nil {
		t.Fatalf("output-dir StartRunningMarker: %v", err)
	}
	if _, err := os.Stat(outPaths.RunningLock); !os.IsNotExist(err) {
		t.Fatalf("output-dir run unexpectedly created %s: %v", outPaths.RunningLock, err)
	}
	if err := outHandle.FinishPublished(); err != nil {
		t.Fatalf("output-dir FinishPublished: %v", err)
	}
	if _, err := os.Stat(outPaths.RunningMarker); !os.IsNotExist(err) {
		t.Fatalf("output-dir marker not unlinked: %v", err)
	}
}

func TestRunningMarkerClassificationStatesAndConditionalUnlink(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 5, 15, 0, 0, 0, time.UTC)

	classifySlot := func(t *testing.T, paths model.ArtifactPaths, lockSupportedOverride *bool) string {
		t.Helper()
		var marker model.RunningMarker
		markerExists := false
		if data, err := os.ReadFile(paths.RunningMarker); err == nil {
			markerExists = true
			if err := json.Unmarshal(data, &marker); err != nil {
				t.Fatalf("decode marker: %v", err)
			}
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
		var status model.Status
		statusExists := false
		if data, err := os.ReadFile(paths.StatusJSON); err == nil {
			statusExists = true
			if err := json.Unmarshal(data, &status); err != nil {
				t.Fatalf("decode status: %v", err)
			}
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if !markerExists && !statusExists {
			return "incomplete"
		}
		if !markerExists && statusExists {
			return "terminal-row1"
		}
		if markerExists && statusExists && status.AttemptID != "" && status.AttemptID == marker.AttemptID {
			return "terminal-row2"
		}
		if lockSupportedOverride != nil && !*lockSupportedOverride {
			return "unknown-row5"
		}
		f, err := os.Open(paths.RunningMarker)
		if err != nil {
			t.Fatal(err)
		}
		outcome, lockErr := defaultTryAdvisoryLock(f, false)
		_ = f.Close()
		if lockErr != nil {
			t.Fatal(lockErr)
		}
		switch outcome {
		case advisoryLockContended:
			return "running-row3"
		case advisoryLockAcquired:
			return "abandoned-row4"
		default:
			return "unknown-row5"
		}
	}

	repo := t.TempDir()
	paths, err := PreparePaths(repo, "", "slot-states", "unit")
	if err != nil {
		t.Fatal(err)
	}

	// Absent/absent incomplete state.
	if got := classifySlot(t, paths, nil); got != "incomplete" {
		t.Fatalf("empty slot classified as %q, want incomplete", got)
	}

	// Row 3: running (marker present + LOCK_EX held + no matching status).
	a1 := "11111111-1111-4111-8111-111111111111"
	h1, err := StartRunningMarker(paths, true, model.RunningMarker{
		AttemptID: a1, CommandID: "unit", Tags: []string{"unit"}, Mode: model.RunModeConfigured, StartedAt: now, TimeoutSec: 30,
	}, safety.Redactor{})
	if err != nil {
		t.Fatalf("start a1: %v", err)
	}
	if advisoryLockingSupported {
		if got := classifySlot(t, paths, nil); got != "running-row3" {
			t.Fatalf("active marker classified as %q, want running-row3", got)
		}
	}

	// Row 2: publish status.json(A1) before unlinking marker -> crash between publish and unlink.
	statusA1 := model.Status{
		Status: model.RunStatusPassed, CommandID: "unit", AttemptID: a1, Tags: []string{"unit"},
		SummaryPath: Rel(repo, paths.SummaryJSON), RawLogPath: Rel(repo, paths.RawLogPath), UpdatedAt: now,
	}
	statusA1.StatusHash = ComputeStatusHash(statusA1)
	if err := WriteStatusJSON(paths, statusA1); err != nil {
		t.Fatal(err)
	}
	// Simulate crash after publish and before unlink via Close() (releases lock without unlinking).
	if err := h1.Close(); err != nil {
		t.Fatal(err)
	}
	if got := classifySlot(t, paths, nil); got != "terminal-row2" {
		t.Fatalf("post-publish crash classified as %q, want terminal-row2", got)
	}

	// Row 4: new attempt A2 publishes marker then fails (Close without FinishPublished) while older status(A1) exists.
	a2 := "22222222-2222-4222-8222-222222222222"
	h2, err := StartRunningMarker(paths, true, model.RunningMarker{
		AttemptID: a2, CommandID: "unit", Tags: []string{"unit"}, Mode: model.RunModeConfigured, StartedAt: now.Add(time.Second), TimeoutSec: 30,
	}, safety.Redactor{})
	if err != nil {
		t.Fatalf("start a2 over stale row2 marker: %v", err)
	}
	if advisoryLockingSupported {
		if got := classifySlot(t, paths, nil); got != "running-row3" {
			t.Fatalf("active rerun classified as %q, want running-row3", got)
		}
	}
	if err := h2.Close(); err != nil {
		t.Fatal(err)
	}
	if advisoryLockingSupported {
		if got := classifySlot(t, paths, nil); got != "abandoned-row4" {
			t.Fatalf("abandoned rerun with older status classified as %q, want abandoned-row4", got)
		}
	}

	// Row 1: subsequent attempt A3 succeeds, writes status(A3), and unlinks marker.
	a3 := "33333333-3333-4333-8333-333333333333"
	h3, err := StartRunningMarker(paths, true, model.RunningMarker{
		AttemptID: a3, CommandID: "unit", Tags: []string{"unit"}, Mode: model.RunModeConfigured, StartedAt: now.Add(2 * time.Second), TimeoutSec: 30,
	}, safety.Redactor{})
	if err != nil {
		t.Fatalf("start a3 over abandoned marker: %v", err)
	}
	statusA3 := statusA1
	statusA3.AttemptID = a3
	if err := WriteStatusJSON(paths, statusA3); err != nil {
		t.Fatal(err)
	}
	if err := h3.FinishPublished(); err != nil {
		t.Fatal(err)
	}
	if got := classifySlot(t, paths, nil); got != "terminal-row1" {
		t.Fatalf("finished rerun classified as %q, want terminal-row1", got)
	}

	// Row 5: unsupported locking (ENOTSUP/ENOLCK or non-Unix) writes bounded redacted marker unlocked without exit 3.
	unsupportedRepo := t.TempDir()
	unsupportedPaths, err := PreparePaths(unsupportedRepo, "", "nfs-slot", "unit")
	if err != nil {
		t.Fatal(err)
	}
	enotsupLocker := func(*os.File, bool) (advisoryLockOutcome, error) {
		return advisoryLockUnsupported, nil
	}
	h5, err := startRunningMarkerWithLocker(unsupportedPaths, true, model.RunningMarker{
		AttemptID: "55555555-5555-4555-8555-555555555555", CommandID: "unit", Tags: []string{"unit"}, Mode: model.RunModeConfigured, StartedAt: now, TimeoutSec: 30,
	}, safety.Redactor{}, true, enotsupLocker, nil)
	if err != nil {
		t.Fatalf("ENOTSUP fallback failed: %v", err)
	}
	if h5.LockSupported() {
		t.Fatal("ENOTSUP marker reported LockSupported() == true")
	}
	falseVal := false
	if got := classifySlot(t, unsupportedPaths, &falseVal); got != "unknown-row5" {
		t.Fatalf("ENOTSUP slot classified as %q, want unknown-row5", got)
	}
	if err := h5.FinishPublished(); err != nil {
		t.Fatalf("ENOTSUP FinishPublished: %v", err)
	}
	if _, err := os.Stat(unsupportedPaths.RunningMarker); !os.IsNotExist(err) {
		t.Fatalf("ENOTSUP marker not unlinked on FinishPublished: %v", err)
	}

	// Conditional os.SameFile unlink: foreign inode at marker path MUST NOT be unlinked.
	foreignRepo := t.TempDir()
	foreignPaths, err := PreparePaths(foreignRepo, "", "foreign-slot", "unit")
	if err != nil {
		t.Fatal(err)
	}
	hOwned, err := StartRunningMarker(foreignPaths, false, model.RunningMarker{
		AttemptID: "66666666-6666-4666-8666-666666666666", CommandID: "unit", Tags: []string{"unit"}, Mode: model.RunModeConfigured, StartedAt: now, TimeoutSec: 30,
	}, safety.Redactor{})
	if err != nil {
		t.Fatal(err)
	}
	foreignPayload := []byte(`{"attempt_id":"foreign-owner"}` + "\n")
	foreignTmp := filepath.Join(foreignPaths.BaseDir, ".foreign.tmp")
	if err := os.WriteFile(foreignTmp, foreignPayload, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(foreignTmp, foreignPaths.RunningMarker); err != nil {
		t.Fatal(err)
	}
	if err := hOwned.FinishPublished(); err != nil {
		t.Fatalf("FinishPublished with foreign marker: %v", err)
	}
	gotForeign, err := os.ReadFile(foreignPaths.RunningMarker)
	if err != nil || string(gotForeign) != string(foreignPayload) {
		t.Fatalf("FinishPublished unlinked or modified foreign marker: %q, %v", gotForeign, err)
	}

	// Pre-publish failure cleans up only unpublished temp file and leaves slot untouched.
	preFailRepo := t.TempDir()
	preFailPaths, err := PreparePaths(preFailRepo, "", "prefail-slot", "unit")
	if err != nil {
		t.Fatal(err)
	}
	existingMarker := []byte(`{"attempt_id":"existing-stale"}` + "\n")
	if err := os.WriteFile(preFailPaths.RunningMarker, existingMarker, 0o644); err != nil {
		t.Fatal(err)
	}
	var seenTmp string
	_, err = startRunningMarkerWithLocker(preFailPaths, true, model.RunningMarker{
		AttemptID: "77777777-7777-4777-8777-777777777777", CommandID: "unit", Tags: []string{"unit"}, Mode: model.RunModeConfigured, StartedAt: now, TimeoutSec: 30,
	}, safety.Redactor{}, advisoryLockingSupported, defaultTryAdvisoryLock, func(tmpPath string) error {
		seenTmp = tmpPath
		if !strings.HasPrefix(filepath.Base(tmpPath), ".unit.running.tmp-") {
			t.Fatalf("unexpected temp marker name: %s", filepath.Base(tmpPath))
		}
		return errors.New("injected pre-publish failure")
	})
	if model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
		t.Fatalf("pre-publish error = %v, want exit 3", err)
	}
	if seenTmp == "" {
		t.Fatal("beforeRename hook was not called")
	}
	if _, err := os.Stat(seenTmp); !os.IsNotExist(err) {
		t.Fatalf("stray temp marker remained after pre-publish failure: %v", err)
	}
	preserved, err := os.ReadFile(preFailPaths.RunningMarker)
	if err != nil || string(preserved) != string(existingMarker) {
		t.Fatalf("pre-publish failure altered existing marker: %q, %v", preserved, err)
	}

	// Symlink at lock or marker path fails closed with exit 3.
	symRepo := t.TempDir()
	symPaths, err := PreparePaths(symRepo, "", "sym-slot", "unit")
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, symPaths.RunningMarker); err != nil {
		t.Fatal(err)
	}
	if _, err := StartRunningMarker(symPaths, true, model.RunningMarker{
		AttemptID: "88888888-8888-4888-8888-888888888888", CommandID: "unit", Tags: []string{"unit"}, Mode: model.RunModeConfigured, StartedAt: now, TimeoutSec: 30,
	}, safety.Redactor{}); model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
		t.Fatalf("symlink marker err = %v, want exit 3", err)
	}
	if data, err := os.ReadFile(outside); err != nil || string(data) != "keep" {
		t.Fatalf("symlink target modified: %q, %v", data, err)
	}

	// Symlink at .<command-id>.running.lock also fails closed with exit 3.
	lockSymRepo := t.TempDir()
	lockSymPaths, err := PreparePaths(lockSymRepo, "", "lock-sym-slot", "unit")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, lockSymPaths.RunningLock); err != nil {
		t.Fatal(err)
	}
	if _, err := StartRunningMarker(lockSymPaths, true, model.RunningMarker{
		AttemptID: "88888888-8888-4888-8888-888888888889", CommandID: "unit", Tags: []string{"unit"}, Mode: model.RunModeConfigured, StartedAt: now, TimeoutSec: 30,
	}, safety.Redactor{}); model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
		t.Fatalf("symlink lock err = %v, want exit 3", err)
	}
	if data, err := os.ReadFile(outside); err != nil || string(data) != "keep" {
		t.Fatalf("symlink lock target modified: %q, %v", data, err)
	}
}

func TestFixedSlotDualWriterAndReaderNonInterference(t *testing.T) {
	t.Parallel()
	if !advisoryLockingSupported {
		t.Skip("advisory flock contention enforcement is Unix-only")
	}
	now := time.Date(2026, 12, 5, 15, 0, 0, 0, time.UTC)

	// Synchronized dual writers: exactly one wins, loser fails closed with exit 3.
	repo := t.TempDir()
	paths, err := PreparePaths(repo, "", "race-slot", "unit")
	if err != nil {
		t.Fatal(err)
	}
	startGate := make(chan struct{})
	releaseWinner := make(chan struct{})
	loserDone := make(chan struct{}, 2)
	var wg sync.WaitGroup
	type outcome struct {
		handle *RunningMarkerHandle
		err    error
	}
	results := make([]outcome, 2)
	for i := range 2 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-startGate
			h, err := StartRunningMarker(paths, true, model.RunningMarker{
				AttemptID:  []string{"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"}[idx],
				CommandID:  "unit",
				Tags:       []string{"unit"},
				Mode:       model.RunModeConfigured,
				StartedAt:  now,
				TimeoutSec: 30,
			}, safety.Redactor{})
			results[idx] = outcome{handle: h, err: err}
			if err != nil {
				loserDone <- struct{}{}
				return
			}
			<-releaseWinner
		}(i)
	}
	close(startGate)
	select {
	case <-loserDone:
	case <-time.After(5 * time.Second):
		close(releaseWinner)
		wg.Wait()
		t.Fatal("timed out waiting for losing writer to fail with exit 3")
	}
	close(releaseWinner)
	wg.Wait()

	winners, losers := 0, 0
	for _, r := range results {
		if r.err == nil {
			winners++
			if err := r.handle.FinishPublished(); err != nil {
				t.Fatalf("winner FinishPublished: %v", err)
			}
		} else {
			losers++
			if model.ExitCodeFor(r.err) != int(model.ExitCodeArtifactError) {
				t.Fatalf("loser err = %v, want exit 3", r.err)
			}
		}
	}
	if winners != 1 || losers != 1 {
		t.Fatalf("dual writers winners=%d losers=%d, want 1 and 1", winners, losers)
	}

	// Fallback live-writer probe: even if .running.lock is removed while writer 1
	// holds LOCK_EX on <command-id>.running.json, writer 2 fails closed with exit 3.
	h1, err := StartRunningMarker(paths, true, model.RunningMarker{
		AttemptID: "cccccccc-cccc-4ccc-8ccc-cccccccccccc", CommandID: "unit", Tags: []string{"unit"}, Mode: model.RunModeConfigured, StartedAt: now, TimeoutSec: 30,
	}, safety.Redactor{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = h1.Close() }()
	if err := os.Remove(paths.RunningLock); err != nil {
		t.Fatal(err)
	}
	if _, err := StartRunningMarker(paths, true, model.RunningMarker{
		AttemptID: "dddddddd-dddd-4ddd-8ddd-dddddddddddd", CommandID: "unit", Tags: []string{"unit"}, Mode: model.RunModeConfigured, StartedAt: now, TimeoutSec: 30,
	}, safety.Redactor{}); model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
		t.Fatalf("fallback live-marker probe err = %v, want exit 3", err)
	}
	if err := h1.Close(); err != nil {
		t.Fatal(err)
	}

	// Concurrent reader holding LOCK_SH|LOCK_NB on a stale unlocked marker MUST NOT
	// cause a starting fixed-path writer to fail with exit 3.
	readerFile, err := os.Open(paths.RunningMarker)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = readerFile.Close() }()
	readerOutcome, err := defaultTryAdvisoryLock(readerFile, false)
	if err != nil || readerOutcome != advisoryLockAcquired {
		t.Fatalf("reader LOCK_SH|LOCK_NB on stale marker = %v, %v", readerOutcome, err)
	}
	hAfterReader, err := StartRunningMarker(paths, true, model.RunningMarker{
		AttemptID: "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee", CommandID: "unit", Tags: []string{"unit"}, Mode: model.RunModeConfigured, StartedAt: now, TimeoutSec: 30,
	}, safety.Redactor{})
	if err != nil {
		t.Fatalf("concurrent reader LOCK_SH blocked starting writer: %v", err)
	}
	if err := hAfterReader.FinishPublished(); err != nil {
		t.Fatalf("FinishPublished after reader non-interference: %v", err)
	}
}

func TestSummarizeSlotLockContentionAndStaleMarkerCleanup(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 5, 15, 0, 0, 0, time.UTC)
	repo := t.TempDir()
	paths, err := PreparePaths(repo, "", "sum-slot", "unit")
	if err != nil {
		t.Fatal(err)
	}

	if advisoryLockingSupported {
		// Live writer blocks AcquireSummarizeSlot with exit 3.
		hLive, err := StartRunningMarker(paths, true, model.RunningMarker{
			AttemptID: "11111111-1111-4111-8111-111111111111", CommandID: "unit", Tags: []string{"unit"}, Mode: model.RunModeConfigured, StartedAt: now, TimeoutSec: 30,
		}, safety.Redactor{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := AcquireSummarizeSlot(paths); model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
			t.Fatalf("summarize during live writer err = %v, want exit 3", err)
		}
		// Release live writer without unlinking -> stale unlocked marker (abandoned).
		if err := hLive.Close(); err != nil {
			t.Fatal(err)
		}

		// Concurrent reader LOCK_SH on stale marker does NOT block AcquireSummarizeSlot.
		reader, err := os.Open(paths.RunningMarker)
		if err != nil {
			t.Fatal(err)
		}
		readerOutcome, err := defaultTryAdvisoryLock(reader, false)
		if err != nil || readerOutcome != advisoryLockAcquired {
			_ = reader.Close()
			t.Fatalf("reader LOCK_SH = %v, %v", readerOutcome, err)
		}
		slotErrPath, err := AcquireSummarizeSlot(paths)
		if err != nil {
			_ = reader.Close()
			t.Fatalf("summarize slot blocked by reader LOCK_SH: %v", err)
		}
		_ = reader.Close()
		// Close() (error path) leaves stale marker untouched.
		if err := slotErrPath.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(paths.RunningMarker); err != nil {
			t.Fatalf("summarize error path removed stale marker: %v", err)
		}

		// FinishPublished() (success path) unlinks stale marker while holding .running.lock.
		slotOK, err := AcquireSummarizeSlot(paths)
		if err != nil {
			t.Fatalf("AcquireSummarizeSlot for success: %v", err)
		}
		if err := slotOK.FinishPublished(); err != nil {
			t.Fatalf("summarize FinishPublished: %v", err)
		}
		if _, err := os.Stat(paths.RunningMarker); !os.IsNotExist(err) {
			t.Fatalf("summarize FinishPublished left stale marker: %v", err)
		}

		// Conditional os.SameFile check on summarize: if a foreign marker replaces
		// the probed stale inode before FinishPublished, summarize MUST NOT unlink it.
		if err := os.WriteFile(paths.RunningMarker, []byte(`{"attempt_id":"probed-stale"}`+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		slotForeign, err := AcquireSummarizeSlot(paths)
		if err != nil {
			t.Fatalf("AcquireSummarizeSlot before foreign replacement: %v", err)
		}
		foreignPayload := []byte(`{"attempt_id":"foreign-after-probe"}` + "\n")
		foreignTmp := filepath.Join(paths.BaseDir, ".foreign-sum.tmp")
		if err := os.WriteFile(foreignTmp, foreignPayload, 0o644); err != nil {
			_ = slotForeign.Close()
			t.Fatal(err)
		}
		if err := os.Rename(foreignTmp, paths.RunningMarker); err != nil {
			_ = slotForeign.Close()
			t.Fatal(err)
		}
		if err := slotForeign.FinishPublished(); err != nil {
			t.Fatalf("summarize FinishPublished with foreign marker: %v", err)
		}
		gotForeign, err := os.ReadFile(paths.RunningMarker)
		if err != nil || string(gotForeign) != string(foreignPayload) {
			t.Fatalf("summarize FinishPublished unlinked or altered foreign marker: %q, %v", gotForeign, err)
		}
		_ = os.Remove(paths.RunningMarker)
	}

	// When locking is unsupported (ENOTSUP/ENOLCK or non-Unix), summarize MUST NOT
	// unlink an existing running marker.
	for _, tc := range []struct {
		name            string
		platformLocking bool
		locker          advisoryLocker
	}{
		{name: "non-unix", platformLocking: false, locker: defaultTryAdvisoryLock},
		{name: "enotsup", platformLocking: true, locker: func(*os.File, bool) (advisoryLockOutcome, error) { return advisoryLockUnsupported, nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			uRepo := t.TempDir()
			uPaths, err := PreparePaths(uRepo, "", "unsup-sum", "unit")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(uPaths.RunningMarker, []byte(`{"attempt_id":"live-unprobed"}`+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			slot, err := acquireSummarizeSlotWithLocker(uPaths, tc.platformLocking, tc.locker)
			if err != nil {
				t.Fatalf("acquireSummarizeSlotWithLocker(%s): %v", tc.name, err)
			}
			if err := slot.FinishPublished(); err != nil {
				t.Fatalf("FinishPublished(%s): %v", tc.name, err)
			}
			if _, err := os.Stat(uPaths.RunningMarker); err != nil {
				t.Fatalf("summarize unlinked marker despite unsupported locking (%s): %v", tc.name, err)
			}
		})
	}
}
