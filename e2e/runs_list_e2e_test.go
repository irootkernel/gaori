package e2e

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/irootkernel/gaori/internal/artifacts"
	"github.com/irootkernel/gaori/internal/model"
	"github.com/irootkernel/gaori/internal/safety"
)

func invokeObservationBinary(t *testing.T, bin, repo string, want int, args ...string) []byte {
	t.Helper()
	cmd := exec.Command(bin, append([]string{"--repo", repo}, args...)...)
	cmd.Dir = repo
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	if want == 0 {
		if err != nil || stderr.Len() != 0 {
			t.Fatalf("gaori %q: %v\nstdout=%s\nstderr=%s", args, err, stdout, &stderr)
		}
	} else if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != want {
		t.Fatalf("gaori %q: %v, want exit %d\nstdout=%s\nstderr=%s", args, err, want, stdout, &stderr)
	}
	return stdout
}

func TestBinaryRunsListStage1(t *testing.T) {
	t.Parallel()
	bin := buildBinary(t, projectRoot(t))
	repo := t.TempDir()
	stamp := time.Date(2026, 12, 6, 1, 2, 3, 0, time.UTC)
	writeStatus := func(id, command, attempt string) model.ArtifactPaths {
		t.Helper()
		var paths model.ArtifactPaths
		if id == "" {
			// Cleanup's cutoff excludes runs created in the current second.
			dir := writeBinaryCleanupRun(t, repo, "20000101T000000", false)
			paths = model.ArtifactPaths{BoundaryDir: repo, BaseDir: dir,
				SummaryJSON: filepath.Join(dir, command+".summary.json"), StatusJSON: filepath.Join(dir, command+".status.json")}
		} else {
			var err error
			paths, err = artifacts.PreparePaths(repo, "", id, command)
			if err != nil {
				t.Fatal(err)
			}
		}
		status := model.Status{Status: model.RunStatusPassed, CommandID: command, Tags: []string{"unit"}, AttemptID: attempt,
			SummaryPath: artifacts.Rel(repo, paths.SummaryJSON), UpdatedAt: stamp}
		if err := artifacts.WriteStatusJSON(paths, status); err != nil {
			t.Fatal(err)
		}
		return paths
	}
	_ = writeStatus("", "unit", "standalone")
	_ = writeStatus("parent", "unit", "completed")
	old := writeStatus("parent", "other", "previous")
	marker, err := artifacts.StartRunningMarker(old, true, model.RunningMarker{
		AttemptID: "current", CommandID: "other", Tags: []string{"unit"}, Mode: model.RunModeConfigured, StartedAt: stamp, TimeoutSec: 10,
	}, safety.Redactor{})
	if err != nil {
		t.Fatal(err)
	}
	liveness := "unknown"
	if marker.LockSupported() {
		liveness = "abandoned"
	}
	if err := marker.Close(); err != nil {
		t.Fatal(err)
	}
	invoke := func(want int, args ...string) []byte {
		t.Helper()
		return invokeObservationBinary(t, bin, repo, want, args...)
	}
	decode := func(raw []byte) []map[string]json.RawMessage {
		t.Helper()
		var result struct {
			Runs []map[string]json.RawMessage `json:"runs"`
		}
		if err := json.Unmarshal(raw, &result); err != nil {
			t.Fatal(err)
		}
		return result.Runs
	}
	defaultRows := decode(invoke(0, "--json", "runs", "list"))
	var clean artifacts.CleanupResult
	if err := json.Unmarshal(invoke(0, "--json", "clean", "--all", "--dry-run"), &clean); err != nil || clean.SelectedRuns != 1 || len(defaultRows) != clean.SelectedRuns {
		t.Fatalf("clean parity: %+v, %v", clean, err)
	}
	if _, ok := defaultRows[0]["native_id"]; ok {
		t.Fatal("default listing exposed opt-in fields")
	}
	rows := decode(invoke(0, "runs", "list", "--scope", "all", "--run-id", "parent", "--include-running", "--limit", "0", "--json"))
	if len(rows) != 3 || string(rows[0]["scope"]) != `"standalone"` || string(rows[0]["run_id"]) != "null" ||
		string(rows[1]["native_id"]) != `"scoped.parent.other"` || string(rows[1]["run_id"]) != `"parent"` ||
		string(rows[1]["liveness"]) != `"`+liveness+`"` || string(rows[1]["attempt_id"]) != `"current"` ||
		string(rows[1]["started_at"]) != `"2026-12-06T01:02:03Z"` || string(rows[2]["liveness"]) != "null" ||
		string(rows[2]["status"]) != `"passed"` || string(rows[2]["exit_code"]) != "0" {
		t.Fatalf("opt-in rows: %s", rows)
	}
	for _, field := range []string{"status", "exit_code", "extractor_status", "failure_count", "updated_at", "summary_markdown", "summary_json", "status_json"} {
		if string(rows[1][field]) != "null" {
			t.Errorf("marker %s = %s", field, rows[1][field])
		}
	}
	falseOptIn := decode(invoke(0, "--json", "runs", "list", "--include-running=false"))
	if len(falseOptIn) != 1 || string(falseOptIn[0]["scope"]) != `"standalone"` {
		t.Fatalf("explicit false opt-in: %s", falseOptIn)
	}
	human := string(invoke(0, "runs", "list", "--scope=scoped", "--include-running"))
	if !strings.Contains(human, "liveness="+liveness+"\tstarted_at=") || !strings.Contains(human, "scoped.parent.unit") || strings.Count(human, "  summary:") != 1 {
		t.Fatalf("human list: %s", human)
	}
	for _, flags := range [][]string{
		{"--run-id", "parent"}, {"--scope", "standalone", "--run-id", "parent"}, {"--scope", "scoped", "--run-id="}, {"--scope", "scoped", "--run-id=../parent"},
		{"--scope", "bad"}, {"--config=test.yaml"}, {"--output-dir=out"}, {"--cursor=v1.bogus"},
	} {
		if stdout := invoke(2, append([]string{"--json", "runs", "list"}, flags...)...); len(stdout) != 0 {
			t.Errorf("%v wrote error to stdout: %s", flags, stdout)
		}
	}
}
