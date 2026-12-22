//go:build integration

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irootkernel/gaori/internal/artifacts"
	"github.com/irootkernel/gaori/internal/insights"
	"github.com/irootkernel/gaori/internal/model"
	"github.com/irootkernel/gaori/internal/runner"
	"github.com/irootkernel/gaori/internal/testkit"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type failingReadImportFile struct {
	importFile
	err error
}

func (f *failingReadImportFile) Read([]byte) (int, error) {
	return 0, f.err
}

func TestFixedSlotSynchronizedDualWritersAndSummarizeContention(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("fixed-slot flock contention enforcement is Unix-only")
	}

	repo := testkit.NewRepoDir(t)
	if err := os.MkdirAll(filepath.Join(repo, ".gaori"), 0o755); err != nil {
		t.Fatal(err)
	}
	configYAML := `version: 2
commands:
  unit:
    command: ["sh", "-c", "echo winner-output"]
    tags: [unit]
    parser: generic
    timeout_sec: 30
`
	if err := os.WriteFile(filepath.Join(repo, ".gaori", "tester.yaml"), []byte(configYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	req := model.RunRequest{
		RepoRoot:  repo,
		RunID:     "dual-slot",
		Mode:      model.RunModeConfigured,
		CommandID: "unit",
	}

	startGate := make(chan struct{})
	winnerInExec := make(chan struct{})
	releaseWinner := make(chan struct{})
	var winnerOnce sync.Once

	execFn := func(ctx context.Context, workDir, commandID string, tags []string, parser string, argv []string, timeoutSec int, raw io.Writer) (model.RunOutput, error) {
		winnerOnce.Do(func() { close(winnerInExec) })
		<-releaseWinner
		return runner.ExecuteContextOnly(ctx, workDir, commandID, tags, parser, argv, timeoutSec, raw)
	}

	type runOutcome struct {
		res  runResult
		code int
		err  error
	}
	outcomes := make([]runOutcome, 2)
	loserDone := make(chan struct{}, 2)
	var wg sync.WaitGroup
	for i := range 2 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-startGate
			res, code, err := executeRunContext(context.Background(), req, execFn, executionObserver{})
			outcomes[idx] = runOutcome{res: res, code: code, err: err}
			if err != nil {
				loserDone <- struct{}{}
			}
		}(i)
	}

	close(startGate)
	<-winnerInExec

	// While winner is executing inside the fixed slot, a concurrent fixed-path
	// summarize targeting the same command ID ("unit") MUST fail with exit 3
	// before opening or importing raw.log.
	summarizeSource := filepath.Join(repo, "unit.raw.log")
	if err := os.WriteFile(summarizeSource, []byte("TypeError: foreign summarize\nsrc/x.go:1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, sumContendErr := executeSummarize(model.RunRequest{
		RepoRoot: repo,
		RunID:    "dual-slot",
		Parser:   "generic",
	}, summarizeSource)
	if model.ExitCodeFor(sumContendErr) != int(model.ExitCodeArtifactError) {
		close(releaseWinner)
		wg.Wait()
		t.Fatalf("concurrent fixed-slot summarize err = %v, want exit 3", sumContendErr)
	}

	// Deterministically wait until the losing run goroutine has failed with exit 3
	// while the winner is still active, then release the winner.
	select {
	case <-loserDone:
	case <-time.After(5 * time.Second):
		close(releaseWinner)
		wg.Wait()
		t.Fatal("timed out waiting for losing writer to fail with exit 3 while winner held slot")
	}
	close(releaseWinner)
	wg.Wait()

	winners, losers := 0, 0
	var winRes runResult
	for _, out := range outcomes {
		if out.err == nil {
			winners++
			winRes = out.res
			if out.code != 0 {
				t.Fatalf("winner exit code = %d, want 0", out.code)
			}
		} else {
			losers++
			if model.ExitCodeFor(out.err) != int(model.ExitCodeArtifactError) {
				t.Fatalf("loser err = %v, want exit 3", out.err)
			}
		}
	}
	if winners != 1 || losers != 1 {
		t.Fatalf("synchronized dual writers winners=%d losers=%d, want 1 and 1", winners, losers)
	}

	rawBytes, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(winRes.RawLog)))
	if err != nil || string(rawBytes) != "winner-output\n" {
		t.Fatalf("winner raw.log = %q, %v (expected intact winner-output)", rawBytes, err)
	}
	var sumDoc model.Summary
	readJSONArtifact(t, filepath.Join(repo, filepath.FromSlash(winRes.SummaryJSON)), &sumDoc)
	var statusDoc model.Status
	readJSONArtifact(t, filepath.Join(repo, filepath.FromSlash(winRes.StatusJSON)), &statusDoc)
	if sumDoc.AttemptID == "" || sumDoc.AttemptID != statusDoc.AttemptID {
		t.Fatalf("winner attempt_id mismatch: summary=%q status=%q", sumDoc.AttemptID, statusDoc.AttemptID)
	}
	markerPath := filepath.Join(filepath.Dir(filepath.Join(repo, filepath.FromSlash(winRes.StatusJSON))), "unit.running.json")
	if _, err := os.Stat(markerPath); !os.IsNotExist(err) {
		t.Fatalf("marker still exists after winner completion: %v", err)
	}

	// Create an abandoned run (stale unlocked marker), then verify:
	// 1. Failed summarize leaves stale marker untouched.
	// 2. Successful summarize publishes terminal status and unlinks stale marker.
	// 3. Summarize never writes a running marker of its own.
	_, _, failRunErr := executeRunContext(context.Background(), req, func(_ context.Context, _, _ string, _ []string, _ string, _ []string, _ int, raw io.Writer) (model.RunOutput, error) {
		_ = raw.(*os.File).Close()
		return model.RunOutput{}, nil
	}, executionObserver{})
	if model.ExitCodeFor(failRunErr) != int(model.ExitCodeArtifactError) {
		t.Fatalf("abandoned setup err = %v, want exit 3", failRunErr)
	}
	if _, err := os.Stat(markerPath); err != nil {
		t.Fatalf("abandoned run did not retain stale marker: %v", err)
	}

	// Failed summarize (inject source-read failure during import) leaves stale marker untouched.
	ops := fileImportIO()
	openSource := ops.openSource
	ops.openSource = func(path string) (importFile, error) {
		f, err := openSource(path)
		if err != nil {
			return nil, err
		}
		return &failingReadImportFile{importFile: f, err: errors.New("injected summarize source read fault")}, nil
	}
	_, _, sumFailErr := executeSummarizeWithIO(model.RunRequest{
		RepoRoot: repo,
		RunID:    "dual-slot",
		Parser:   "generic",
	}, summarizeSource, ops)
	if sumFailErr == nil {
		t.Fatal("expected failed summarize")
	}
	if _, err := os.Stat(markerPath); err != nil {
		t.Fatalf("failed summarize removed stale marker: %v", err)
	}

	// Successful summarize unlinks stale marker and publishes terminal status.json.
	sumOK, code, err := executeSummarize(model.RunRequest{
		RepoRoot: repo,
		RunID:    "dual-slot",
		Parser:   "generic",
	}, summarizeSource)
	if err != nil || code != 0 {
		t.Fatalf("successful summarize failed: code=%d err=%v", code, err)
	}
	if _, err := os.Stat(markerPath); !os.IsNotExist(err) {
		t.Fatalf("successful fixed-slot summarize left stale marker behind: %v", err)
	}
	var sumStatus model.Status
	readJSONArtifact(t, filepath.Join(repo, filepath.FromSlash(sumOK.StatusJSON)), &sumStatus)
	if sumStatus.Status != model.RunStatusFailed || sumStatus.AttemptID == statusDoc.AttemptID {
		t.Fatalf("summarize did not publish new terminal attempt: %+v", sumStatus)
	}
}

