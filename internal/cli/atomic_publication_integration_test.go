//go:build integration

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/irootkernel/gaori/internal/artifacts"
	"github.com/irootkernel/gaori/internal/insights"
	"github.com/irootkernel/gaori/internal/model"
	"github.com/irootkernel/gaori/internal/runner"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var attemptIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestExecutionAndSummarizeEmitMatchingAttemptIDAcrossModes(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".gaori"), 0o755); err != nil {
		t.Fatal(err)
	}
	configYAML := `version: 2
commands:
  unit:
    command: ["sh", "-c", "echo 'TypeError: boom'; echo 'src/app.go:12'; exit 1"]
    tags: [unit]
    parser: generic
    timeout_sec: 30
`
	if err := os.WriteFile(filepath.Join(repo, ".gaori", "tester.yaml"), []byte(configYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	seen := make(map[string]string)
	assertAttemptArtifacts := func(label, summaryRel, statusRel string) {
		t.Helper()
		var summary model.Summary
		readJSONArtifact(t, filepath.Join(repo, filepath.FromSlash(summaryRel)), &summary)
		var status model.Status
		readJSONArtifact(t, filepath.Join(repo, filepath.FromSlash(statusRel)), &status)

		if !attemptIDPattern.MatchString(summary.AttemptID) {
			t.Fatalf("%s summary.attempt_id = %q, want UUIDv4", label, summary.AttemptID)
		}
		if status.AttemptID != summary.AttemptID {
			t.Fatalf("%s status.attempt_id = %q, summary.attempt_id = %q", label, status.AttemptID, summary.AttemptID)
		}
		if prev, dup := seen[summary.AttemptID]; dup {
			t.Fatalf("%s reused attempt_id %q from %s", label, summary.AttemptID, prev)
		}
		seen[summary.AttemptID] = label

		if !artifacts.IsKnownRunStatus(status.Status) {
			t.Fatalf("%s status is non-terminal: %q", label, status.Status)
		}
		if status.StatusHash != artifacts.ComputeStatusHash(status) {
			t.Fatalf("%s status_hash mismatch: got %q", label, status.StatusHash)
		}
		withoutAttempt := status
		withoutAttempt.AttemptID = ""
		if artifacts.ComputeStatusHash(withoutAttempt) != status.StatusHash {
			t.Fatalf("%s attempt_id affected status_hash", label)
		}

		baseDir := filepath.Dir(filepath.Join(repo, filepath.FromSlash(statusRel)))
		for _, dir := range []string{baseDir, filepath.Join(baseDir, "excerpts")} {
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				if strings.HasPrefix(entry.Name(), ".") && strings.Contains(entry.Name(), ".tmp-") {
					t.Fatalf("%s left stray hidden temp file %s in %s", label, entry.Name(), dir)
				}
			}
		}
	}

	// 1. Configured run
	configured, code, err := executeRunContext(context.Background(), model.RunRequest{
		RepoRoot:  repo,
		Mode:      model.RunModeConfigured,
		CommandID: "unit",
	}, runner.ExecuteContextOnly, executionObserver{})
	if err != nil || code != 1 {
		t.Fatalf("configured run failed: code=%d err=%v", code, err)
	}
	assertAttemptArtifacts("configured", configured.SummaryJSON, configured.StatusJSON)

	// 2. Ad-hoc run
	adHoc, code, err := executeRunContext(context.Background(), model.RunRequest{
		RepoRoot:    repo,
		Mode:        model.RunModeAdHoc,
		Tags:        []string{"unit"},
		Parser:      "generic",
		TimeoutSec:  30,
		CommandArgv: []string{"sh", "-c", "echo ok"},
	}, runner.ExecuteContextOnly, executionObserver{})
	if err != nil || code != 0 {
		t.Fatalf("ad-hoc run failed: code=%d err=%v", code, err)
	}
	assertAttemptArtifacts("ad-hoc", adHoc.SummaryJSON, adHoc.StatusJSON)

	// 3. Summarize
	summarized, code, err := executeSummarize(model.RunRequest{
		RepoRoot: repo,
		Parser:   "generic",
	}, configured.RawLog)
	if err != nil || code != 0 {
		t.Fatalf("summarize failed: code=%d err=%v", code, err)
	}
	assertAttemptArtifacts("summarize", summarized.SummaryJSON, summarized.StatusJSON)

	// 4 & 5. MCP start_configured_run and start_ad_hoc_run
	manager := newMCPManager(globalOptions{RepoRoot: repo})
	defer manager.close()
	server := newMCPServer(manager, NewBuildInfo("gaori", "0.1.20", "test", "test"))
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v1"}, nil)
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(context.Background(), serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := serverSession.Close(); err != nil {
			t.Errorf("close server session: %v", err)
		}
	}()
	clientSession, err := client.Connect(context.Background(), clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := clientSession.Close(); err != nil {
			t.Errorf("close client session: %v", err)
		}
	}()

	runMCP := func(label, tool string, args map[string]any) {
		t.Helper()
		started, err := clientSession.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil || started.IsError {
			t.Fatalf("%s start failed: res=%+v err=%v", label, started, err)
		}
		var initSnap mcpSnapshot
		decodeToolOutput(t, started, &initSnap)
		finished, err := clientSession.CallTool(context.Background(), &mcp.CallToolParams{
			Name:      "await_run",
			Arguments: map[string]any{"invocation_id": initSnap.InvocationID},
		})
		if err != nil || finished.IsError {
			t.Fatalf("%s await failed: res=%+v err=%v", label, finished, err)
		}
		var doneSnap mcpSnapshot
		decodeToolOutput(t, finished, &doneSnap)
		if doneSnap.Result == nil {
			t.Fatalf("%s finished without result: %+v", label, doneSnap)
		}
		assertAttemptArtifacts(label, doneSnap.Result.SummaryJSON, doneSnap.Result.StatusJSON)
	}

	runMCP("mcp-configured", "start_configured_run", map[string]any{"command_id": "unit"})
	runMCP("mcp-ad-hoc", "start_ad_hoc_run", map[string]any{
		"argv":        []string{"sh", "-c", "echo ok"},
		"tags":        []string{"unit"},
		"parser":      "generic",
		"timeout_sec": 30,
	})
}

