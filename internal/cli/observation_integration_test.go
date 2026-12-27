//go:build integration

package cli

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/irootkernel/gaori/internal/artifacts"
	"github.com/irootkernel/gaori/internal/model"
	"github.com/irootkernel/gaori/internal/safety"
)

const (
	integrationObservationID = "scoped.slot.unit"
	firstObservationAttempt  = "00000000-0000-4000-8000-000000000001"
	nextObservationAttempt   = "00000000-0000-4000-8000-000000000002"
)

func observationIntegrationPairWithRef(t *testing.T, repo, command, attempt, reference, content string) (model.ArtifactPaths, model.Status, model.Summary) {
	t.Helper()
	paths, err := artifacts.PreparePaths(repo, "", "slot", command)
	if err != nil {
		t.Fatal(err)
	}
	if err := artifacts.WriteExcerpt(paths, filepath.Join(paths.BaseDir, filepath.FromSlash(reference)), content); err != nil {
		t.Fatal(err)
	}
	started := time.Date(2026, 12, 6, 1, 2, 3, 0, time.UTC)
	duration := int64(1)
	redacted := false
	summary := model.Summary{
		Status: model.RunStatusFailed, CommandID: command, AttemptID: attempt, Tags: []string{"unit"}, CommandArgv: []string{"argv-only-secret"},
		ExitCode: 1, ExtractorStatus: model.ExtractorStatusPrecise, StartedAt: started, EndedAt: started.Add(time.Millisecond), DurationMS: duration,
		RawLog: artifacts.Rel(repo, paths.RawLogPath), RawLogSHA256: artifacts.SHA256([]byte("raw")), FailureCount: 1,
		Failures: []model.Failure{{ID: "F001", Kind: "error", Signature: "failure", File: "/absolute/host/source.go", Excerpt: reference,
			ExcerptSHA256: artifacts.SHA256([]byte(content)), RawSpan: model.RawSpan{StartLine: 1, EndLine: 1}}},
	}
	status := model.Status{
		Schema: model.StatusSchemaV1, Status: summary.Status, CommandID: command, AttemptID: attempt, Tags: summary.Tags,
		ExitCode: summary.ExitCode, ExtractorStatus: summary.ExtractorStatus, UpdatedAt: summary.EndedAt, DurationMS: &duration,
		RedactionConfigured: &redacted, SummaryPath: artifacts.Rel(repo, paths.SummaryJSON), RawLogPath: summary.RawLog,
		RawLogSHA256: summary.RawLogSHA256, FailureSignatures: artifacts.FailureSignatureHashes(summary.Failures),
	}
	return paths, status, summary
}

func observationIntegrationPair(t *testing.T, repo, command, attempt, content string) (model.ArtifactPaths, model.Status, model.Summary) {
	t.Helper()
	return observationIntegrationPairWithRef(t, repo, command, attempt, "excerpts/"+command+"-F001.log", content)
}

func publishObservationIntegrationPair(t *testing.T, paths model.ArtifactPaths, status model.Status, summary model.Summary) {
	t.Helper()
	var err error
	status.SummarySHA256, err = artifacts.WriteSummaryJSON(paths, summary)
	if err != nil {
		t.Fatal(err)
	}
	status.StatusHash = artifacts.ComputeStatusHash(status)
	if err := artifacts.WriteStatusJSON(paths, status); err != nil {
		t.Fatal(err)
	}
}

func runObservationIntegration(t *testing.T, repo string, want int, args ...string) []byte {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Main(append([]string{"--json", "--repo", repo}, args...), &stdout, &stderr)
	if code != want || (want != 0) != (stderr.Len() > 0) {
		t.Fatalf("gaori %q exit=%d want=%d stdout=%s stderr=%s", args, code, want, &stdout, &stderr)
	}
	return stdout.Bytes()
}

func checkObservationIntegrationError(t *testing.T, repo, code string, retryable bool, args ...string) {
	t.Helper()
	var document observationErrorEnvelope
	if err := json.Unmarshal(runObservationIntegration(t, repo, 3, args...), &document); err != nil {
		t.Fatal(err)
	}
	if document.Schema != "gaori.error/v1" || document.Error.Code != code || document.Error.Retryable != retryable {
		t.Fatalf("gaori %q: %+v", args, document)
	}
}

func observationIntegrationData(t *testing.T, raw []byte, schema string) json.RawMessage {
	t.Helper()
	var document observationEnvelope
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	if document.Schema != schema || (len(document.Page) != 0) != (schema == runsListObservationSchema) ||
		document.Source.Revision != artifacts.ObservationRevision(document.Data, document.Page) {
		t.Fatalf("invalid envelope: %s", raw)
	}
	return document.Data
}

