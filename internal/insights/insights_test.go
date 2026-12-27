package insights

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/irootkernel/gaori/internal/artifacts"
	"github.com/irootkernel/gaori/internal/model"
)

const (
	revisionA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	revisionB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func TestNewSelectorRequiresExactRevisionAndDependentDirtyPolicy(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		revision string
		dirty    bool
		want     string
		valid    bool
	}{
		{want: "all", valid: true},
		{dirty: true},
		{revision: "abc"},
		{revision: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"},
		{revision: revisionA, want: "clean_only", valid: true},
		{revision: revisionA, dirty: true, want: "include_dirty", valid: true},
		{revision: revisionA + revisionB[:24], want: "clean_only", valid: true},
	} {
		selector, err := NewSelector(test.revision, test.dirty)
		if (err == nil) != test.valid {
			t.Fatalf("NewSelector(%q, %v) error=%v", test.revision, test.dirty, err)
		}
		if err == nil && selector.Policy != test.want {
			t.Fatalf("policy=%q, want %q", selector.Policy, test.want)
		}
	}
}

func TestDistributionRecentChangeAndEstimateUseExactFormulas(t *testing.T) {
	t.Parallel()
	d := distribution([]int64{9, 1, 2, 8})
	if d != (Distribution{Count: 4, MinMS: 1, MaxMS: 9, MeanMS: 5, MedianMS: 5, P80MS: 9, P90MS: 9}) {
		t.Fatalf("distribution = %+v", d)
	}
	if got := distribution([]int64{1, 2}).MedianMS; got != 2 {
		t.Fatalf("half-away median = %d, want 2", got)
	}

	newestFirst := []int64{4000, 4000, 4000, 4000, 4000, 2000, 2000, 2000, 2000, 2000}
	recent := recentChange(newestFirst)
	if recent.Availability != Available || recent.Direction != "increasing" || recent.DeltaMS == nil || *recent.DeltaMS != 2000 || recent.DeltaPercent == nil || *recent.DeltaPercent != 100 {
		t.Fatalf("recent change = %+v", recent)
	}

	stats := CommandStats{CommandID: "unit", Selector: Selector{Policy: "all"}, RecentChange: recent}
	for _, duration := range []int64{1000, 2000, 3000, 4000, 5000} {
		stats.samples = append(stats.samples, sample{status: model.RunStatusPassed, durationMS: duration})
	}
	estimate := EstimateCommand(stats, 2500)
	if estimate.Availability != Available || estimate.HistoricalCompletedCount == nil || *estimate.HistoricalCompletedCount != 2 || estimate.HistoricalCompletedPercent == nil || *estimate.HistoricalCompletedPercent != 40 {
		t.Fatalf("estimate position = %+v", estimate)
	}
	if estimate.Targets["mean"].TargetMS != 3000 || estimate.Targets["mean"].RemainingMS != 500 || estimate.Targets["median"].RemainingMS != 500 {
		t.Fatalf("estimate targets = %+v", estimate.Targets)
	}
	if estimate.Conditional.Availability != Available || estimate.Conditional.Count != 3 || estimate.Conditional.MeanMS != 1500 || estimate.Conditional.MedianMS != 1500 || estimate.Conditional.P80MS != 2500 {
		t.Fatalf("conditional = %+v", estimate.Conditional)
	}

	estimate = EstimateCommand(stats, 5000)
	if estimate.Conditional.Availability != BeyondObservedMax || estimate.Conditional.Count != 0 {
		t.Fatalf("beyond max = %+v", estimate.Conditional)
	}
}

func TestLoadCommandStatsAppliesSelectorBeforeLimitAndHandlesLegacy(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	dirty := true
	clean := false
	writeInsightRun(t, repo, "20260803T000000", insightFixture{revision: revisionA, dirty: &dirty, durationMS: 3000})
	writeInsightRun(t, repo, "20260802T000000", insightFixture{revision: revisionB, dirty: &clean, durationMS: 2000})
	writeInsightRun(t, repo, "20260801T000000", insightFixture{revision: revisionA, dirty: &clean, durationMS: 1000})

	selector, _ := NewSelector(revisionA, false)
	stats, err := LoadCommandStats(repo, "unit", selector, 1)
	if err != nil {
		t.Fatal(err)
	}
	if stats.ObservedTerminalCount != 1 || stats.Outcomes["passed"].Distribution.DurationForTest() != 1000 {
		t.Fatalf("clean selection did not occur before limit: %+v", stats)
	}

	selector, _ = NewSelector(revisionA, true)
	stats, err = LoadCommandStats(repo, "unit", selector, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(stats.samples) != 2 || stats.samples[0].durationMS != 3000 || stats.samples[1].durationMS != 1000 {
		t.Fatalf("include-dirty selection = %+v", stats.samples)
	}

	unscoped, _ := NewSelector("", false)
	stats, err = LoadCommandStats(repo, "unit", unscoped, 3)
	if err != nil || stats.ObservedTerminalCount != 3 {
		t.Fatalf("legacy unscoped history = count %d error %v", stats.ObservedTerminalCount, err)
	}
	noMatch, _ := NewSelector("cccccccccccccccccccccccccccccccccccccccc", false)
	stats, err = LoadCommandStats(repo, "unit", noMatch, 3)
	if err != nil || stats.Availability != NoMatchingSamples || stats.ObservedTerminalCount != 0 {
		t.Fatalf("no-match stats = %+v error=%v", stats, err)
	}
}

func (d *Distribution) DurationForTest() int64 {
	if d == nil {
		return -1
	}
	return d.MeanMS
}

func TestLoadCommandStatsSeparatesOutcomesAndBoundsRecurringFailures(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	writeInsightRun(t, repo, "20260805T000000", insightFixture{status: model.RunStatusFailed, durationMS: 5000, failures: []model.Failure{{ID: "F001", Signature: "alpha"}, {ID: "F002", Signature: "alpha"}, {ID: "F003", Signature: "beta"}}})
	writeInsightRun(t, repo, "20260804T000000", insightFixture{status: model.RunStatusFailed, durationMS: 4000, failures: []model.Failure{{ID: "F004", Signature: "alpha"}, {ID: "F005", Signature: "gamma"}}})
	writeInsightRun(t, repo, "20260803T000000", insightFixture{status: model.RunStatusFailed, durationMS: 3000, extractor: model.ExtractorStatusDegraded})
	writeInsightRun(t, repo, "20260802T000000", insightFixture{status: model.RunStatusTimedOut, durationMS: 2000, failures: []model.Failure{{ID: "F006", Signature: "ignored"}}})
	writeInsightRun(t, repo, "20260801T000000", insightFixture{status: model.RunStatusPassed, durationMS: 1000})

	selector, _ := NewSelector("", false)
	stats, err := LoadCommandStats(repo, "unit", selector, 20)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Outcomes["failed"].Count != 3 || stats.Outcomes["timed_out"].Count != 1 || stats.Outcomes["passed"].Count != 1 {
		t.Fatalf("outcomes = %+v", stats.Outcomes)
	}
	if stats.ClassifiedFailedRuns != 2 || stats.UnclassifiedFailedRuns != 1 || stats.DegradedFailureEvidenceRuns != 1 {
		t.Fatalf("failure counts = classified %d unclassified %d degraded %d", stats.ClassifiedFailedRuns, stats.UnclassifiedFailedRuns, stats.DegradedFailureEvidenceRuns)
	}
	if len(stats.RecurringFailures) != 3 || stats.RecurringFailures[0].Signature != "alpha" || stats.RecurringFailures[0].RunCount != 2 || stats.RecurringFailures[0].LatestFailureID != "F001" {
		t.Fatalf("recurrence = %+v", stats.RecurringFailures)
	}
	for _, failure := range stats.RecurringFailures {
		if failure.Signature == "ignored" {
			t.Fatal("timed-out signature entered failed recurrence")
		}
	}
}

func TestLoadCommandStatsSkipsInconsistentEvidenceWithoutRawLog(t *testing.T) {
	t.Parallel()
	clean, dirty, differentDuration := false, true, int64(2000)
	for _, test := range []struct {
		name          string
		mutate        func(*model.Status, *model.Summary)
		resyncSummary bool
	}{
		{name: "status hash", mutate: func(status *model.Status, _ *model.Summary) { status.StatusHash = "sha256:stale" }},
		{name: "summary checksum", mutate: func(status *model.Status, _ *model.Summary) {
			status.SummarySHA256 = "sha256:stale"
			status.StatusHash = artifacts.ComputeStatusHash(*status)
		}},
		{name: "metadata", mutate: func(status *model.Status, _ *model.Summary) {
			status.ExitCode = 9
			status.StatusHash = artifacts.ComputeStatusHash(*status)
		}},
		{name: "raw log locator", mutate: func(status *model.Status, _ *model.Summary) {
			status.RawLogPath = ".gaori/runs/standalone/other/unit.raw.log"
			status.StatusHash = artifacts.ComputeStatusHash(*status)
		}},
		{name: "unsupported status schema", mutate: func(status *model.Status, _ *model.Summary) {
			status.Schema = "gaori-status.v2"
		}},
		{name: "status Git revision", resyncSummary: true, mutate: func(status *model.Status, summary *model.Summary) {
			summary.GitRevision, summary.GitDirty = revisionA, &clean
			status.GitRevision, status.GitDirty = revisionB, &clean
		}},
		{name: "status Git dirty state", resyncSummary: true, mutate: func(status *model.Status, summary *model.Summary) {
			summary.GitRevision, summary.GitDirty = revisionA, &clean
			status.GitRevision, status.GitDirty = revisionA, &dirty
		}},
		{name: "status half Git pair", resyncSummary: true, mutate: func(status *model.Status, summary *model.Summary) {
			summary.GitRevision, summary.GitDirty = revisionA, &clean
			status.GitRevision = revisionA
		}},
		{name: "status duration", mutate: func(status *model.Status, _ *model.Summary) {
			status.DurationMS = &differentDuration
		}},
		{name: "status attempt ID", resyncSummary: true, mutate: func(status *model.Status, summary *model.Summary) {
			summary.AttemptID = "11111111-1111-4111-8111-111111111111"
			status.AttemptID = "22222222-2222-4222-8222-222222222222"
		}},
		{name: "revision without dirty state", resyncSummary: true, mutate: func(_ *model.Status, summary *model.Summary) {
			summary.GitRevision = revisionA
			summary.GitDirty = nil
		}},
		{name: "dirty state without revision", resyncSummary: true, mutate: func(_ *model.Status, summary *model.Summary) {
			dirty := false
			summary.GitDirty = &dirty
		}},
		{name: "malformed revision", resyncSummary: true, mutate: func(_ *model.Status, summary *model.Summary) {
			dirty := false
			summary.GitRevision = "abc"
			summary.GitDirty = &dirty
		}},
		{name: "failure count", resyncSummary: true, mutate: func(_ *model.Status, summary *model.Summary) {
			summary.FailureCount++
		}},
		{name: "warning count", resyncSummary: true, mutate: func(_ *model.Status, summary *model.Summary) {
			summary.WarningCount++
		}},
		{name: "extractor status", resyncSummary: true, mutate: func(status *model.Status, summary *model.Summary) {
			status.ExtractorStatus = model.ExtractorStatus("unknown")
			status.StatusHash = artifacts.ComputeStatusHash(*status)
			summary.ExtractorStatus = status.ExtractorStatus
		}},
		{name: "signature hashes", mutate: func(status *model.Status, _ *model.Summary) {
			status.FailureSignatures = []string{"sha256:stale"}
			status.StatusHash = artifacts.ComputeStatusHash(*status)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			repo := t.TempDir()
			writeInsightRun(t, repo, "20260802T000000", insightFixture{durationMS: 1000})
			statusPath, summaryPath := writeInsightRun(t, repo, "20260801T000000", insightFixture{status: model.RunStatusFailed, durationMS: 1000, failures: []model.Failure{{ID: "F001", Signature: "failure"}}})
			status := readJSON[model.Status](t, statusPath)
			summary := readJSON[model.Summary](t, summaryPath)
			test.mutate(&status, &summary)
			if test.resyncSummary {
				writeJSON(t, summaryPath, summary)
				summaryData, err := os.ReadFile(summaryPath)
				if err != nil {
					t.Fatal(err)
				}
				status.SummarySHA256 = artifacts.SHA256(summaryData)
				status.StatusHash = artifacts.ComputeStatusHash(status)
			}
			writeJSON(t, statusPath, status)

			selector, _ := NewSelector("", false)
			stats, err := LoadCommandStats(repo, "unit", selector, 20)
			if err != nil {
				t.Fatalf("expected inconsistent regular evidence to be skipped, got error=%v", err)
			}
			if stats.SkippedRuns != 1 || stats.ObservedTerminalCount != 1 || stats.Outcomes["passed"].Count != 1 {
				t.Fatalf("unexpected stats after skipping %s: %+v", test.name, stats)
			}
		})
	}

	t.Run("missing truncated malformed summary path and oversized regular files", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name    string
			corrupt func(t *testing.T, statusPath, summaryPath string)
		}{
			{name: "missing summary", corrupt: func(t *testing.T, _, summaryPath string) {
				if err := os.Remove(summaryPath); err != nil {
					t.Fatal(err)
				}
			}},
			{name: "truncated status", corrupt: func(t *testing.T, statusPath, _ string) {
				if err := os.WriteFile(statusPath, []byte(`{"status":"passed"`), 0o644); err != nil {
					t.Fatal(err)
				}
			}},
			{name: "truncated summary", corrupt: func(t *testing.T, _, summaryPath string) {
				if err := os.WriteFile(summaryPath, []byte(`{"status":"passed"`), 0o644); err != nil {
					t.Fatal(err)
				}
			}},
			{name: "mismatched summary path", corrupt: func(t *testing.T, statusPath, _ string) {
				status := readJSON[model.Status](t, statusPath)
				status.SummaryPath = ".gaori/runs/standalone/other/unit.summary.json"
				status.StatusHash = artifacts.ComputeStatusHash(status)
				writeJSON(t, statusPath, status)
			}},
			{name: "oversized regular summary", corrupt: func(t *testing.T, _, summaryPath string) {
				if err := os.WriteFile(summaryPath, make([]byte, 70*1024), 0o644); err != nil {
					t.Fatal(err)
				}
			}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				repo := t.TempDir()
				writeInsightRun(t, repo, "20260802T000000", insightFixture{durationMS: 1000})
				statusPath, summaryPath := writeInsightRun(t, repo, "20260801T000000", insightFixture{durationMS: 1000})
				tc.corrupt(t, statusPath, summaryPath)
				selector, _ := NewSelector("", false)
				stats, err := LoadCommandStats(repo, "unit", selector, 20)
				if err != nil || stats.SkippedRuns != 1 || stats.ObservedTerminalCount != 1 {
					t.Fatalf("%s: stats=%+v err=%v", tc.name, stats, err)
				}
			})
		}
	})

	repo := t.TempDir()
	writeInsightRun(t, repo, "20260801T000000", insightFixture{durationMS: 1000})
	selector, _ := NewSelector("", false)
	stats, err := LoadCommandStats(repo, "unit", selector, 20)
	if err != nil || stats.ObservedTerminalCount != 1 {
		t.Fatalf("missing raw log should not be opened: stats=%+v err=%v", stats, err)
	}
}

