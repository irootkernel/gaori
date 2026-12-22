//go:build integration

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/irootkernel/gaori/internal/artifacts"
	"github.com/irootkernel/gaori/internal/insights"
	"github.com/irootkernel/gaori/internal/model"
	"github.com/irootkernel/gaori/internal/runner"
	"github.com/irootkernel/gaori/internal/safety"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const contextRefsTestConfigYAML = `version: 2
commands:
  unit:
    command: ["sh", "-c", "printf 'ENV=%s\n' \"$AQUARIUM_CONTEXT\"; echo 'TypeError: boom'; echo 'src/app.test.ts:7:1'; exit 1"]
    tags: [unit]
    parser: generic
    timeout_sec: 30
  ok:
    command: ["sh", "-c", "printf 'ENV=%s\n' \"$AQUARIUM_CONTEXT\"; echo ok"]
    tags: [unit]
    parser: generic
    timeout_sec: 30
  sentinel:
    command: ["sh", "-c", "touch sentinel-ran"]
    tags: [unit]
    parser: generic
    timeout_sec: 30
redaction:
  patterns:
    - name: secret
      regex: 'SECRET[0-9]+'
      replace: '<redacted>'
`

func writeContextRefsTestRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".gaori"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".gaori", "tester.yaml"), []byte(contextRefsTestConfigYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	return repo
}

func contextRefsLookupEnv(ambient string, present bool) func(string) (string, bool) {
	return func(key string) (string, bool) {
		if key == "AQUARIUM_CONTEXT" {
			return ambient, present
		}
		return "", false
	}
}