func TestObservationPublishWindow(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	paths, status, summary := observationIntegrationPair(t, repo, "unit", firstObservationAttempt, "evidence")
	publishObservationIntegrationPair(t, paths, status, summary)
	startMarker := func() *artifacts.RunningMarkerHandle {
		t.Helper()
		marker, err := artifacts.StartRunningMarker(paths, true, model.RunningMarker{
			AttemptID: nextObservationAttempt, CommandID: "unit", Tags: []string{"unit"}, Mode: model.RunModeConfigured,
			StartedAt: summary.StartedAt.Add(time.Minute), TimeoutSec: 10,
		}, safety.Redactor{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = marker.Close() })
		if !marker.LockSupported() {
			t.Skip("requires a filesystem that supports flock")
		}
		return marker
	}
	marker := startMarker()
	summary.AttemptID = nextObservationAttempt
	if _, err := artifacts.WriteSummaryJSON(paths, summary); err != nil {
		t.Fatal(err)
	}
	list := observationIntegrationData(t, runObservationIntegration(t, repo, 0, "runs", "list", "--scope", "scoped", "--include-running", "--run-id", "slot"), runsListObservationSchema)
	if !bytes.Contains(list, []byte(`"status":null`)) || !bytes.Contains(list, []byte(`"liveness":"running"`)) ||
		!bytes.Contains(list, []byte(`"attempt_id":"`+nextObservationAttempt+`"`)) {
		t.Fatalf("list did not classify the publish window from the marker: %s", list)
	}
	for _, args := range [][]string{{"runs", "show", integrationObservationID}, {"excerpt", integrationObservationID, "F001"}} {
		checkObservationIntegrationError(t, repo, "publish_in_progress", true, args...)
	}
	if err := marker.Close(); err != nil {
		t.Fatal(err)
	}
	show := observationIntegrationData(t, runObservationIntegration(t, repo, 0, "runs", "show", integrationObservationID), runsShowObservationSchema)
	if !bytes.Contains(show, []byte(`"liveness":"abandoned"`)) || !bytes.Contains(show, []byte(nextObservationAttempt)) {
		t.Fatalf("failed publish should leave the new attempt abandoned: %s", show)
	}
	checkObservationIntegrationError(t, repo, "run_not_finished", false, "excerpt", integrationObservationID, "F001")
	if err := os.Remove(paths.RunningMarker); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"runs", "show", integrationObservationID}, {"excerpt", integrationObservationID, "F001"}} {
		checkObservationIntegrationError(t, repo, "artifact_integrity_error", false, args...)
	}
	_ = startMarker()
	status.AttemptID = nextObservationAttempt
	status.ExitCode++
	publishObservationIntegrationPair(t, paths, status, summary)
	for _, args := range [][]string{{"runs", "show", integrationObservationID}, {"excerpt", integrationObservationID, "F001"}} {
		checkObservationIntegrationError(t, repo, "artifact_integrity_error", false, args...)
	}
}

func TestObservationAttemptBinding(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	for _, attempt := range []string{firstObservationAttempt, nextObservationAttempt} {
		paths, status, summary := observationIntegrationPair(t, repo, "unit", attempt, "excerpt for "+attempt)
		publishObservationIntegrationPair(t, paths, status, summary)
		show := observationIntegrationData(t, runObservationIntegration(t, repo, 0, "runs", "show", "--attempt-id", attempt, integrationObservationID), runsShowObservationSchema)
		if !bytes.Contains(show, []byte(`"attempt_id":"`+attempt+`"`)) {
			t.Fatalf("wrong show attempt: %s", show)
		}
		excerpt := observationIntegrationData(t, runObservationIntegration(t, repo, 0, "excerpt", "--attempt-id", attempt, integrationObservationID, "F001"), excerptObservationSchema)
		var got excerptObservationData
		if err := json.Unmarshal(excerpt, &got); err != nil || got.AttemptID != attempt || got.FailureID != "F001" ||
			got.Content != "excerpt for "+attempt || got.DigestStatus != "verified" || got.ExcerptSHA256 != summary.Failures[0].ExcerptSHA256 {
			t.Fatalf("excerpt=%+v err=%v", got, err)
		}
	}
	checkObservationIntegrationError(t, repo, "attempt_mismatch", false, "runs", "show", "--attempt-id", firstObservationAttempt, integrationObservationID)
	checkObservationIntegrationError(t, repo, "attempt_mismatch", false, "excerpt", "--attempt-id", firstObservationAttempt, integrationObservationID, "F001")
	otherPaths, otherStatus, otherSummary := observationIntegrationPair(t, repo, "other", firstObservationAttempt, "different F001 content")
	publishObservationIntegrationPair(t, otherPaths, otherStatus, otherSummary)
	unitExcerpt := observationIntegrationData(t, runObservationIntegration(t, repo, 0, "excerpt", "--attempt-id", nextObservationAttempt, integrationObservationID, "F001"), excerptObservationSchema)
	var gotUnit excerptObservationData
	if err := json.Unmarshal(unitExcerpt, &gotUnit); err != nil || gotUnit.Content != "excerpt for "+nextObservationAttempt || gotUnit.DigestStatus != "verified" {
		t.Fatalf("scoped unit excerpt collided with other command: %+v err=%v", gotUnit, err)
	}
	otherExcerpt := observationIntegrationData(t, runObservationIntegration(t, repo, 0, "excerpt", "--attempt-id", firstObservationAttempt, "scoped.slot.other", "F001"), excerptObservationSchema)
	var gotOther excerptObservationData
	if err := json.Unmarshal(otherExcerpt, &gotOther); err != nil || gotOther.Content != "different F001 content" || gotOther.DigestStatus != "verified" {
		t.Fatalf("scoped other excerpt mismatch: %+v err=%v", gotOther, err)
	}

	t.Run("tampered excerpt bytes fail integrity", func(t *testing.T) {
		t.Parallel()
		tamperRepo := t.TempDir()
		paths, status, summary := observationIntegrationPair(t, tamperRepo, "unit", firstObservationAttempt, "original excerpt")
		publishObservationIntegrationPair(t, paths, status, summary)
		if err := os.WriteFile(filepath.Join(paths.ExcerptsDir, "unit-F001.log"), []byte("tampered excerpt"), 0o644); err != nil {
			t.Fatal(err)
		}
		checkObservationIntegrationError(t, tamperRepo, "artifact_integrity_error", false, "excerpt", "--attempt-id", firstObservationAttempt, integrationObservationID, "F001")
	})

	t.Run("legacy excerpts/F001.log collision fails integrity", func(t *testing.T) {
		t.Parallel()
		legacyRepo := t.TempDir()
		unitPaths, unitStatus, unitSummary := observationIntegrationPairWithRef(t, legacyRepo, "unit", nextObservationAttempt, "excerpts/F001.log", "unit legacy excerpt")
		publishObservationIntegrationPair(t, unitPaths, unitStatus, unitSummary)
		legacyOtherPaths, legacyOtherStatus, legacyOtherSummary := observationIntegrationPairWithRef(t, legacyRepo, "other", firstObservationAttempt, "excerpts/F001.log", "other legacy excerpt")
		publishObservationIntegrationPair(t, legacyOtherPaths, legacyOtherStatus, legacyOtherSummary)
		checkObservationIntegrationError(t, legacyRepo, "artifact_integrity_error", false, "excerpt", "--attempt-id", nextObservationAttempt, integrationObservationID, "F001")
		_ = runObservationIntegration(t, legacyRepo, 0, "excerpt", "scoped.slot.other", "F001")
	})
}

