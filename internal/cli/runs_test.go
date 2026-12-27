//go:build !integration

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/irootkernel/gaori/internal/artifacts"
	"github.com/irootkernel/gaori/internal/insights"
	"github.com/irootkernel/gaori/internal/model"
)

const runsRevisionA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func writeRunsInsightConfig(t *testing.T, repo string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(repo, ".gaori"), 0o755); err != nil {
		t.Fatal(err)
	}
	configText := "version: 2\ncommands:\n  unit:\n    command: [\"sh\", \"-c\", \"touch must-not-run\"]\n    tags: [unit]\n    parser: generic\n    timeout_sec: 10\n"
	if err := os.WriteFile(filepath.Join(repo, ".gaori", "tester.yaml"), []byte(configText), 0o644); err != nil {
		t.Fatal(err)
	}
}

type runsInsightFixture struct {
	status     model.RunStatus
	durationMS int64
	revision   string
	dirty      *bool
	failures   []model.Failure
}

func writeRunsInsightRun(t *testing.T, repo, runName string, fixture runsInsightFixture) {
	t.Helper()
	if fixture.status == "" {
		fixture.status = model.RunStatusPassed
	}
	runDir := filepath.Join(repo, ".gaori", "runs", "standalone", runName)
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	startedAt, err := time.Parse("20060102T150405", runName)
	if err != nil {
		t.Fatal(err)
	}
	endedAt := startedAt.Add(time.Duration(fixture.durationMS) * time.Millisecond)
	exitCode := 0
	if fixture.status != model.RunStatusPassed {
		exitCode = 1
	}
	rawHash := artifacts.SHA256([]byte("raw evidence is intentionally absent"))
	summary := model.Summary{
		Status: fixture.status, CommandID: "unit", Tags: []string{"unit"}, Parser: "generic",
		CommandArgv: []string{"sh", "-c", "touch must-not-run"}, GitRevision: fixture.revision, GitDirty: fixture.dirty,
		ExitCode: exitCode, StartedAt: startedAt, EndedAt: endedAt, DurationMS: fixture.durationMS,
		RawLog: filepath.ToSlash(filepath.Join(".gaori", "runs", "standalone", runName, "unit.raw.log")), RawLogSHA256: rawHash,
		ExtractorStatus: model.ExtractorStatusPrecise, FailureCount: len(fixture.failures), Failures: fixture.failures, Warnings: []model.Warning{},
	}
	summaryData, err := json.Marshal(summary)
	if err != nil {
		t.Fatal(err)
	}
	summaryRel := filepath.ToSlash(filepath.Join(".gaori", "runs", "standalone", runName, "unit.summary.json"))
	if err := os.WriteFile(filepath.Join(runDir, "unit.summary.json"), summaryData, 0o644); err != nil {
		t.Fatal(err)
	}
	failureHashes := make([]string, 0, len(fixture.failures))
	for _, failure := range fixture.failures {
		failureHashes = append(failureHashes, artifacts.SHA256([]byte(failure.Signature)))
	}
	sort.Strings(failureHashes)
	status := model.Status{
		Status: fixture.status, CommandID: "unit", Tags: []string{"unit"}, ExitCode: exitCode,
		GitRevision: fixture.revision, GitDirty: fixture.dirty,
		ExtractorStatus: model.ExtractorStatusPrecise, SummaryPath: summaryRel, SummarySHA256: artifacts.SHA256(summaryData),
		RawLogPath: summary.RawLog, RawLogSHA256: rawHash, FailureSignatures: failureHashes, WarningSignatures: []string{}, UpdatedAt: endedAt,
	}
	status.StatusHash = artifacts.ComputeStatusHash(status)
	statusData, err := json.Marshal(status)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "unit.status.json"), statusData, 0o644); err != nil {
		t.Fatal(err)
	}
}

func runMain(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	exitCode := Main(args, &stdout, &stderr)
	return exitCode, stdout.String(), stderr.String()
}

