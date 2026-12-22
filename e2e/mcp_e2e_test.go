package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/irootkernel/gaori/internal/model"
	"github.com/irootkernel/gaori/internal/safety"
	"github.com/irootkernel/gaori/internal/testkit"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestBinaryMCPExitsCleanlyOnEOF(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	bin := buildBinary(t, root)
	repo := testkit.NewRepoDir(t)
	if err := os.MkdirAll(filepath.Join(repo, ".gaori"), 0o755); err != nil {
		t.Fatal(err)
	}
	config := "version: 2\ncommands:\n  unit:\n    command: [\"sh\", \"-c\", \"echo started; sleep 30\"]\n    tags: [unit]\n    parser: generic\n    timeout_sec: 30\n"
	if err := os.WriteFile(filepath.Join(repo, ".gaori", "tester.yaml"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(bin, "--repo", repo, "mcp")
	command.Dir = repo
	stdin, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	encoder := json.NewEncoder(stdin)
	decoder := json.NewDecoder(stdout)
	if err := encoder.Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "eof-test", "version": "1"}}}); err != nil {
		t.Fatal(err)
	}
	var response map[string]any
	if err := decoder.Decode(&response); err != nil || response["id"] != float64(1) {
		t.Fatalf("initialize response = %v, err=%v", response, err)
	}
	if err := encoder.Encode(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}); err != nil {
		t.Fatal(err)
	}
	if err := encoder.Encode(map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list", "params": map[string]any{}}); err != nil {
		t.Fatal(err)
	}
	response = nil
	if err := decoder.Decode(&response); err != nil || response["id"] != float64(2) {
		t.Fatalf("tools/list response = %v, err=%v", response, err)
	}
	if err := encoder.Encode(map[string]any{"jsonrpc": "2.0", "id": 3, "method": "tools/call", "params": map[string]any{"name": "start_configured_run", "arguments": map[string]any{"command_id": "unit"}}}); err != nil {
		t.Fatal(err)
	}
	response = nil
	if err := decoder.Decode(&response); err != nil || response["id"] != float64(3) {
		t.Fatalf("start response = %v, err=%v", response, err)
	}
	result, ok := response["result"].(map[string]any)
	if !ok {
		t.Fatalf("start result = %#v", response["result"])
	}
	structured, ok := result["structuredContent"].(map[string]any)
	if !ok {
		t.Fatalf("start structuredContent = %#v", result["structuredContent"])
	}
	invocationID, ok := structured["invocation_id"].(string)
	if !ok || invocationID == "" {
		t.Fatalf("start invocation_id = %#v", structured["invocation_id"])
	}
	rawPath := waitForInterruptedRaw(t, repo, "")
	waitForRawMarker(t, rawPath, "started\n")
	if err := encoder.Encode(map[string]any{"jsonrpc": "2.0", "id": 4, "method": "tools/call", "params": map[string]any{"name": "await_run", "arguments": map[string]any{"invocation_id": invocationID}}}); err != nil {
		t.Fatal(err)
	}
	if err := stdin.Close(); err != nil {
		t.Fatal(err)
	}
	if err := command.Wait(); err != nil {
		t.Fatalf("MCP server did not exit cleanly: %v stderr=%q", err, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("unexpected MCP shutdown output: stderr=%q", stderr.String())
	}
	status := readStatus(t, strings.TrimSuffix(rawPath, ".raw.log")+".status.json")
	if status.Status != model.RunStatusKilled || status.ExitCode != 137 {
		t.Fatalf("MCP EOF status with active await = %s/%d", status.Status, status.ExitCode)
	}
}

func TestBinaryMCPImmediateEOFIsCleanShutdown(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	bin := buildBinary(t, root)
	command := exec.Command(bin, "mcp")
	stdin, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	encoder := json.NewEncoder(stdin)
	if err := encoder.Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "eof-test", "version": "1"}}}); err != nil {
		t.Fatal(err)
	}
	if err := stdin.Close(); err != nil {
		t.Fatal(err)
	}
	if err := command.Wait(); err != nil {
		t.Fatalf("MCP server treated immediate EOF as failure: %v stderr=%q stdout=%q", err, stderr.String(), stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("unexpected MCP shutdown error: %q", stderr.String())
	}
}

func TestBinaryMCPEmptyEOFIsCleanShutdown(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	bin := buildBinary(t, root)
	command := exec.Command(bin, "mcp")
	var stdout, stderr bytes.Buffer
	command.Stdin = bytes.NewReader(nil)
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("empty EOF failed: %v stdout=%q stderr=%q", err, stdout.String(), stderr.String())
	}
}