func TestErrorPathMarkerRetentionAndRerunReplacement(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".gaori"), 0o755); err != nil {
		t.Fatal(err)
	}
	configYAML := `version: 2
commands:
  unit:
    command: ["sh", "-c", "echo 'TypeError: err'; echo 'src/app.go:10'; exit 1"]
    tags: [unit]
    parser: generic
    timeout_sec: 30
`
	if err := os.WriteFile(filepath.Join(repo, ".gaori", "tester.yaml"), []byte(configYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	req := model.RunRequest{
		RepoRoot:  repo,
		RunID:     "r4-07-slot",
		Mode:      model.RunModeConfigured,
		CommandID: "unit",
	}

	// Attempt 1: succeeds and publishes status.json(A1) + summary.json(A1).
	res1, code1, err := executeRunContext(context.Background(), req, runner.ExecuteContextOnly, executionObserver{})
	if err != nil || code1 != 1 {
		t.Fatalf("attempt 1 failed: code=%d err=%v", code1, err)
	}
	statusPath := filepath.Join(repo, filepath.FromSlash(res1.StatusJSON))
	summaryPath := filepath.Join(repo, filepath.FromSlash(res1.SummaryJSON))
	markerPath := filepath.Join(filepath.Dir(statusPath), "unit.running.json")

	statusA1Bytes, err := os.ReadFile(statusPath)
	if err != nil {
		t.Fatal(err)
	}
	summaryA1Bytes, err := os.ReadFile(summaryPath)
	if err != nil {
		t.Fatal(err)
	}
	var statusA1 model.Status
	readJSONArtifact(t, statusPath, &statusA1)

	// Attempt 2: post-publish error BEFORE summary.json (raw close failure).
	_, _, err = executeRunContext(context.Background(), req, func(_ context.Context, _, _ string, _ []string, _ string, _ []string, _ int, raw io.Writer) (model.RunOutput, error) {
		f := raw.(*os.File)
		_, _ = io.WriteString(f, "partial attempt 2\n")
		_ = f.Close()
		return model.RunOutput{}, nil
	}, executionObserver{})
	if model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
		t.Fatalf("attempt 2 err = %v, want exit 3", err)
	}
	gotStatusAfter2, err := os.ReadFile(statusPath)
	if err != nil || !bytes.Equal(gotStatusAfter2, statusA1Bytes) {
		t.Fatal("attempt 2 pre-summary error modified prior status.json(A1)")
	}
	gotSummaryAfter2, err := os.ReadFile(summaryPath)
	if err != nil || !bytes.Equal(gotSummaryAfter2, summaryA1Bytes) {
		t.Fatal("attempt 2 pre-summary error modified prior summary.json(A1)")
	}
	var markerA2 model.RunningMarker
	readJSONArtifact(t, markerPath, &markerA2)
	if markerA2.AttemptID == "" || markerA2.AttemptID == statusA1.AttemptID {
		t.Fatalf("attempt 2 retained marker attempt_id = %q, prior status = %q", markerA2.AttemptID, statusA1.AttemptID)
	}

	// Attempt 3: post-publish error AFTER summary.json publication (WriteStatusJSON fails).
	_, _, err = executeRunContext(context.Background(), req, runner.ExecuteContextOnly, executionObserver{
		writeStatus: func(model.ArtifactPaths, model.Status) error {
			return model.NewGaoriError(model.ExitCodeArtifactError, "write status json", errors.New("injected status write failure"))
		},
	})
	if model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
		t.Fatalf("attempt 3 err = %v, want exit 3", err)
	}
	gotStatusAfter3, err := os.ReadFile(statusPath)
	if err != nil || !bytes.Equal(gotStatusAfter3, statusA1Bytes) {
		t.Fatal("attempt 3 status-write failure modified prior status.json(A1)")
	}
	var markerA3 model.RunningMarker
	readJSONArtifact(t, markerPath, &markerA3)
	if markerA3.AttemptID == "" || markerA3.AttemptID == statusA1.AttemptID || markerA3.AttemptID == markerA2.AttemptID {
		t.Fatalf("attempt 3 retained marker attempt_id = %q, want distinct from A1=%q and A2=%q", markerA3.AttemptID, statusA1.AttemptID, markerA2.AttemptID)
	}
	var summaryA3 model.Summary
	readJSONArtifact(t, summaryPath, &summaryA3)
	if summaryA3.AttemptID != markerA3.AttemptID {
		t.Fatalf("summary(A3) attempt_id = %q, want marker attempt_id %q", summaryA3.AttemptID, markerA3.AttemptID)
	}

	// Attempt 4: subsequent rerun atomically replaces stale marker A3 and unlinks on success.
	res4, code4, err := executeRunContext(context.Background(), req, runner.ExecuteContextOnly, executionObserver{})
	if err != nil || code4 != 1 {
		t.Fatalf("attempt 4 failed: code=%d err=%v", code4, err)
	}
	if _, err := os.Stat(markerPath); !os.IsNotExist(err) {
		t.Fatalf("attempt 4 left stale marker behind: %v", err)
	}
	var statusA4 model.Status
	readJSONArtifact(t, filepath.Join(repo, filepath.FromSlash(res4.StatusJSON)), &statusA4)
	if statusA4.AttemptID == "" || statusA4.AttemptID == statusA1.AttemptID || statusA4.AttemptID == markerA3.AttemptID {
		t.Fatalf("attempt 4 status attempt_id = %q, want new terminal attempt", statusA4.AttemptID)
	}
}

