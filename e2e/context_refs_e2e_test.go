package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/irootkernel/gaori/internal/artifacts"
	"github.com/irootkernel/gaori/internal/model"
	"github.com/irootkernel/gaori/internal/safety"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestBinaryContextRefsAcrossEntrypoints(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	bin := buildBinary(t, root)
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".gaori"), 0o755); err != nil {
		t.Fatal(err)
	}
	config := `version: 2
commands:
  unit:
    command: ["sh", "-c", "if [ -n \"${AQUARIUM_CONTEXT+x}\" ]; then printf 'ENV=%s\n' \"$AQUARIUM_CONTEXT\"; else echo ENV_ABSENT; fi; echo 'TypeError: ctxrf failure'; echo 'src/app.test.ts:5:1'; exit 1"]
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
	if err := os.WriteFile(filepath.Join(repo, ".gaori", "tester.yaml"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}

	ambient := `{"v":1,"refs":["aq:dolgorae:session:amb-1","aq:tool:task:shared","bad-ambient","aq:tool:task:SECRET123"]}`
	envWithAmbient := append(os.Environ(), "AQUARIUM_CONTEXT="+ambient)

	// 1. CLI configured run: explicit + ambient merge, single non-echoing warning,
	//    authoritative exit 1, child preserves AQUARIUM_CONTEXT, summary.json invariant.
	cmd := exec.Command(bin, "--repo", repo, "--json", "run", "--context-ref", "aq:tool:task:exp-1", "--context-ref", "aq:tool:task:shared", "unit")
	cmd.Dir = repo
	cmd.Env = envWithAmbient
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	requireExitCode(t, err, 1, append(stdout.Bytes(), stderr.Bytes()...))
	if got := strings.TrimSpace(stderr.String()); got != "warning: dropped invalid, redacted, or excess ambient AQUARIUM_CONTEXT refs" {
		t.Fatalf("CLI configured stderr = %q, want single non-echoing warning", got)
	}
	var cfgRes binaryRunResult
	if err := json.Unmarshal(stdout.Bytes(), &cfgRes); err != nil {
		t.Fatalf("decode configured JSON %q: %v", stdout.String(), err)
	}
	cfgStatus := readStatus(t, filepath.Join(repo, filepath.FromSlash(cfgRes.StatusJSON)))
	wantCfgRefs := []string{"aq:tool:task:exp-1", "aq:tool:task:shared", "aq:dolgorae:session:amb-1"}
	if !slices.Equal(cfgStatus.ContextRefs, wantCfgRefs) {
		t.Fatalf("CLI configured status context_refs = %v, want %v", cfgStatus.ContextRefs, wantCfgRefs)
	}
	if cfgStatus.StatusHash != artifacts.ComputeStatusHash(cfgStatus) {
		t.Fatalf("CLI configured status_hash mismatch")
	}
	cfgSummaryBytes, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(cfgRes.SummaryJSON)))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(cfgSummaryBytes), "context_refs") {
		t.Fatalf("summary.json unexpectedly contains context_refs")
	}
	cfgRaw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(cfgRes.RawLog)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cfgRaw), "ENV="+ambient) {
		t.Fatalf("CLI child did not preserve AQUARIUM_CONTEXT: %q", string(cfgRaw))
	}

	// 2. CLI summarize with --context-ref and AQUARIUM_CONTEXT.
	sumCmd := exec.Command(bin, "--repo", repo, "--json", "summarize", "--context-ref", "aq:tool:task:sum-1", cfgRes.RawLog)
	sumCmd.Dir = repo
	sumCmd.Env = append(os.Environ(), `AQUARIUM_CONTEXT={"v":1,"refs":["aq:dolgorae:session:sum-amb"]}`)
	sumOut, err := sumCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("CLI summarize failed: %v\n%s", err, sumOut)
	}
	var sumRes binaryRunResult
	if err := json.Unmarshal(sumOut, &sumRes); err != nil {
		t.Fatalf("decode summarize JSON %q: %v", sumOut, err)
	}
	sumStatus := readStatus(t, filepath.Join(repo, filepath.FromSlash(sumRes.StatusJSON)))
	if !slices.Equal(sumStatus.ContextRefs, []string{"aq:tool:task:sum-1", "aq:dolgorae:session:sum-amb"}) {
		t.Fatalf("CLI summarize context_refs = %v", sumStatus.ContextRefs)
	}

	// 3. CLI fail-closed exit 2 on explicit redaction collision without running child or echoing secret.
	failCmd := exec.Command(bin, "--repo", repo, "run", "--context-ref", "aq:tool:task:SECRET456", "sentinel")
	failCmd.Dir = repo
	failOut, failErr := failCmd.CombinedOutput()
	requireExitCode(t, failErr, int(model.ExitCodeConfigError), failOut)
	if strings.Contains(string(failOut), "SECRET456") {
		t.Fatalf("CLI collision error echoed secret: %s", failOut)
	}
	if _, err := os.Stat(filepath.Join(repo, "sentinel-ran")); !os.IsNotExist(err) {
		t.Fatalf("sentinel ran despite explicit redaction collision")
	}

	// 4. Built-binary MCP server spawned with AQUARIUM_CONTEXT:
	//    - Ignores ambient AQUARIUM_CONTEXT.
	//    - Strips AQUARIUM_CONTEXT from every spawned child command.
	//    - Accepts explicit context_refs on both start_configured_run and start_ad_hoc_run.
	//    - Rejects malformed context_refs synchronously.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	mcpCmd := exec.Command(bin, "--repo", repo, "mcp")
	mcpCmd.Dir = repo
	mcpCmd.Env = envWithAmbient
	client := mcp.NewClient(&mcp.Implementation{Name: "gaori-e2e-ctxrf", Version: "v1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: mcpCmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := session.Close(); err != nil {
			t.Errorf("close MCP session: %v", err)
		}
	}()

	mcpCfg := callMCPTool[mcpBinarySnapshot](t, ctx, session, "start_configured_run", map[string]any{
		"command_id":   "unit",
		"context_refs": []string{"aq:tool:task:mcp-cfg"},
	})
	mcpCfg = awaitMCPFinish(t, ctx, session, mcpCfg)
	if mcpCfg.Result.StatusJSON == "" || mcpCfg.Error != nil {
		t.Fatalf("MCP configured run failed: %+v", mcpCfg)
	}
	mcpCfgStatus := readStatus(t, filepath.Join(repo, filepath.FromSlash(mcpCfg.Result.StatusJSON)))
	if !slices.Equal(mcpCfgStatus.ContextRefs, []string{"aq:tool:task:mcp-cfg"}) {
		t.Fatalf("MCP configured status context_refs = %v, want explicit only", mcpCfgStatus.ContextRefs)
	}
	mcpCfgRaw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(mcpCfg.Result.RawLog)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mcpCfgRaw), "ENV_ABSENT") {
		t.Fatalf("MCP configured child did not strip AQUARIUM_CONTEXT: %q", string(mcpCfgRaw))
	}

	mcpAdHoc := callMCPTool[mcpBinarySnapshot](t, ctx, session, "start_ad_hoc_run", map[string]any{
		"argv":         []string{"sh", "-c", `if [ -n "${AQUARIUM_CONTEXT+x}" ]; then echo ENV_LEAKED; else echo ENV_ABSENT; fi`},
		"tags":         []string{"unit"},
		"context_refs": []string{"aq:tool:task:mcp-adhoc"},
	})
	mcpAdHoc = awaitMCPFinish(t, ctx, session, mcpAdHoc)
	if mcpAdHoc.Result.StatusJSON == "" || mcpAdHoc.Error != nil {
		t.Fatalf("MCP ad-hoc run failed: %+v", mcpAdHoc)
	}
	mcpAdHocStatus := readStatus(t, filepath.Join(repo, filepath.FromSlash(mcpAdHoc.Result.StatusJSON)))
	if !slices.Equal(mcpAdHocStatus.ContextRefs, []string{"aq:tool:task:mcp-adhoc"}) {
		t.Fatalf("MCP ad-hoc status context_refs = %v, want explicit only", mcpAdHocStatus.ContextRefs)
	}
	mcpAdHocRaw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(mcpAdHoc.Result.RawLog)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mcpAdHocRaw), "ENV_ABSENT") {
		t.Fatalf("MCP ad-hoc child did not strip AQUARIUM_CONTEXT: %q", string(mcpAdHocRaw))
	}

	invalidRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "start_configured_run",
		Arguments: map[string]any{"command_id": "unit", "context_refs": []string{"bad-ref"}},
	})
	if err != nil {
		t.Fatalf("MCP invalid call transport error: %v", err)
	}
	if !invalidRes.IsError {
		t.Fatalf("expected MCP tool error for malformed context_refs")
	}

	// 5. Confirm MCP list_runs remains flat standalone-only (ADR-0026 §7).
	listRunsRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "list_runs",
		Arguments: map[string]any{},
	})
	if err != nil || listRunsRes.IsError {
		t.Fatalf("MCP list_runs failed: err=%v res=%+v", err, listRunsRes)
	}
	listRunsJSON, err := json.Marshal(listRunsRes.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(listRunsJSON), `"context_refs"`) || strings.Contains(string(listRunsJSON), `"run_ref"`) {
		t.Fatalf("MCP list_runs must remain unchanged: %s", listRunsJSON)
	}

	// 6. Confirm version --json and --version --json advertise capabilities: ["context_refs"]
	//    while plain-text --version stays unchanged.
	verOut, err := exec.Command(bin, "version", "--json").CombinedOutput()
	if err != nil {
		t.Fatalf("version --json failed: %v\n%s", err, verOut)
	}
	verAliasOut, err := exec.Command(bin, "--version", "--json").CombinedOutput()
	if err != nil {
		t.Fatalf("--version --json failed: %v\n%s", err, verAliasOut)
	}
	if !bytes.Equal(verOut, verAliasOut) {
		t.Fatalf("version --json and --version --json differ:\n%s\nvs\n%s", verOut, verAliasOut)
	}
	var verFields map[string]json.RawMessage
	if err := json.Unmarshal(verOut, &verFields); err != nil {
		t.Fatal(err)
	}
	if string(verFields["capabilities"]) != `["context_refs"]` {
		t.Fatalf("version --json capabilities = %s, want [\"context_refs\"]", verFields["capabilities"])
	}
	plainVerOut, err := exec.Command(bin, "--version").CombinedOutput()
	if err != nil {
		t.Fatalf("--version failed: %v\n%s", err, plainVerOut)
	}
	if strings.Contains(string(plainVerOut), "context_refs") || !strings.HasPrefix(string(plainVerOut), "gaori v") {
		t.Fatalf("plain-text --version changed unexpectedly: %q", plainVerOut)
	}
}

func TestBinaryContextRefsObservationAndWorktreeIsolation(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	bin := buildBinary(t, root)

	// 1. Linked worktrees isolation: create a real Git repo + linked worktree,
	//    run identical --run-id shared-run + command unit with distinct context_refs,
	//    and verify runs list --repo <wt> and runs show --repo <wt> return only that worktree's run.
	baseDir := t.TempDir()
	mainWT := filepath.Join(baseDir, "main-wt")
	linkedWT := filepath.Join(baseDir, "linked-wt")
	if err := os.MkdirAll(filepath.Join(mainWT, ".gaori"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfgYAML := `version: 2