func TestBinaryMCPMalformedInputFails(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	bin := buildBinary(t, root)
	for _, test := range []struct {
		name  string
		input []byte
	}{
		{name: "malformed complete frame", input: []byte("{not-json}\n")},
		{name: "truncated JSON", input: []byte(`{"jsonrpc":"2.0"`)},
		{name: "partial UTF-8", input: []byte{'{', '"', 'x', '"', ':', '"', 0xe2, 0x82}},
		{name: "trailing partial frame", input: []byte("{}\n{")},
	} {
		t.Run(test.name, func(t *testing.T) {
			command := exec.Command(bin, "mcp")
			var stdout, stderr bytes.Buffer
			command.Stdin = bytes.NewReader(test.input)
			command.Stdout = &stdout
			command.Stderr = &stderr
			err := command.Run()
			requireExitCode(t, err, int(model.ExitCodeParserError), append(stdout.Bytes(), stderr.Bytes()...))
		})
	}
}

type mcpBinarySnapshot struct {
	InvocationID          string          `json:"invocation_id"`
	Revision              int64           `json:"revision"`
	Phase                 string          `json:"phase"`
	Changed               bool            `json:"changed"`
	CancellationRequested bool            `json:"cancellation_requested"`
	Result                binaryRunResult `json:"result"`
	Error                 *struct {
		ExitCode int    `json:"exit_code"`
		Message  string `json:"message"`
	} `json:"gaori_error"`
}

type mcpBinaryCancelOutput struct {
	Accepted bool              `json:"accepted"`
	Snapshot mcpBinarySnapshot `json:"snapshot"`
}

type mcpBinaryRunEstimate struct {
	Schema            string           `json:"schema"`
	InvocationID      string           `json:"invocation_id"`
	Revision          int64            `json:"revision"`
	Phase             string           `json:"phase"`
	UnsupportedReason string           `json:"unsupported_reason"`
	ElapsedMS         *int64           `json:"elapsed_ms"`
	Estimate          *json.RawMessage `json:"estimate"`
	ActualDurationMS  *int64           `json:"actual_duration_ms"`
	Result            binaryRunResult  `json:"result"`
}