func TestRunningMarkerMatchesSummaryStartAndGitProvenanceAcrossModes(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	runGit("init")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test")
	if err := os.MkdirAll(filepath.Join(repo, ".gaori"), 0o755); err != nil {
		t.Fatal(err)
	}
	configYAML := `version: 2
commands:
  unit-tok_secret99:
    command: ["sh", "-c", "echo ok"]
    tags: [unit, tok_tag88]
    parser: generic
    timeout_sec: 45
redaction:
  patterns:
    - name: tok
      regex: 'tok_[A-Za-z0-9]+'
      replace: '<redacted>'
`
	if err := os.WriteFile(filepath.Join(repo, ".gaori", "tester.yaml"), []byte(configYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", ".gaori/tester.yaml")
	runGit("commit", "-m", "initial")
	// Leave an untracked file so git_dirty is deterministically true.
	if err := os.WriteFile(filepath.Join(repo, "dirty.txt"), []byte("dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Compare both CLI modes' marker metadata with the summary and terminal Git provenance.
	for _, mode := range []model.RunMode{model.RunModeConfigured, model.RunModeAdHoc} {
		var observedMarker model.RunningMarker
		var observedRaw []byte
		captureExec := func(ctx context.Context, workDir, commandID string, tags []string, parser string, argv []string, timeoutSec int, raw io.Writer) (model.RunOutput, error) {
			rawFile := raw.(*os.File)
			markerPath := filepath.Join(filepath.Dir(rawFile.Name()), commandID+".running.json")
			data, err := os.ReadFile(markerPath)
			if err != nil {
				t.Fatalf("%s marker missing while running: %v", mode, err)
			}
			observedRaw = data
			if err := json.Unmarshal(data, &observedMarker); err != nil {
				t.Fatalf("%s decode marker: %v", mode, err)
			}
			return runner.ExecuteContextOnly(ctx, workDir, commandID, tags, parser, argv, timeoutSec, raw)
		}

		req := model.RunRequest{RepoRoot: repo, Mode: mode}
		if mode == model.RunModeConfigured {
			req.CommandID = "unit-tok_secret99"
		} else {
			req.Tags = []string{"tok_tag88", "unit"}
			req.Parser = "generic"
			req.TimeoutSec = 45
			req.CommandArgv = []string{"sh", "-c", "echo tok_argv77"}
		}
		res, code, err := executeRunContext(context.Background(), req, captureExec, executionObserver{})
		if err != nil || code != 0 {
			t.Fatalf("%s run failed: code=%d err=%v", mode, code, err)
		}
		var summary model.Summary
		readJSONArtifact(t, filepath.Join(repo, filepath.FromSlash(res.SummaryJSON)), &summary)

		if observedMarker.Mode != mode {
			t.Fatalf("%s marker mode = %q", mode, observedMarker.Mode)
		}
		if observedMarker.AttemptID != summary.AttemptID || summary.AttemptID == "" {
			t.Fatalf("%s attempt_id mismatch: marker=%q summary=%q", mode, observedMarker.AttemptID, summary.AttemptID)
		}
		if observedMarker.CommandID != summary.CommandID {
			t.Fatalf("%s command_id mismatch: marker=%q summary=%q", mode, observedMarker.CommandID, summary.CommandID)
		}
		if !slices.Equal(observedMarker.Tags, summary.Tags) {
			t.Fatalf("%s tags mismatch: marker=%v summary=%v", mode, observedMarker.Tags, summary.Tags)
		}
		if !observedMarker.StartedAt.Equal(summary.StartedAt) {
			t.Fatalf("%s started_at mismatch: marker=%v summary=%v", mode, observedMarker.StartedAt, summary.StartedAt)
		}
		if observedMarker.TimeoutSec != 45 {
			t.Fatalf("%s timeout_sec = %d, want 45", mode, observedMarker.TimeoutSec)
		}
		if observedMarker.GitRevision == "" || observedMarker.GitRevision != summary.GitRevision {
			t.Fatalf("%s git_revision mismatch: marker=%q summary=%q", mode, observedMarker.GitRevision, summary.GitRevision)
		}
		if observedMarker.GitDirty == nil || summary.GitDirty == nil || !*observedMarker.GitDirty || !*summary.GitDirty {
			t.Fatalf("%s git_dirty mismatch: marker=%v summary=%v", mode, observedMarker.GitDirty, summary.GitDirty)
		}
		var status model.Status
		readJSONArtifact(t, filepath.Join(repo, filepath.FromSlash(res.StatusJSON)), &status)
		if status.GitRevision != summary.GitRevision || status.GitDirty == nil || *status.GitDirty != *summary.GitDirty {
			t.Fatalf("%s status Git provenance differs from summary: revision=%q dirty=%v", mode, status.GitRevision, status.GitDirty)
		}
		if status.RedactionConfigured == nil || !*status.RedactionConfigured {
			t.Fatalf("%s redaction configuration flag is not true", mode)
		}
		for _, secret := range []string{"tok_secret99", "tok_tag88", "tok_argv77", "invocation_id", "command_argv"} {
			if strings.Contains(string(observedRaw), secret) {
				t.Fatalf("%s marker leaked forbidden text %q:\n%s", mode, secret, string(observedRaw))
			}
		}
		markerPath := filepath.Join(filepath.Dir(filepath.Join(repo, filepath.FromSlash(res.RawLog))), strings.TrimSuffix(filepath.Base(res.RawLog), ".raw.log")+".running.json")
		if _, err := os.Stat(markerPath); !os.IsNotExist(err) {
			t.Fatalf("%s marker not unlinked after publish: %v", mode, err)
		}
	}

	// Verify both MCP start paths write a marker without invocation_id and unlink on completion.
	manager := newMCPManager(globalOptions{RepoRoot: repo})
	defer manager.close()
	server := newMCPServer(manager, NewBuildInfo("gaori", "0.1.20", "test", "test"))
	client := mcp.NewClient(&mcp.Implementation{Name: "livem-test", Version: "v1"}, nil)
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(context.Background(), serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = serverSession.Close() }()
	clientSession, err := client.Connect(context.Background(), clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = clientSession.Close() }()

	readyFile := filepath.Join(repo, "mcp-ready")
	releaseFile := filepath.Join(repo, "mcp-release")
	waitScript := "touch '" + readyFile + "'; while [ ! -f '" + releaseFile + "' ]; do sleep 0.02; done"

	started, err := clientSession.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "start_ad_hoc_run",
		Arguments: map[string]any{
			"argv":        []string{"sh", "-c", waitScript},
			"tags":        []string{"unit", "tok_tag88"},
			"parser":      "generic",
			"timeout_sec": 30,
		},
	})
	if err != nil || started.IsError {
		t.Fatalf("MCP start_ad_hoc_run failed: %+v, %v", started, err)
	}
	var initSnap mcpSnapshot
	decodeToolOutput(t, started, &initSnap)

	// Wait until child signals ready -> marker MUST exist under standalone/<ts>/*.running.json.
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(readyFile); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for MCP child ready file")
		}
		time.Sleep(10 * time.Millisecond)
	}
	matches, err := filepath.Glob(filepath.Join(repo, ".gaori", "runs", "standalone", "*", "*.running.json"))
	if err != nil || len(matches) != 1 {
		_ = os.WriteFile(releaseFile, []byte("go"), 0o644)
		t.Fatalf("MCP live running markers = %v, %v (want exactly 1)", matches, err)
	}
	mcpMarkerBytes, err := os.ReadFile(matches[0])
	if err != nil {
		_ = os.WriteFile(releaseFile, []byte("go"), 0o644)
		t.Fatal(err)
	}
	for _, forbidden := range []string{initSnap.InvocationID, "invocation_id", "command_argv", "tok_tag88"} {
		if strings.Contains(string(mcpMarkerBytes), forbidden) {
			_ = os.WriteFile(releaseFile, []byte("go"), 0o644)
			t.Fatalf("MCP running marker contained forbidden %q:\n%s", forbidden, string(mcpMarkerBytes))
		}
	}
	if err := os.WriteFile(releaseFile, []byte("go"), 0o644); err != nil {
		t.Fatal(err)
	}
	finished, err := clientSession.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "await_run",
		Arguments: map[string]any{"invocation_id": initSnap.InvocationID},
	})
	if err != nil || finished.IsError {
		t.Fatalf("MCP await_run failed: %+v, %v", finished, err)
	}
	if _, err := os.Stat(matches[0]); !os.IsNotExist(err) {
		t.Fatalf("MCP running marker was not unlinked after completion: %v", err)
	}

	// Verify insights ignores an abandoned standalone run directory containing only a running marker.
	abandonedDir := filepath.Join(repo, ".gaori", "runs", "standalone", "20261205T000001")
	if err := os.MkdirAll(filepath.Join(abandonedDir, "excerpts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(abandonedDir, "unit-tok_secret99.running.json"), []byte(`{"attempt_id":"abandoned"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stats, err := insights.LoadCommandStats(repo, "unit-tok_secret99", insights.Selector{Policy: "all"}, 20)
	if err != nil {
		t.Fatalf("LoadCommandStats with abandoned standalone marker: %v", err)
	}
	if stats.ObservedTerminalCount != 1 || stats.SkippedRuns < 1 {
		t.Fatalf("insights stats = %+v, want 1 terminal run and >=1 skipped", stats)
	}
}

func TestPostPublishMarkerCleanupFailurePreservesAuthoritativeExitCode(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".gaori"), 0o755); err != nil {
		t.Fatal(err)
	}
	configYAML := `version: 2
commands:
  pass:
    command: ["sh", "-c", "echo ok"]
    tags: [unit]
    parser: generic
    timeout_sec: 30
  fail:
    command: ["sh", "-c", "echo boom; exit 7"]
    tags: [unit]
    parser: generic
    timeout_sec: 30
`
	if err := os.WriteFile(filepath.Join(repo, ".gaori", "tester.yaml"), []byte(configYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		commandID  string
		wantCode   int
		wantStatus model.RunStatus
	}{
		{commandID: "pass", wantCode: 0, wantStatus: model.RunStatusPassed},
		{commandID: "fail", wantCode: 7, wantStatus: model.RunStatusFailed},
	} {
		t.Run(tc.commandID, func(t *testing.T) {
			req := model.RunRequest{
				RepoRoot:  repo,
				RunID:     "cleanup-warn-" + tc.commandID,
				Mode:      model.RunModeConfigured,
				CommandID: tc.commandID,
			}
			res, code, err := executeRunContext(context.Background(), req, runner.ExecuteContextOnly, executionObserver{
				finishMarker: func(h *artifacts.RunningMarkerHandle) error {
					// Simulate unlink failure after status.json is published while
					// still releasing descriptors via Close (as defer does).
					_ = h.Close()
					return model.NewGaoriError(model.ExitCodeArtifactError, "finish running marker", errors.New("injected post-publish unlink failure"))
				},
			})
			if err != nil {
				t.Fatalf("post-publish marker cleanup failure overrode run result with err: %v", err)
			}
			if code != tc.wantCode {
				t.Fatalf("exit code = %d, want %d", code, tc.wantCode)
			}
			if res.Status != tc.wantStatus || res.ExitCode != tc.wantCode {
				t.Fatalf("runResult = (%q, %d), want (%q, %d)", res.Status, res.ExitCode, tc.wantStatus, tc.wantCode)
			}
			if !strings.Contains(res.diagnostic, "injected post-publish unlink failure") {
				t.Fatalf("expected non-fatal cleanup warning in diagnostic, got %q", res.diagnostic)
			}
			var statusDoc model.Status
			readJSONArtifact(t, filepath.Join(repo, filepath.FromSlash(res.StatusJSON)), &statusDoc)
			if statusDoc.Status != tc.wantStatus || statusDoc.ExitCode != tc.wantCode {
				t.Fatalf("published status.json = (%q, %d), want (%q, %d)", statusDoc.Status, statusDoc.ExitCode, tc.wantStatus, tc.wantCode)
			}
		})
	}
}