func TestCLIContextRefsRunAndSummarize(t *testing.T) {
	t.Parallel()
	info := NewBuildInfo("gaori", "0.1.20", "test", "now")
	const ambientValid = `{"v":1,"refs":["aq:dolgorae:session:amb-1","aq:tool:task:shared","bad-ref","aq:tool:task:SECRET777","aq:dolgorae:session:amb-2"]}`
	wantMerged := []string{"aq:tool:task:exp-1", "aq:tool:task:shared", "aq:dolgorae:session:amb-1", "aq:dolgorae:session:amb-2"}

	// 1. Configured run with explicit --context-ref (before & after command-id) + ambient AQUARIUM_CONTEXT:
	//    - Explicit first, then ambient, deduplicated.
	//    - Invalid & redacted ambient refs dropped with single non-echoing stderr warning.
	//    - Authoritative exit code 1 preserved.
	//    - Running marker carries context_refs during execution.
	t.Run("configured_run_marker_and_ambient_merge", func(t *testing.T) {
		t.Parallel()
		repo := writeContextRefsTestRepo(t)
		deps := runtimeDeps{lookupEnv: contextRefsLookupEnv(ambientValid, true)}

		var markerSnapshot model.RunningMarker
		var markerCaptured bool
		markerExec := func(ctx context.Context, workDir, commandID string, tags []string, parser string, argv []string, timeoutSec int, raw io.Writer) (model.RunOutput, error) {
			markerPath := filepath.Join(repo, ".gaori", "runs", "scoped", "run-marker-check", "artifacts", "test", commandID+".running.json")
			readJSONArtifact(t, markerPath, &markerSnapshot)
			markerCaptured = true
			return runner.ExecuteContextOnly(ctx, workDir, commandID, tags, parser, argv, timeoutSec, raw)
		}
		resMarker, codeMarker, err := executeRunContext(context.Background(), model.RunRequest{
			RepoRoot:    repo,
			RunID:       "run-marker-check",
			Mode:        model.RunModeConfigured,
			CommandID:   "unit",
			ContextRefs: []string{"aq:tool:task:exp-1", "aq:tool:task:shared", "aq:tool:task:exp-1"},
		}, markerExec, executionObserver{lookupEnv: deps.lookupEnv})
		if err != nil || codeMarker != 1 {
			t.Fatalf("configured run with marker capture failed: code=%d err=%v", codeMarker, err)
		}
		if !markerCaptured || !slices.Equal(markerSnapshot.ContextRefs, wantMerged) {
			t.Fatalf("running marker context_refs = %v (captured=%v), want %v", markerSnapshot.ContextRefs, markerCaptured, wantMerged)
		}
		if !strings.Contains(resMarker.diagnostic, "warning: dropped invalid, redacted, or excess ambient AQUARIUM_CONTEXT refs") {
			t.Fatalf("expected single ambient drop warning, got %q", resMarker.diagnostic)
		}
		if strings.Contains(resMarker.diagnostic, "SECRET777") || strings.Contains(resMarker.diagnostic, "bad-ref") {
			t.Fatalf("diagnostic echoed dropped ref: %q", resMarker.diagnostic)
		}

		var stdout, stderr bytes.Buffer
		exitCode := runWithDeps([]string{
			"--repo", repo, "--json",
			"run", "--context-ref", "aq:tool:task:exp-1", "unit", "--context-ref", "aq:tool:task:shared",
		}, &stdout, &stderr, info, deps)
		if exitCode != 1 {
			t.Fatalf("CLI configured run exit=%d, want 1; stderr=%q", exitCode, stderr.String())
		}
		if got := strings.TrimSpace(stderr.String()); got != "warning: dropped invalid, redacted, or excess ambient AQUARIUM_CONTEXT refs" {
			t.Fatalf("stderr = %q, want single non-echoing warning", got)
		}
		var cliResult runResult
		if err := json.Unmarshal(stdout.Bytes(), &cliResult); err != nil {
			t.Fatalf("decode stdout %q: %v", stdout.String(), err)
		}
		var statusWithRefs model.Status
		readJSONArtifact(t, filepath.Join(repo, filepath.FromSlash(cliResult.StatusJSON)), &statusWithRefs)
		if !slices.Equal(statusWithRefs.ContextRefs, wantMerged) {
			t.Fatalf("status context_refs = %v, want %v", statusWithRefs.ContextRefs, wantMerged)
		}
		// Verify summary.json contains NO context_refs field at all.
		summaryRaw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(cliResult.SummaryJSON)))
		if err != nil {
			t.Fatal(err)
		}
		var summaryFields map[string]json.RawMessage
		if err := json.Unmarshal(summaryRaw, &summaryFields); err != nil {
			t.Fatal(err)
		}
		if _, has := summaryFields["context_refs"]; has {
			t.Fatalf("summary.json unexpectedly contains context_refs")
		}
	})

	// 2. Compare status_hash, summary_sha256, failure/warning signatures, and excerpt_sha256
	//    across identical fixed-path summarize runs with and without context_refs.
	t.Run("summarize_hash_parity_with_and_without_ambient", func(t *testing.T) {
		t.Parallel()
		repo := writeContextRefsTestRepo(t)
		rawFixture := filepath.Join(repo, "fixture.raw.log")
		if err := os.WriteFile(rawFixture, []byte("TypeError: identical\nsrc/foo.test.ts:12:3\nWARNING: deprecated API\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		withDeps := runtimeDeps{lookupEnv: contextRefsLookupEnv(`{"v":1,"refs":["aq:dolgorae:session:sum-amb"]}`, true)}
		var stdout, stderr bytes.Buffer
		if code := runWithDeps([]string{"--repo", repo, "--run-id", "sum-compare", "--json", "summarize", "--context-ref", "aq:tool:task:sum-exp", rawFixture}, &stdout, &stderr, info, withDeps); code != 0 {
			t.Fatalf("summarize with refs failed: code=%d stderr=%q", code, stderr.String())
		}
		if stderr.Len() != 0 {
			t.Fatalf("unexpected stderr on valid summarize refs: %q", stderr.String())
		}
		var sumResWith runResult
		if err := json.Unmarshal(stdout.Bytes(), &sumResWith); err != nil {
			t.Fatal(err)
		}
		var sumStatusWith model.Status
		readJSONArtifact(t, filepath.Join(repo, filepath.FromSlash(sumResWith.StatusJSON)), &sumStatusWith)
		rawSumWith, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(sumResWith.SummaryJSON)))
		if err != nil {
			t.Fatal(err)
		}
		var sumSummaryWith model.Summary
		if err := json.Unmarshal(rawSumWith, &sumSummaryWith); err != nil {
			t.Fatal(err)
		}
		if sumStatusWith.SummarySHA256 != artifacts.SHA256(rawSumWith) {
			t.Fatalf("summarize with refs summary_sha256 mismatch")
		}
		if !slices.Equal(sumStatusWith.ContextRefs, []string{"aq:tool:task:sum-exp", "aq:dolgorae:session:sum-amb"}) {
			t.Fatalf("summarize status context_refs = %v", sumStatusWith.ContextRefs)
		}

		withoutDeps := runtimeDeps{lookupEnv: contextRefsLookupEnv("", false)}
		stdout.Reset()
		stderr.Reset()
		if code := runWithDeps([]string{"--repo", repo, "--run-id", "sum-compare", "--json", "summarize", rawFixture}, &stdout, &stderr, info, withoutDeps); code != 0 {
			t.Fatalf("summarize without refs failed: code=%d stderr=%q", code, stderr.String())
		}
		var sumResWithout runResult
		if err := json.Unmarshal(stdout.Bytes(), &sumResWithout); err != nil {
			t.Fatal(err)
		}
		var sumStatusWithout model.Status
		readJSONArtifact(t, filepath.Join(repo, filepath.FromSlash(sumResWithout.StatusJSON)), &sumStatusWithout)
		rawSumWithout, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(sumResWithout.SummaryJSON)))
		if err != nil {
			t.Fatal(err)
		}
		var sumSummaryWithout model.Summary
		if err := json.Unmarshal(rawSumWithout, &sumSummaryWithout); err != nil {
			t.Fatal(err)
		}
		if sumSummaryWith.AttemptID == sumSummaryWithout.AttemptID {
			t.Fatalf("expected distinct attempt IDs across summarize runs, got %q", sumSummaryWith.AttemptID)
		}
		if sumStatusWithout.SummarySHA256 != artifacts.SHA256(rawSumWithout) {
			t.Fatalf("summarize without refs summary_sha256 mismatch")
		}

		if sumStatusWith.StatusHash != sumStatusWithout.StatusHash {
			t.Fatalf("status_hash changed with context_refs: with=%s without=%s", sumStatusWith.StatusHash, sumStatusWithout.StatusHash)
		}
		if sumStatusWith.RawLogSHA256 != sumStatusWithout.RawLogSHA256 {
			t.Fatalf("raw_log_sha256 changed")
		}
		if !slices.Equal(sumStatusWith.FailureSignatures, sumStatusWithout.FailureSignatures) ||
			!slices.Equal(sumStatusWith.WarningSignatures, sumStatusWithout.WarningSignatures) {
			t.Fatalf("signatures changed with context_refs")
		}
		if len(sumSummaryWith.Failures) == 0 || sumSummaryWith.Failures[0].ExcerptSHA256 != sumSummaryWithout.Failures[0].ExcerptSHA256 {
			t.Fatalf("excerpt_sha256 changed with context_refs")
		}
		// On-disk summary.json bytes and summary_sha256 must be 100% identical except for per-attempt UUID.
		normalizedWith := bytes.ReplaceAll(rawSumWith, []byte(sumSummaryWith.AttemptID), []byte(sumSummaryWithout.AttemptID))
		if !bytes.Equal(normalizedWith, rawSumWithout) {
			t.Fatalf("on-disk summary.json bytes differed with context_refs:\nwith:\n%s\nwithout:\n%s", normalizedWith, rawSumWithout)
		}
		if artifacts.SHA256(normalizedWith) != sumStatusWithout.SummarySHA256 {
			t.Fatalf("normalized summary_sha256 differed: got %s want %s", artifacts.SHA256(normalizedWith), sumStatusWithout.SummarySHA256)
		}
	})

	// 2b. Summarize emits exactly one non-echoing stderr warning on invalid ambient refs and supports --context-ref=value.
	t.Run("summarize_invalid_ambient_warning_and_eq_form", func(t *testing.T) {
		t.Parallel()
		repo := writeContextRefsTestRepo(t)
		rawFixture := filepath.Join(repo, "fixture.raw.log")
		if err := os.WriteFile(rawFixture, []byte("TypeError: identical\nsrc/foo.test.ts:12:3\nWARNING: deprecated API\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		warnDeps := runtimeDeps{lookupEnv: contextRefsLookupEnv(`{"v":1,"refs":["bad-ambient","aq:tool:task:sum-ok"]}`, true)}
		var stdout, stderr bytes.Buffer
		if code := runWithDeps([]string{"--repo", repo, "--json", "summarize", "--context-ref=aq:tool:task:eq-form", rawFixture}, &stdout, &stderr, info, warnDeps); code != 0 {
			t.Fatalf("summarize with invalid ambient failed: code=%d stderr=%q", code, stderr.String())
		}
		if strings.Count(strings.TrimSpace(stderr.String()), "\n") != 0 || !strings.Contains(stderr.String(), "AQUARIUM_CONTEXT") || strings.Contains(stderr.String(), "bad-ambient") {
			t.Fatalf("expected single non-echoing stderr diagnostic on summarize, got %q", stderr.String())
		}
		var sumResWarn runResult
		if err := json.Unmarshal(stdout.Bytes(), &sumResWarn); err != nil {
			t.Fatal(err)
		}
		var sumStatusWarn model.Status
		readJSONArtifact(t, filepath.Join(repo, filepath.FromSlash(sumResWarn.StatusJSON)), &sumStatusWarn)
		if !slices.Equal(sumStatusWarn.ContextRefs, []string{"aq:tool:task:eq-form", "aq:tool:task:sum-ok"}) {
			t.Fatalf("summarize warn context_refs = %v", sumStatusWarn.ContextRefs)
		}
	})

	// 3. Ad-hoc run preserves --context-ref after -- for child argv and records Gaori's --context-ref before --.
	t.Run("adhoc_post_boundary_context_ref", func(t *testing.T) {
		t.Parallel()
		repo := writeContextRefsTestRepo(t)
		emptyDeps := runtimeDeps{lookupEnv: contextRefsLookupEnv("", false)}
		var stdout, stderr bytes.Buffer
		if code := runWithDeps([]string{
			"--repo", repo, "--json",
			"run", "--tag", "unit", "--context-ref", "aq:tool:task:adhoc-1",
			"--", "sh", "-c", `printf 'ARGS=%s %s\n' "$1" "$2"`, "sh", "--context-ref", "child-arg",
		}, &stdout, &stderr, info, emptyDeps); code != 0 {
			t.Fatalf("ad-hoc run failed: code=%d stderr=%q", code, stderr.String())
		}
		var adHocRes runResult
		if err := json.Unmarshal(stdout.Bytes(), &adHocRes); err != nil {
			t.Fatal(err)
		}
		var adHocStatus model.Status
		readJSONArtifact(t, filepath.Join(repo, filepath.FromSlash(adHocRes.StatusJSON)), &adHocStatus)
		if !slices.Equal(adHocStatus.ContextRefs, []string{"aq:tool:task:adhoc-1"}) {
			t.Fatalf("ad-hoc context_refs = %v", adHocStatus.ContextRefs)
		}
		adHocRaw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(adHocRes.RawLog)))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(adHocRaw), "ARGS=--context-ref child-arg") {
			t.Fatalf("ad-hoc child did not receive post-boundary --context-ref: %q", string(adHocRaw))
		}
	})

	// 4. Insights reads standalone status with 16x256B context_refs without error.
	t.Run("insights_max_16x256B_and_padded_status", func(t *testing.T) {
		t.Parallel()
		repo := writeContextRefsTestRepo(t)
		emptyDeps := runtimeDeps{lookupEnv: contextRefsLookupEnv("", false)}
		maxTool := "t" + strings.Repeat("a", 31)
		maxKind := "k" + strings.Repeat("b", 31)
		max16Args := []string{"--repo", repo, "--json", "run", "ok"}
		for i := range safety.MaxContextRefs {
			idPrefix := fmt.Sprintf("m%02d-", i)
			nativeID := idPrefix + strings.Repeat("a", safety.MaxContextRefNativeIDBytes-len(idPrefix))
			ref := "aq:" + maxTool + ":" + maxKind + ":" + nativeID
			if len(ref) != safety.MaxContextRefBytes {
				t.Fatalf("ref len = %d, want %d", len(ref), safety.MaxContextRefBytes)
			}
			max16Args = append(max16Args, "--context-ref", ref)
		}
		var stdout, stderr bytes.Buffer
		if code := runWithDeps(max16Args, &stdout, &stderr, info, emptyDeps); code != 0 {
			t.Fatalf("16x256B ok run failed: code=%d stderr=%q", code, stderr.String())
		}
		stats, err := insights.LoadCommandStats(repo, "ok", insights.Selector{Policy: "all"}, insights.DefaultLimit)
		if err != nil || stats.ObservedTerminalCount != 1 {
			t.Fatalf("insights LoadCommandStats with 16x256B status failed: count=%d err=%v", stats.ObservedTerminalCount, err)
		}

		// Verify insights also reads a status.json whose size sits in (64 KiB, 72 KiB].
		var maxRes runResult
		if err := json.Unmarshal(stdout.Bytes(), &maxRes); err != nil {
			t.Fatal(err)
		}
		maxStatusPath := filepath.Join(repo, filepath.FromSlash(maxRes.StatusJSON))
		maxStatusRaw, err := os.ReadFile(maxStatusPath)
		if err != nil {
			t.Fatal(err)
		}
		paddedStatus := append(maxStatusRaw, bytes.Repeat([]byte(" "), safety.MaxSummaryBytes-len(maxStatusRaw)+2048)...)
		if len(paddedStatus) <= safety.MaxSummaryBytes || len(paddedStatus) > safety.MaxStatusBytes {
			t.Fatalf("padded status len = %d, want in (%d, %d]", len(paddedStatus), safety.MaxSummaryBytes, safety.MaxStatusBytes)
		}
		if err := os.WriteFile(maxStatusPath, paddedStatus, 0o644); err != nil {
			t.Fatal(err)
		}
		stats, err = insights.LoadCommandStats(repo, "ok", insights.Selector{Policy: "all"}, insights.DefaultLimit)
		if err != nil || stats.ObservedTerminalCount != 1 {
			t.Fatalf("insights LoadCommandStats on (64,72] KiB status failed: count=%d err=%v", stats.ObservedTerminalCount, err)
		}
	})

	// 5. Fail-closed exit 2 with ZERO artifacts and ZERO execution on malformed, >16, and redaction collision.
	failCases := []struct {
		name        string
		buildArgs   func(repo, rawLog string) []string
		forbidInErr string
	}{
		{
			name: "run malformed",
			buildArgs: func(repo, _ string) []string {
				return []string{"--repo", repo, "run", "--context-ref", "not-valid-ref", "sentinel"}
			},
			forbidInErr: "not-valid-ref",
		},
		{
			name: "run over 16 pre-dedup",
			buildArgs: func(repo, _ string) []string {
				args := []string{"--repo", repo, "run", "sentinel"}
				for range safety.MaxContextRefs + 1 {
					args = append(args, "--context-ref", "aq:tool:kind:dup")
				}
				return args
			},
		},
		{
			name: "run redaction collision",
			buildArgs: func(repo, _ string) []string {
				return []string{"--repo", repo, "run", "--context-ref", "aq:tool:kind:SECRET888", "sentinel"}
			},
			forbidInErr: "SECRET888",
		},
		{
			name: "summarize malformed",
			buildArgs: func(repo, rawLog string) []string {
				return []string{"--repo", repo, "summarize", "--context-ref", "bad/ref", rawLog}
			},
			forbidInErr: "bad/ref",
		},
		{
			name: "summarize redaction collision",
			buildArgs: func(repo, rawLog string) []string {
				return []string{"--repo", repo, "summarize", "--context-ref", "aq:tool:kind:SECRET999", rawLog}
			},
			forbidInErr: "SECRET999",
		},
	}
	for _, tc := range failCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			failRepo := writeContextRefsTestRepo(t)
			failRaw := filepath.Join(failRepo, "sample.raw.log")
			if err := os.WriteFile(failRaw, []byte("ok\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			emptyDeps := runtimeDeps{lookupEnv: contextRefsLookupEnv("", false)}
			var outBuf, errBuf bytes.Buffer
			if code := runWithDeps(tc.buildArgs(failRepo, failRaw), &outBuf, &errBuf, info, emptyDeps); code != int(model.ExitCodeConfigError) {
				t.Fatalf("exit=%d, want 2; stderr=%q", code, errBuf.String())
			}
			if tc.forbidInErr != "" && strings.Contains(errBuf.String(), tc.forbidInErr) {
				t.Fatalf("stderr echoed colliding/invalid ref %q: %q", tc.forbidInErr, errBuf.String())
			}
			if _, err := os.Stat(filepath.Join(failRepo, "sentinel-ran")); !os.IsNotExist(err) {
				t.Fatalf("child command executed despite invalid --context-ref")
			}
			if _, err := os.Stat(filepath.Join(failRepo, ".gaori", "runs")); !os.IsNotExist(err) {
				t.Fatalf("artifacts directory created despite invalid --context-ref")
			}
		})
	}
}

