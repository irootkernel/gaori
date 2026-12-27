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

	"github.com/irootkernel/gaori/internal/cli"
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

type liveHandshakePayload struct {
	Capabilities []string               `json:"capabilities"`
	ReadSchemas  []skillReadDeclaration `json:"read_schemas"`
}

func liveCLIHandshake(t *testing.T) liveHandshakePayload {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if exit := cli.Main([]string{"version", "--json"}, &stdout, &stderr); exit != 0 {
		t.Fatalf("cli.Main(version --json) exited %d: %s", exit, stderr.String())
	}
	var handshake liveHandshakePayload
	if err := json.Unmarshal(stdout.Bytes(), &handshake); err != nil {
		t.Fatalf("decode live version handshake: %v (%s)", err, stdout.String())
	}
	return handshake
}

func TestMCPDocumentationAndSkillContract(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	handshake := liveCLIHandshake(t)

	wantFormats := map[string]skillReadFormat{
		"config check":            {envelope: "gaori.config-check/v1"},
		"runs list":               {envelope: "gaori.runs-list/v1"},
		"runs show":               {envelope: "gaori.runs-show/v1", flat: "Envelope only"},
		"excerpt (run-addressed)": {envelope: "gaori.excerpt/v1", flat: "Envelope only"},
		"excerpt --summary":       {envelope: "gaori.excerpt/v1"},
		"parsers list":            {envelope: "gaori.parsers-list/v1"},
		"parsers detect":          {envelope: "gaori.parsers-detect/v1"},
		"parsers catalog":         {envelope: "gaori.parsers-catalog/v1"},
	}
	execFormats := readSkillFormats(t, root, executionReadSkill)
	if !maps.Equal(execFormats, wantFormats) {
		t.Errorf("use-gaori CLI read formats = %v, want %v", execFormats, wantFormats)
	}

	// Every read_schemas entry declared by the executable CLI handshake must map
	// to an exact envelope row in use-gaori or use-gaori-status.
	allSkillSchemas := make(map[string]string)
	for cmd, fmtSpec := range execFormats {
		wireCmd := cmd
		if strings.HasPrefix(wireCmd, "excerpt") {
			wireCmd = "excerpt"
		}
		allSkillSchemas[wireCmd] = fmtSpec.envelope
	}
	for cmd, fmtSpec := range readSkillFormats(t, root, statusReadSkill) {
		allSkillSchemas[cmd] = fmtSpec.envelope
	}
	declaredWireSchemas := make(map[string]string, len(handshake.ReadSchemas))
	for _, entry := range handshake.ReadSchemas {
		declaredWireSchemas[entry.Command] = entry.Schema
	}
	if !maps.Equal(allSkillSchemas, declaredWireSchemas) {
		t.Errorf("skill read-schema tables %v differ from live CLI handshake %v", allSkillSchemas, declaredWireSchemas)
	}

	// Operator-facing reference surfaces (README.md and docs/user-interface.md)
	// must list all 10 MCP tool identifiers; architecture and integration docs
	// must cover the lifecycle, listing, and insight MCP tools.
	allMCPTools := []string{
		"start_configured_run", "start_ad_hoc_run", "get_run", "wait_run", "await_run",
		"cancel_run", "get_excerpt", "get_command_stats", "estimate_run", "list_runs",
	}
	for _, relative := range []string{"README.md", "docs/user-interface.md"} {
		text := readAwaitDocument(t, root, relative)
		for _, toolName := range allMCPTools {
			if !strings.Contains(text, toolName) {
				t.Errorf("%s is missing MCP tool identifier %q", relative, toolName)
			}
		}
	}
	for _, relative := range []string{"docs/architecture/README.md", "docs/integration-guide.md"} {
		text := readAwaitDocument(t, root, relative)
		for _, toolName := range []string{"wait_run", "await_run", "cancel_run", "get_command_stats", "estimate_run", "list_runs"} {
			if !strings.Contains(text, toolName) {
				t.Errorf("%s is missing MCP tool identifier %q", relative, toolName)
			}
		}
	}

	for _, relative := range []string{
		"README.md", "docs/specs/README.md", "docs/architecture/README.md", "docs/integration-guide.md",
		"docs/user-interface.md", "skills/use-gaori/references/lifecycle.md", "skills/use-gaori/references/recovery.md",
	} {
		text := readAwaitDocument(t, root, relative)
		for _, token := range []string{"cancel_run", "accepted", "finished"} {
			if !strings.Contains(text, token) {
				t.Errorf("%s is missing cancellation-reconciliation token %q", relative, token)
			}
		}
	}

	skillTokens := map[string][]string{
		"skills/use-gaori/SKILL.md": {
			"start_configured_run", "start_ad_hoc_run", "get_run", "wait_run", "await_run",
			"cancel_run", "get_excerpt", "estimate_run", "list_runs",
			"config check", "summary_markdown", "summary_json", "extractor_status", "--context-ref",
		},
		"skills/use-gaori/references/fallbacks.md": {"--version", "--timeout-sec"},
		"skills/use-gaori/references/authoring.md": {"rules propose --summary", "rules search --"},
	}
	skillTokens["skills/use-gaori/SKILL.md"] = append(skillTokens["skills/use-gaori/SKILL.md"], handshake.Capabilities...)
	for relative, tokens := range skillTokens {
		text := readAwaitDocument(t, root, relative)
		for _, token := range tokens {
			if !strings.Contains(text, token) {
				t.Errorf("%s is missing contract token %q", relative, token)
			}
		}
	}

	readme := readAwaitDocument(t, root, "README.md")
	for _, snippet := range []string{
		`gaori_skill_parent="${HOME}/.agents/skills"`,
		`test ! -e "$gaori_skill_target" && test ! -L "$gaori_skill_target"`,
		`mktemp -d "$gaori_skill_parent/.use-gaori.XXXXXX"`,
	} {
		if !strings.Contains(readme, snippet) {
			t.Errorf("README use-gaori installation snippet is missing %q", snippet)
		}
	}
}

