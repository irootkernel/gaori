package e2e

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/irootkernel/gaori/internal/artifacts"
	"github.com/irootkernel/gaori/internal/model"
	"github.com/irootkernel/gaori/internal/safety"
)

func TestBinaryObservationReads(t *testing.T) {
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
	if flat := invoke(0, "--json", "excerpt", "--summary", output.SummaryJSON, failureID); !bytes.Contains(flat, []byte(`"excerpt_path"`)) || bytes.Contains(flat, []byte(`"schema"`)) {
		t.Fatalf("legacy excerpt envelope changed: %s", flat)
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