func TestBinaryMCPLifecycleAndBoundedEvidence(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	bin := buildBinary(t, root)
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".gaori"), 0o755); err != nil {
		t.Fatal(err)
	}
	config := "version: 2\ncommands:\n  fail:\n    command: [\"sh\", \"-c\", \"echo 'TypeError: token=secret failed'; echo 'src/demo.test.ts:12:3'; exit 7\"]\n    tags: [unit]\n    parser: generic\n    timeout_sec: 30\n  broken:\n    command: [\"token=secret-missing-binary\"]\n    tags: [unit]\n    parser: generic\n    timeout_sec: 30\n  slow:\n    command: [\"sh\", \"-c\", \"echo started; sleep 30\"]\n    tags: [unit]\n    parser: generic\n    timeout_sec: 30\nredaction:\n  patterns:\n    - name: token\n      regex: 'token=[^ ]+'\n      replace: 'token=<redacted>'\n"
	if err := os.WriteFile(filepath.Join(repo, ".gaori", "tester.yaml"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.Command(bin, "--repo", repo, "mcp")
	command.Dir = repo
	client := mcp.NewClient(&mcp.Implementation{Name: "gaori-e2e", Version: "v1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: command}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := session.Close(); err != nil {
			t.Errorf("close MCP session: %v", err)
		}
	}()

	tools, err := session.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 10 {
		t.Fatalf("list tools: count=%d err=%v", len(tools.Tools), err)
	}
	assertMCPToolErrorDoesNotContain(t, ctx, session, "get_run", map[string]any{
		"invocation_id": "run-999999",
	}, "run-999999")
	assertMCPToolErrorDoesNotContain(t, ctx, session, "wait_run", map[string]any{
		"invocation_id":  "run-000001-token=secret",
		"after_revision": 0,
		"timeout_ms":     1,
	}, "token=secret")
	assertMCPToolErrorDoesNotContain(t, ctx, session, "await_run", map[string]any{
		"invocation_id": "run-000001-token=secret",
	}, "token=secret")
	assertMCPToolError(t, ctx, session, "start_ad_hoc_run", map[string]any{
		"argv": []string{"true"}, "tags": []string{"unit"}, "timeout_sec": nil,
	})

	failed := callMCPTool[mcpBinarySnapshot](t, ctx, session, "start_configured_run", map[string]any{"command_id": "fail"})
	failed = awaitMCPFinish(t, ctx, session, failed)
	stats := callMCPTool[struct {
		Schema                string `json:"schema"`
		CommandID             string `json:"command_id"`
		ObservedTerminalCount int    `json:"observed_terminal_count"`
	}](t, ctx, session, "get_command_stats", map[string]any{"command_id": "fail"})
	if stats.Schema != "gaori-command-stats.v1" || stats.CommandID != "fail" || stats.ObservedTerminalCount != 1 {
		t.Fatalf("historical stats = %+v", stats)
	}
	finishedEstimate := callMCPTool[mcpBinaryRunEstimate](t, ctx, session, "estimate_run", map[string]any{"invocation_id": failed.InvocationID})
	if finishedEstimate.Schema != "gaori-run-estimate.v1" || finishedEstimate.Phase != "finished" || finishedEstimate.Estimate != nil || finishedEstimate.ActualDurationMS == nil || finishedEstimate.Result.ExitCode != 7 {
		t.Fatalf("finished estimate = %+v", finishedEstimate)
	}
	assertMCPToolError(t, ctx, session, "wait_run", map[string]any{
		"invocation_id": failed.InvocationID, "after_revision": 0, "timeout_ms": nil,
	})
	if failed.Result.Status != model.RunStatusFailed || failed.Result.ExitCode != 7 || failed.Result.ExtractorStatus != string(model.ExtractorStatusPrecise) {
		t.Fatalf("failed result = %+v", failed.Result)
	}
	encoded, err := json.Marshal(failed)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "token=secret") {
		t.Fatalf("MCP snapshot exposed raw secret: %s", encoded)
	}
	excerpt := callMCPTool[map[string]string](t, ctx, session, "get_excerpt", map[string]any{"invocation_id": failed.InvocationID, "failure_id": "F001"})
	content := excerpt["content"]
	if len(excerpt) != 3 || excerpt["failure_id"] != "F001" || excerpt["excerpt_path"] == "" ||
		!strings.Contains(content, "token=<redacted>") || strings.Contains(content, "token=secret") {
		t.Fatalf("unexpected flat excerpt: %v", excerpt)
	}
	nativeID := filepath.Base(filepath.Dir(failed.Result.StatusJSON))
	cliExcerpt, err := exec.CommandContext(ctx, bin, "--repo", repo, "--json", "excerpt", nativeID, "F001").Output()
	if err != nil {
		t.Fatalf("CLI excerpt for native ID %q: %v (stdout=%s)", nativeID, err, cliExcerpt)
	}
	var cliData struct {
		Content string `json:"content"`
	}
	if err := json.Unmarshal(binaryObservationFields(t, cliExcerpt, "gaori.excerpt/v1")["data"], &cliData); err != nil || cliData.Content != content {
		t.Fatalf("CLI excerpt differs from MCP: %s (%v)", cliExcerpt, err)
	}
	assertMCPToolErrorDoesNotContain(t, ctx, session, "get_excerpt", map[string]any{
		"invocation_id": nativeID, "failure_id": "F001",
	}, nativeID)
	raw, err := os.ReadFile(filepath.Join(repo, failed.Result.RawLog))
	if err != nil || !strings.Contains(string(raw), "token=secret") {
		t.Fatalf("raw evidence was not preserved: err=%v raw=%q", err, raw)
	}

	excerptPath := filepath.Join(filepath.Dir(filepath.Join(repo, failed.Result.SummaryJSON)), filepath.FromSlash(excerpt["excerpt_path"]))
	if err := os.WriteFile(excerptPath, []byte("TypeError: token=secret copied from raw log\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	assertMCPToolErrorDoesNotContain(t, ctx, session, "get_excerpt", map[string]any{
		"invocation_id": failed.InvocationID,
		"failure_id":    "F001",
	}, "token=secret")
	assertMCPToolErrorDoesNotContain(t, ctx, session, "get_excerpt", map[string]any{
		"invocation_id": failed.InvocationID,
		"failure_id":    "token=secret",
	}, "token=secret")
	if err := os.WriteFile(excerptPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	callMCPTool[struct {
		Content string `json:"content"`
	}](t, ctx, session, "get_excerpt", map[string]any{"invocation_id": failed.InvocationID, "failure_id": "F001"})
	summaryDir := filepath.Dir(filepath.Join(repo, failed.Result.SummaryJSON))
	relocatedSummaryDir := summaryDir + "-relocated"
	if err := os.Rename(summaryDir, relocatedSummaryDir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(relocatedSummaryDir, summaryDir); err != nil {
		t.Fatal(err)
	}
	assertMCPToolErrorDoesNotContain(t, ctx, session, "get_excerpt", map[string]any{
		"invocation_id": failed.InvocationID,
		"failure_id":    "F001",
	}, "relocated")
	if err := os.Remove(summaryDir); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(relocatedSummaryDir, summaryDir); err != nil {
		t.Fatal(err)
	}

	passed := callMCPTool[mcpBinarySnapshot](t, ctx, session, "start_ad_hoc_run", map[string]any{
		"argv": []string{"sh", "-c", "echo ok"}, "tags": []string{"unit"}, "parser": "generic", "timeout_sec": 10,
	})
	passed = awaitMCPFinish(t, ctx, session, passed)
	if passed.Result.Status != model.RunStatusPassed || passed.Result.ExitCode != 0 {
		t.Fatalf("ad-hoc result = %+v", passed.Result)
	}
	adHocEstimate := callMCPTool[mcpBinaryRunEstimate](t, ctx, session, "estimate_run", map[string]any{"invocation_id": passed.InvocationID})
	if adHocEstimate.UnsupportedReason != "configured_runs_only" || adHocEstimate.Estimate != nil {
		t.Fatalf("ad-hoc estimate = %+v", adHocEstimate)
	}

	timedOut := callMCPTool[mcpBinarySnapshot](t, ctx, session, "start_ad_hoc_run", map[string]any{
		"argv": []string{"sh", "-c", "echo partial; sleep 30"}, "tags": []string{"unit"}, "timeout_sec": 1,
	})
	timedOut = awaitMCPFinish(t, ctx, session, timedOut)
	if timedOut.Result.Status != model.RunStatusTimedOut || timedOut.Result.ExitCode != int(model.ExitCodeTimeout) {
		t.Fatalf("timeout result = %+v", timedOut.Result)
	}

	invalid := callMCPTool[mcpBinarySnapshot](t, ctx, session, "start_configured_run", map[string]any{"command_id": "missing"})
	invalid = awaitMCPFinish(t, ctx, session, invalid)
	if invalid.Error == nil || invalid.Error.ExitCode != int(model.ExitCodeConfigError) || invalid.Result.Status != "" {
		t.Fatalf("invalid result = %+v", invalid)
	}

	broken := callMCPTool[mcpBinarySnapshot](t, ctx, session, "start_configured_run", map[string]any{"command_id": "broken"})
	broken = awaitMCPFinish(t, ctx, session, broken)
	if broken.Error == nil || broken.Error.ExitCode != int(model.ExitCodeParserError) || !strings.Contains(broken.Error.Message, "token=<redacted>") || strings.Contains(broken.Error.Message, "token=secret") || len(broken.Error.Message) > safety.MaxExcerptBytes {
		t.Fatalf("unsafe await_run error = %+v", broken.Error)
	}

	slow := callMCPTool[mcpBinarySnapshot](t, ctx, session, "start_configured_run", map[string]any{"command_id": "slow"})
	slow = callMCPTool[mcpBinarySnapshot](t, ctx, session, "wait_run", map[string]any{"invocation_id": slow.InvocationID, "after_revision": slow.Revision, "timeout_ms": 5000})
	if slow.Phase != "executing" {
		t.Fatalf("slow phase = %q", slow.Phase)
	}
	liveEstimate := callMCPTool[mcpBinaryRunEstimate](t, ctx, session, "estimate_run", map[string]any{"invocation_id": slow.InvocationID})
	if liveEstimate.Phase != "executing" || liveEstimate.Revision != slow.Revision || liveEstimate.ElapsedMS == nil || liveEstimate.Estimate == nil {
		t.Fatalf("executing estimate = %+v", liveEstimate)
	}
	insightCurrent := callMCPTool[mcpBinarySnapshot](t, ctx, session, "get_run", map[string]any{"invocation_id": slow.InvocationID})
	if insightCurrent.Revision != slow.Revision || insightCurrent.CancellationRequested {
		t.Fatalf("estimate_run changed invocation: before=%+v after=%+v", slow, insightCurrent)
	}
	waiterCtx, cancelWaiter := context.WithTimeout(ctx, 50*time.Millisecond)
	_, err = session.CallTool(waiterCtx, &mcp.CallToolParams{Name: "await_run", Arguments: map[string]any{"invocation_id": slow.InvocationID}})
	cancelWaiter()
	if !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
		t.Fatalf("host-timed-out await_run error = %v", err)
	}
	current := callMCPTool[mcpBinarySnapshot](t, ctx, session, "get_run", map[string]any{"invocation_id": slow.InvocationID})
	if current.Phase != "executing" || current.CancellationRequested {
		t.Fatalf("timed-out await_run changed execution: %+v", current)
	}

	const waiterCount = 4
	type awaitResult struct {
		snapshot mcpBinarySnapshot
		err      error
	}
	awaitResults := make(chan awaitResult, waiterCount)
	for range waiterCount {
		go func() {
			result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "await_run", Arguments: map[string]any{"invocation_id": slow.InvocationID}})
			if err != nil {
				awaitResults <- awaitResult{err: err}
				return
			}
			snapshot, err := decodeMCPToolResult[mcpBinarySnapshot](result)
			awaitResults <- awaitResult{snapshot: snapshot, err: err}
		}()
	}
	cancelled := callMCPTool[mcpBinaryCancelOutput](t, ctx, session, "cancel_run", map[string]any{"invocation_id": slow.InvocationID})
	if !cancelled.Accepted || !cancelled.Snapshot.CancellationRequested {
		t.Fatalf("first cancel response = %+v", cancelled)
	}
	repeated := callMCPTool[mcpBinaryCancelOutput](t, ctx, session, "cancel_run", map[string]any{"invocation_id": slow.InvocationID})
	if repeated.Accepted || !repeated.Snapshot.CancellationRequested {
		t.Fatalf("repeated cancel response = %+v", repeated)
	}
	slow = awaitMCPFinish(t, ctx, session, repeated.Snapshot)
	if slow.Result.Status != model.RunStatusKilled || slow.Result.ExitCode != 137 {
		t.Fatalf("cancelled result = %+v", slow.Result)
	}
	for range waiterCount {
		awaited := <-awaitResults
		if awaited.err != nil {
			t.Fatal(awaited.err)
		}
		if awaited.snapshot.Phase != "finished" || awaited.snapshot.Revision != slow.Revision || awaited.snapshot.Result.Status != model.RunStatusKilled || awaited.snapshot.Result.ExitCode != 137 {
			t.Fatalf("concurrent await_run snapshot = %+v, want revision %d killed/137", awaited.snapshot, slow.Revision)
		}
	}
	finishedCancel := callMCPTool[mcpBinaryCancelOutput](t, ctx, session, "cancel_run", map[string]any{"invocation_id": slow.InvocationID})
	if finishedCancel.Accepted || finishedCancel.Snapshot.Phase != "finished" || finishedCancel.Snapshot.Revision != slow.Revision {
		t.Fatalf("finished cancel response = %+v, finished revision=%d", finishedCancel, slow.Revision)
	}
}