func TestExecuteRunContextStopsInterruptsBeforeMaterialization(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".gaori"), 0o755); err != nil {
		t.Fatal(err)
	}
	configYAML := `version: 2
commands:
  unit:
    command: ["sh", "-c", "echo ok"]
    tags: [unit]
    parser: generic
    timeout_sec: 30
`
	if err := os.WriteFile(filepath.Join(repo, ".gaori", "tester.yaml"), []byte(configYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	interrupts := make(chan os.Signal, 2)
	stopped := false
	stoppedAtExecuting := false
	stoppedAtMaterializing := false
	ctx := runner.WithInterrupts(context.Background(), interrupts, func() {
		stopped = true
	})

	req := model.RunRequest{
		RepoRoot:  repo,
		Mode:      model.RunModeConfigured,
		CommandID: "unit",
	}
	_, code, err := executeRunContext(ctx, req, runner.Execute, executionObserver{
		phase: func(p executionPhase) {
			if p == executionPhaseExecuting {
				stoppedAtExecuting = stopped
			}
			if p == executionPhaseMaterializing {
				stoppedAtMaterializing = stopped
			}
		},
	})
	if err != nil || code != 0 {
		t.Fatalf("executeRunContext = (code=%d, err=%v), want (0, nil)", code, err)
	}
	if stoppedAtExecuting {
		t.Fatal("interrupt subscription was stopped prematurely before child execution")
	}
	if !stoppedAtMaterializing {
		t.Fatal("interrupt subscription was still active when materialization began")
	}
}
