package e2e

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/irootkernel/gaori/internal/artifacts"
	"github.com/irootkernel/gaori/internal/model"
	"github.com/irootkernel/gaori/internal/testkit"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestBinaryAtomicPublicationAndAttemptIDAcrossEntrypoints(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	bin := buildBinary(t, root)
	repo := testkit.NewRepoDir(t)
	if err := os.MkdirAll(filepath.Join(repo, ".gaori"), 0o755); err != nil {
		t.Fatal(err)
	}
	config := `version: 2
commands:
  unit:
    command: ["sh", "-c", "echo 'TypeError: e2e failure'; echo 'src/app.test.ts:5:1'; exit 1"]
    tags: [unit]
    parser: generic
    timeout_sec: 30
`
	if err := os.WriteFile(filepath.Join(repo, ".gaori", "tester.yaml"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}

	attemptPattern := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	seen := make(map[string]string)

	verifyArtifacts := func(label, summaryRel, statusRel string) {
		t.Helper()
		summaryData, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(summaryRel)))
		if err != nil {
			t.Fatalf("%s read summary.json: %v", label, err)
		}
		var summary model.Summary
		if err := json.Unmarshal(summaryData, &summary); err != nil {
			t.Fatalf("%s decode summary.json: %v", label, err)
		}
		statusData, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(statusRel)))
		if err != nil {
			t.Fatalf("%s read status.json: %v", label, err)
		}
		var status model.Status
		if err := json.Unmarshal(statusData, &status); err != nil {
			t.Fatalf("%s decode status.json: %v", label, err)
		}
		if !attemptPattern.MatchString(summary.AttemptID) {
			t.Fatalf("%s invalid summary attempt_id %q", label, summary.AttemptID)
		}
		if status.AttemptID != summary.AttemptID {
			t.Fatalf("%s mismatched attempt_id: summary=%q status=%q", label, summary.AttemptID, status.AttemptID)
		}
		if prev, dup := seen[summary.AttemptID]; dup {
			t.Fatalf("%s reused attempt_id %q from %s", label, summary.AttemptID, prev)
		}
		seen[summary.AttemptID] = label

		if !artifacts.IsKnownRunStatus(status.Status) {
			t.Fatalf("%s non-terminal status %q", label, status.Status)
		}
		if status.StatusHash != artifacts.ComputeStatusHash(status) {
			t.Fatalf("%s status_hash mismatch: %q", label, status.StatusHash)
		}
		withoutAttempt := status
		withoutAttempt.AttemptID = ""
		if artifacts.ComputeStatusHash(withoutAttempt) != status.StatusHash {
			t.Fatalf("%s attempt_id changed status_hash", label)
		}
		if status.SummarySHA256 != artifacts.SHA256(summaryData) {
			t.Fatalf("%s summary_sha256 mismatch", label)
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

	// 1. CLI configured run (exits 1)
	cmd := exec.Command(bin, "--repo", repo, "--json", "run", "unit")
	cmd.Dir = repo
	configuredOut := runExpectedExit(t, cmd, 1)
	var configured binaryRunResult
	if err := json.Unmarshal([]byte(configuredOut), &configured); err != nil {
		t.Fatalf("decode configured result %q: %v", configuredOut, err)
	}
	verifyArtifacts("cli-configured", configured.SummaryJSON, configured.StatusJSON)

	// 2. CLI ad-hoc run (exits 0)
	adHoc := runBinaryJSON(t, bin, repo, "run", "--tag", "unit", "--parser", "generic", "--", "sh", "-c", "echo ok")
	verifyArtifacts("cli-ad-hoc", adHoc.SummaryJSON, adHoc.StatusJSON)

	// 3. CLI summarize (exits 0)
	summarized := runBinaryJSON(t, bin, repo, "summarize", "--parser", "generic", configured.RawLog)
	verifyArtifacts("cli-summarize", summarized.SummaryJSON, summarized.StatusJSON)

	// 4 & 5. MCP start_configured_run and start_ad_hoc_run
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	mcpCmd := exec.Command(bin, "--repo", repo, "mcp")
	mcpCmd.Dir = repo
	client := mcp.NewClient(&mcp.Implementation{Name: "gaori-e2e-livem", Version: "v1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: mcpCmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := session.Close(); err != nil {
			t.Errorf("close MCP session: %v", err)
		}
	}()

	mcpConfigured := callMCPTool[mcpBinarySnapshot](t, ctx, session, "start_configured_run", map[string]any{"command_id": "unit"})
	mcpConfigured = awaitMCPFinish(t, ctx, session, mcpConfigured)
	verifyArtifacts("mcp-configured", mcpConfigured.Result.SummaryJSON, mcpConfigured.Result.StatusJSON)

	mcpAdHoc := callMCPTool[mcpBinarySnapshot](t, ctx, session, "start_ad_hoc_run", map[string]any{
		"argv":        []string{"sh", "-c", "echo ok"},
		"tags":        []string{"unit"},
		"parser":      "generic",
		"timeout_sec": 30,
	})
	mcpAdHoc = awaitMCPFinish(t, ctx, session, mcpAdHoc)
	verifyArtifacts("mcp-ad-hoc", mcpAdHoc.Result.SummaryJSON, mcpAdHoc.Result.StatusJSON)
}
