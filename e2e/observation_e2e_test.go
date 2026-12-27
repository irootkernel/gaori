package e2e

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/irootkernel/gaori/internal/artifacts"
	"github.com/irootkernel/gaori/internal/model"
	"github.com/irootkernel/gaori/internal/safety"
)

func binaryObservationFields(t *testing.T, output []byte, schema string) map[string]json.RawMessage {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(output, &fields); err != nil {
		t.Fatalf("decode %s: %v (stdout=%s)", schema, err, output)
	}
	count := 4
	hashInput := fields["data"]
	if schema == "gaori.runs-list/v1" {
		count++
		hashInput = bytes.Join([][]byte{fields["data"], fields["page"]}, []byte("\n"))
	}
	var source map[string]json.RawMessage
	if err := json.Unmarshal(fields["source"], &source); err != nil || len(source) != 1 ||
		string(source["revision"]) != fmt.Sprintf(`"sha256:%x"`, sha256.Sum256(hashInput)) ||
		len(fields) != count || string(fields["schema"]) != strconv.Quote(schema) || len(fields["tool_version"]) == 0 ||
		!bytes.HasPrefix(fields["data"], []byte{'{'}) || (len(fields["page"]) != 0) != (count == 5) {
		t.Fatalf("invalid %s envelope: %s", schema, output)
	}
	return fields
}

func requireBinaryObservationError(t *testing.T, output []byte, code string) {
	t.Helper()
	var fields, body map[string]json.RawMessage
	if err := json.Unmarshal(output, &fields); err != nil || len(fields) != 3 ||
		string(fields["schema"]) != `"gaori.error/v1"` || len(fields["tool_version"]) == 0 ||
		json.Unmarshal(fields["error"], &body) != nil || len(body) != 2 ||
		string(body["code"]) != strconv.Quote(code) || string(body["retryable"]) != "false" {
		t.Fatalf("expected typed %s error, got %s", code, output)
	}
}

