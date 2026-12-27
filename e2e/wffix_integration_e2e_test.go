package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/irootkernel/gaori/internal/artifacts"
	"github.com/irootkernel/gaori/internal/insights"
	"github.com/irootkernel/gaori/internal/testkit"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestBinaryWFFIXCrossWorkflowIntegration(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	bin := buildBinary(t, root)

	t.Run("scoped_excerpts_and_clean", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		if err := os.MkdirAll(filepath.Join(repo, ".gaori"), 0o755); err != nil {
			t.Fatal(err)
		}
		cfg := `version: 2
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
		if err := os.WriteFile(filepath.Join(repo, ".gaori", "tester.yaml"), []byte(cfg), 0o644); err != nil {
			t.Fatal(err)
		}

		const runID = "wffix-slot"
		invokeObservationBinary(t, bin, repo, 1, "--json", "--run-id", runID, "run", "unit")
		invokeObservationBinary(t, bin, repo, 1, "--json", "--run-id", runID, "run", "other-cmd")

		scopedRoot := filepath.Join(repo, ".gaori", "runs", "scoped", runID)
		baseDir := filepath.Join(scopedRoot, "artifacts", "test")
		for _, rel := range []string{"excerpts/unit-F001.log", "excerpts/other-cmd-F001.log"} {
			if _, err := os.Stat(filepath.Join(baseDir, filepath.FromSlash(rel))); err != nil {
				t.Fatalf("expected namespaced excerpt %s: %v", rel, err)
			}
		}
		if _, err := os.Stat(filepath.Join(baseDir, "excerpts", "F001.log")); !os.IsNotExist(err) {
			t.Fatalf("scoped run should not write unnamespaced excerpts/F001.log: err=%v", err)
		}

		for _, tc := range []struct {
			nativeID string
			wantText string
		}{
			{"scoped." + runID + ".unit", "unit failure"},
			{"scoped." + runID + ".other-cmd", "other failure"},
		} {
			fields := binaryObservationFields(t, invokeObservationBinary(t, bin, repo, 0, "--json", "excerpt", tc.nativeID, "F001"), "gaori.excerpt/v1")
			var got struct {
				DigestStatus string `json:"digest_status"`
				Content      string `json:"content"`
			}
			if err := json.Unmarshal(fields["data"], &got); err != nil || got.DigestStatus != "verified" || !strings.Contains(got.Content, tc.wantText) {
				t.Fatalf("%s excerpt=%+v err=%v", tc.nativeID, got, err)
			}
		}

		var cleaned artifacts.CleanupResult
		cleanOut := invokeObservationBinary(t, bin, repo, 0, "--json", "clean", "--scope", "scoped", "--run-id", runID, "--all")
		if err := json.Unmarshal(cleanOut, &cleaned); err != nil {
			t.Fatalf("decode cleanup json %q: %v", cleanOut, err)
		}
		if cleaned.RemovedRuns != 1 || cleaned.SkippedRuns != 0 {
			t.Fatalf("cleanup=%+v, want removed_runs=1 skipped_runs=0", cleaned)
		}
		if _, err := os.Stat(scopedRoot); !os.IsNotExist(err) {
			t.Fatalf("scoped directory %q still exists: err=%v", scopedRoot, err)
		}
	})

	t.Run("summarize_run_and_insights", func(t *testing.T) {
		t.Parallel()
		repo := testkit.NewRepoDir(t)
		if err := os.MkdirAll(filepath.Join(repo, ".gaori"), 0o755); err != nil {
			t.Fatal(err)
		}
		cfg := `version: 2
commands:
  unit:
    command: ["sh", "-c", "echo ok"]
    tags: [unit]
    parser: generic
    timeout_sec: 10
`
		if err := os.WriteFile(filepath.Join(repo, ".gaori", "tester.yaml"), []byte(cfg), 0o644); err != nil {
			t.Fatal(err)
		}

		var runRes binaryRunResult
		if err := json.Unmarshal(invokeObservationBinary(t, bin, repo, 0, "--json", "run", "unit"), &runRes); err != nil {
			t.Fatalf("decode run json: %v", err)
		}
		rawLog := filepath.Join(repo, filepath.FromSlash(runRes.RawLog))
		invokeObservationBinary(t, bin, repo, 0, "--json", "summarize", rawLog)

		statsFields := binaryObservationFields(t, invokeObservationBinary(t, bin, repo, 0, "--json", "runs", "stats", "unit"), "gaori.runs-stats/v1")
		var stats insights.CommandStats
		if err := json.Unmarshal(statsFields["data"], &stats); err != nil {
			t.Fatalf("decode stats: %v", err)
		}
		if stats.ObservedTerminalCount != 1 || stats.SkippedRuns != 1 {
			t.Fatalf("stats=%+v, want observed_terminal_count=1 skipped_runs=1", stats)
		}

		estimateFields := binaryObservationFields(t, invokeObservationBinary(t, bin, repo, 0, "--json", "runs", "estimate", "unit", "--elapsed-ms", "1"), "gaori.runs-estimate/v1")
		var estimate insights.Estimate
		if err := json.Unmarshal(estimateFields["data"], &estimate); err != nil {
			t.Fatalf("decode estimate: %v", err)
		}
		if estimate.CommandID != "unit" || estimate.SuccessfulSampleCount != 1 || estimate.ElapsedMS != 1 {
			t.Fatalf("estimate=%+v, want command_id=unit successful_sample_count=1 elapsed_ms=1", estimate)
		}
	})

	t.Run("mcp_10_tools_and_version_handshake", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()

		humanOut := invokeObservationBinary(t, bin, repo, 0, "--version")
		humanVersion, hasNewline := strings.CutSuffix(string(humanOut), "\n")
		version, hasPrefix := strings.CutPrefix(humanVersion, "gaori ")
		if !hasNewline || !hasPrefix || version == "" {
			t.Fatalf("unexpected --version output: %q", humanOut)
		}

		versionJSON := invokeObservationBinary(t, bin, repo, 0, "version", "--json")
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(versionJSON, &fields); err != nil {
			t.Fatal(err)
		}
		if len(fields) != 5 || string(fields["name"]) != `"gaori"` || string(fields["version"]) != strconv.Quote(version) || string(fields["capabilities"]) != `["context_refs"]` {
			t.Fatalf("unexpected version handshake: %s", versionJSON)
		}
		var schemas []struct {
			Command string `json:"command"`
			Schema  string `json:"schema"`
		}
		if err := json.Unmarshal(fields["read_schemas"], &schemas); err != nil {
			t.Fatal(err)
		}
		wantSchemas := map[string]string{
			"config check":    "gaori.config-check/v1",
			"excerpt":         "gaori.excerpt/v1",
			"parsers catalog": "gaori.parsers-catalog/v1",
			"parsers detect":  "gaori.parsers-detect/v1",
			"parsers list":    "gaori.parsers-list/v1",
			"runs estimate":   "gaori.runs-estimate/v1",
			"runs list":       "gaori.runs-list/v1",
			"runs show":       "gaori.runs-show/v1",
			"runs stats":      "gaori.runs-stats/v1",
		}
		if len(schemas) != len(wantSchemas) {
			t.Fatalf("read_schemas count=%d, want %d: %s", len(schemas), len(wantSchemas), fields["read_schemas"])
		}
		for _, entry := range schemas {
			if want, ok := wantSchemas[entry.Command]; !ok || entry.Schema != want {
				t.Fatalf("unexpected or duplicate read_schema entry %+v in %s", entry, fields["read_schemas"])
			}
			delete(wantSchemas, entry.Command)
		}
		if len(wantSchemas) != 0 {
			t.Fatalf("missing read_schemas entries %v in %s", wantSchemas, fields["read_schemas"])
		}
		var errEntries []struct {
			Code string `json:"code"`
		}
		if err := json.Unmarshal(fields["errors"], &errEntries); err != nil {
			t.Fatal(err)
		}
		if len(errEntries) != 14 {
			t.Fatalf("errors count=%d, want 14: %s", len(errEntries), fields["errors"])
		}
		for i, entry := range errEntries {
			if entry.Code == "" || (i > 0 && errEntries[i-1].Code >= entry.Code) {
				t.Fatalf("errors are not strictly sorted by code: %s", fields["errors"])
			}
		}

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		cmd := exec.Command(bin, "--repo", repo, "mcp")
		cmd.Dir = repo
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		client := mcp.NewClient(&mcp.Implementation{Name: "gaori-wffix-e2e", Version: "v1"}, nil)
		session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
		if err != nil {
			t.Fatalf("connect MCP: %v stderr=%q", err, stderr.String())
		}
		defer func() {
			if closeErr := session.Close(); closeErr != nil {
				t.Errorf("close MCP session: %v", closeErr)
			}
		}()

		listed, err := session.ListTools(ctx, nil)
		if err != nil {
			t.Fatalf("list MCP tools: %v", err)
		}
		gotTools := make([]string, 0, len(listed.Tools))
		for _, tool := range listed.Tools {
			gotTools = append(gotTools, tool.Name)
		}
		slices.Sort(gotTools)
		wantTools := []string{
			"await_run",
			"cancel_run",
			"estimate_run",
			"get_command_stats",
			"get_excerpt",
			"get_run",
			"list_runs",
			"start_ad_hoc_run",
			"start_configured_run",
			"wait_run",
		}
		if !slices.Equal(gotTools, wantTools) {
			t.Fatalf("MCP tools=%v, want %v", gotTools, wantTools)
		}
	})
}