func TestCLIContextRefsSubprocessEnvPreservation(t *testing.T) {
	// Intentionally non-parallel: verifies real OS AQUARIUM_CONTEXT propagation
	// through public Main/Run default os.LookupEnv into the spawned child process (§7.4).
	repo := writeContextRefsTestRepo(t)
	const ambientValid = `{"v":1,"refs":["aq:dolgorae:session:amb-1","aq:tool:task:shared","bad-ref","aq:tool:task:SECRET777","aq:dolgorae:session:amb-2"]}`
	t.Setenv("AQUARIUM_CONTEXT", ambientValid)

	var stdout, stderr bytes.Buffer
	exitCode := Main([]string{
		"--repo", repo, "--json",
		"run", "--context-ref", "aq:tool:task:exp-1", "unit", "--context-ref", "aq:tool:task:shared",
	}, &stdout, &stderr)
	if exitCode != 1 {
		t.Fatalf("CLI configured run exit=%d, want 1; stderr=%q", exitCode, stderr.String())
	}
	if got := strings.TrimSpace(stderr.String()); got != "warning: dropped invalid, redacted, or excess ambient AQUARIUM_CONTEXT refs" {
		t.Fatalf("stderr = %q, want single non-echoing warning", got)
	}
	var cliResult runResult
	if err := json.Unmarshal(stdout.Bytes(), &cliResult); err != nil {
		t.Fatalf("decode stdout %q: %v", stdout.String(), err)
	}
	wantMerged := []string{"aq:tool:task:exp-1", "aq:tool:task:shared", "aq:dolgorae:session:amb-1", "aq:dolgorae:session:amb-2"}
	var statusWithRefs model.Status
	readJSONArtifact(t, filepath.Join(repo, filepath.FromSlash(cliResult.StatusJSON)), &statusWithRefs)
	if !slices.Equal(statusWithRefs.ContextRefs, wantMerged) {
		t.Fatalf("status context_refs = %v, want %v", statusWithRefs.ContextRefs, wantMerged)
	}
	rawBytes, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(cliResult.RawLog)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawBytes), "ENV="+ambientValid) {
		t.Fatalf("CLI child did not preserve AQUARIUM_CONTEXT: raw=%q", string(rawBytes))
	}
}