func TestValidateSummaryObservationMetadata(t *testing.T) {
	t.Parallel()
	clean := false
	started := time.Date(2026, time.August, 1, 0, 0, 0, 0, time.UTC)
	const attemptID = "11111111-1111-4111-8111-111111111111"
	summary := model.Summary{
		Status: model.RunStatusPassed, CommandID: "unit", ExtractorStatus: model.ExtractorStatusNoMatch,
		StartedAt: started, EndedAt: started.Add(time.Second), DurationMS: 1000,
		CommandArgv: []string{"true"}, AttemptID: attemptID, GitRevision: revisionA, GitDirty: &clean,
	}
	const schema = `"schema":"` + model.StatusSchemaV1 + `"`
	const git = `"git_revision":"` + revisionA + `","git_dirty":false`
	const attempt = `"attempt_id":"` + attemptID + `"`
	const duration = `"duration_ms":1000`
	for _, test := range []struct {
		name       string
		metadata   string
		withoutGit bool
		wantError  bool
	}{
		{name: "legacy omitted"},
		{name: "legacy null duration", metadata: `"duration_ms":null`},
		{name: "versioned matching", metadata: schema + "," + git + "," + attempt + "," + duration},
		{name: "versioned without Git provenance", metadata: schema + "," + attempt + "," + duration, withoutGit: true},
		{name: "versioned null duration", metadata: schema + "," + git + "," + attempt + `,"duration_ms":null`, wantError: true},
		{name: "versioned omitted duration", metadata: schema + "," + git + "," + attempt, wantError: true},
		{name: "versioned omitted Git pair", metadata: schema + "," + attempt + "," + duration, wantError: true},
		{name: "versioned omitted attempt", metadata: schema + "," + git + "," + duration, wantError: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			status := model.Status{Status: summary.Status, CommandID: summary.CommandID, ExtractorStatus: summary.ExtractorStatus}
			if err := json.Unmarshal([]byte("{"+test.metadata+"}"), &status); err != nil {
				t.Fatal(err)
			}
			candidate := summary
			if test.withoutGit {
				candidate.GitRevision, candidate.GitDirty = "", nil
			}
			if err := validateSummary(status, candidate); (err != nil) != test.wantError {
				t.Fatalf("validateSummary error = %v, want error = %v", err, test.wantError)
			}
		})
	}
}

