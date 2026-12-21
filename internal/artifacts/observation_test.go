package artifacts

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/irootkernel/gaori/internal/model"
	"github.com/irootkernel/gaori/internal/safety"
)

const observationStamp = "20261206T010203-001"

func observationFixture(t *testing.T, scoped bool) (string, string, model.ArtifactPaths) {
	t.Helper()
	repo := t.TempDir()
	id := observationStamp
	dir := filepath.Join(repo, ".gaori", "runs", "standalone", id)
	if scoped {
		id = "scoped.slot.unit"
		dir = filepath.Join(repo, ".gaori", "runs", "scoped", "slot", "artifacts", "test")
	}
	paths := pathsForBase(repo, dir, "unit")
	if err := os.MkdirAll(paths.ExcerptsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return repo, id, paths
}

func observationPair(repo string, paths model.ArtifactPaths) (model.Status, model.Summary) {
	gitDirty := false
	redacted := false
	started := time.Date(2026, 12, 6, 1, 2, 3, 0, time.UTC)
	summary := model.Summary{
		CommandID: "unit", AttemptID: "old", Status: model.RunStatusFailed, Tags: []string{"unit"}, ExitCode: 1,
		RawLog: Rel(repo, paths.RawLogPath), RawLogSHA256: SHA256([]byte("raw")), ExtractorStatus: model.ExtractorStatusPrecise,
		GitRevision: strings.Repeat("a", 40), GitDirty: &gitDirty, StartedAt: started, EndedAt: started.Add(time.Millisecond),
		DurationMS: 1, CommandArgv: []string{"argv-only"}, FailureCount: 1, WarningCount: 1,
		Failures: []model.Failure{{ID: "F001", Signature: "failed", Excerpt: "excerpts/F001.log", ExcerptSHA256: SHA256([]byte("evidence"))}},
		Warnings: []model.Warning{{ID: "W001", Signature: "warning"}},
	}
	duration := summary.DurationMS
	status := model.Status{
		Schema: model.StatusSchemaV1, Status: summary.Status, CommandID: summary.CommandID, AttemptID: summary.AttemptID,
		Tags: summary.Tags, ExitCode: summary.ExitCode, ExtractorStatus: summary.ExtractorStatus, SummaryPath: Rel(repo, paths.SummaryJSON),
		RawLogPath: summary.RawLog, RawLogSHA256: summary.RawLogSHA256, FailureSignatures: FailureSignatureHashes(summary.Failures),
		WarningSignatures: WarningSignatureHashes(summary.Warnings), GitRevision: summary.GitRevision, GitDirty: summary.GitDirty,
		DurationMS: &duration, RedactionConfigured: &redacted, UpdatedAt: summary.EndedAt,
	}
	return status, summary
}

func writeObservationPair(t *testing.T, paths model.ArtifactPaths, status model.Status, summary model.Summary) {
	t.Helper()
	var err error
	status.SummarySHA256, err = WriteSummaryJSON(paths, summary)
	if err != nil {
		t.Fatal(err)
	}
	status.StatusHash = ComputeStatusHash(status)
	if err := WriteStatusJSON(paths, status); err != nil {
		t.Fatal(err)
	}
}

func writeObservationMarker(t *testing.T, filename, attempt string) {
	t.Helper()
	marker := model.RunningMarker{AttemptID: attempt, CommandID: "unit", Tags: []string{"unit"}, Mode: model.RunModeConfigured,
		StartedAt: time.Date(2026, 12, 6, 1, 2, 3, 0, time.UTC), TimeoutSec: 10}
	data, err := json.Marshal(marker)
	if err != nil {
		t.Fatal(err)
	}
	writeObservationBytes(t, filename, data)
}

func writeObservationBytes(t *testing.T, filename string, data []byte) {
	t.Helper()
	if err := os.WriteFile(filename, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestObservationNativeIDAndContainment(t *testing.T) {
	t.Parallel()
	for _, scoped := range []bool{false, true} {
		repo, id, paths := observationFixture(t, scoped)
		status, summary := observationPair(repo, paths)
		writeObservationPair(t, paths, status, summary)
		writeObservationBytes(t, filepath.Join(paths.BaseDir, ".hidden.status.json"), []byte("partial"))
		run, err := ObserveRun(repo, id)
		if err != nil || run.Status == nil || run.NativeID != id || (run.RunID != "") != scoped {
			t.Fatalf("id=%s run=%+v err=%v", id, run, err)
		}
	}
	for _, id := range []string{"", "../" + observationStamp, `/` + observationStamp, `..\` + observationStamp,
		"20261206T010203-000", "scoped.slot.extra.unit", "scoped..unit", "scoped.slot.bad/name", `scoped.slot.bad\name`} {
		if _, err := ObserveRun(t.TempDir(), id); !errors.Is(err, ObservationInvalidArguments) {
			t.Errorf("native ID %q: %v", id, err)
		}
	}
	repo, id, paths := observationFixture(t, false)
	longID := "scoped." + strings.Repeat("a", 190) + ".unit"
	if _, err := ObserveRun(repo, longID); !errors.Is(err, ObservationRunNotFound) {
		t.Errorf("long valid native ID: %v", err)
	}
	customDir := filepath.Join(repo, "custom", "runs", id)
	if err := os.MkdirAll(filepath.Dir(customDir), 0o755); err != nil {
		t.Fatal(err)
	}
	status, summary := observationPair(repo, paths)
	writeObservationPair(t, paths, status, summary)
	writeObservationBytes(t, filepath.Join(paths.BaseDir, "other.status.json"), []byte("{}"))
	if _, err := ObserveRun(repo, id); !errors.Is(err, ObservationIntegrityError) {
		t.Fatalf("multiple stems: %v", err)
	}
	if err := os.Remove(filepath.Join(paths.BaseDir, "other.status.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(paths.BaseDir, customDir); err != nil {
		t.Fatal(err)
	}
	if _, err := ObserveRun(repo, id); !errors.Is(err, ObservationRunNotFound) {
		t.Fatalf("custom run: %v", err)
	}
	if err := os.Symlink(customDir, paths.BaseDir); err != nil {
		t.Fatal(err)
	}
	if _, err := ObserveRun(repo, id); !errors.Is(err, ObservationIntegrityError) {
		t.Fatalf("symlinked standalone root: %v", err)
	}
	for _, victim := range []string{"status", "marker", "summary", "excerpts", "excerpt"} {
		t.Run(victim, func(t *testing.T) {
			repo, id, paths := observationFixture(t, true)
			status, summary := observationPair(repo, paths)
			writeObservationPair(t, paths, status, summary)
			excerptPath := filepath.Join(paths.ExcerptsDir, "F001.log")
			if victim == "excerpts" || victim == "excerpt" {
				writeObservationBytes(t, excerptPath, []byte("evidence"))
			}
			victims := map[string]string{"status": paths.StatusJSON, "marker": paths.RunningMarker, "summary": paths.SummaryJSON,
				"excerpts": paths.ExcerptsDir, "excerpt": excerptPath}
			filename := victims[victim]
			target := filepath.Join(paths.BaseDir, "relocated")
			if victim == "marker" || victim == "excerpt" {
				target = filepath.Join(t.TempDir(), "outside")
			}
			if victim == "marker" {
				writeObservationMarker(t, filename, status.AttemptID)
			}
			if err := os.Rename(filename, target); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, filename); err != nil {
				t.Fatal(err)
			}
			run, err := ObserveRun(repo, id)
			if victim == "excerpts" || victim == "excerpt" {
				if err != nil {
					t.Fatal(err)
				}
				_, _, err = run.ReadExcerpt("F001")
			}
			if !errors.Is(err, ObservationIntegrityError) {
				t.Fatalf("symlinked %s: %v", victim, err)
			}
		})
	}
}

func TestObservationMarkerRows(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, marker, status, liveness string
		lock                           advisoryLockOutcome
		wantErr                        ObservationError
		damagedSummary                 bool
	}{
		{name: "row 1 legacy", status: "legacy"},
		{name: "row 2 held", marker: "old", status: "old", lock: advisoryLockContended},
		{name: "row 2 unlocked", marker: "old", status: "old", lock: advisoryLockAcquired},
		{name: "row 3 older", marker: "new", status: "old", lock: advisoryLockContended, liveness: "running"},
		{name: "row 3 absent", marker: "new", lock: advisoryLockContended, liveness: "running"},
		{name: "row 4 failed publish", marker: "new", status: "old", lock: advisoryLockAcquired, liveness: "abandoned", damagedSummary: true},
		{name: "row 4 legacy", marker: "new", status: "legacy", lock: advisoryLockAcquired, liveness: "abandoned"},
		{name: "row 4 absent", marker: "new", lock: advisoryLockAcquired, liveness: "abandoned"},
		{name: "row 5 older", marker: "new", status: "old", lock: advisoryLockUnsupported, liveness: "unknown"},
		{name: "row 5 absent", marker: "new", lock: advisoryLockUnsupported, liveness: "unknown"},
		{name: "absent both", wantErr: ObservationRunNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, id, paths := observationFixture(t, true)
			if tc.marker != "" {
				writeObservationMarker(t, paths.RunningMarker, tc.marker)
			}
			if tc.status != "" {
				status, summary := observationPair(repo, paths)
				if tc.status == "legacy" {
					status.Schema, status.AttemptID, summary.AttemptID = "", "", ""
					status.RedactionConfigured = nil
				}
				writeObservationPair(t, paths, status, summary)
				if tc.damagedSummary {
					summary.AttemptID = tc.marker
					if _, err := WriteSummaryJSON(paths, summary); err != nil {
						t.Fatal(err)
					}
				}
			}
			probes := 0
			run, err := observeRunWithLocker(repo, id, func(file *os.File, exclusive bool) (advisoryLockOutcome, error) {
				probes++
				if filepath.Base(file.Name()) != filepath.Base(paths.RunningMarker) || exclusive {
					t.Fatalf("unexpected probe %s exclusive=%t", file.Name(), exclusive)
				}
				return tc.lock, nil
			})
			if (probes == 1) != (tc.marker != "") {
				t.Fatalf("probes=%d marker=%q", probes, tc.marker)
			}
			if tc.wantErr != "" {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("got %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil || run.Liveness != tc.liveness || (run.Status == nil) != (tc.liveness != "") {
				t.Fatalf("run=%+v err=%v", run, err)
			}
			if run.Marker != nil && run.AttemptID() != tc.marker {
				t.Fatalf("wrong attempt: %q", run.AttemptID())
			}
		})
	}
	for _, event := range []string{"replace", "unlink", "publish", "replace twice"} {
		t.Run(event, func(t *testing.T) {
			repo, id, paths := observationFixture(t, true)
			writeObservationMarker(t, paths.RunningMarker, "new")
			status, summary := observationPair(repo, paths)
			probes := 0
			run, err := observeRunWithLocker(repo, id, func(_ *os.File, _ bool) (advisoryLockOutcome, error) {
				probes++
				if probes == 1 || event == "replace twice" {
					switch event {
					case "replace", "replace twice":
						temp := paths.RunningMarker + ".tmp"
						writeObservationMarker(t, temp, "replacement")
						if err := os.Rename(temp, paths.RunningMarker); err != nil {
							t.Fatal(err)
						}
					case "unlink", "publish":
						status.AttemptID, summary.AttemptID = "new", "new"
						writeObservationPair(t, paths, status, summary)
						if event == "unlink" {
							if err := os.Remove(paths.RunningMarker); err != nil {
								t.Fatal(err)
							}
						}
					}
				}
				return advisoryLockAcquired, nil
			})
			switch event {
			case "replace twice":
				if !errors.Is(err, ObservationIntegrityError) || !errors.Is(err, errObservationChanged) || probes != 2 {
					t.Fatalf("probes=%d error=%v", probes, err)
				}
			case "replace":
				if err != nil || probes != 2 || run.Liveness != "abandoned" || run.AttemptID() != "replacement" {
					t.Fatalf("run=%+v probes=%d err=%v", run, probes, err)
				}
			default:
				if err != nil || probes != 1 || run.Status == nil || run.AttemptID() != "new" {
					t.Fatalf("run=%+v probes=%d err=%v", run, probes, err)
				}
			}
		})
	}
}

func TestObservationStatusRechecksMarkerInode(t *testing.T) {
	t.Parallel()
	repo, _, paths := observationFixture(t, true)
	markerName := filepath.Base(paths.RunningMarker)
	writeObservationMarker(t, paths.RunningMarker, "old")
	root, err := os.OpenRoot(paths.BaseDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	marker, markerInfo, _, err := probeObservationMarker(root, markerName, func(*os.File, bool) (advisoryLockOutcome, error) {
		return advisoryLockAcquired, nil
	})
	if err != nil || marker == nil || marker.AttemptID != "old" {
		t.Fatalf("probe marker=%+v, err=%v", marker, err)
	}

	replacement := paths.RunningMarker + ".replacement"
	writeObservationMarker(t, replacement, "new")
	if err := os.Rename(replacement, paths.RunningMarker); err != nil {
		t.Fatal(err)
	}
	status, summary := observationPair(repo, paths)
	status.AttemptID, summary.AttemptID = "new", "new"
	writeObservationPair(t, paths, status, summary)
	if got, err := readObservationStatusAfterMarker(root, filepath.Base(paths.StatusJSON), markerName, markerInfo); !errors.Is(err, errObservationChanged) || got != nil {
		t.Fatalf("status=%+v, err=%v, want a retry after replacement", got, err)
	}
}

func TestObservationMarkerMetadata(t *testing.T) {
	t.Parallel()
	redactor, err := safety.NewRedactor([]model.RedactionPattern{{Name: "command", Regex: `^unit$`, Replace: ""}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		redactor  safety.Redactor
		timeout   int
		wantError error
	}{
		{name: "redacted empty command", redactor: redactor, timeout: 10},
		{name: "zero timeout", wantError: ObservationIntegrityError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, id, paths := observationFixture(t, true)
			_, data, err := PrepareRunningMarker(model.RunningMarker{
				AttemptID: "pending", CommandID: "unit", Mode: model.RunModeConfigured,
				StartedAt: time.Date(2026, 12, 6, 1, 2, 3, 0, time.UTC), TimeoutSec: tc.timeout,
			}, tc.redactor)
			if err != nil {
				t.Fatal(err)
			}
			writeObservationBytes(t, paths.RunningMarker, data)
			run, err := observeRunWithLocker(repo, id, func(_ *os.File, _ bool) (advisoryLockOutcome, error) {
				return advisoryLockUnsupported, nil
			})
			if !errors.Is(err, tc.wantError) {
				t.Fatalf("error = %v, want %v", err, tc.wantError)
			}
			if tc.wantError == nil && (run.Marker == nil || run.Marker.CommandID != "" || run.Liveness != "unknown") {
				t.Fatalf("run = %+v, want observed marker with a redacted empty command ID", run)
			}
		})
	}
}

func TestObservationArtifactIntegrity(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		alter func(*model.Status, *model.Summary)
	}{
		{"schema", func(s *model.Status, _ *model.Summary) { s.Schema = "v2" }},
		{"terminal enum", func(s *model.Status, _ *model.Summary) { s.Status = "running" }},
		{"summary locator", func(s *model.Status, _ *model.Summary) { s.SummaryPath = "../other" }},
		{"status parity", func(_ *model.Status, s *model.Summary) { s.Status = model.RunStatusKilled }},
		{"command", func(_ *model.Status, s *model.Summary) { s.CommandID = "other" }},
		{"tags", func(_ *model.Status, s *model.Summary) { s.Tags = []string{"other"} }},
		{"exit code", func(_ *model.Status, s *model.Summary) { s.ExitCode = 2 }},
		{"extractor", func(_ *model.Status, s *model.Summary) { s.ExtractorStatus = model.ExtractorStatusPartial }},
		{"raw locator", func(_ *model.Status, s *model.Summary) { s.RawLog = "other.log" }},
		{"raw digest", func(_ *model.Status, s *model.Summary) { s.RawLogSHA256 = SHA256(nil) }},
		{"failure hashes", func(s *model.Status, _ *model.Summary) { s.FailureSignatures = nil }},
		{"warning hashes", func(s *model.Status, _ *model.Summary) { s.WarningSignatures = nil }},
		{"Git revision", func(_ *model.Status, s *model.Summary) { s.GitRevision = strings.Repeat("b", 40) }},
		{"Git dirty", func(_ *model.Status, s *model.Summary) { dirty := true; s.GitDirty = &dirty }},
		{"Git half pair", func(s *model.Status, _ *model.Summary) { s.GitDirty = nil }},
		{"attempt mismatch", func(_ *model.Status, s *model.Summary) { s.AttemptID = "other" }},
		{"both attempts empty", func(s *model.Status, summary *model.Summary) { s.AttemptID, summary.AttemptID = "", "" }},
		{"duration mismatch", func(_ *model.Status, s *model.Summary) { s.DurationMS++ }},
		{"null duration with argv", func(s *model.Status, _ *model.Summary) { s.DurationMS = nil }},
		{"v1 redaction absent", func(s *model.Status, _ *model.Summary) { s.RedactionConfigured = nil }},
		{"v1 excerpt digest absent", func(_ *model.Status, s *model.Summary) { s.Failures[0].ExcerptSHA256 = "" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, id, paths := observationFixture(t, false)
			status, summary := observationPair(repo, paths)
			tc.alter(&status, &summary)
			writeObservationPair(t, paths, status, summary)
			if _, err := ObserveRun(repo, id); !errors.Is(err, ObservationIntegrityError) {
				t.Fatalf("error=%v", err)
			}
		})
	}
	t.Run("v1 redaction null", func(t *testing.T) {
		repo, id, paths := observationFixture(t, true)
		status, summary := observationPair(repo, paths)
		var err error
		status.SummarySHA256, err = WriteSummaryJSON(paths, summary)
		if err != nil {
			t.Fatal(err)
		}
		status.StatusHash = ComputeStatusHash(status)
		data, err := json.Marshal(struct {
			model.Status
			RedactionConfigured *bool `json:"redaction_configured"`
		}{Status: status})
		if err != nil {
			t.Fatal(err)
		}
		writeObservationBytes(t, paths.StatusJSON, data)
		if _, err := ObserveRun(repo, id); !errors.Is(err, ObservationIntegrityError) {
			t.Fatalf("error=%v", err)
		}
	})
	for _, name := range []string{"status hash", "status JSON", "marker size", "summary size", "summary digest", "status directory"} {
		t.Run(name, func(t *testing.T) {
			repo, id, paths := observationFixture(t, true)
			status, summary := observationPair(repo, paths)
			writeObservationPair(t, paths, status, summary)
			switch name {
			case "status hash":
				status.StatusHash = SHA256(nil)
				if err := WriteStatusJSON(paths, status); err != nil {
					t.Fatal(err)
				}
			case "status JSON":
				writeObservationBytes(t, paths.StatusJSON, []byte("{"))
			case "marker size":
				writeObservationBytes(t, paths.RunningMarker, make([]byte, safety.MaxRunningMarkerBytes+1))
			case "summary size":
				writeObservationBytes(t, paths.SummaryJSON, make([]byte, safety.MaxSummaryBytes+1))
			case "summary digest":
				writeObservationBytes(t, paths.SummaryJSON, []byte("{}"))
			case "status directory":
				if err := os.Remove(paths.StatusJSON); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(paths.StatusJSON, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := ObserveRun(repo, id); !errors.Is(err, ObservationIntegrityError) {
				t.Fatalf("error=%v", err)
			}
		})
	}
	t.Run("excerpt", func(t *testing.T) {
		repo, id, paths := observationFixture(t, true)
		status, summary := observationPair(repo, paths)
		writeObservationPair(t, paths, status, summary)
		run, err := ObserveRun(repo, id)
		if err != nil {
			t.Fatal(err)
		}
		excerpt := filepath.Join(paths.ExcerptsDir, "F001.log")
		for _, data := range [][]byte{nil, make([]byte, safety.MaxExcerptBytes+1), []byte("wrong")} {
			if data != nil {
				writeObservationBytes(t, excerpt, data)
			}
			if _, _, err := run.ReadExcerpt("F001"); !errors.Is(err, ObservationIntegrityError) {
				t.Fatalf("error=%v", err)
			}
		}
		writeObservationBytes(t, excerpt, []byte("evidence"))
		if _, got, err := run.ReadExcerpt("F001"); err != nil || string(got) != "evidence" {
			t.Fatalf("excerpt=%q err=%v", got, err)
		}
		for _, ref := range []string{"../F001.log", "excerpts/../unit.status.json", "excerpts//F001.log", `excerpts/..\F001.log`} {
			summary.Failures[0].Excerpt = ref
			writeObservationPair(t, paths, status, summary)
			run, err := ObserveRun(repo, id)
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := run.ReadExcerpt("F001"); !errors.Is(err, ObservationIntegrityError) {
				t.Fatalf("unsafe excerpt %q: %v", ref, err)
			}
		}
	})
}
