package artifacts

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/irootkernel/gaori/internal/model"
	"github.com/irootkernel/gaori/internal/safety"
)

func TestSelfRunRefBoundsAndGrammar(t *testing.T) {
	t.Parallel()

	ref, ok := SelfRunRef("20261129T014755")
	if !ok || ref != "aq:gaori:run:20261129T014755" {
		t.Fatalf("standalone stamp: ref=%q ok=%v", ref, ok)
	}
	ref, ok = SelfRunRef("20261129T014755-001")
	if !ok || ref != "aq:gaori:run:20261129T014755-001" {
		t.Fatalf("standalone suffixed stamp: ref=%q ok=%v", ref, ok)
	}

	// Exact 187-byte scoped.<run-id>.<command-id> boundary is accepted; 188 bytes is omitted.
	// len("scoped.") = 7, len(".") = 1 -> runID + cmdID = 179 for 187 bytes.
	scoped187 := "scoped." + strings.Repeat("r", 90) + "." + strings.Repeat("c", 89)
	if len(scoped187) != safety.MaxContextRefNativeIDBytes {
		t.Fatalf("scoped187 len = %d, want %d", len(scoped187), safety.MaxContextRefNativeIDBytes)
	}
	ref, ok = SelfRunRef(scoped187)
	if !ok || ref != "aq:gaori:run:"+scoped187 {
		t.Fatalf("187-byte scoped ref: ref=%q ok=%v", ref, ok)
	}

	scoped188 := scoped187 + "x"
	if len(scoped188) != safety.MaxContextRefNativeIDBytes+1 {
		t.Fatalf("scoped188 len = %d, want %d", len(scoped188), safety.MaxContextRefNativeIDBytes+1)
	}
	if ref, ok := SelfRunRef(scoped188); ok || ref != "" {
		t.Fatalf("188-byte scoped ref must be omitted: ref=%q ok=%v", ref, ok)
	}

	for _, bad := range []string{"", ".leading-dot", "bad/slash", "has space", "has:colon"} {
		if ref, ok := SelfRunRef(bad); ok || ref != "" {
			t.Fatalf("SelfRunRef(%q) = (%q, %v), want (\"\", false)", bad, ref, ok)
		}
	}
}