commands:
  unit:
    command: ["sh", "-c", "echo ok"]
    tags: [unit]
    parser: generic
    timeout_sec: 30
`
	if err := os.WriteFile(filepath.Join(mainWT, ".gaori", "tester.yaml"), []byte(cfgYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Gaori Test",
			"GIT_AUTHOR_EMAIL=gaori@example.com",
			"GIT_COMMITTER_NAME=Gaori Test",
			"GIT_COMMITTER_EMAIL=gaori@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, out)
		}
	}
	runGit(mainWT, "init")
	runGit(mainWT, "add", ".gaori/tester.yaml")
	runGit(mainWT, "commit", "-m", "initial")
	runGit(mainWT, "worktree", "add", "-b", "linked-branch", linkedWT)

	const (
		refMain   = "aq:dolgorae:session:main-wt"
		refLinked = "aq:dolgorae:session:linked-wt"
		sharedRun = "shared-run"
		sharedNID = "scoped.shared-run.unit"
	)

	// Run identical --run-id + command in both worktrees with distinct context refs.
	invokeObservationBinary(t, bin, mainWT, 0, "--run-id", sharedRun, "run", "--context-ref", refMain, "unit")
	invokeObservationBinary(t, bin, linkedWT, 0, "--run-id", sharedRun, "run", "--context-ref", refLinked, "unit")

	for _, tc := range []struct {
		name     string
		wt       string
		ownRef   string
		otherRef string
	}{
		{"main worktree", mainWT, refMain, refLinked},
		{"linked worktree", linkedWT, refLinked, refMain},
	} {
		// runs list --scope scoped --context-ref <ownRef> returns exactly 1 row for this worktree.
		ownOut := invokeObservationBinary(t, bin, tc.wt, 0, "--json", "runs", "list", "--scope", "scoped", "--context-ref", tc.ownRef)
		ownEnv := binaryObservationFields(t, ownOut, "gaori.runs-list/v1")
		var ownList struct {
			Runs []struct {
				NativeID    string   `json:"native_id"`
				RunRef      string   `json:"run_ref"`
				ContextRefs []string `json:"context_refs"`
			} `json:"runs"`
		}
		if err := json.Unmarshal(ownEnv["data"], &ownList); err != nil {
			t.Fatal(err)
		}
		if len(ownList.Runs) != 1 || ownList.Runs[0].NativeID != sharedNID ||
			ownList.Runs[0].RunRef != "aq:gaori:run:"+sharedNID ||
			!slices.Equal(ownList.Runs[0].ContextRefs, []string{tc.ownRef}) {
			t.Fatalf("%s own list = %+v", tc.name, ownList.Runs)
		}

		// runs list --scope scoped --context-ref <otherRef> returns 0 rows (no cross-worktree bleed).
		otherOut := invokeObservationBinary(t, bin, tc.wt, 0, "--json", "runs", "list", "--scope", "scoped", "--context-ref", tc.otherRef)
		otherEnv := binaryObservationFields(t, otherOut, "gaori.runs-list/v1")
		var otherList struct {
			Runs []json.RawMessage `json:"runs"`
		}
		if err := json.Unmarshal(otherEnv["data"], &otherList); err != nil {
			t.Fatal(err)
		}
		if len(otherList.Runs) != 0 {
			t.Fatalf("%s unexpectedly saw other worktree's run: %s", tc.name, otherEnv["data"])
		}

		// runs show scoped.shared-run.unit returns only this worktree's context_refs and run_ref.
		showOut := invokeObservationBinary(t, bin, tc.wt, 0, "--json", "runs", "show", sharedNID)
		showEnv := binaryObservationFields(t, showOut, "gaori.runs-show/v1")
		var showData struct {
			NativeID    string   `json:"native_id"`
			RunRef      string   `json:"run_ref"`
			ContextRefs []string `json:"context_refs"`
		}
		if err := json.Unmarshal(showEnv["data"], &showData); err != nil {
			t.Fatal(err)
		}
		if showData.NativeID != sharedNID || showData.RunRef != "aq:gaori:run:"+sharedNID ||
			!slices.Equal(showData.ContextRefs, []string{tc.ownRef}) {
			t.Fatalf("%s runs show = %+v", tc.name, showData)
		}
	}

	// 2. Exact 187B vs 188B scoped.<run-id>.<command-id> boundary through the real binary
	//    plus runs list --context-ref paging, cursor_invalid, and invalid_arguments checks.
	boundRepo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(boundRepo, ".gaori"), 0o755); err != nil {
		t.Fatal(err)
	}
	runID90 := strings.Repeat("r", 90)
	cmdID89 := strings.Repeat("a", 89)
	cmdID90 := strings.Repeat("b", 90)
	native187 := "scoped." + runID90 + "." + cmdID89
	native188 := "scoped." + runID90 + "." + cmdID90
	boundCfg := "version: 2\ncommands:\n" +
		"  " + cmdID89 + ":\n    command: [\"sh\", \"-c\", \"echo ok\"]\n    tags: [unit]\n    parser: generic\n    timeout_sec: 30\n" +
		"  " + cmdID90 + ":\n    command: [\"sh\", \"-c\", \"echo ok\"]\n    tags: [unit]\n    parser: generic\n    timeout_sec: 30\n"
	if err := os.WriteFile(filepath.Join(boundRepo, ".gaori", "tester.yaml"), []byte(boundCfg), 0o644); err != nil {
		t.Fatal(err)
	}

	const (
		refBound = "aq:dolgorae:session:boundary"
		refOther = "aq:dolgorae:session:other"
	)
	invokeObservationBinary(t, bin, boundRepo, 0, "--run-id", runID90, "run", "--context-ref", refBound, cmdID89)
	invokeObservationBinary(t, bin, boundRepo, 0, "--run-id", runID90, "run", "--context-ref", refBound, cmdID90)
	invokeObservationBinary(t, bin, boundRepo, 0, "run", "--context-ref", refBound, cmdID89)
	invokeObservationBinary(t, bin, boundRepo, 0, "run", "--context-ref", refOther, cmdID89)

	// Add an active/abandoned scoped running marker carrying refBound to verify
	// --scope all --include-running --context-ref and marker runs show surfacing.
	markerPaths, err := artifacts.PreparePaths(boundRepo, "", "live-slot", cmdID89)
	if err != nil {
		t.Fatal(err)
	}
	markerHandle, err := artifacts.StartRunningMarker(markerPaths, true, model.RunningMarker{
		AttemptID:   "00000000-0000-4000-8000-000000000099",
		CommandID:   cmdID89,
		Tags:        []string{"unit"},
		Mode:        model.RunModeConfigured,
		StartedAt:   time.Now().UTC(),
		TimeoutSec:  30,
		ContextRefs: []string{refBound},
	}, safety.Redactor{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = markerHandle.Close() })

	// Verify standalone + scoped + marker all match under --scope all --include-running --context-ref refBound.
	allOut := invokeObservationBinary(t, bin, boundRepo, 0, "--json", "runs", "list", "--scope", "all", "--include-running", "--context-ref", refBound)
	allEnv := binaryObservationFields(t, allOut, "gaori.runs-list/v1")
	var allRows struct {
		Runs []map[string]json.RawMessage `json:"runs"`
	}
	if err := json.Unmarshal(allEnv["data"], &allRows); err != nil || len(allRows.Runs) != 4 {
		t.Fatalf("all+running refBound rows (want 4: 1 standalone + 2 scoped terminal + 1 scoped marker): %s (%v)", allEnv["data"], err)
	}
	markerNID := "scoped.live-slot." + cmdID89
	markerShowOut := invokeObservationBinary(t, bin, boundRepo, 0, "--json", "runs", "show", markerNID)
	markerShowEnv := binaryObservationFields(t, markerShowOut, "gaori.runs-show/v1")
	var markerShowFields map[string]json.RawMessage
	if err := json.Unmarshal(markerShowEnv["data"], &markerShowFields); err != nil {
		t.Fatal(err)
	}
	if string(markerShowFields["run_ref"]) != `"aq:gaori:run:`+markerNID+`"` ||
		string(markerShowFields["context_refs"]) != `["`+refBound+`"]` ||
		string(markerShowFields["status"]) != "null" {
		t.Fatalf("marker runs show unexpected fields: %s", markerShowEnv["data"])
	}

	// Verify 187B emits run_ref and 188B omits run_ref in both runs list and runs show.
	listOut := invokeObservationBinary(t, bin, boundRepo, 0, "--json", "runs", "list", "--scope", "scoped", "--context-ref", refBound)
	listEnv := binaryObservationFields(t, listOut, "gaori.runs-list/v1")
	var listRows struct {
		Runs []map[string]json.RawMessage `json:"runs"`
	}
	if err := json.Unmarshal(listEnv["data"], &listRows); err != nil || len(listRows.Runs) != 2 {
		t.Fatalf("boundary list rows: %s (%v)", listEnv["data"], err)
	}
	seen187, seen188 := false, false
	for _, row := range listRows.Runs {
		var nid string
		if err := json.Unmarshal(row["native_id"], &nid); err != nil {
			t.Fatal(err)
		}
		switch nid {
		case native187:
			seen187 = true
			if string(row["run_ref"]) != `"aq:gaori:run:`+native187+`"` || string(row["context_refs"]) != `["`+refBound+`"]` {
				t.Fatalf("187B list row: %v", row)
			}
		case native188:
			seen188 = true
			if _, has := row["run_ref"]; has || string(row["context_refs"]) != `["`+refBound+`"]` {
				t.Fatalf("188B list row must omit run_ref and preserve context_refs: %v", row)
			}
		}
	}
	if !seen187 || !seen188 {
		t.Fatalf("missing boundary rows: seen187=%v seen188=%v", seen187, seen188)
	}

	for _, tc := range []struct {
		nid        string
		wantRunRef bool
	}{
		{native187, true},
		{native188, false},
	} {
		showOut := invokeObservationBinary(t, bin, boundRepo, 0, "--json", "runs", "show", tc.nid)
		showEnv := binaryObservationFields(t, showOut, "gaori.runs-show/v1")
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(showEnv["data"], &fields); err != nil {
			t.Fatal(err)
		}
		_, hasRunRef := fields["run_ref"]
		if hasRunRef != tc.wantRunRef || string(fields["native_id"]) != `"`+tc.nid+`"` || string(fields["context_refs"]) != `["`+refBound+`"]` {
			t.Fatalf("runs show %s: wantRunRef=%v got %s", tc.nid, tc.wantRunRef, showEnv["data"])
		}
	}

	// Cursor obtained under --context-ref refBound fails with cursor_invalid if reused with refOther or omitted.
	p1Out := invokeObservationBinary(t, bin, boundRepo, 0, "--json", "runs", "list", "--scope", "scoped", "--limit", "1", "--context-ref", refBound)
	p1Env := binaryObservationFields(t, p1Out, "gaori.runs-list/v1")
	var p1Page struct {
		NextCursor *string `json:"next_cursor"`
	}
	if err := json.Unmarshal(p1Env["page"], &p1Page); err != nil || p1Page.NextCursor == nil {
		t.Fatalf("missing cursor on boundary page 1: %s", p1Env["page"])
	}
	invokeObservationBinary(t, bin, boundRepo, 0, "--json", "runs", "list", "--scope", "scoped", "--limit", "1", "--context-ref", refBound, "--cursor", *p1Page.NextCursor)
	requireBinaryObservationError(t, invokeObservationBinary(t, bin, boundRepo, 2, "--json", "runs", "list", "--scope", "scoped", "--limit", "1", "--context-ref", refOther, "--cursor", *p1Page.NextCursor), "cursor_invalid")
	requireBinaryObservationError(t, invokeObservationBinary(t, bin, boundRepo, 2, "--json", "runs", "list", "--scope", "scoped", "--limit", "1", "--cursor", *p1Page.NextCursor), "cursor_invalid")

	// Validation errors on runs list --context-ref.
	for _, bad := range [][]string{
		{"--context-ref", "bad-ref"},
		{"--context-ref", ""},
		{"--context-ref", refBound, "--context-ref", refOther},
	} {
		requireBinaryObservationError(t, invokeObservationBinary(t, bin, boundRepo, 2, append([]string{"--json", "runs", "list"}, bad...)...), "invalid_arguments")
	}
}