func TestUseGaoriStatusSkillContract(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	handshake := liveCLIHandshake(t)

	wantFormats := map[string]skillReadFormat{
		"runs stats":    {envelope: "gaori.runs-stats/v1", flat: "gaori-command-stats.v1"},
		"runs estimate": {envelope: "gaori.runs-estimate/v1", flat: "gaori-command-estimate.v1"},
	}
	if got := readSkillFormats(t, root, statusReadSkill); !maps.Equal(got, wantFormats) {
		t.Errorf("use-gaori-status CLI read formats = %v, want %v", got, wantFormats)
	}

	skillRoot := filepath.Join(root, "skills", "use-gaori-status")
	entries, err := os.ReadDir(skillRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "SKILL.md" || entries[0].IsDir() {
		t.Fatalf("status skill must remain independently installable as one entrypoint: %+v", entries)
	}
	text := readAwaitDocument(t, root, statusReadSkill)
	assertSkillFrontmatter(t, statusReadSkill, text, "use-gaori-status")

	requiredTokens := []string{
		"get_command_stats", "estimate_run", "runs stats", "runs estimate",
		"gaori-command-stats.v1", "gaori-command-estimate.v1", "gaori-run-estimate.v1",
		"configured_runs_only", "no_matching_samples", "insufficient_samples", "beyond_observed_max",
		"phase", "elapsed_ms", "git_revision", "include_dirty", "use-gaori",
	}
	requiredTokens = append(requiredTokens, handshake.Capabilities...)
	for _, token := range requiredTokens {
		if !strings.Contains(text, token) {
			t.Errorf("use-gaori-status is missing contract token %q", token)
		}
	}
	for _, forbidden := range []string{
		"gaori --json run ",
		"start_configured_run(",
		"start_ad_hoc_run(",
		"cancel_run(",
		"gaori --repo <target-root> clean",
	} {
		if strings.Contains(text, forbidden) {
			t.Errorf("use-gaori-status contains mutating or execution recipe %q", forbidden)
		}
	}

	crossReferencedDocs := map[string][]string{
		"CHANGELOG.md":                {"use-gaori-status"},
		"README.md":                   {"use-gaori-status"},
		"docs/architecture/README.md": {"use-gaori-status"},
		"docs/architecture-decision-records/README.md": {"ADR-0020", "use-gaori-status"},
		"docs/implementation-tips/README.md":           {"use-gaori-status"},
		"docs/integration-guide.md":                    {"use-gaori-status"},
		"docs/specs/README.md":                         {"GAORI-REQ-RQINS-006", "use-gaori-status"},
		"docs/user-interface.md":                       {"use-gaori-status"},
	}
	for relative, tokens := range crossReferencedDocs {
		docText := readAwaitDocument(t, root, relative)
		for _, token := range tokens {
			if !strings.Contains(docText, token) {
				t.Errorf("%s is missing identifier %q", relative, token)
			}
		}
	}

	readme := readAwaitDocument(t, root, "README.md")
	for _, snippet := range []string{
		`gaori_status_skill_parent="${HOME}/.agents/skills"`,
		`test ! -e "$gaori_status_skill_target" && test ! -L "$gaori_status_skill_target"`,
		`mktemp -d "$gaori_status_skill_parent/.use-gaori-status.XXXXXX"`,
	} {
		if !strings.Contains(readme, snippet) {
			t.Errorf("README use-gaori-status installation snippet is missing %q", snippet)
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

func TestBinaryMCPInsightsResilientToSummarizeAndCorruption(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	bin := buildBinary(t, root)
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".gaori"), 0o755); err != nil {
		t.Fatal(err)
	}
	config := "version: 2\ncommands:\n  fail:\n    command: [\"sh\", \"-c\", \"echo boom; exit 7\"]\n    tags: [unit]\n    parser: generic\n    timeout_sec: 30\n  slow:\n    command: [\"sh\", \"-c\", \"sleep 30\"]\n    tags: [unit]\n    parser: generic\n    timeout_sec: 30\n"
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

	finished := callMCPTool[mcpBinarySnapshot](t, ctx, session, "start_configured_run", map[string]any{"command_id": "fail"})
	finished = awaitMCPFinish(t, ctx, session, finished)
	rawPath := filepath.Join(repo, filepath.FromSlash(finished.Result.RawLog))
	runBinaryJSON(t, bin, repo, "summarize", rawPath)

	runsDir := filepath.Join(repo, ".gaori", "runs", "standalone")
	corruptDir := filepath.Join(runsDir, "20260101T000000")
	foreignDir := filepath.Join(runsDir, "20260102T000000")
	if err := os.MkdirAll(corruptDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(foreignDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(corruptDir, "fail.status.json"), []byte("{truncated"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(foreignDir, "other.status.json"), []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}

	stats := callMCPTool[struct {
		Schema                string `json:"schema"`
		ObservedTerminalCount int    `json:"observed_terminal_count"`
		SkippedRuns           int    `json:"skipped_runs"`
	}](t, ctx, session, "get_command_stats", map[string]any{"command_id": "fail"})
	if stats.Schema != "gaori-command-stats.v1" || stats.ObservedTerminalCount != 1 || stats.SkippedRuns != 2 {
		t.Fatalf("unexpected resilient MCP stats = %+v", stats)
	}

	slow := callMCPTool[mcpBinarySnapshot](t, ctx, session, "start_configured_run", map[string]any{"command_id": "slow"})
	slow = callMCPTool[mcpBinarySnapshot](t, ctx, session, "wait_run", map[string]any{"invocation_id": slow.InvocationID, "after_revision": slow.Revision, "timeout_ms": 5000})
	live := callMCPTool[mcpBinaryRunEstimate](t, ctx, session, "estimate_run", map[string]any{"invocation_id": slow.InvocationID})
	if live.Phase != "executing" || live.Estimate == nil {
		t.Fatalf("unexpected resilient MCP estimate = %+v", live)
	}
	callMCPTool[mcpBinaryCancelOutput](t, ctx, session, "cancel_run", map[string]any{"invocation_id": slow.InvocationID})
	awaitMCPFinish(t, ctx, session, slow)
}