func TestContextRefsStorageIsolationAndAllowances(t *testing.T) {
	t.Parallel()

	maxTool := "t" + strings.Repeat("a", 31)
	maxKind := "k" + strings.Repeat("b", 31)
	maxRefs := make([]string, safety.MaxContextRefs)
	for i := range maxRefs {
		idPrefix := fmt.Sprintf("r%02d-", i)
		nativeID := idPrefix + strings.Repeat("x", safety.MaxContextRefNativeIDBytes-len(idPrefix))
		maxRefs[i] = "aq:" + maxTool + ":" + maxKind + ":" + nativeID
		if len(maxRefs[i]) != safety.MaxContextRefBytes {
			t.Fatalf("ref %d len = %d, want %d", i, len(maxRefs[i]), safety.MaxContextRefBytes)
		}
	}
	// Preserve caller order (reverse alphabetical) and verify no sorting or redaction.
	slices.Reverse(maxRefs)

	// 1. status_hash is completely invariant across context_refs.
	baseStatus := model.Status{
		Schema:          model.StatusSchemaV1,
		Status:          model.RunStatusFailed,
		CommandID:       "unit",
		AttemptID:       "550e8400-e29b-41d4-a716-446655440000",
		Tags:            []string{"unit"},
		ExitCode:        1,
		ExtractorStatus: model.ExtractorStatusPrecise,
		SummaryPath:     ".gaori/runs/standalone/20261221T000000/unit.summary.json",
		SummarySHA256:   SHA256([]byte("{}\n")),
		RawLogPath:      ".gaori/runs/standalone/20261221T000000/unit.raw.log",
		RawLogSHA256:    SHA256([]byte("raw\n")),
		FailureSignatures: []string{
			SHA256([]byte("boom")),
		},
		WarningSignatures: []string{},
		UpdatedAt:         time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC),
	}
	hashWithout := ComputeStatusHash(baseStatus)
	withRefs := baseStatus
	withRefs.ContextRefs = slices.Clone(maxRefs)
	if hashWith := ComputeStatusHash(withRefs); hashWith != hashWithout {
		t.Fatalf("context_refs changed status_hash: with=%s without=%s", hashWith, hashWithout)
	}

	// 2. PrepareRunningMarker preserves context_refs verbatim (no redaction, no sorting)
	//    and honors MaxRunningMarkerBytes (64 KiB + 8 KiB) while rejecting > MaxRunningMarkerBytes.
	redactor, err := safety.NewRedactor([]model.RedactionPattern{
		{Name: "token", Regex: `secret_val`, Replace: "<redacted>"},
	})
	if err != nil {
		t.Fatal(err)
	}
	markerIn := model.RunningMarker{
		AttemptID:   "550e8400-e29b-41d4-a716-446655440000",
		CommandID:   "unit-secret_val",
		Tags:        []string{"z-tag", "a-tag"},
		Mode:        model.RunModeConfigured,
		StartedAt:   time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC),
		TimeoutSec:  60,
		ContextRefs: slices.Clone(maxRefs),
	}
	prepared, markerBytes, err := PrepareRunningMarker(markerIn, redactor)
	if err != nil {
		t.Fatalf("PrepareRunningMarker with 16x256B refs failed: %v", err)
	}
	if prepared.CommandID != "unit-<redacted>" {
		t.Fatalf("CommandID not redacted: %q", prepared.CommandID)
	}
	if !slices.Equal(prepared.ContextRefs, maxRefs) {
		t.Fatalf("marker ContextRefs were altered or reordered")
	}
	if len(markerBytes) > safety.MaxRunningMarkerBytes {
		t.Fatalf("markerBytes len %d exceeds MaxRunningMarkerBytes %d", len(markerBytes), safety.MaxRunningMarkerBytes)
	}

	// A marker whose base metadata sits near 64 KiB plus 16x256B refs fits inside MaxRunningMarkerBytes.
	nearLimitTags := make([]string, 0, 1200)
	for i := range 1200 {
		nearLimitTags = append(nearLimitTags, fmt.Sprintf("t%04d-%s", i, strings.Repeat("a", 42)))
	}
	paddedMarker := markerIn
	paddedMarker.Tags = nearLimitTags
	_, paddedBytes, err := PrepareRunningMarker(paddedMarker, safety.Redactor{})
	if err != nil {
		t.Fatalf("marker within 64KiB+8KiB allowance failed: %v", err)
	}
	if len(paddedBytes) <= safety.MaxSummaryBytes || len(paddedBytes) > safety.MaxRunningMarkerBytes {
		t.Fatalf("paddedBytes len = %d, want in (%d, %d]", len(paddedBytes), safety.MaxSummaryBytes, safety.MaxRunningMarkerBytes)
	}

	// 3. Verify BoundSummaryEvidence stays strictly at 64 KiB and round-trip (64, 72] KiB
	//    status.json and .running.json artifacts through ObserveRun, ListRuns, and ListStandalone.
	repo := t.TempDir()
	now := time.Date(2026, 12, 21, 1, 2, 3, 0, time.UTC)
	paths, err := preparePathsAt(repo, "", "", "unit", now)
	if err != nil {
		t.Fatal(err)
	}
	redactionFalse := false
	dur := int64(42)
	summary := model.Summary{
		Status:          model.RunStatusPassed,
		CommandID:       "unit",
		AttemptID:       "550e8400-e29b-41d4-a716-446655440000",
		Tags:            []string{"unit"},
		Parser:          "generic",
		CommandArgv:     []string{"echo", "ok"},
		ExitCode:        0,
		StartedAt:       now,
		EndedAt:         now.Add(42 * time.Millisecond),
		DurationMS:      dur,
		RawLog:          Rel(repo, paths.RawLogPath),
		RawLogSHA256:    SHA256([]byte("ok\n")),
		ExtractorStatus: model.ExtractorStatusNoMatch,
		Failures:        []model.Failure{},
		Warnings:        []model.Warning{},
	}
	boundedSummary, err := BoundSummaryEvidence(summary)
	if err != nil {
		t.Fatalf("BoundSummaryEvidence failed: %v", err)
	}
	boundedJSON, err := marshalSummaryJSON(boundedSummary)
	if err != nil || len(boundedJSON)+1 > safety.MaxSummaryBytes {
		t.Fatalf("BoundSummaryEvidence exceeded 64 KiB: len=%d err=%v", len(boundedJSON)+1, err)
	}
	summarySHA, err := WriteSummaryJSON(paths, boundedSummary)
	if err != nil {
		t.Fatal(err)
	}
	status := model.Status{
		Schema:              model.StatusSchemaV1,
		Status:              model.RunStatusPassed,
		CommandID:           "unit",
		AttemptID:           summary.AttemptID,
		Tags:                []string{"unit"},
		DurationMS:          &dur,
		RedactionConfigured: &redactionFalse,
		ExitCode:            0,
		ExtractorStatus:     model.ExtractorStatusNoMatch,
		SummaryPath:         Rel(repo, paths.SummaryJSON),
		SummarySHA256:       summarySHA,
		RawLogPath:          summary.RawLog,
		RawLogSHA256:        summary.RawLogSHA256,
		FailureSignatures:   []string{},
		WarningSignatures:   []string{},
		UpdatedAt:           now.Add(42 * time.Millisecond),
		ContextRefs:         slices.Clone(maxRefs),
	}
	status.StatusHash = ComputeStatusHash(status)
	if err := WriteStatusJSON(paths, status); err != nil {
		t.Fatalf("WriteStatusJSON with 16x256B refs failed: %v", err)
	}

	nativeID := "20261221T010203"
	observed, err := ObserveRun(repo, nativeID)
	if err != nil {
		t.Fatalf("ObserveRun with 16x256B context_refs failed: %v", err)
	}
	if !slices.Equal(observed.Status.ContextRefs, maxRefs) {
		t.Fatalf("observed ContextRefs mismatch")
	}
	listed, err := ListStandalone(repo)
	if err != nil || len(listed.Runs) != 1 {
		t.Fatalf("ListStandalone failed: runs=%d err=%v", len(listed.Runs), err)
	}

	// Pin the (64, 72] KiB read/write allowance for both status.json and .running.json,
	// plus valid-JSON > 72 KiB rejection on both read paths.
	t.Run("allowance_between_64KiB_and_72KiB", func(t *testing.T) {
		bigRepo := t.TempDir()
		bigStatusPaths, err := preparePathsAt(bigRepo, "", "", "unit", now)
		if err != nil {
			t.Fatal(err)
		}
		bigSummary := summary
		bigSummary.Tags = slices.Clone(nearLimitTags)
		bigSummary.RawLog = Rel(bigRepo, bigStatusPaths.RawLogPath)
		bigSummaryBytes, err := marshalSummaryJSON(bigSummary)
		if err != nil {
			t.Fatal(err)
		}
		bigSummaryBytes = append(bigSummaryBytes, '\n')
		// Keep summary.json strictly <= 64 KiB while status.json with 16x256B refs lands in (64, 72] KiB.
		trimmedTags := slices.Clone(nearLimitTags)
		for len(bigSummaryBytes) > safety.MaxSummaryBytes {
			trimmedTags = trimmedTags[:len(trimmedTags)-10]
			bigSummary.Tags = trimmedTags
			bigSummaryBytes, err = marshalSummaryJSON(bigSummary)
			if err != nil {
				t.Fatal(err)
			}
			bigSummaryBytes = append(bigSummaryBytes, '\n')
		}
		bigSumSHA, err := WriteSummaryJSON(bigStatusPaths, bigSummary)
		if err != nil {
			t.Fatalf("WriteSummaryJSON failed: %v", err)
		}
		bigStatus := status
		bigStatus.Tags = trimmedTags
		bigStatus.SummaryPath = Rel(bigRepo, bigStatusPaths.SummaryJSON)
		bigStatus.SummarySHA256 = bigSumSHA
		bigStatus.RawLogPath = bigSummary.RawLog
		bigStatus.StatusHash = ComputeStatusHash(bigStatus)
		if err := WriteStatusJSON(bigStatusPaths, bigStatus); err != nil {
			t.Fatalf("WriteStatusJSON in (64, 72] KiB failed: %v", err)
		}
		stInfo, err := os.Stat(bigStatusPaths.StatusJSON)
		if err != nil {
			t.Fatal(err)
		}
		if stInfo.Size() <= safety.MaxSummaryBytes || stInfo.Size() > safety.MaxStatusBytes {
			t.Fatalf("status.json size = %d, want in (%d, %d]", stInfo.Size(), safety.MaxSummaryBytes, safety.MaxStatusBytes)
		}
		gotObs, err := ObserveRun(bigRepo, nativeID)
		if err != nil || !slices.Equal(gotObs.Status.ContextRefs, maxRefs) {
			t.Fatalf("ObserveRun on (64,72] KiB status failed: err=%v", err)
		}
		gotList, err := ListRuns(bigRepo, ListSelectors{})
		if err != nil || len(gotList.Runs) != 1 {
			t.Fatalf("ListRuns on (64,72] KiB status failed: runs=%d err=%v", len(gotList.Runs), err)
		}
		gotStandalone, err := ListStandalone(bigRepo)
		if err != nil || len(gotStandalone.Runs) != 1 {
			t.Fatalf("ListStandalone on (64,72] KiB status failed: runs=%d err=%v", len(gotStandalone.Runs), err)
		}

		// Marker in (64, 72] KiB round-trips through StartRunningMarker, ObserveRun, and ListRuns(IncludeRunning).
		markerTime := now.Add(time.Second)
		markerPaths, err := preparePathsAt(bigRepo, "", "", "unit", markerTime)
		if err != nil {
			t.Fatal(err)
		}
		markerHandle, err := StartRunningMarker(markerPaths, false, paddedMarker, safety.Redactor{})
		if err != nil {
			t.Fatalf("StartRunningMarker in (64,72] KiB failed: %v", err)
		}
		if err := markerHandle.Close(); err != nil {
			t.Fatal(err)
		}
		mkInfo, err := os.Stat(markerPaths.RunningMarker)
		if err != nil {
			t.Fatal(err)
		}
		if mkInfo.Size() <= safety.MaxSummaryBytes || mkInfo.Size() > safety.MaxRunningMarkerBytes {
			t.Fatalf("running.json size = %d, want in (%d, %d]", mkInfo.Size(), safety.MaxSummaryBytes, safety.MaxRunningMarkerBytes)
		}
		markerNativeID := "20261221T010204"
		gotMarkerObs, err := ObserveRun(bigRepo, markerNativeID)
		if err != nil || gotMarkerObs.Marker == nil || !slices.Equal(gotMarkerObs.Marker.ContextRefs, maxRefs) {
			t.Fatalf("ObserveRun on (64,72] KiB marker failed: err=%v", err)
		}
		gotMarkerList, err := ListRuns(bigRepo, ListSelectors{IncludeRunning: true})
		if err != nil || len(gotMarkerList.Runs) != 2 {
			t.Fatalf("ListRuns(IncludeRunning) on (64,72] KiB artifacts failed: runs=%d err=%v", len(gotMarkerList.Runs), err)
		}

		// Valid JSON > 72 KiB fails closed on read for both status.json and .running.json.
		overStatusRaw, err := os.ReadFile(bigStatusPaths.StatusJSON)
		if err != nil {
			t.Fatal(err)
		}
		overStatusPad := append(overStatusRaw, bytes.Repeat([]byte(" "), safety.MaxStatusBytes-len(overStatusRaw)+16)...)
		if err := os.WriteFile(bigStatusPaths.StatusJSON, overStatusPad, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := ObserveRun(bigRepo, nativeID); !errors.Is(err, ObservationIntegrityError) {
			t.Fatalf("ObserveRun on >72KiB valid-JSON status err = %v, want ObservationIntegrityError", err)
		}
		if _, err := ListStandalone(bigRepo); model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
			t.Fatalf("ListStandalone on >72KiB valid-JSON status err = %v, want exit 3", err)
		}

		overMarkerRaw, err := os.ReadFile(markerPaths.RunningMarker)
		if err != nil {
			t.Fatal(err)
		}
		overMarkerPad := append(overMarkerRaw, bytes.Repeat([]byte(" "), safety.MaxRunningMarkerBytes-len(overMarkerRaw)+16)...)
		if err := os.WriteFile(markerPaths.RunningMarker, overMarkerPad, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := ObserveRun(bigRepo, markerNativeID); !errors.Is(err, ObservationIntegrityError) {
			t.Fatalf("ObserveRun on >72KiB valid-JSON marker err = %v, want ObservationIntegrityError", err)
		}
	})

	// WriteStatusJSON rejects payloads exceeding MaxStatusBytes.
	oversizedStatus := status
	oversizedStatus.Tags = make([]string, 0, 2000)
	for i := range 2000 {
		oversizedStatus.Tags = append(oversizedStatus.Tags, fmt.Sprintf("tag-%05d-%s", i, strings.Repeat("t", 40)))
	}
	if err := WriteStatusJSON(paths, oversizedStatus); model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
		t.Fatalf("oversized status err = %v, want exit 3", err)
	}

	// Malformed or >16 on-disk context_refs fail closed as artifact_integrity_error (exit 3)
	// for both status.json and .running.json.
	for _, tc := range []struct {
		name string
		refs []string
	}{
		{name: "malformed", refs: []string{"not-a-ref"}},
		{name: "over-cap", refs: append(slices.Clone(maxRefs), "aq:tool:kind:extra")},
	} {
		t.Run("on_disk_status_"+tc.name, func(t *testing.T) {
			badRepo := t.TempDir()
			badPaths, err := preparePathsAt(badRepo, "", "", "unit", now)
			if err != nil {
				t.Fatal(err)
			}
			badSummary := summary
			badSummary.RawLog = Rel(badRepo, badPaths.RawLogPath)
			badSumSHA, err := WriteSummaryJSON(badPaths, badSummary)
			if err != nil {
				t.Fatal(err)
			}
			badStatus := status
			badStatus.SummaryPath = Rel(badRepo, badPaths.SummaryJSON)
			badStatus.SummarySHA256 = badSumSHA
			badStatus.RawLogPath = badSummary.RawLog
			badStatus.ContextRefs = tc.refs
			badStatus.StatusHash = ComputeStatusHash(badStatus)
			raw, err := json.MarshalIndent(badStatus, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(badPaths.StatusJSON, append(raw, '\n'), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := ObserveRun(badRepo, nativeID); !errors.Is(err, ObservationIntegrityError) {
				t.Fatalf("ObserveRun err = %v, want ObservationIntegrityError", err)
			}
			if _, err := ListStandalone(badRepo); model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
				t.Fatalf("ListStandalone err = %v, want exit 3", err)
			}
		})

		t.Run("on_disk_marker_"+tc.name, func(t *testing.T) {
			badRepo := t.TempDir()
			badPaths, err := preparePathsAt(badRepo, "", "", "unit", now)
			if err != nil {
				t.Fatal(err)
			}
			badMarker := markerIn
			badMarker.ContextRefs = tc.refs
			raw, err := json.MarshalIndent(badMarker, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(badPaths.RunningMarker, append(raw, '\n'), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := ObserveRun(badRepo, nativeID); !errors.Is(err, ObservationIntegrityError) {
				t.Fatalf("ObserveRun marker err = %v, want ObservationIntegrityError", err)
			}
			if _, err := ListRuns(badRepo, ListSelectors{IncludeRunning: true}); !errors.Is(err, ObservationIntegrityError) {
				t.Fatalf("ListRuns(IncludeRunning) marker err = %v, want ObservationIntegrityError", err)
			}
		})
	}
}

func TestListRunsContextRefFilterAndCursorBinding(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	stamp := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)

	const (
		refA     = "aq:dolgorae:session:alpha"
		refB     = "aq:dolgorae:session:beta"
		refAlpha = "aq:dolgorae:session:alpha-extended"
	)

	writeStatus := func(scope, id, stem string, updated time.Time, refs []string) {
		t.Helper()
		paths := listingPaths(t, repo, scope, id, stem)
		status := model.Status{
			Schema:          model.StatusSchemaV1,
			Status:          model.RunStatusPassed,
			CommandID:       stem,
			AttemptID:       "att-" + id + "-" + stem,
			Tags:            []string{"unit"},
			ExitCode:        0,
			ExtractorStatus: model.ExtractorStatusNoMatch,
			SummaryPath:     Rel(repo, paths.SummaryJSON),
			UpdatedAt:       updated,
			ContextRefs:     refs,
		}
		if err := WriteStatusJSON(paths, status); err != nil {
			t.Fatal(err)
		}
	}

	writeStatus("standalone", "20261221T100001", "unit", stamp.Add(time.Second), []string{refA})
	writeStatus("standalone", "20261221T100002", "unit", stamp.Add(2*time.Second), []string{refAlpha})
	writeStatus("standalone", "20261221T100003", "unit", stamp.Add(3*time.Second), []string{refB, refA})
	writeStatus("scoped", "slot-1", "unit", stamp.Add(4*time.Second), []string{refA})
	writeStatus("scoped", "slot-2", "unit", stamp.Add(5*time.Second), []string{refB})

	// Non-terminal marker rows: one carrying refA (must match) and one carrying refB (must be filtered out).
	markerPaths := listingPaths(t, repo, "scoped", "slot-live", "unit")
	markerData, err := json.Marshal(model.RunningMarker{
		AttemptID:   "att-live",
		CommandID:   "unit",
		Tags:        []string{"unit"},
		Mode:        model.RunModeConfigured,
		StartedAt:   stamp.Add(6 * time.Second),
		TimeoutSec:  30,
		ContextRefs: []string{refA},
	})
	if err != nil {
		t.Fatal(err)
	}
	writeObservationBytes(t, markerPaths.RunningMarker, markerData)

	nonMatchMarkerPaths := listingPaths(t, repo, "scoped", "slot-live-other", "unit")
	nonMatchMarkerData, err := json.Marshal(model.RunningMarker{
		AttemptID:   "att-live-other",
		CommandID:   "unit",
		Tags:        []string{"unit"},
		Mode:        model.RunModeConfigured,
		StartedAt:   stamp.Add(7 * time.Second),
		TimeoutSec:  30,
		ContextRefs: []string{refB},
	})
	if err != nil {
		t.Fatal(err)
	}
	writeObservationBytes(t, nonMatchMarkerPaths.RunningMarker, nonMatchMarkerData)

	// 1. Standalone exact match (refA matches 20261221T100003 and 20261221T100001, NOT refAlpha).
	snap, err := ListRuns(repo, ListSelectors{ContextRef: refA})
	if err != nil {
		t.Fatalf("standalone ContextRef filter: %v", err)
	}
	if len(snap.Runs) != 2 || snap.Runs[0].NativeID != "20261221T100003" || snap.Runs[1].NativeID != "20261221T100001" {
		t.Fatalf("unexpected standalone matches: %+v", snap.Runs)
	}
	if !slices.Equal(snap.Runs[0].ContextRefs, []string{refB, refA}) || !slices.Equal(snap.Runs[1].ContextRefs, []string{refA}) {
		t.Fatalf("unexpected standalone context_refs: %+v", snap.Runs)
	}

	// 2. Scoped + IncludeRunning matches both terminal slot-1 and marker slot-live.
	scoped := ListScopeScoped
	scopedSnap, err := ListRuns(repo, ListSelectors{Scope: &scoped, ContextRef: refA, IncludeRunning: true})
	if err != nil {
		t.Fatalf("scoped ContextRef filter: %v", err)
	}
	if len(scopedSnap.Runs) != 2 || scopedSnap.Runs[0].NativeID != "scoped.slot-live.unit" || scopedSnap.Runs[1].NativeID != "scoped.slot-1.unit" {
		t.Fatalf("unexpected scoped matches: %+v", scopedSnap.Runs)
	}
	if scopedSnap.Runs[0].Terminal != nil || !slices.Equal(scopedSnap.Runs[0].ContextRefs, []string{refA}) {
		t.Fatalf("expected marker row with context_refs: %+v", scopedSnap.Runs[0])
	}

	// 3. Scope all + IncludeRunning matches all 4 rows carrying refA.
	all := ListScopeAll
	allSnap, err := ListRuns(repo, ListSelectors{Scope: &all, ContextRef: refA, IncludeRunning: true})
	if err != nil {
		t.Fatalf("all ContextRef filter: %v", err)
	}
	if len(allSnap.Runs) != 4 {
		t.Fatalf("all matches = %d, want 4", len(allSnap.Runs))
	}

	// 4. Cursor binds ContextRef into selectors_sha256.
	one := 1
	page1, err := snap.Page(&one, nil)
	if err != nil || page1.NextCursor == nil || len(page1.Runs) != 1 {
		t.Fatalf("page1 = %+v err=%v", page1, err)
	}
	cursor := page1.NextCursor
	page2, err := snap.Page(&one, cursor)
	if err != nil || len(page2.Runs) != 1 || page2.Runs[0].NativeID != "20261221T100001" || page2.NextCursor != nil {
		t.Fatalf("page2 = %+v err=%v", page2, err)
	}
	if err := ValidateListPage(ListSelectors{ContextRef: refB}, &one, cursor); !errors.Is(err, ObservationCursorInvalid) {
		t.Fatalf("cursor reused with different context_ref: err=%v, want cursor_invalid", err)
	}
	if err := ValidateListPage(ListSelectors{}, &one, cursor); !errors.Is(err, ObservationCursorInvalid) {
		t.Fatalf("cursor reused without context_ref: err=%v, want cursor_invalid", err)
	}

	// 5. Invalid ContextRef fails validation with ObservationInvalidArguments before scanning.
	over256 := "aq:tool:kind:" + strings.Repeat("a", safety.MaxContextRefBytes)
	for _, bad := range []string{"not-a-ref", "aq:Tool:kind:id", over256} {
		if _, err := ListRuns(repo, ListSelectors{ContextRef: bad}); !errors.Is(err, ObservationInvalidArguments) {
			t.Fatalf("ListRuns(ContextRef=%q) err=%v, want ObservationInvalidArguments", bad, err)
		}
	}
}
