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
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestBinaryContextRefsAcrossEntrypoints(t *testing.T) {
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

	// 5. Confirm version --json output is NOT changed yet in CTXRF-001 (no capabilities key).
	verOut, err := exec.Command(bin, "version", "--json").CombinedOutput()
	if err != nil {
		t.Fatalf("version --json failed: %v\n%s", err, verOut)
	}
	var verFields map[string]json.RawMessage
	if err := json.Unmarshal(verOut, &verFields); err != nil {
		t.Fatal(err)
	}
	if _, has := verFields["capabilities"]; has {
		t.Fatalf("version --json must not advertise capabilities in CTXRF-001: %s", verOut)
	}
}