func assertMCPToolErrorDoesNotContain(t *testing.T, ctx context.Context, session *mcp.ClientSession, name string, arguments map[string]any, forbidden string) {
	t.Helper()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError || strings.Contains(string(encoded), forbidden) {
		t.Fatalf("tool result isError=%t result=%s", result.IsError, encoded)
	}
}

func assertMCPToolError(t *testing.T, ctx context.Context, session *mcp.ClientSession, name string, arguments map[string]any) {
	t.Helper()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError {
		t.Fatalf("tool %s unexpectedly succeeded: %+v", name, result)
	}
}

func TestMCPDocumentationAndSkillContract(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	wantFormats := map[string]skillReadFormat{
		"config check": {envelope: "gaori.config-check/v1"}, "runs list": {envelope: "gaori.runs-list/v1"},
		"runs show":               {envelope: "gaori.runs-show/v1", flat: "Envelope only"},
		"excerpt (run-addressed)": {envelope: "gaori.excerpt/v1", flat: "Envelope only"}, "excerpt --summary": {envelope: "gaori.excerpt/v1"},
		"parsers list": {envelope: "gaori.parsers-list/v1"}, "parsers detect": {envelope: "gaori.parsers-detect/v1"},
		"parsers catalog": {envelope: "gaori.parsers-catalog/v1"},
	}
	if got := readSkillFormats(t, root, executionReadSkill); !maps.Equal(got, wantFormats) {
		t.Errorf("use-gaori CLI read formats: %v", got)
	}
	paths := []string{
		"README.md", "docs/user-interface.md", "docs/architecture/README.md", "docs/integration-guide.md",
		"skills/use-gaori/SKILL.md", "skills/use-gaori/references/lifecycle.md", "skills/use-gaori/references/recovery.md",
	}
	completionStatus := map[string]string{
		"docs/architecture/README.md": "Status: Complete through `RSTAT`",
		"docs/user-interface.md":      "complete through `RSTAT`",
	}
	drainContractPaths := map[string]bool{
		"README.md":                                true,
		"docs/architecture/README.md":              true,
		"docs/integration-guide.md":                true,
		"docs/user-interface.md":                   true,
		"skills/use-gaori/references/lifecycle.md": true,
		"skills/use-gaori/references/recovery.md":  true,
	}
	acceptedContractPaths := []string{
		"README.md", "docs/specs/README.md", "docs/architecture/README.md", "docs/integration-guide.md", "docs/user-interface.md",
		"skills/use-gaori/references/lifecycle.md", "skills/use-gaori/references/recovery.md",
	}
	for _, relative := range paths {
		data, err := os.ReadFile(filepath.Join(root, relative))
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		for _, required := range []string{"wait_run", "cancel_run", "list_runs"} {
			if !strings.Contains(text, required) {
				t.Errorf("%s does not describe %s", relative, required)
			}
		}
		if expected := completionStatus[relative]; expected != "" && !strings.Contains(text, expected) {
			t.Errorf("%s does not contain current MCP completion status %q", relative, expected)
		}
		if drainContractPaths[relative] && !strings.Contains(strings.ToLower(text), "after every in-flight process-start gate resolves") {
			t.Errorf("%s does not describe the post-gate MCP drain deadline", relative)
		}
	}
	for _, relative := range acceptedContractPaths {
		data, err := os.ReadFile(filepath.Join(root, relative))
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		if !strings.Contains(text, "accepted") || !strings.Contains(text, "first cancellation request") || !strings.Contains(text, "finished") {
			t.Errorf("%s does not define cancel_run.accepted and final-result reconciliation", relative)
		}
	}
	skillSources := map[string][]string{
		"skills/use-gaori/SKILL.md": {
			"start_configured_run", "start_ad_hoc_run", "get_run", "wait_run", "cancel_run", "get_excerpt", "list_runs",
			"config check", "summary_markdown", "summary_json", "extractor_status", "Legacy `summary` and `extractor`", "references/read-json.md",
		},
		"skills/use-gaori/references/fallbacks.md": {"--version", "--timeout-sec"},
	}
	for relative, required := range skillSources {
		content, err := os.ReadFile(filepath.Join(root, relative))
		if err != nil {
			t.Fatal(err)
		}
		for _, fragment := range required {
			if !strings.Contains(string(content), fragment) {
				t.Errorf("%s is missing %q", relative, fragment)
			}
		}
	}
	authoring, err := os.ReadFile(filepath.Join(root, "skills/use-gaori/references/authoring.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{"rules propose --summary", "rules search -- --json", "proposal path returned by its JSON output"} {
		if !strings.Contains(string(authoring), required) {
			t.Errorf("use-gaori authoring reference is missing %q", required)
		}
	}
	readme, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{`gaori_skill_parent="${HOME}/.agents/skills"`, `test ! -e "$gaori_skill_target" && test ! -L "$gaori_skill_target"`, `mktemp -d "$gaori_skill_parent/.use-gaori.XXXXXX"`} {
		if !strings.Contains(string(readme), required) {
			t.Errorf("README use-gaori installation guidance is missing %q", required)
		}
	}
}

func TestUseGaoriStatusSkillContract(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	wantFormats := map[string]skillReadFormat{
		"runs stats":    {envelope: "gaori.runs-stats/v1", flat: "gaori-command-stats.v1"},
		"runs estimate": {envelope: "gaori.runs-estimate/v1", flat: "gaori-command-estimate.v1"},
	}
	if got := readSkillFormats(t, root, statusReadSkill); !maps.Equal(got, wantFormats) {
		t.Errorf("use-gaori-status CLI read formats: %v", got)
	}
	skillRoot := filepath.Join(root, "skills", "use-gaori-status")
	entries, err := os.ReadDir(skillRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "SKILL.md" || entries[0].IsDir() {
		t.Fatalf("status skill must remain independently installable as one entrypoint: %+v", entries)
	}
	data, err := os.ReadFile(filepath.Join(skillRoot, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, required := range []string{
		"name: use-gaori-status", "automatically", "get_command_stats", "gaori --json --repo <target-root> runs stats <command-id>",
		"estimate_run", "exactly once", "already known", "same attached MCP server", "phase", "elapsed_ms",
		"two independently revision-scoped", "side by side", "calculate a delta", "configured_runs_only",
		"no_matching_samples", "insufficient_samples", "beyond_observed_max", "use-gaori",
		"Never start, await, poll, retry, cancel, clean, or summarize a run", "raw logs",
		"review acceptance", "release", "runtime activation", "gaori-run-estimate.v1",
	} {
		if !strings.Contains(text, required) {
			t.Errorf("use-gaori-status is missing contract %q", required)
		}
	}
	if strings.Contains(text, "gaori --json run ") || strings.Contains(text, "start_configured_run(") || strings.Contains(text, "start_ad_hoc_run(") {
		t.Error("use-gaori-status contains an executable run recipe")
	}

	documents := map[string][]string{
		"CHANGELOG.md":                {"## v0.1.18 - 2026-09-29", "## v0.1.17 - 2026-09-14", "Read-only historical run statistics and caller-elapsed estimates", "use-gaori-status"},
		"README.md":                   {"use-gaori-status", "Neither skill is installed or activated by Gaori itself"},
		"docs/architecture/README.md": {"Status: Complete through `RSTAT`", "use-gaori-status", "without arithmetic"},
		"docs/architecture-decision-records/README.md": {"ADR-0020", "Status: Accepted", "use-gaori-status"},
		"docs/implementation-tips/README.md":           {"Status: Current source-tree guidance through `RSTAT`", "use-gaori-status", "calculation-free"},
		"docs/integration-guide.md":                    {"Read-only status skill", "use-gaori-status", "never installed by Gaori"},
		"docs/specs/README.md":                         {"implemented run-status and timing insights", "GAORI-REQ-RQINS-006", "[x]", "Normative calculation and selection contract"},
		"docs/user-interface.md":                       {"Read-only status skill", "use-gaori-status", "performs no pairwise or other arithmetic"},
	}
	for relative, required := range documents {
		content, err := os.ReadFile(filepath.Join(root, relative))
		if err != nil {
			t.Fatal(err)
		}
		for _, fragment := range required {
			if !strings.Contains(string(content), fragment) {
				t.Errorf("%s is missing RSTAT contract %q", relative, fragment)
			}
		}
	}

	readme, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{
		`gaori_status_skill_parent="${HOME}/.agents/skills"`,
		`test ! -e "$gaori_status_skill_target" && test ! -L "$gaori_status_skill_target"`,
		`mktemp -d "$gaori_status_skill_parent/.use-gaori-status.XXXXXX"`,
	} {
		if !strings.Contains(string(readme), required) {
			t.Errorf("README use-gaori-status installation guidance is missing %q", required)
		}
	}
}

func waitForMCPFinish(t *testing.T, ctx context.Context, session *mcp.ClientSession, snapshot mcpBinarySnapshot) mcpBinarySnapshot {
	t.Helper()
	for snapshot.Phase != "finished" {
		snapshot = callMCPTool[mcpBinarySnapshot](t, ctx, session, "wait_run", map[string]any{
			"invocation_id": snapshot.InvocationID, "after_revision": snapshot.Revision, "timeout_ms": 5000,
		})
	}
	return snapshot
}

func awaitMCPFinish(t *testing.T, ctx context.Context, session *mcp.ClientSession, snapshot mcpBinarySnapshot) mcpBinarySnapshot {
	t.Helper()
	return callMCPTool[mcpBinarySnapshot](t, ctx, session, "await_run", map[string]any{"invocation_id": snapshot.InvocationID})
}

func callMCPTool[T any](t *testing.T, ctx context.Context, session *mcp.ClientSession, name string, arguments map[string]any) T {
	t.Helper()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		t.Fatalf("call %s: %v", name, err)
	}
	if result.IsError {
		data, _ := json.Marshal(result)
		t.Fatalf("call %s returned tool error: %s", name, data)
	}
	output, err := decodeMCPToolResult[T](result)
	if err != nil {
		data, _ := json.Marshal(result.StructuredContent)
		t.Fatalf("decode %s result: %v (%s)", name, err, data)
	}
	return output
}

func decodeMCPToolResult[T any](result *mcp.CallToolResult) (T, error) {
	var output T
	data, err := json.Marshal(result.StructuredContent)
	if err != nil {
		return output, err
	}
	err = json.Unmarshal(data, &output)
	return output, err
}

// TestBinaryMCPListsCompletedStandaloneEvidence closes the gap the use-gaori skill
// creates: an MCP-attached agent is told to establish current state from the
// completed-run index, which previously required leaving MCP for the CLI.
func TestBinaryMCPListsCompletedStandaloneEvidence(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	bin := buildBinary(t, root)
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".gaori"), 0o755); err != nil {
		t.Fatal(err)
	}
	config := "version: 2\ncommands:\n  fail:\n    command: [\"sh\", \"-c\", \"echo 'TypeError: token=secret failed'; exit 7\"]\n    tags: [unit]\n    parser: generic\n    timeout_sec: 30\nredaction:\n  patterns:\n    - name: token\n      regex: 'token=[^ ]+'\n      replace: 'token=<redacted>'\n"
	if err := os.WriteFile(filepath.Join(repo, ".gaori", "tester.yaml"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.Command(bin, "--repo", repo, "mcp")
	command.Dir = repo
	client := mcp.NewClient(&mcp.Implementation{Name: "gaori-e2e", Version: "v1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: command}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := session.Close(); err != nil {
			t.Errorf("close MCP session: %v", err)
		}
	}()

	// An empty argument object and an absent one must both satisfy the schema.
	for _, arguments := range []map[string]any{{}, nil} {
		empty := callMCPTool[map[string]json.RawMessage](t, ctx, session, "list_runs", arguments)
		if string(empty["runs"]) != "[]" || string(empty["runs_truncated"]) != "false" {
			t.Fatalf("expected no completed evidence before the first run: %+v", empty)
		}
	}

	started := callMCPTool[mcpBinarySnapshot](t, ctx, session, "start_configured_run", map[string]any{"command_id": "fail"})
	started = waitForMCPFinish(t, ctx, session, started)
	if started.Result.Status != model.RunStatusFailed || started.Result.ExitCode != 7 {
		t.Fatalf("unexpected run result: %+v", started.Result)
	}

	scoped, _ := runBinaryJSONWithExit(t, bin, repo, 7, "--run-id", "slot", "run", "fail")
	if scoped.Status != model.RunStatusFailed || scoped.ExitCode != 7 || !strings.HasPrefix(scoped.StatusJSON, ".gaori/runs/scoped/slot/artifacts/test/") {
		t.Fatalf("unexpected scoped run result: %+v", scoped)
	}
	if _, err := os.Stat(filepath.Join(repo, scoped.StatusJSON)); err != nil {
		t.Fatalf("missing terminal status for the matching scoped run: %v", err)
	}

	listed := callMCPTool[map[string]json.RawMessage](t, ctx, session, "list_runs", map[string]any{"tags": []string{"unit"}, "status": "failed"})
	var runs []map[string]json.RawMessage
	if err := json.Unmarshal(listed["runs"], &runs); err != nil || len(listed) != 3 || len(runs) != 1 ||
		string(listed["skipped_runs"]) != "0" || string(listed["runs_truncated"]) != "false" {
		t.Fatalf("list_runs = %+v (%v), want only the completed standalone run", listed, err)
	}
	run := runs[0]
	legacyKeys := []string{"run_dir", "command_id", "tags", "status", "exit_code", "extractor_status", "failure_count",
		"updated_at", "summary_markdown", "summary_json", "status_json"}
	if len(run) != len(legacyKeys) {
		t.Fatalf("unexpected list_runs row keys: %v", run)
	}
	for _, key := range legacyKeys {
		if _, ok := run[key]; !ok {
			t.Fatalf("list_runs row missing %q: %v", key, run)
		}
	}
	if string(run["command_id"]) != `"fail"` || string(run["status"]) != `"failed"` || string(run["exit_code"]) != "7" {
		t.Fatalf("unexpected listing: %v", run)
	}
	if !strings.HasPrefix(started.Result.SummaryJSON, ".gaori/runs/standalone/") || !strings.HasSuffix(started.Result.SummaryMarkdown, "fail.summary.md") ||
		string(run["summary_json"]) != strconv.Quote(started.Result.SummaryJSON) || string(run["summary_markdown"]) != strconv.Quote(started.Result.SummaryMarkdown) {
		t.Fatalf("unexpected artifact references: %v", run)
	}

	encoded, err := json.Marshal(listed)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "token=secret") {
		t.Fatalf("listing surfaced unredacted evidence: %s", encoded)
	}
	// A listed run is finished evidence, not a session invocation.
	if strings.Contains(string(encoded), "invocation_id") {
		t.Fatalf("listing exposed an invocation identity: %s", encoded)
	}
}