func TestLoadCommandStatsRejectsSymlinkedSummary(t *testing.T) {
	t.Parallel()
	selector, _ := NewSelector("", false)

	t.Run("external symlinked summary", func(t *testing.T) {
		repo := t.TempDir()
		_, summaryPath := writeInsightRun(t, repo, "20260801T000000", insightFixture{durationMS: 1000})
		outside := filepath.Join(t.TempDir(), "outside.json")
		if err := os.WriteFile(outside, []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(summaryPath); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, summaryPath); err != nil {
			t.Skipf("symlink unsupported: %v", err)
		}
		if _, err := LoadCommandStats(repo, "unit", selector, 20); err == nil || model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
			t.Fatalf("error=%v, want artifact error", err)
		}
	})

	t.Run("internal symlinked summary", func(t *testing.T) {
		repo := t.TempDir()
		_, summaryPath := writeInsightRun(t, repo, "20260801T000000", insightFixture{durationMS: 1000})
		inside := filepath.Join(repo, "inside.json")
		if err := os.WriteFile(inside, []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(summaryPath); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(inside, summaryPath); err != nil {
			t.Skipf("symlink unsupported: %v", err)
		}
		if _, err := LoadCommandStats(repo, "unit", selector, 20); err == nil || model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
			t.Fatalf("error=%v, want artifact error", err)
		}
	})

	t.Run("symlinked status", func(t *testing.T) {
		repo := t.TempDir()
		statusPath, _ := writeInsightRun(t, repo, "20260801T000000", insightFixture{durationMS: 1000})
		outside := filepath.Join(t.TempDir(), "outside.status.json")
		if err := os.WriteFile(outside, []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(statusPath); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, statusPath); err != nil {
			t.Skipf("symlink unsupported: %v", err)
		}
		if _, err := LoadCommandStats(repo, "unit", selector, 20); err == nil || model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
			t.Fatalf("error=%v, want artifact error", err)
		}
	})

	t.Run("non-regular summary and status", func(t *testing.T) {
		for _, target := range []string{"status", "summary"} {
			t.Run(target, func(t *testing.T) {
				repo := t.TempDir()
				statusPath, summaryPath := writeInsightRun(t, repo, "20260801T000000", insightFixture{durationMS: 1000})
				victim := summaryPath
				if target == "status" {
					victim = statusPath
				}
				if err := os.Remove(victim); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(victim, 0o755); err != nil {
					t.Fatal(err)
				}
				if _, err := LoadCommandStats(repo, "unit", selector, 20); err == nil || model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
					t.Fatalf("error=%v, want artifact error", err)
				}
			})
		}
	})

	t.Run("top-level symlinked run dir and non-dir", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			entry   string
			symlink bool
		}{
			{name: "utc symlink", entry: "20260801T000000", symlink: true},
			{name: "unrecognized symlink", entry: "manual-link", symlink: true},
			{name: "top-level regular file", entry: "notes.txt", symlink: false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				repo := t.TempDir()
				runsDir := filepath.Join(repo, ".gaori", "runs", "standalone")
				if err := os.MkdirAll(runsDir, 0o755); err != nil {
					t.Fatal(err)
				}
				if tc.symlink {
					if err := os.Symlink(t.TempDir(), filepath.Join(runsDir, tc.entry)); err != nil {
						t.Skipf("symlink unsupported: %v", err)
					}
				} else {
					if err := os.WriteFile(filepath.Join(runsDir, tc.entry), []byte("file\n"), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				if _, err := LoadCommandStats(repo, "unit", selector, 20); err == nil || model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
					t.Fatalf("%s: error=%v, want artifact error", tc.name, err)
				}
			})
		}
	})

	t.Run("gaori dir escaping repo root", func(t *testing.T) {
		repo := t.TempDir()
		outside := t.TempDir()
		if err := os.MkdirAll(filepath.Join(outside, "runs", "standalone"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(repo, ".gaori")); err != nil {
			t.Skipf("symlink unsupported: %v", err)
		}
		if _, err := LoadCommandStats(repo, "unit", selector, 20); err == nil || model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
			t.Fatalf("error=%v, want artifact error", err)
		}
	})

	t.Run("symlinked summary rejected even with malformed or summarize status", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			status []byte
		}{
			{name: "malformed status", status: []byte(`{"status":"passed"`)},
			{name: "versioned summarize status", status: func() []byte {
				s := model.Status{
					Schema: model.StatusSchemaV1, AttemptID: "11111111-1111-4111-8111-111111111111",
					Status: model.RunStatusPassed, CommandID: "unit", Tags: []string{"unit"},
					ExtractorStatus: model.ExtractorStatusNoMatch,
					SummaryPath:     ".gaori/runs/standalone/20260801T000000/unit.summary.json",
					SummarySHA256:   "sha256:placeholder", RawLogPath: ".gaori/runs/standalone/20260801T000000/unit.raw.log", RawLogSHA256: "sha256:raw",
					FailureSignatures: []string{}, WarningSignatures: []string{},
				}
				s.StatusHash = artifacts.ComputeStatusHash(s)
				b, _ := json.Marshal(s)
				return b
			}()},
		} {
			t.Run(tc.name, func(t *testing.T) {
				repo := t.TempDir()
				statusPath, summaryPath := writeInsightRun(t, repo, "20260801T000000", insightFixture{durationMS: 1000})
				if err := os.WriteFile(statusPath, tc.status, 0o644); err != nil {
					t.Fatal(err)
				}
				outside := filepath.Join(t.TempDir(), "outside.json")
				if err := os.WriteFile(outside, []byte("{}\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(summaryPath); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, summaryPath); err != nil {
					t.Skipf("symlink unsupported: %v", err)
				}
				if _, err := LoadCommandStats(repo, "unit", selector, 20); err == nil || model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
					t.Fatalf("%s: error=%v, want artifact error", tc.name, err)
				}
			})
		}
	})

	t.Run("limit 1 still scans older dirs for skipped runs and symlink safety", func(t *testing.T) {
		// Older incomplete dir must still be counted in SkippedRuns.
		repo := t.TempDir()
		writeInsightRun(t, repo, "20260802T000000", insightFixture{durationMS: 1000})
		incompleteDir := filepath.Join(repo, ".gaori", "runs", "standalone", "20260801T000000")
		if err := os.MkdirAll(incompleteDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(incompleteDir, "unit.raw.log"), []byte("partial\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		stats, err := LoadCommandStats(repo, "unit", selector, 1)
		if err != nil || stats.ObservedTerminalCount != 1 || stats.SkippedRuns != 1 {
			t.Fatalf("limit=1 incomplete: stats=%+v err=%v", stats, err)
		}

		// Older target symlinked status or summary must still fail closed with exit 3.
		for _, victimKind := range []string{"status", "summary"} {
			t.Run("older symlinked "+victimKind, func(t *testing.T) {
				symRepo := t.TempDir()
				writeInsightRun(t, symRepo, "20260802T000000", insightFixture{durationMS: 1000})
				oldStatus, oldSummary := writeInsightRun(t, symRepo, "20260801T000000", insightFixture{durationMS: 1000})
				victim := oldSummary
				if victimKind == "status" {
					victim = oldStatus
				}
				outside := filepath.Join(t.TempDir(), "outside.json")
				if err := os.WriteFile(outside, []byte("{}\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(victim); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, victim); err != nil {
					t.Skipf("symlink unsupported: %v", err)
				}
				if _, err := LoadCommandStats(symRepo, "unit", selector, 1); err == nil || model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
					t.Fatalf("limit=1 older %s symlink: error=%v, want artifact error", victimKind, err)
				}
			})
		}
	})
}

func TestLoadCommandStatsHandlesForeignIncompleteSummarizeAndClockSkew(t *testing.T) {
	t.Parallel()
	selector, _ := NewSelector("", false)

	t.Run("foreign runs ignored without incrementing skipped runs", func(t *testing.T) {
		repo := t.TempDir()
		writeInsightRun(t, repo, "20260801T000000", insightFixture{durationMS: 1200})
		foreignDir := filepath.Join(repo, ".gaori", "runs", "standalone", "20260802T000000")
		if err := os.MkdirAll(foreignDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(foreignDir, "lint.status.json"), []byte("{broken\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		stats, err := LoadCommandStats(repo, "unit", selector, 20)
		if err != nil {
			t.Fatalf("foreign run aborted stats: %v", err)
		}
		if stats.ObservedTerminalCount != 1 || stats.SkippedRuns != 0 {
			t.Fatalf("foreign run stats=%+v, want observed=1 skipped=0", stats)
		}
	})

	t.Run("incomplete and unrecognized dirs increment skipped runs", func(t *testing.T) {
		repo := t.TempDir()
		writeInsightRun(t, repo, "20260801T000000", insightFixture{durationMS: 1200})
		incompleteDir := filepath.Join(repo, ".gaori", "runs", "standalone", "20260802T000000")
		if err := os.MkdirAll(incompleteDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(incompleteDir, "unit.raw.log"), []byte("partial\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(incompleteDir, ".unit.status.json.tmp-abc"), []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(repo, ".gaori", "runs", "standalone", "manual-backup"), 0o755); err != nil {
			t.Fatal(err)
		}
		stats, err := LoadCommandStats(repo, "unit", selector, 20)
		if err != nil {
			t.Fatal(err)
		}
		if stats.ObservedTerminalCount != 1 || stats.SkippedRuns != 2 {
			t.Fatalf("stats=%+v, want observed=1 skipped=2", stats)
		}
	})

	t.Run("versioned and legacy summarize runs skipped", func(t *testing.T) {
		repo := t.TempDir()
		writeInsightRun(t, repo, "20260801T000000", insightFixture{durationMS: 1200})
		// Versioned summarize run (gaori-status.v1, duration_ms: null).
		vDir := filepath.Join(repo, ".gaori", "runs", "standalone", "20260802T000000")
		if err := os.MkdirAll(vDir, 0o755); err != nil {
			t.Fatal(err)
		}
		vSummary := model.Summary{
			Status: model.RunStatusPassed, CommandID: "unit", Tags: []string{"unit"}, Parser: "generic",
			RawLog: ".gaori/runs/standalone/20260802T000000/unit.raw.log", RawLogSHA256: "sha256:raw",
			ExtractorStatus: model.ExtractorStatusNoMatch, Failures: []model.Failure{}, Warnings: []model.Warning{},
		}
		writeJSON(t, filepath.Join(vDir, "unit.summary.json"), vSummary)
		vSummaryData, err := os.ReadFile(filepath.Join(vDir, "unit.summary.json"))
		if err != nil {
			t.Fatal(err)
		}
		vStatus := model.Status{
			Schema: model.StatusSchemaV1, AttemptID: "11111111-1111-4111-8111-111111111111",
			Status: model.RunStatusPassed, CommandID: "unit", Tags: []string{"unit"},
			ExtractorStatus: model.ExtractorStatusNoMatch,
			SummaryPath:     ".gaori/runs/standalone/20260802T000000/unit.summary.json",
			SummarySHA256:   artifacts.SHA256(vSummaryData), RawLogPath: vSummary.RawLog, RawLogSHA256: vSummary.RawLogSHA256,
			FailureSignatures: []string{}, WarningSignatures: []string{},
		}
		vStatus.StatusHash = artifacts.ComputeStatusHash(vStatus)
		writeJSON(t, filepath.Join(vDir, "unit.status.json"), vStatus)

		// Legacy unversioned summarize run (empty argv, zero timestamps, duration_ms: 0).
		lDir := filepath.Join(repo, ".gaori", "runs", "standalone", "20260803T000000")
		if err := os.MkdirAll(lDir, 0o755); err != nil {
			t.Fatal(err)
		}
		lSummary := model.Summary{
			Status: model.RunStatusPassed, CommandID: "unit", Tags: []string{"unit"}, Parser: "generic",
			RawLog: ".gaori/runs/standalone/20260803T000000/unit.raw.log", RawLogSHA256: "sha256:raw",
			ExtractorStatus: model.ExtractorStatusNoMatch, Failures: []model.Failure{}, Warnings: []model.Warning{},
		}
		writeJSON(t, filepath.Join(lDir, "unit.summary.json"), lSummary)
		lSummaryData, err := os.ReadFile(filepath.Join(lDir, "unit.summary.json"))
		if err != nil {
			t.Fatal(err)
		}
		lStatus := model.Status{
			Status: model.RunStatusPassed, CommandID: "unit", Tags: []string{"unit"},
			ExtractorStatus: model.ExtractorStatusNoMatch,
			SummaryPath:     ".gaori/runs/standalone/20260803T000000/unit.summary.json",
			SummarySHA256:   artifacts.SHA256(lSummaryData), RawLogPath: lSummary.RawLog, RawLogSHA256: lSummary.RawLogSHA256,
			FailureSignatures: []string{}, WarningSignatures: []string{},
		}
		lStatus.StatusHash = artifacts.ComputeStatusHash(lStatus)
		writeJSON(t, filepath.Join(lDir, "unit.status.json"), lStatus)

		stats, err := LoadCommandStats(repo, "unit", selector, 20)
		if err != nil {
			t.Fatalf("summarize coexistence failed: %v", err)
		}
		if stats.ObservedTerminalCount != 1 || stats.SkippedRuns != 2 {
			t.Fatalf("stats=%+v, want observed=1 skipped=2", stats)
		}
	})

	t.Run("clock skew accepted while negative duration and inverted timestamps skipped", func(t *testing.T) {
		repo := t.TempDir()
		writeSkewed := func(name string, wallDelta time.Duration, durationMS int64) {
			statusPath, summaryPath := writeInsightRun(t, repo, name, insightFixture{durationMS: 1000})
			status := readJSON[model.Status](t, statusPath)
			summary := readJSON[model.Summary](t, summaryPath)
			summary.EndedAt = summary.StartedAt.Add(wallDelta)
			summary.DurationMS = durationMS
			writeJSON(t, summaryPath, summary)
			summaryData, err := os.ReadFile(summaryPath)
			if err != nil {
				t.Fatal(err)
			}
			status.SummarySHA256 = artifacts.SHA256(summaryData)
			status.UpdatedAt = summary.EndedAt
			status.StatusHash = artifacts.ComputeStatusHash(status)
			writeJSON(t, statusPath, status)
		}
		writeSkewed("20260801T000000", 1001*time.Millisecond, 1000) // 1 ms skew
		writeSkewed("20260802T000000", 6000*time.Millisecond, 1000) // 5 s skew
		writeSkewed("20260803T000000", 1000*time.Millisecond, -1)   // negative duration
		writeSkewed("20260804T000000", -1*time.Millisecond, 1000)   // ended before started

		stats, err := LoadCommandStats(repo, "unit", selector, 20)
		if err != nil {
			t.Fatalf("clock skew failed: %v", err)
		}
		if stats.ObservedTerminalCount != 2 || stats.SkippedRuns != 2 {
			t.Fatalf("stats=%+v, want observed=2 skipped=2", stats)
		}
	})

	t.Run("invalid and over-cap context_refs skipped cleanly", func(t *testing.T) {
		overCap := make([]string, 17)
		for i := range overCap {
			overCap[i] = "aq:tool:kind:ref-" + string(rune('a'+i))
		}
		for _, tc := range []struct {
			name string
			refs []string
		}{
			{name: "malformed ref", refs: []string{"bad-ref"}},
			{name: "over-cap refs", refs: overCap},
		} {
			t.Run(tc.name, func(t *testing.T) {
				repo := t.TempDir()
				writeInsightRun(t, repo, "20260802T000000", insightFixture{durationMS: 1000})
				statusPath, _ := writeInsightRun(t, repo, "20260801T000000", insightFixture{durationMS: 1000})
				status := readJSON[model.Status](t, statusPath)
				status.ContextRefs = tc.refs
				status.StatusHash = artifacts.ComputeStatusHash(status)
				writeJSON(t, statusPath, status)

				stats, err := LoadCommandStats(repo, "unit", selector, 20)
				if err != nil {
					t.Fatalf("%s: expected skip, got error=%v", tc.name, err)
				}
				if stats.ObservedTerminalCount != 1 || stats.SkippedRuns != 1 {
					t.Fatalf("%s: stats=%+v, want observed=1 skipped=1", tc.name, stats)
				}
			})
		}
	})
}

type insightFixture struct {
	status     model.RunStatus
	extractor  model.ExtractorStatus
	durationMS int64
	revision   string
	dirty      *bool
	failures   []model.Failure
}

func writeInsightRun(t *testing.T, repo, name string, fixture insightFixture) (string, string) {
	t.Helper()
	if fixture.status == "" {
		fixture.status = model.RunStatusPassed
	}
	if fixture.extractor == "" {
		fixture.extractor = model.ExtractorStatusNoMatch
	}
	ended := time.Date(2026, time.August, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(fixture.durationMS) * time.Millisecond)
	summary := model.Summary{
		Status: fixture.status, CommandID: "unit", Tags: []string{"unit"}, Parser: "generic",
		CommandArgv: []string{"go", "test", "./..."}, GitRevision: fixture.revision, GitDirty: fixture.dirty,
		ExitCode: statusExitCode(fixture.status), StartedAt: ended.Add(-time.Duration(fixture.durationMS) * time.Millisecond), EndedAt: ended,
		DurationMS: fixture.durationMS, RawLog: filepath.ToSlash(filepath.Join(".gaori", "runs", "standalone", name, "unit.raw.log")),
		RawLogSHA256: "sha256:raw", ExtractorStatus: fixture.extractor, FailureCount: len(fixture.failures),
		Failures: slices.Clone(fixture.failures), Warnings: []model.Warning{},
	}
	runDir := filepath.Join(repo, ".gaori", "runs", "standalone", name)
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	summaryPath := filepath.Join(runDir, "unit.summary.json")
	writeJSON(t, summaryPath, summary)
	summaryData, err := os.ReadFile(summaryPath)
	if err != nil {
		t.Fatal(err)
	}
	status := model.Status{
		Status: fixture.status, CommandID: "unit", Tags: []string{"unit"}, ExitCode: statusExitCode(fixture.status), ExtractorStatus: fixture.extractor,
		SummaryPath: filepath.ToSlash(filepath.Join(".gaori", "runs", "standalone", name, "unit.summary.json")), SummarySHA256: artifacts.SHA256(summaryData),
		RawLogPath: summary.RawLog, RawLogSHA256: summary.RawLogSHA256, FailureSignatures: failureHashes(fixture.failures), WarningSignatures: []string{}, UpdatedAt: ended,
	}
	status.StatusHash = artifacts.ComputeStatusHash(status)
	statusPath := filepath.Join(runDir, "unit.status.json")
	writeJSON(t, statusPath, status)
	return statusPath, summaryPath
}

func statusExitCode(status model.RunStatus) int {
	if status == model.RunStatusPassed {
		return 0
	}
	return 1
}

func failureHashes(failures []model.Failure) []string {
	hashes := make([]string, 0, len(failures))
	for _, failure := range failures {
		hashes = append(hashes, artifacts.SHA256([]byte(failure.Signature)))
	}
	slices.Sort(hashes)
	return hashes
}

func writeJSON(t *testing.T, path string, value any) {
	t.Helper()
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readJSON[T any](t *testing.T, path string) T {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatal(err)
	}
	return value
}