func TestLegacyArtifactsWithoutAttemptIDRemainReadableAcrossConsumers(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".gaori"), 0o755); err != nil {
		t.Fatal(err)
	}
	configYAML := `version: 2
commands:
  unit:
    command: ["sh", "-c", "exit 1"]
    tags: [unit]
    parser: generic
    timeout_sec: 30
`
	if err := os.WriteFile(filepath.Join(repo, ".gaori", "tester.yaml"), []byte(configYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	runRel := ".gaori/runs/standalone/20260801T000000"
	runDir := filepath.Join(repo, filepath.FromSlash(runRel))
	excerptsDir := filepath.Join(runDir, "excerpts")
	if err := os.MkdirAll(excerptsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	rawBytes := []byte("TypeError: legacy failure\nsrc/legacy.go:42\n")
	rawPath := filepath.Join(runDir, "unit.raw.log")
	if err := os.WriteFile(rawPath, rawBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	rawSHA := artifacts.SHA256(rawBytes)

	excerptPath := filepath.Join(excerptsDir, "F001.log")
	if err := os.WriteFile(excerptPath, rawBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	started := time.Date(2026, time.August, 1, 0, 0, 0, 0, time.UTC)
	ended := started.Add(1500 * time.Millisecond)
	summary := model.Summary{
		Status:          model.RunStatusFailed,
		CommandID:       "unit",
		Tags:            []string{"unit"},
		Parser:          "generic",
		CommandArgv:     []string{"sh", "-c", "exit 1"},
		ExitCode:        1,
		StartedAt:       started,
		EndedAt:         ended,
		DurationMS:      1500,
		RawLog:          runRel + "/unit.raw.log",
		RawLogSHA256:    rawSHA,
		ExtractorStatus: model.ExtractorStatusPrecise,
		FailureCount:    1,
		WarningCount:    0,
		Failures: []model.Failure{{
			ID:        "F001",
			Kind:      "test_failure",
			Signature: "TypeError: legacy failure",
			File:      "src/legacy.go",
			Line:      42,
			RawSpan:   model.RawSpan{StartLine: 1, EndLine: 2, StartByte: 0, EndByte: len(rawBytes) - 1},
			Excerpt:   "excerpts/F001.log",
		}},
		Warnings: []model.Warning{},
	}
	summaryBytes, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	summaryBytes = append(summaryBytes, '\n')
	if bytes.Contains(summaryBytes, []byte("attempt_id")) {
		t.Fatalf("legacy summary unexpectedly contained attempt_id: %s", summaryBytes)
	}
	summaryPath := filepath.Join(runDir, "unit.summary.json")
	if err := os.WriteFile(summaryPath, summaryBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	status := model.Status{
		Status:            model.RunStatusFailed,
		CommandID:         "unit",
		Tags:              []string{"unit"},
		ExitCode:          1,
		ExtractorStatus:   model.ExtractorStatusPrecise,
		SummaryPath:       runRel + "/unit.summary.json",
		SummarySHA256:     artifacts.SHA256(summaryBytes),
		RawLogPath:        runRel + "/unit.raw.log",
		RawLogSHA256:      rawSHA,
		FailureSignatures: signatureHashes(summary.Failures),
		WarningSignatures: []string{},
		UpdatedAt:         ended,
	}
	status.StatusHash = artifacts.ComputeStatusHash(status)
	statusBytes, err := json.MarshalIndent(status, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	statusBytes = append(statusBytes, '\n')
	if bytes.Contains(statusBytes, []byte("attempt_id")) {
		t.Fatalf("legacy status unexpectedly contained attempt_id: %s", statusBytes)
	}
	statusPath := filepath.Join(runDir, "unit.status.json")
	if err := os.WriteFile(statusPath, statusBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Listing
	listed, err := artifacts.ListStandalone(repo)
	if err != nil {
		t.Fatalf("listing legacy run failed: %v", err)
	}
	if len(listed.Runs) != 1 || listed.Runs[0].CommandID != "unit" {
		t.Fatalf("unexpected legacy listing: %+v", listed)
	}

	// 2. Insights
	stats, err := insights.LoadCommandStats(repo, "unit", insights.Selector{Policy: "all"}, 10)
	if err != nil {
		t.Fatalf("insights on legacy run failed: %v", err)
	}
	if stats.ObservedTerminalCount != 1 || stats.Outcomes["failed"].Count != 1 {
		t.Fatalf("unexpected legacy stats: %+v", stats)
	}

	// 3. Excerpt
	buildInfo := NewBuildInfo("gaori", "0.1.20", "test", "test")
	var out, errBuf bytes.Buffer
	if code := Run([]string{"--repo", repo, "excerpt", "--summary", summaryPath, "F001"}, &out, &errBuf, buildInfo); code != 0 {
		t.Fatalf("excerpt on legacy run failed: code=%d stderr=%s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "TypeError: legacy failure") {
		t.Fatalf("unexpected legacy excerpt output: %q", out.String())
	}

	// 4. Rules propose --summary
	out.Reset()
	errBuf.Reset()
	if code := Run([]string{"--repo", repo, "rules", "propose", "--summary", summaryPath, "--failure", "F001"}, &out, &errBuf, buildInfo); code != 0 {
		t.Fatalf("rules propose --summary on legacy run failed: code=%d stderr=%s", code, errBuf.String())
	}

	// Confirm legacy files were not backfilled or modified.
	afterSummary, err := os.ReadFile(summaryPath)
	if err != nil || !bytes.Equal(afterSummary, summaryBytes) {
		t.Fatalf("legacy summary was modified: err=%v", err)
	}
	afterStatus, err := os.ReadFile(statusPath)
	if err != nil || !bytes.Equal(afterStatus, statusBytes) {
		t.Fatalf("legacy status was modified: err=%v", err)
	}
}

func decodeToolOutput(t *testing.T, result *mcp.CallToolResult, target any) {
	t.Helper()
	raw, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, target); err != nil {
		t.Fatal(err)
	}
}