func writeRunsListStatus(t *testing.T, repo, runName, commandID string, tags []string, status model.RunStatus, exitCode int) {
	t.Helper()
	runDir := filepath.Join(repo, ".gaori", "runs", "standalone", runName)
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(model.Status{
		Status:            status,
		CommandID:         commandID,
		Tags:              tags,
		ExitCode:          exitCode,
		ExtractorStatus:   model.ExtractorStatusPrecise,
		SummaryPath:       ".gaori/runs/standalone/" + runName + "/" + commandID + ".summary.json",
		FailureSignatures: []string{"only"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, commandID+".status.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRunsListReportsCompletedEvidenceWithSelectors(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	writeRunsListStatus(t, repo, "20260801T000000", "unit", []string{"go", "unit"}, model.RunStatusPassed, 0)
	writeRunsListStatus(t, repo, "20260802T000000", "web", []string{"unit", "web"}, model.RunStatusFailed, 1)
	writeRunsListStatus(t, repo, "20260803T000000", "e2e", []string{"e2e", "go"}, model.RunStatusFailed, 1)

	var stdout, stderr bytes.Buffer
	if exitCode := Main([]string{"--repo", repo, "--json", "runs", "list"}, &stdout, &stderr); exitCode != 0 {
		t.Fatalf("exit=%d stderr=%s", exitCode, stderr.String())
	}
	var all runsListResult
	if err := json.Unmarshal(requireObservationJSON(t, stdout.Bytes(), "gaori.runs-list/v1")["data"], &all); err != nil {
		t.Fatal(err)
	}
	if len(all.Runs) != 3 || all.Runs[0].CommandID != "e2e" || all.Runs[2].CommandID != "unit" {
		t.Fatalf("expected newest-first listing, got %+v", all.Runs)
	}
	if all.Runs[0].FailureCount == nil || *all.Runs[0].FailureCount != 1 {
		t.Fatalf("expected failure count from status signatures: %+v", all.Runs[0])
	}

	stdout.Reset()
	stderr.Reset()
	if exitCode := Main([]string{"--repo", repo, "--json", "runs", "list", "--tag", "go", "--status", "failed"}, &stdout, &stderr); exitCode != 0 {
		t.Fatalf("exit=%d stderr=%s", exitCode, stderr.String())
	}
	var filtered runsListResult
	if err := json.Unmarshal(requireObservationJSON(t, stdout.Bytes(), "gaori.runs-list/v1")["data"], &filtered); err != nil {
		t.Fatal(err)
	}
	if len(filtered.Runs) != 1 || filtered.Runs[0].CommandID != "e2e" {
		t.Fatalf("tag and status selectors did not apply: %+v", filtered.Runs)
	}

	stdout.Reset()
	stderr.Reset()
	if exitCode := Main([]string{"--repo", repo, "--json", "runs", "list", "--limit", "2"}, &stdout, &stderr); exitCode != 0 {
		t.Fatalf("exit=%d stderr=%s", exitCode, stderr.String())
	}
	var limited runsListResult
	if err := json.Unmarshal(requireObservationJSON(t, stdout.Bytes(), "gaori.runs-list/v1")["data"], &limited); err != nil {
		t.Fatal(err)
	}
	if len(limited.Runs) != 2 {
		t.Fatalf("limit did not apply: %+v", limited.Runs)
	}
}

func TestRunsListCutover(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	clean := false
	writeRunsInsightRun(t, repo, "20260801T000000", runsInsightFixture{durationMS: 10, revision: runsRevisionA, dirty: &clean})
	writeRunsListStatus(t, repo, "20260802T000000", "web", []string{"web"}, model.RunStatusFailed, 7)

	page := func(args ...string) (map[string]json.RawMessage, string) {
		t.Helper()
		exit, out, stderr := runMain(t, append([]string{"--repo", repo, "--json", "runs", "list"}, args...)...)
		if exit != 0 || stderr != "" {
			t.Fatalf("%v exit=%d stdout=%q stderr=%q", args, exit, out, stderr)
		}
		fields := requireObservationJSON(t, []byte(out), "gaori.runs-list/v1")
		next := requireJSONFields(t, fields["page"], "next_cursor")
		var cursor string
		if err := json.Unmarshal(next["next_cursor"], &cursor); err != nil {
			t.Fatal(err)
		}
		return requireJSONFields(t, fields["data"], "runs", "skipped_runs"), cursor
	}
	first, cursor := page("--limit", "1")
	if !strings.HasPrefix(cursor, "v1.") || !strings.Contains(string(first["runs"]), `"native_id":"20260802T000000"`) {
		t.Fatalf("first page: %s cursor=%q", first["runs"], cursor)
	}
	second, exhausted := page("--limit", "1", "--cursor", cursor)
	if exhausted != "" {
		t.Fatalf("unexpected continuation: %q", exhausted)
	}
	var rows []map[string]json.RawMessage
	if err := json.Unmarshal(second["runs"], &rows); err != nil || len(rows) != 1 {
		t.Fatalf("second page: %s (%v)", second["runs"], err)
	}
	row := rows[0]
	for field, want := range map[string]string{
		"scope": `"standalone"`, "native_id": `"20260801T000000"`, "run_id": "null", "liveness": "null",
		"git_revision": `"` + runsRevisionA + `"`, "git_dirty": "false", "status": `"passed"`,
	} {
		if string(row[field]) != want {
			t.Errorf("%s=%s, want %s", field, row[field], want)
		}
	}
	empty, cursor := page("--tag", "unmatched")
	if string(empty["runs"]) != "[]" || cursor != "" {
		t.Fatalf("empty list: %s cursor=%q", empty["runs"], cursor)
	}
	if exit, out, stderr := runMain(t, "--repo", repo, "runs", "list", "--tag", "unmatched"); exit != 0 || stderr != "" || out != "No runs matched\nRuns: 0 (skipped=0)\n" {
		t.Fatalf("empty human list exit=%d stdout=%q stderr=%q", exit, out, stderr)
	}
	if exit, out, stderr := runMain(t, "runs", "list", "--version"); exit != 0 || stderr != "" || out != "gaori v0.1.20\n" {
		t.Fatalf("version shortcut: %d stdout=%q stderr=%q", exit, out, stderr)
	}
	if exit, out, stderr := runMain(t, "runs", "list", "--scope", "--version"); exit != 2 || out != "" || !strings.Contains(stderr, "unsupported scope") {
		t.Fatalf("local option value was consumed as a global flag: %d stdout=%q stderr=%q", exit, out, stderr)
	}

	// A half-populated terminal pair fails closed. Invalid page options take
	// precedence even when a selected directory contains corrupt evidence.
	statusPath := filepath.Join(repo, ".gaori", "runs", "standalone", "20260801T000000", "unit.status.json")
	statusBytes, err := os.ReadFile(statusPath)
	if err != nil {
		t.Fatal(err)
	}
	var status model.Status
	if err := json.Unmarshal(statusBytes, &status); err != nil {
		t.Fatal(err)
	}
	status.GitDirty = nil
	if err := artifacts.WriteStatusJSON(model.ArtifactPaths{BoundaryDir: repo, BaseDir: filepath.Dir(statusPath), StatusJSON: statusPath}, status); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		opts []string
		exit int
		code string
	}{
		{nil, 3, "artifact_integrity_error"},
		{[]string{"--limit", "0"}, 2, "invalid_arguments"},
		{[]string{"--limit", "51"}, 2, "invalid_arguments"},
		{[]string{"--cursor="}, 2, "cursor_invalid"},
		{[]string{"--cursor", "v1.bogus"}, 2, "cursor_invalid"},
	} {
		for _, jsonMode := range []bool{false, true} {
			args := []string{"--repo", repo}
			if jsonMode {
				args = append(args, "--json")
			}
			args = append(append(args, "runs", "list"), tc.opts...)
			exit, out, stderr := runMain(t, args...)
			if exit != tc.exit || stderr == "" {
				t.Fatalf("args=%v exit=%d stdout=%q stderr=%q", args, exit, out, stderr)
			}
			if jsonMode {
				requireObservationErrorJSON(t, []byte(out), tc.code)
			} else if out != "" {
				t.Fatalf("unexpected human output: %q", out)
			}
		}
	}
}

func TestRunsListIsReadOnlyAndHumanReadable(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	writeRunsListStatus(t, repo, "20260801T000000", "unit", []string{"go", "unit"}, model.RunStatusFailed, 1)

	var stdout, stderr bytes.Buffer
	if exitCode := Main([]string{"--repo", repo, "runs", "list"}, &stdout, &stderr); exitCode != 0 {
		t.Fatalf("exit=%d stderr=%s", exitCode, stderr.String())
	}
	output := stdout.String()
	for _, want := range []string{"unit", "tags=go,unit", "status=failed", "exit=1", "unit.summary.md", "Runs: 1"} {
		if !strings.Contains(output, want) {
			t.Fatalf("missing %q in output: %s", want, output)
		}
	}
	if _, err := os.Stat(filepath.Join(repo, ".gaori", "runs", "standalone", "20260801T000000", "unit.raw.log")); !os.IsNotExist(err) {
		t.Fatalf("runs list created or required raw evidence: %v", err)
	}
}

// New command options must not become globally reserved value-taking names, or
// they would swallow the trailing global option of an unrelated command whose
// operand happens to spell one of them.
func TestRunsListOptionNamesRemainUsableAsSearchOperands(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	for _, query := range []string{"--status", "--limit", "--cursor", "--context-ref", "--elapsed-ms", "--git-revision", "--proposal"} {
		var stdout, stderr bytes.Buffer
		if exitCode := Main([]string{"--repo", repo, "rules", "search", query, "--json"}, &stdout, &stderr); exitCode != 0 {
			t.Fatalf("query=%s exit=%d stdout=%s stderr=%s", query, exitCode, stdout.String(), stderr.String())
		}
		if strings.TrimSpace(stdout.String()) != "[]" {
			t.Fatalf("query=%s did not resolve --json as a global option: %q", query, stdout.String())
		}
	}
}

func TestRunsListRejectsUnsupportedInput(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	for _, args := range [][]string{
		{"--repo", repo, "runs"},
		{"--repo", repo, "runs", "show"},
		{"--repo", repo, "runs", "list", "extra"},
		{"--repo", repo, "runs", "list", "--status", "unknown"},
		{"--repo", repo, "runs", "list", "--limit", "-1"},
		{"--repo", repo, "runs", "list", "--tag", "bad tag"},
		{"--repo", repo, "--run-id", "parent", "runs", "list"},
		{"--repo", repo, "--output-dir", repo, "runs", "list"},
	} {
		var stdout, stderr bytes.Buffer
		if exitCode := Main(args, &stdout, &stderr); exitCode != 2 {
			t.Fatalf("args=%v exit=%d stdout=%s stderr=%s", args, exitCode, stdout.String(), stderr.String())
		}
		if stdout.Len() != 0 {
			t.Fatalf("args=%v produced stdout=%q", args, stdout.String())
		}
	}
}

func TestRunsStatsSelectorsAndHumanJSONParity(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	writeRunsInsightConfig(t, repo)
	clean, dirty := false, true
	writeRunsInsightRun(t, repo, "20260801T000000", runsInsightFixture{durationMS: 1000})
	writeRunsInsightRun(t, repo, "20260802T000000", runsInsightFixture{durationMS: 2000, revision: runsRevisionA, dirty: &clean})
	writeRunsInsightRun(t, repo, "20260803T000000", runsInsightFixture{durationMS: 3000, revision: runsRevisionA, dirty: &dirty})
	writeRunsInsightRun(t, repo, "20260804T000000", runsInsightFixture{status: model.RunStatusFailed, durationMS: 4000, revision: runsRevisionA, dirty: &clean, failures: []model.Failure{{ID: "F001", Signature: "assertion failed"}}})

	exitCode, output, stderr := runMain(t, "--repo", repo, "--json", "runs", "stats", "unit", "--git-revision", runsRevisionA, "--limit", "20")
	if exitCode != 0 {
		t.Fatalf("exit=%d stderr=%s", exitCode, stderr)
	}
	var stats insights.CommandStats
	if err := json.Unmarshal(requireObservationJSON(t, []byte(output), "gaori.runs-stats/v1")["data"], &stats); err != nil {
		t.Fatal(err)
	}
	if stats.Schema != "gaori-command-stats.v1" || stats.Selector.Policy != "clean_only" || stats.ObservedTerminalCount != 2 || stats.Outcomes["passed"].Count != 1 || stats.ClassifiedFailedRuns != 1 {
		t.Fatalf("clean stats = %+v", stats)
	}

	exitCode, output, stderr = runMain(t, "--repo", repo, "--json", "runs", "stats", "unit", "--git-revision", runsRevisionA, "--include-dirty", "--limit", "2")
	if exitCode != 0 {
		t.Fatalf("exit=%d stderr=%s", exitCode, stderr)
	}
	if err := json.Unmarshal(requireObservationJSON(t, []byte(output), "gaori.runs-stats/v1")["data"], &stats); err != nil {
		t.Fatal(err)
	}
	if stats.Selector.Policy != "include_dirty" || stats.ObservedTerminalCount != 2 || stats.Outcomes["failed"].Count != 1 || stats.Outcomes["passed"].Distribution.MeanMS != 3000 {
		t.Fatalf("include-dirty stats = %+v", stats)
	}

	exitCode, output, stderr = runMain(t, "--repo", repo, "runs", "stats", "unit", "--git-revision", runsRevisionA, "--include-dirty", "--limit", "2")
	if exitCode != 0 {
		t.Fatalf("exit=%d stderr=%s", exitCode, stderr)
	}
	for _, fact := range []string{"Command: unit", "policy=include_dirty", "revision=" + runsRevisionA, "Limit: 2", "Samples: observed=2", "passed: count=1 percentage=50.0%", "failed: count=1 percentage=50.0%", "classified=1", `signature="assertion failed"`} {
		if !strings.Contains(output, fact) {
			t.Fatalf("human output missing JSON fact %q:\n%s", fact, output)
		}
	}

	missingRevision := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	exitCode, output, stderr = runMain(t, "--repo", repo, "--json", "runs", "stats", "unit", "--git-revision", missingRevision)
	if exitCode != 0 {
		t.Fatalf("no match exit=%d stderr=%s", exitCode, stderr)
	}
	if err := json.Unmarshal(requireObservationJSON(t, []byte(output), "gaori.runs-stats/v1")["data"], &stats); err != nil {
		t.Fatal(err)
	}
	if stats.Availability != insights.NoMatchingSamples || stats.ObservedTerminalCount != 0 {
		t.Fatalf("no-match stats = %+v", stats)
	}
}

func TestRunsEstimateAvailableInsufficientAndReadOnly(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	writeRunsInsightConfig(t, repo)
	for i, duration := range []int64{1000, 2000, 3000, 4000, 5000} {
		writeRunsInsightRun(t, repo, time.Date(2026, 8, i+1, 0, 0, 0, 0, time.UTC).Format("20060102T150405"), runsInsightFixture{durationMS: duration})
	}
	before, err := os.ReadDir(filepath.Join(repo, ".gaori", "runs", "standalone"))
	if err != nil {
		t.Fatal(err)
	}
	exitCode, output, stderr := runMain(t, "--repo", repo, "--json", "runs", "estimate", "unit", "--elapsed-ms", "2500")
	if exitCode != 0 {
		t.Fatalf("exit=%d stderr=%s", exitCode, stderr)
	}
	var estimate insights.Estimate
	if err := json.Unmarshal(requireObservationJSON(t, []byte(output), "gaori.runs-estimate/v1")["data"], &estimate); err != nil {
		t.Fatal(err)
	}
	if estimate.Schema != "gaori-command-estimate.v1" || estimate.Availability != insights.Available || estimate.SuccessfulSampleCount != 5 || estimate.HistoricalCompletedCount == nil || *estimate.HistoricalCompletedCount != 2 || estimate.Targets["median"].RemainingMS != 500 {
		t.Fatalf("estimate = %+v", estimate)
	}
	exitCode, output, stderr = runMain(t, "--repo", repo, "runs", "estimate", "unit", "--elapsed-ms", "2500")
	if exitCode != 0 {
		t.Fatalf("exit=%d stderr=%s", exitCode, stderr)
	}
	for _, fact := range []string{"Elapsed: 2500 ms", "Successful samples: 5", "Historical completed: count=2 percentage=40.0%", "median: target_ms=3000 remaining_ms=500", "Conditional remaining: availability=available count=3"} {
		if !strings.Contains(output, fact) {
			t.Fatalf("human output missing JSON fact %q:\n%s", fact, output)
		}
	}
	after, err := os.ReadDir(filepath.Join(repo, ".gaori", "runs", "standalone"))
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Fatalf("read-only command changed evidence entries: before=%d after=%d", len(before), len(after))
	}
	if _, err := os.Stat(filepath.Join(repo, "must-not-run")); !os.IsNotExist(err) {
		t.Fatalf("configured child ran: %v", err)
	}

	smallRepo := t.TempDir()
	writeRunsInsightConfig(t, smallRepo)
	writeRunsInsightRun(t, smallRepo, "20260801T000000", runsInsightFixture{durationMS: 1000})
	exitCode, output, stderr = runMain(t, "--repo", smallRepo, "--json", "runs", "estimate", "unit", "--elapsed-ms", "1")
	if exitCode != 0 || stderr != "" {
		t.Fatalf("insufficient exit=%d stderr=%s", exitCode, stderr)
	}
	estimate = insights.Estimate{}
	if err := json.Unmarshal(requireObservationJSON(t, []byte(output), "gaori.runs-estimate/v1")["data"], &estimate); err != nil {
		t.Fatal(err)
	}
	if estimate.Availability != insights.InsufficientSamples || estimate.HistoricalCompletedCount != nil || estimate.Targets != nil {
		t.Fatalf("insufficient estimate = %+v", estimate)
	}
}

func TestRunsInsightsRejectInvalidInputAndUnsafeEvidence(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	writeRunsInsightConfig(t, repo)
	for _, args := range [][]string{
		{"--repo", repo, "runs", "stats"},
		{"--repo", repo, "runs", "stats", "missing"},
		{"--repo", repo, "runs", "stats", "unit", "--git-revision", "abc"},
		{"--repo", repo, "runs", "stats", "unit", "--include-dirty"},
		{"--repo", repo, "runs", "stats", "unit", "--limit", "0"},
		{"--repo", repo, "runs", "stats", "unit", "--limit", "51"},
		{"--repo", repo, "runs", "estimate", "unit"},
		{"--repo", repo, "runs", "estimate", "unit", "--elapsed-ms", "0"},
		{"--repo", repo, "runs", "estimate", "unit", "--elapsed-ms", "86400001"},
		{"--repo", repo, "--run-id", "fixed", "runs", "stats", "unit"},
		{"--repo", repo, "--output-dir", repo, "runs", "estimate", "unit", "--elapsed-ms", "1"},
	} {
		exitCode, stdout, _ := runMain(t, args...)
		if exitCode != int(model.ExitCodeConfigError) || stdout != "" {
			t.Fatalf("args=%v exit=%d stdout=%q", args, exitCode, stdout)
		}
		exitCode, stdout, stderr := runMain(t, append([]string{"--json"}, args...)...)
		if exitCode != 2 || stderr == "" {
			t.Fatalf("args=%v exit=%d stdout=%q stderr=%q", args, exitCode, stdout, stderr)
		}
		requireObservationErrorJSON(t, []byte(stdout), "invalid_arguments")
	}

	writeRunsInsightRun(t, repo, "20260802T000000", runsInsightFixture{durationMS: 1000})
	writeRunsInsightRun(t, repo, "20260801T000000", runsInsightFixture{durationMS: 1000})
	summaryPath := filepath.Join(repo, ".gaori", "runs", "standalone", "20260801T000000", "unit.summary.json")
	if err := os.WriteFile(summaryPath, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	exitCode, stdout, stderr := runMain(t, "--repo", repo, "--json", "runs", "stats", "unit")
	if exitCode != 0 || stderr != "" {
		t.Fatalf("corrupt regular JSON stats exit=%d stdout=%q stderr=%q", exitCode, stdout, stderr)
	}
	var stats insights.CommandStats
	if err := json.Unmarshal(requireObservationJSON(t, []byte(stdout), "gaori.runs-stats/v1")["data"], &stats); err != nil {
		t.Fatal(err)
	}
	if stats.ObservedTerminalCount != 1 || stats.SkippedRuns != 1 {
		t.Fatalf("unexpected resilient stats=%+v", stats)
	}
	exitCode, stdout, stderr = runMain(t, "--repo", repo, "--json", "runs", "estimate", "unit", "--elapsed-ms", "1")
	if exitCode != 0 || stderr != "" {
		t.Fatalf("corrupt regular JSON estimate exit=%d stdout=%q stderr=%q", exitCode, stdout, stderr)
	}

	outside := filepath.Join(t.TempDir(), "outside.json")
	if err := os.WriteFile(outside, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(summaryPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, summaryPath); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	exitCode, stdout, stderr = runMain(t, "--repo", repo, "runs", "stats", "unit")
	if exitCode != int(model.ExitCodeArtifactError) || stdout != "" || stderr == "" {
		t.Fatalf("unsafe evidence exit=%d stdout=%q stderr=%q", exitCode, stdout, stderr)
	}
	exitCode, stdout, stderr = runMain(t, "--repo", repo, "--json", "runs", "estimate", "unit", "--elapsed-ms", "1")
	if exitCode != 3 || stderr == "" {
		t.Fatalf("unsafe JSON history exit=%d stdout=%q stderr=%q", exitCode, stdout, stderr)
	}
	requireObservationErrorJSON(t, []byte(stdout), "artifact_integrity_error")
}

func TestRunsListContextRefFilteringValidationAndBounds(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	// Write a config whose redaction pattern would match SECRET42, verifying
	// that `runs list --context-ref` is config-free (ADR-0026 §7).
	if err := os.MkdirAll(filepath.Join(repo, ".gaori"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".gaori", "tester.yaml"), []byte(`version: 2
commands:
  unit:
    command: ["echo", "ok"]
    tags: [unit]
    parser: generic
    timeout_sec: 10
redaction:
  patterns:
    - name: secret
      regex: 'SECRET[0-9]+'
      replace: '<redacted>'
`), 0o644); err != nil {
		t.Fatal(err)
	}

	const (
		refA      = "aq:dolgorae:session:alpha"
		refB      = "aq:dolgorae:session:beta"
		refSecret = "aq:tool:task:SECRET42"
	)

	writeStatusWithRefs := func(scope, runID, cmdID string, updated time.Time, refs []string) {
		t.Helper()
		var dir string
		var relPrefix string
		if scope == "standalone" {
			dir = filepath.Join(repo, ".gaori", "runs", "standalone", runID)
			relPrefix = ".gaori/runs/standalone/" + runID
		} else {
			dir = filepath.Join(repo, ".gaori", "runs", "scoped", runID, "artifacts", "test")
			relPrefix = ".gaori/runs/scoped/" + runID + "/artifacts/test"
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		dur := int64(5)
		redacted := false
		summary := model.Summary{
			Status: model.RunStatusPassed, CommandID: cmdID, AttemptID: "att-" + runID + "-" + cmdID,
			Tags: []string{"unit"}, Parser: "generic", CommandArgv: []string{"echo", "ok"},
			ExitCode: 0, StartedAt: updated.Add(-time.Second), EndedAt: updated, DurationMS: dur,
			RawLog: relPrefix + "/" + cmdID + ".raw.log", RawLogSHA256: artifacts.SHA256([]byte("ok\n")),
			ExtractorStatus: model.ExtractorStatusNoMatch, Failures: []model.Failure{}, Warnings: []model.Warning{},
		}
		paths := model.ArtifactPaths{
			BoundaryDir: repo, BaseDir: dir,
			SummaryJSON: filepath.Join(dir, cmdID+".summary.json"),
			StatusJSON:  filepath.Join(dir, cmdID+".status.json"),
		}
		sumSHA, err := artifacts.WriteSummaryJSON(paths, summary)
		if err != nil {
			t.Fatal(err)
		}
		status := model.Status{
			Schema: model.StatusSchemaV1, Status: model.RunStatusPassed, CommandID: cmdID,
			AttemptID: summary.AttemptID, Tags: []string{"unit"}, DurationMS: &dur,
			RedactionConfigured: &redacted, ExitCode: 0, ExtractorStatus: model.ExtractorStatusNoMatch,
			SummaryPath: relPrefix + "/" + cmdID + ".summary.json", SummarySHA256: sumSHA,
			RawLogPath: summary.RawLog, RawLogSHA256: summary.RawLogSHA256,
			FailureSignatures: []string{}, WarningSignatures: []string{}, UpdatedAt: updated,
			ContextRefs: refs,
		}
		status.StatusHash = artifacts.ComputeStatusHash(status)
		if err := artifacts.WriteStatusJSON(paths, status); err != nil {
			t.Fatal(err)
		}
	}

	baseTime := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	writeStatusWithRefs("standalone", "20261221T120001", "unit", baseTime.Add(time.Second), []string{refA})
	writeStatusWithRefs("standalone", "20261221T120002", "unit", baseTime.Add(2*time.Second), []string{refB, refA})
	writeStatusWithRefs("standalone", "20261221T120003", "unit", baseTime.Add(3*time.Second), []string{refSecret})

	// Exact 187-byte vs 188-byte scoped.<run-id>.<command-id> boundary.
	// len("scoped.") = 7, len(".") = 1 -> runID(90) + cmdID(89) = 187 bytes; cmdID(90) = 188 bytes.
	runID90 := strings.Repeat("r", 90)
	cmdID89 := strings.Repeat("c", 89)
	cmdID90 := strings.Repeat("d", 90)
	native187 := "scoped." + runID90 + "." + cmdID89
	native188 := "scoped." + runID90 + "." + cmdID90
	if len(native187) != 187 || len(native188) != 188 {
		t.Fatalf("unexpected boundary lengths: %d %d", len(native187), len(native188))
	}
	writeStatusWithRefs("scoped", runID90, cmdID89, baseTime.Add(4*time.Second), []string{refA})
	writeStatusWithRefs("scoped", runID90, cmdID90, baseTime.Add(5*time.Second), []string{refA})

	// Non-terminal marker row with refA.
	markerDir := filepath.Join(repo, ".gaori", "runs", "scoped", "live-slot", "artifacts", "test")
	if err := os.MkdirAll(markerDir, 0o755); err != nil {
		t.Fatal(err)
	}
	markerJSON, err := json.Marshal(model.RunningMarker{
		AttemptID: "att-live", CommandID: "unit", Tags: []string{"unit"},
		Mode: model.RunModeConfigured, StartedAt: baseTime.Add(6 * time.Second), TimeoutSec: 30,
		ContextRefs: []string{refA},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(markerDir, "unit.running.json"), markerJSON, 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Config-free exact-match filtering (refSecret matches even though config has SECRET regex).
	exit, out, stderr := runMain(t, "--repo", repo, "--json", "runs", "list", "--context-ref", refSecret)
	if exit != 0 || stderr != "" {
		t.Fatalf("config-free refSecret filter exit=%d stderr=%q", exit, stderr)
	}
	env := requireObservationJSON(t, []byte(out), "gaori.runs-list/v1")
	var listRes runsListResult
	if err := json.Unmarshal(env["data"], &listRes); err != nil {
		t.Fatal(err)
	}
	if len(listRes.Runs) != 1 || listRes.Runs[0].NativeID != "20261221T120003" ||
		listRes.Runs[0].RunRef != "aq:gaori:run:20261221T120003" ||
		len(listRes.Runs[0].ContextRefs) != 1 || listRes.Runs[0].ContextRefs[0] != refSecret {
		t.Fatalf("unexpected refSecret row: %+v", listRes.Runs)
	}

	// 2. Scope all + --include-running + --context-ref refA returns 5 rows (2 standalone + 2 scoped terminal + 1 scoped marker)
	//    with 187B emitting run_ref and 188B omitting run_ref while preserving native_id and context_refs.
	exit, out, stderr = runMain(t, "--repo", repo, "--json", "runs", "list", "--scope", "all", "--include-running", "--context-ref", refA)
	if exit != 0 || stderr != "" {
		t.Fatalf("all+running refA exit=%d stderr=%q", exit, stderr)
	}
	env = requireObservationJSON(t, []byte(out), "gaori.runs-list/v1")
	var rawData struct {
		Runs []map[string]json.RawMessage `json:"runs"`
	}
	if err := json.Unmarshal(env["data"], &rawData); err != nil {
		t.Fatal(err)
	}
	if len(rawData.Runs) != 5 {
		t.Fatalf("expected 5 rows for refA, got %d: %s", len(rawData.Runs), env["data"])
	}
	byNative := map[string]map[string]json.RawMessage{}
	for _, r := range rawData.Runs {
		var nid string
		if err := json.Unmarshal(r["native_id"], &nid); err != nil {
			t.Fatal(err)
		}
		byNative[nid] = r
	}
	if string(byNative[native187]["run_ref"]) != `"`+"aq:gaori:run:"+native187+`"` {
		t.Fatalf("187B row run_ref = %s", byNative[native187]["run_ref"])
	}
	if _, present := byNative[native188]["run_ref"]; present {
		t.Fatalf("188B row must omit run_ref: %s", byNative[native188]["run_ref"])
	}
	if string(byNative[native188]["context_refs"]) != `["`+refA+`"]` {
		t.Fatalf("188B row context_refs = %s", byNative[native188]["context_refs"])
	}
	if string(byNative["scoped.live-slot.unit"]["run_ref"]) != `"aq:gaori:run:scoped.live-slot.unit"` ||
		string(byNative["scoped.live-slot.unit"]["context_refs"]) != `["`+refA+`"]` {
		t.Fatalf("marker row unexpected ref fields: %v", byNative["scoped.live-slot.unit"])
	}

	// Verify runs show --json on both 187B and 188B scoped native IDs.
	for _, tc := range []struct {
		nativeID   string
		wantRunRef string
	}{
		{native187, `"aq:gaori:run:` + native187 + `"`},
		{native188, ""},
	} {
		exit, out, stderr := runMain(t, "--repo", repo, "--json", "runs", "show", tc.nativeID)
		if exit != 0 || stderr != "" {
			t.Fatalf("runs show %s exit=%d stderr=%q", tc.nativeID, exit, stderr)
		}
		showEnv := requireObservationJSON(t, []byte(out), "gaori.runs-show/v1")
		var showFields map[string]json.RawMessage
		if err := json.Unmarshal(showEnv["data"], &showFields); err != nil {
			t.Fatal(err)
		}
		if string(showFields["native_id"]) != `"`+tc.nativeID+`"` || string(showFields["context_refs"]) != `["`+refA+`"]` {
			t.Fatalf("runs show %s fields: %s", tc.nativeID, showEnv["data"])
		}
		if tc.wantRunRef == "" {
			if _, has := showFields["run_ref"]; has {
				t.Fatalf("188B runs show must omit run_ref: %s", showEnv["data"])
			}
		} else if string(showFields["run_ref"]) != tc.wantRunRef {
			t.Fatalf("187B runs show run_ref = %s, want %s", showFields["run_ref"], tc.wantRunRef)
		}
	}

	// 3. Keyset cursor binding for --context-ref.
	exit, out, stderr = runMain(t, "--repo", repo, "--json", "runs", "list", "--limit", "1", "--context-ref", refA)
	if exit != 0 || stderr != "" {
		t.Fatalf("page1 exit=%d stderr=%q", exit, stderr)
	}
	page1Env := requireObservationJSON(t, []byte(out), "gaori.runs-list/v1")
	var page1Meta struct {
		NextCursor *string `json:"next_cursor"`
	}
	if err := json.Unmarshal(page1Env["page"], &page1Meta); err != nil || page1Meta.NextCursor == nil {
		t.Fatalf("page1 cursor missing: %s", page1Env["page"])
	}
	cursor := *page1Meta.NextCursor
	exit, out, stderr = runMain(t, "--repo", repo, "--json", "runs", "list", "--limit", "1", "--context-ref", refA, "--cursor", cursor)
	if exit != 0 || stderr != "" {
		t.Fatalf("page2 exit=%d stderr=%q", exit, stderr)
	}
	page2Env := requireObservationJSON(t, []byte(out), "gaori.runs-list/v1")
	var page2List runsListResult
	if err := json.Unmarshal(page2Env["data"], &page2List); err != nil {
		t.Fatal(err)
	}
	if len(page2List.Runs) != 1 || page2List.Runs[0].NativeID != "20261221T120001" {
		t.Fatalf("page2 unexpected runs: %+v", page2List.Runs)
	}
	if string(page2Env["page"]) != `{"next_cursor":null}` {
		t.Fatalf("page2 expected exhausted cursor, got %s", page2Env["page"])
	}
	for _, badArgs := range [][]string{
		{"--limit", "1", "--context-ref", refB, "--cursor", cursor},
		{"--limit", "1", "--cursor", cursor},
	} {
		exit, out, stderr := runMain(t, append([]string{"--repo", repo, "--json", "runs", "list"}, badArgs...)...)
		if exit != 2 || stderr == "" {
			t.Fatalf("cursor mismatch %v exit=%d stderr=%q", badArgs, exit, stderr)
		}
		requireObservationErrorJSON(t, []byte(out), "cursor_invalid")
	}

	// 4. Validation errors on runs list --context-ref (malformed, >256B, empty, repeated) -> exit 2 invalid_arguments.
	over256 := "aq:tool:kind:" + strings.Repeat("x", 250)
	for _, badFlags := range [][]string{
		{"--context-ref", "bad-ref-value"},
		{"--context-ref", over256},
		{"--context-ref", ""},
		{"--context-ref="},
		{"--context-ref", refA, "--context-ref", refB},
	} {
		exit, out, stderr := runMain(t, append([]string{"--repo", repo, "--json", "runs", "list"}, badFlags...)...)
		if exit != 2 || stderr == "" {
			t.Fatalf("invalid %v exit=%d stdout=%q stderr=%q", badFlags, exit, out, stderr)
		}
		requireObservationErrorJSON(t, []byte(out), "invalid_arguments")
		if strings.Contains(stderr, "bad-ref-value") {
			t.Fatalf("stderr echoed invalid ref: %q", stderr)
		}
	}
}