func TestMCPContextRefsAndAmbientIsolation(t *testing.T) {
	// Uses t.Setenv for AQUARIUM_CONTEXT, so not t.Parallel().
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".gaori"), 0o755); err != nil {
		t.Fatal(err)
	}
	configYAML := `version: 2
commands:
  unit:
    command: ["sh", "-c", "if [ -n \"${AQUARIUM_CONTEXT+x}\" ]; then echo LEAKED=$AQUARIUM_CONTEXT; else echo STRIPPED; fi"]
    tags: [unit]
    parser: generic
    timeout_sec: 30
redaction:
  patterns:
    - name: secret
      regex: 'SECRET[0-9]+'
      replace: '<redacted>'
`
	if err := os.WriteFile(filepath.Join(repo, ".gaori", "tester.yaml"), []byte(configYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	// Set ambient AQUARIUM_CONTEXT in the server process environment.
	// MCP MUST ignore it and strip it from every spawned child command (D13)
	// without mutating server process env or breaking child PWD.
	const ambientMCP = `{"v":1,"refs":["aq:dolgorae:session:stale-ambient"]}`
	t.Setenv("AQUARIUM_CONTEXT", ambientMCP)
	t.Setenv("PWD", t.TempDir())

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	manager := newMCPManager(globalOptions{RepoRoot: repo})
	defer manager.close()
	server := newMCPServer(manager, NewBuildInfo("gaori", "0.1.20", "test", "now"))
	client := mcp.NewClient(&mcp.Implementation{Name: "ctxrf-test-client", Version: "v1"}, nil)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = serverSession.Close() }()
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = clientSession.Close() }()

	callTool := func(name string, args map[string]any) (*mcp.CallToolResult, mcpSnapshot) {
		t.Helper()
		res, err := clientSession.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatalf("CallTool(%s) transport error: %v", name, err)
		}
		if res.IsError {
			return res, mcpSnapshot{}
		}
		data, err := json.Marshal(res.StructuredContent)
		if err != nil {
			t.Fatal(err)
		}
		var snap mcpSnapshot
		if err := json.Unmarshal(data, &snap); err != nil {
			t.Fatal(err)
		}
		return res, snap
	}

	// 1. start_configured_run with explicit context_refs: records explicit only, strips AQUARIUM_CONTEXT from child.
	res, started := callTool("start_configured_run", map[string]any{
		"command_id":   "unit",
		"context_refs": []string{"aq:tool:task:mcp-cfg-1", "aq:tool:task:mcp-cfg-1", "aq:tool:task:mcp-cfg-2"},
	})
	if res.IsError {
		t.Fatalf("start_configured_run unexpected error: %+v", res.Content)
	}
	_, finished := callTool("await_run", map[string]any{"invocation_id": started.InvocationID})
	if finished.Result == nil || finished.Error != nil {
		t.Fatalf("configured MCP run failed: %+v", finished)
	}
	var cfgStatus model.Status
	readJSONArtifact(t, filepath.Join(repo, filepath.FromSlash(finished.Result.StatusJSON)), &cfgStatus)
	if !slices.Equal(cfgStatus.ContextRefs, []string{"aq:tool:task:mcp-cfg-1", "aq:tool:task:mcp-cfg-2"}) {
		t.Fatalf("MCP configured context_refs = %v, want explicit only (no ambient)", cfgStatus.ContextRefs)
	}
	cfgRaw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(finished.Result.RawLog)))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(cfgRaw)) != "STRIPPED" {
		t.Fatalf("MCP configured child env leaked AQUARIUM_CONTEXT: %q", string(cfgRaw))
	}

	// 2. start_ad_hoc_run with no context_refs: records NO context_refs (ignores ambient),
	//    strips AQUARIUM_CONTEXT, and preserves child PWD == repoRoot.
	res, adHocStart := callTool("start_ad_hoc_run", map[string]any{
		"argv": []string{"sh", "-c", `if [ -n "${AQUARIUM_CONTEXT+x}" ]; then echo LEAKED=$AQUARIUM_CONTEXT; else printf 'STRIPPED\nPWD=%s\n' "$PWD"; fi`},
		"tags": []string{"unit"},
	})
	if res.IsError {
		t.Fatalf("start_ad_hoc_run unexpected error: %+v", res.Content)
	}
	_, adHocDone := callTool("await_run", map[string]any{"invocation_id": adHocStart.InvocationID})
	if adHocDone.Result == nil || adHocDone.Error != nil {
		t.Fatalf("ad-hoc MCP run failed: %+v", adHocDone)
	}
	var adHocStatus model.Status
	readJSONArtifact(t, filepath.Join(repo, filepath.FromSlash(adHocDone.Result.StatusJSON)), &adHocStatus)
	if len(adHocStatus.ContextRefs) != 0 {
		t.Fatalf("MCP ad-hoc without explicit refs unexpectedly recorded %v", adHocStatus.ContextRefs)
	}
	adHocRaw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(adHocDone.Result.RawLog)))
	if err != nil {
		t.Fatal(err)
	}
	adHocLines := strings.Split(strings.TrimSpace(string(adHocRaw)), "\n")
	if len(adHocLines) != 2 || adHocLines[0] != "STRIPPED" || !strings.HasPrefix(adHocLines[1], "PWD=") {
		t.Fatalf("MCP ad-hoc child output unexpected: %q", string(adHocRaw))
	}
	gotPWDInfo, err := os.Stat(strings.TrimPrefix(adHocLines[1], "PWD="))
	if err != nil {
		t.Fatalf("stat MCP child PWD: %v", err)
	}
	repoInfo, err := os.Stat(repo)
	if err != nil {
		t.Fatalf("stat repo: %v", err)
	}
	if !os.SameFile(gotPWDInfo, repoInfo) {
		t.Fatalf("MCP child PWD = %q, want same dir as repo %q", strings.TrimPrefix(adHocLines[1], "PWD="), repo)
	}
	if got := os.Getenv("AQUARIUM_CONTEXT"); got != ambientMCP {
		t.Fatalf("MCP server process AQUARIUM_CONTEXT mutated: got %q, want %q", got, ambientMCP)
	}

	// 3. Synchronous rejection on malformed or >16 context_refs before manager.start.
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{
			tool: "start_configured_run",
			args: map[string]any{"command_id": "unit", "context_refs": []string{"bad-ref"}},
		},
		{
			tool: "start_ad_hoc_run",
			args: map[string]any{
				"argv":         []string{"echo", "hi"},
				"tags":         []string{"unit"},
				"context_refs": slices.Repeat([]string{"aq:tool:kind:dup"}, safety.MaxContextRefs+1),
			},
		},
	} {
		errRes, _ := callTool(tc.tool, tc.args)
		if !errRes.IsError {
			t.Fatalf("%s expected synchronous validation error", tc.tool)
		}
	}

	// 4. Explicit redaction collision in MCP fails closed with exit 2 and non-echoing message.
	res, collideStart := callTool("start_configured_run", map[string]any{
		"command_id":   "unit",
		"context_refs": []string{"aq:tool:kind:SECRET555"},
	})
	if res.IsError {
		t.Fatalf("unexpected sync error before redactor load: %+v", res.Content)
	}
	_, collideDone := callTool("await_run", map[string]any{"invocation_id": collideStart.InvocationID})
	if collideDone.Error == nil || collideDone.Error.ExitCode != int(model.ExitCodeConfigError) {
		t.Fatalf("MCP redaction collision outcome = %+v, want exit 2 error", collideDone)
	}
	if strings.Contains(collideDone.Error.Message, "SECRET555") {
		t.Fatalf("MCP error echoed colliding ref: %q", collideDone.Error.Message)
	}
}