func TestBinaryObservationReads(t *testing.T) {
	t.Parallel()
	bin := buildBinary(t, projectRoot(t))
	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".gaori"), 0o755); err != nil {
		t.Fatal(err)
	}
	config := `version: 2
commands:
  unit:
    command: ["sh", "-c", "echo 'TypeError: observation failure'; echo 'src/app.go:12'; exit 1"]
    tags: [unit]
    parser: generic
    timeout_sec: 10
`
	if err := os.WriteFile(filepath.Join(repo, ".gaori", "tester.yaml"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	invoke := func(want int, args ...string) []byte {
		t.Helper()
		cmd := exec.Command(bin, append([]string{"--repo", repo}, args...)...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if want != 0 {
			requireExitCode(t, err, want, append(append([]byte{}, out...), stderr.Bytes()...))
		} else if err != nil || stderr.Len() != 0 {
			t.Fatalf("gaori %q failed: %v\nstdout=%s\nstderr=%s", args, err, out, &stderr)
		}
		return out
	}
	var output binaryRunResult
	if err := json.Unmarshal(invoke(1, "--json", "run", "unit"), &output); err != nil {
		t.Fatal(err)
	}
	standaloneID := filepath.Base(filepath.Dir(output.StatusJSON))
	type showData struct {
		AttemptID string          `json:"attempt_id"`
		Scope     string          `json:"scope"`
		RunID     *string         `json:"run_id"`
		Status    model.RunStatus `json:"status"`
		Liveness  string          `json:"liveness"`
		Failures  []model.Failure `json:"failures"`
	}
	show := func(id string) showData {
		t.Helper()
		var envelope struct {
			Schema string   `json:"schema"`
			Data   showData `json:"data"`
		}
		out := invoke(0, "runs", "show", id, "--json")
		if err := json.Unmarshal(out, &envelope); err != nil || envelope.Schema != "gaori.runs-show/v1" || envelope.Data.AttemptID == "" {
			t.Fatalf("runs show %s stdout=%s err=%v", id, out, err)
		}
		return envelope.Data
	}
	standalone := show(standaloneID)
	if standalone.Scope != "standalone" || standalone.RunID != nil || standalone.Status != model.RunStatusFailed || len(standalone.Failures) == 0 {
		t.Fatalf("unexpected standalone evidence: %+v", standalone)
	}
	if out := invoke(0, "runs", "show", standaloneID); !bytes.Contains(out, []byte("status=failed")) {
		t.Fatalf("human show: %s", out)
	}
	failureID := standalone.Failures[0].ID
	var excerpt struct {
		Schema string `json:"schema"`
		Data   struct {
			DigestStatus  string `json:"digest_status"`
			ExcerptSHA256 string `json:"excerpt_sha256"`
			Content       string `json:"content"`
		} `json:"data"`
	}
	out := invoke(0, "excerpt", "--attempt-id", standalone.AttemptID, standaloneID, failureID, "--json")
	if err := json.Unmarshal(out, &excerpt); err != nil || excerpt.Schema != "gaori.excerpt/v1" || excerpt.Data.DigestStatus != "verified" ||
		excerpt.Data.ExcerptSHA256 != standalone.Failures[0].ExcerptSHA256 || !bytes.Contains([]byte(excerpt.Data.Content), []byte("observation failure")) {
		t.Fatalf("excerpt stdout=%s err=%v", out, err)
	}
	if human := invoke(0, "excerpt", standaloneID, failureID); string(human) != excerpt.Data.Content {
		t.Fatalf("human excerpt differs: %s", human)
	}
	legacy := binaryObservationFields(t, invoke(0, "--json", "excerpt", "--summary", output.SummaryJSON, failureID), "gaori.excerpt/v1")
	var pathExcerpt map[string]string
	if err := json.Unmarshal(legacy["data"], &pathExcerpt); err != nil || len(pathExcerpt) != 3 ||
		pathExcerpt["excerpt_path"] == "" || pathExcerpt["failure_id"] != failureID || pathExcerpt["content"] != excerpt.Data.Content {
		t.Fatalf("invalid summary-addressed excerpt: %s (%v)", legacy["data"], err)
	}
	const scopedID = "scoped.slot.unit"
	invoke(1, "--run-id", "slot", "run", "unit")
	scoped := show(scopedID)
	if scoped.Scope != "scoped" || scoped.RunID == nil || *scoped.RunID != "slot" || scoped.Status != model.RunStatusFailed {
		t.Fatalf("unexpected scoped evidence: %+v", scoped)
	}
	invoke(0, "excerpt", "--attempt-id", scoped.AttemptID, scopedID, failureID)
	invoke(1, "--run-id", "slot", "run", "unit")
	if out := invoke(3, "--json", "excerpt", "--attempt-id", scoped.AttemptID, scopedID, failureID); !bytes.Contains(out, []byte(`"code":"attempt_mismatch"`)) {
		t.Fatalf("stale excerpt: %s", out)
	}
	if out := invoke(3, "--json", "runs", "show", "scoped.missing.unit"); !bytes.Contains(out, []byte(`"code":"run_not_found"`)) {
		t.Fatalf("missing run: %s", out)
	}
	paths, err := artifacts.PreparePaths(repo, "", "slot", "unit")
	if err != nil {
		t.Fatal(err)
	}
	marker, err := artifacts.StartRunningMarker(paths, true, model.RunningMarker{
		AttemptID: "00000000-0000-4000-8000-000000000003", CommandID: "unit", Tags: []string{"unit"},
		Mode: model.RunModeConfigured, StartedAt: time.Now().UTC(), TimeoutSec: 10,
	}, safety.Redactor{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = marker.Close() })
	wantLiveness := "unknown"
	if marker.LockSupported() {
		wantLiveness = "running"
	}
	if live := show(scopedID); live.Liveness != wantLiveness || live.Status != "" || len(live.Failures) != 0 {
		t.Fatalf("unexpected live evidence: %+v", live)
	}
	if out := invoke(3, "--json", "excerpt", scopedID, failureID); !bytes.Contains(out, []byte(`"code":"run_not_finished"`)) {
		t.Fatalf("nonterminal excerpt: %s", out)
	}
}

func TestBinaryScopedExcerptNamespacingAndLegacyReadback(t *testing.T) {
	t.Parallel()
	bin := buildBinary(t, projectRoot(t))
	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".gaori"), 0o755); err != nil {
		t.Fatal(err)
	}
	config := `version: 2
commands:
  unit:
    command: ["sh", "-c", "echo 'TypeError: unit failure'; echo 'src/unit.go:10'; exit 1"]
    tags: [unit]
    parser: generic
    timeout_sec: 10
  other-cmd:
    command: ["sh", "-c", "echo 'TypeError: other failure'; echo 'src/other.go:20'; exit 1"]
    tags: [other]
    parser: generic
    timeout_sec: 10
`
	if err := os.WriteFile(filepath.Join(repo, ".gaori", "tester.yaml"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	invoke := func(want int, args ...string) []byte {
		t.Helper()
		cmd := exec.Command(bin, append([]string{"--repo", repo}, args...)...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if want != 0 {
			requireExitCode(t, err, want, append(append([]byte{}, out...), stderr.Bytes()...))
		} else if err != nil || stderr.Len() != 0 {
			t.Fatalf("gaori %q failed: %v\nstdout=%s\nstderr=%s", args, err, out, &stderr)
		}
		return out
	}

	var unitRun, otherRun binaryRunResult
	if err := json.Unmarshal(invoke(1, "--json", "--run-id", "multi", "run", "unit"), &unitRun); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(invoke(1, "--json", "--run-id", "multi", "run", "other-cmd"), &otherRun); err != nil {
		t.Fatal(err)
	}
	baseDir := filepath.Join(repo, ".gaori", "runs", "scoped", "multi", "artifacts", "test")
	for _, rel := range []string{"excerpts/unit-F001.log", "excerpts/other-cmd-F001.log"} {
		if _, err := os.Stat(filepath.Join(baseDir, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("expected namespaced scoped excerpt %s: %v", rel, err)
		}
	}
	if _, err := os.Stat(filepath.Join(baseDir, "excerpts", "F001.log")); !os.IsNotExist(err) {
		t.Fatalf("scoped run should not write unnamespaced excerpts/F001.log: err=%v", err)
	}

	for _, tc := range []struct {
		nativeID    string
		summaryPath string
		wantRef     string
		wantText    string
	}{
		{"scoped.multi.unit", unitRun.SummaryJSON, "excerpts/unit-F001.log", "unit failure"},
		{"scoped.multi.other-cmd", otherRun.SummaryJSON, "excerpts/other-cmd-F001.log", "other failure"},
	} {
		out := binaryObservationFields(t, invoke(0, "--json", "excerpt", tc.nativeID, "F001"), "gaori.excerpt/v1")
		var got struct {
			DigestStatus string `json:"digest_status"`
			Content      string `json:"content"`
		}
		if err := json.Unmarshal(out["data"], &got); err != nil || got.DigestStatus != "verified" ||
			!bytes.Contains([]byte(got.Content), []byte(tc.wantText)) {
			t.Fatalf("%s excerpt=%+v err=%v", tc.nativeID, got, err)
		}
		summaryOut := binaryObservationFields(t, invoke(0, "--json", "excerpt", "--summary", tc.summaryPath, "F001"), "gaori.excerpt/v1")
		var gotSummary struct {
			ExcerptPath string `json:"excerpt_path"`
			Content     string `json:"content"`
		}
		if err := json.Unmarshal(summaryOut["data"], &gotSummary); err != nil || gotSummary.ExcerptPath != tc.wantRef ||
			!bytes.Contains([]byte(gotSummary.Content), []byte(tc.wantText)) {
			t.Fatalf("%s summary excerpt=%+v err=%v", tc.nativeID, gotSummary, err)
		}
	}

	var standaloneRun binaryRunResult
	if err := json.Unmarshal(invoke(1, "--json", "run", "unit"), &standaloneRun); err != nil {
		t.Fatal(err)
	}
	standaloneExcerpt := filepath.Join(repo, filepath.Dir(standaloneRun.SummaryJSON), "excerpts", "F001.log")
	if _, err := os.Stat(standaloneExcerpt); err != nil {
		t.Fatalf("standalone run must keep excerpts/F001.log: %v", err)
	}

	outDir := filepath.Join(t.TempDir(), "custom-out")
	var outputDirRun binaryRunResult
	if err := json.Unmarshal(invoke(1, "--json", "--output-dir", outDir, "run", "unit"), &outputDirRun); err != nil {
		t.Fatal(err)
	}
	outputDirExcerpt := filepath.Join(filepath.Dir(outputDirRun.SummaryJSON), "excerpts", "F001.log")
	if !filepath.IsAbs(outputDirExcerpt) {
		outputDirExcerpt = filepath.Join(repo, outputDirExcerpt)
	}
	if _, err := os.Stat(outputDirExcerpt); err != nil {
		t.Fatalf("--output-dir run must keep excerpts/F001.log: %v", err)
	}

	// Zero-shim readback of a legacy scoped summary recording excerpts/F001.log.
	legacyPaths, err := artifacts.PreparePaths(repo, "", "legacy", "unit")
	if err != nil {
		t.Fatal(err)
	}
	const legacyRef = "excerpts/F001.log"
	const legacyContent = "legacy scoped failure\n"
	if err := artifacts.WriteExcerpt(legacyPaths, filepath.Join(legacyPaths.BaseDir, filepath.FromSlash(legacyRef)), legacyContent); err != nil {
		t.Fatal(err)
	}
	started := time.Date(2026, 12, 20, 1, 2, 3, 0, time.UTC)
	duration := int64(5)
	redacted := false
	summary := model.Summary{
		Status: model.RunStatusFailed, CommandID: "unit", AttemptID: "00000000-0000-4000-8000-000000000010",
		Tags: []string{"unit"}, CommandArgv: []string{"sh"}, ExitCode: 1, ExtractorStatus: model.ExtractorStatusPrecise,
		StartedAt: started, EndedAt: started.Add(5 * time.Millisecond), DurationMS: duration,
		RawLog: artifacts.Rel(repo, legacyPaths.RawLogPath), RawLogSHA256: artifacts.SHA256([]byte("raw")), FailureCount: 1,
		Failures: []model.Failure{{
			ID: "F001", Kind: "error", Signature: "legacy failure", Excerpt: legacyRef,
			ExcerptSHA256: artifacts.SHA256([]byte(legacyContent)), RawSpan: model.RawSpan{StartLine: 1, EndLine: 1},
		}},
	}
	summarySHA, err := artifacts.WriteSummaryJSON(legacyPaths, summary)
	if err != nil {
		t.Fatal(err)
	}
	status := model.Status{
		Schema: model.StatusSchemaV1, Status: summary.Status, CommandID: "unit", AttemptID: summary.AttemptID,
		Tags: summary.Tags, ExitCode: summary.ExitCode, ExtractorStatus: summary.ExtractorStatus,
		UpdatedAt: summary.EndedAt, DurationMS: &duration, RedactionConfigured: &redacted,
		SummaryPath: artifacts.Rel(repo, legacyPaths.SummaryJSON), SummarySHA256: summarySHA,
		RawLogPath: summary.RawLog, RawLogSHA256: summary.RawLogSHA256,
		FailureSignatures: artifacts.FailureSignatureHashes(summary.Failures),
	}
	status.StatusHash = artifacts.ComputeStatusHash(status)
	if err := artifacts.WriteStatusJSON(legacyPaths, status); err != nil {
		t.Fatal(err)
	}

	runAddrOut := binaryObservationFields(t, invoke(0, "--json", "excerpt", "scoped.legacy.unit", "F001"), "gaori.excerpt/v1")
	if !bytes.Contains(runAddrOut["data"], []byte(`"digest_status":"verified"`)) ||
		!bytes.Contains(runAddrOut["data"], []byte(`"content":"legacy scoped failure\n"`)) {
		t.Fatalf("legacy run-addressed excerpt failed: %s", runAddrOut["data"])
	}
	summaryOut := binaryObservationFields(t, invoke(0, "--json", "excerpt", "--summary", legacyPaths.SummaryJSON, "F001"), "gaori.excerpt/v1")
	if !bytes.Contains(summaryOut["data"], []byte(`"excerpt_path":"excerpts/F001.log"`)) ||
		!bytes.Contains(summaryOut["data"], []byte(`"content":"legacy scoped failure\n"`)) {
		t.Fatalf("legacy --summary excerpt failed: %s", summaryOut["data"])
	}
}