func TestObservationLegacyAndSensitivity(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	paths, status, summary := observationIntegrationPair(t, repo, "unit", firstObservationAttempt, "evidence")
	publishObservationIntegrationPair(t, paths, status, summary)
	if err := os.WriteFile(paths.RawLogPath, []byte("raw"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(paths.RawLogPath); err != nil {
		t.Fatal(err)
	}
	list := func() []string {
		t.Helper()
		var entries []string
		err := filepath.WalkDir(repo, func(filename string, _ fs.DirEntry, err error) error {
			entries = append(entries, filename)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return entries
	}
	before := list()
	show := observationIntegrationData(t, runObservationIntegration(t, repo, 0, "runs", "show", integrationObservationID), runsShowObservationSchema)
	if !bytes.Contains(show, []byte(`"file":"/absolute/host/source.go"`)) || !bytes.Contains(show, []byte(`"redaction_configured":false`)) ||
		bytes.Contains(show, []byte("argv-only-secret")) || bytes.Contains(show, []byte("command_argv")) || bytes.Contains(show, []byte("raw_log")) {
		t.Fatalf("unexpected sensitivity projection: %s", show)
	}
	_ = runObservationIntegration(t, repo, 0, "excerpt", integrationObservationID, "F001")
	checkObservationIntegrationError(t, repo, "failure_not_found", false, "excerpt", integrationObservationID, "F999")
	if after := list(); !slices.Equal(before, after) {
		t.Fatalf("reads modified evidence paths: before=%q after=%q", before, after)
	}
	status.Schema, status.AttemptID, status.RedactionConfigured, status.DurationMS = "", "", nil, nil
	summary.AttemptID, summary.Failures[0].ExcerptSHA256 = "", ""
	publishObservationIntegrationPair(t, paths, status, summary)
	show = observationIntegrationData(t, runObservationIntegration(t, repo, 0, "runs", "show", integrationObservationID), runsShowObservationSchema)
	for _, absent := range []string{"excerpt_sha256", "attempt_id", "redaction_configured"} {
		if strings.Contains(string(show), absent) {
			t.Fatalf("legacy field %q must be omitted: %s", absent, show)
		}
	}
	checkObservationIntegrationError(t, repo, "excerpt_unverified_legacy", false, "excerpt", integrationObservationID, "F001")
	checkObservationIntegrationError(t, repo, "attempt_mismatch", false, "runs", "show", "--attempt-id", firstObservationAttempt, integrationObservationID)
	checkObservationIntegrationError(t, repo, "attempt_mismatch", false, "excerpt", "--attempt-id", firstObservationAttempt, integrationObservationID, "F001")
	if data := observationIntegrationData(t, runObservationIntegration(t, repo, 0, "excerpt", "--summary", paths.SummaryJSON, "F001"), excerptObservationSchema); string(data) != `{"content":"evidence","excerpt_path":"excerpts/unit-F001.log","failure_id":"F001"}` {
		t.Fatalf("legacy data=%s", data)
	}
}
