package e2e

import (
	"bytes"
	"encoding/json"
	"os"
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

func TestBinaryRunsListPaging(t *testing.T) {
	t.Parallel()
	bin := buildBinary(t, projectRoot(t))
	repo := t.TempDir()
	stamp := time.Date(2026, 12, 6, 1, 2, 3, 0, time.UTC)
	writeStatus := func(scope, id, command, attempt string) model.ArtifactPaths {
		t.Helper()
		var paths model.ArtifactPaths
		if scope == "standalone" {
			// Cleanup's cutoff excludes runs created in the current second.
			dir := filepath.Join(repo, ".gaori", "runs", "standalone", id)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			paths = model.ArtifactPaths{BoundaryDir: repo, BaseDir: dir,
				SummaryJSON: filepath.Join(dir, command+".summary.json"), StatusJSON: filepath.Join(dir, command+".status.json")}
		} else {
			var err error
			paths, err = artifacts.PreparePaths(repo, "", id, command)
			if err != nil {
				t.Fatal(err)
			}
		}
		clean := false
		status := model.Status{Status: model.RunStatusPassed, CommandID: command, Tags: []string{"unit"}, AttemptID: attempt,
			SummaryPath: artifacts.Rel(repo, paths.SummaryJSON), UpdatedAt: stamp,
			GitRevision: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", GitDirty: &clean}
		if err := artifacts.WriteStatusJSON(paths, status); err != nil {
			t.Fatal(err)
		}
		return paths
	}
	_ = writeStatus("standalone", "20000101T000000", "unit", "standalone")
	_ = writeStatus("scoped", "parent", "unit", "completed")
	old := writeStatus("scoped", "parent", "other", "previous")
	markerDirty := false
	marker, err := artifacts.StartRunningMarker(old, true, model.RunningMarker{
		AttemptID: "current", CommandID: "other", Tags: []string{"unit"}, Mode: model.RunModeConfigured, StartedAt: stamp, TimeoutSec: 10,
		GitRevision: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", GitDirty: &markerDirty,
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
	decode := func(raw []byte) ([]map[string]json.RawMessage, *string) {
		t.Helper()
		var result struct {
			Runs []map[string]json.RawMessage `json:"runs"`
		}
		fields := binaryObservationFields(t, raw, "gaori.runs-list/v1")
		if err := json.Unmarshal(fields["data"], &result); err != nil || result.Runs == nil {
			t.Fatalf("list data=%s (%v)", fields["data"], err)
		}
		var page map[string]json.RawMessage
		var cursor *string
		if err := json.Unmarshal(fields["page"], &page); err != nil || len(page) != 1 || json.Unmarshal(page["next_cursor"], &cursor) != nil {
			t.Fatalf("invalid list page: %s (%v)", fields["page"], err)
		}
		return result.Runs, cursor
	}
	defaultRows, next := decode(invoke(0, "--json", "runs", "list"))
	var clean artifacts.CleanupResult
	if err := json.Unmarshal(invoke(0, "--json", "clean", "--all", "--dry-run"), &clean); err != nil || clean.SelectedRuns != 1 || len(defaultRows) != clean.SelectedRuns {
		t.Fatalf("clean parity: %+v, %v", clean, err)
	}
	if next != nil || string(defaultRows[0]["native_id"]) != `"20000101T000000"` || string(defaultRows[0]["liveness"]) != "null" ||
		string(defaultRows[0]["git_dirty"]) != "false" || string(defaultRows[0]["git_revision"]) != `"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"` {
		t.Fatalf("unexpected default rows %s or cursor %v", defaultRows, next)
	}
	rows, next := decode(invoke(0, "runs", "list", "--scope", "all", "--run-id", "parent", "--include-running", "--json"))
	if next != nil || len(rows) != 3 || string(rows[0]["scope"]) != `"standalone"` || string(rows[0]["run_id"]) != "null" ||
		string(rows[1]["native_id"]) != `"scoped.parent.other"` || string(rows[1]["run_id"]) != `"parent"` ||
		string(rows[1]["liveness"]) != `"`+liveness+`"` || string(rows[1]["attempt_id"]) != `"current"` ||
		string(rows[1]["git_revision"]) != `"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"` || string(rows[1]["git_dirty"]) != "false" ||
		string(rows[1]["started_at"]) != `"2026-12-06T01:02:03Z"` || string(rows[2]["liveness"]) != "null" ||
		string(rows[2]["status"]) != `"passed"` || string(rows[2]["exit_code"]) != "0" {
		t.Fatalf("opt-in rows: %s", rows)
	}
	for _, field := range []string{"status", "exit_code", "extractor_status", "failure_count", "updated_at", "summary_markdown", "summary_json", "status_json"} {
		if string(rows[1][field]) != "null" {
			t.Errorf("marker %s = %s", field, rows[1][field])
		}
	}
	falseOptIn, next := decode(invoke(0, "--json", "runs", "list", "--include-running=false"))
	if next != nil || len(falseOptIn) != 1 || string(falseOptIn[0]["scope"]) != `"standalone"` {
		t.Fatalf("explicit false opt-in: %s", falseOptIn)
	}
	human := string(invoke(0, "runs", "list", "--scope=scoped", "--include-running"))
	if !strings.Contains(human, "liveness="+liveness+"\tstarted_at=") || !strings.Contains(human, "scoped.parent.unit") || strings.Count(human, "  summary:") != 1 {
		t.Fatalf("human list: %s", human)
	}
	for _, flags := range [][]string{
		{"--run-id", "parent"}, {"--scope", "standalone", "--run-id", "parent"}, {"--scope", "scoped", "--run-id="}, {"--scope", "scoped", "--run-id=../parent"},
		{"--scope", "bad"}, {"--config=test.yaml"}, {"--output-dir=out"}, {"--limit", "0"}, {"--limit", "51"},
	} {
		requireBinaryObservationError(t, invoke(2, append([]string{"--json", "runs", "list"}, flags...)...), "invalid_arguments")
	}
	for _, cursor := range []string{"", "v1.bogus"} {
		requireBinaryObservationError(t, invoke(2, "--json", "runs", "list", "--cursor", cursor), "cursor_invalid")
	}

	// Add enough immutable standalone evidence to exercise both public bounds.
	for i := range 51 {
		id := time.Date(2000, 1, i+2, 0, 0, 0, 0, time.UTC).Format("20060102T150405")
		writeStatus("standalone", id, "unit", "standalone")
	}
	for _, tc := range []struct {
		flags []string
		size  int
	}{
		{nil, 20},
		{[]string{"--limit", "50"}, 50},
	} {
		listArgs := append([]string{"runs", "list"}, tc.flags...)
		rows, token := decode(invoke(0, append([]string{"--json"}, listArgs...)...))
		if len(rows) != tc.size || token == nil || !strings.HasPrefix(*token, "v1.") {
			t.Fatalf("size=%d got %d rows and token %v", tc.size, len(rows), token)
		}
		human := string(invoke(0, listArgs...))
		_, cursorLine, found := strings.Cut(human, "\nMore runs available. Continue with --cursor ")
		humanToken, newline := strings.CutSuffix(cursorLine, "\n")
		if strings.Count(human, "  summary:") != tc.size || !found || !newline || humanToken != *token {
			t.Fatalf("unexpected human first page (limit %d): %s", tc.size, human)
		}
		requireBinaryObservationError(t, invoke(2, "--json", "runs", "list", "--cursor", *token, "--scope", "all"), "cursor_invalid")
		token = &humanToken
		seen := map[string]bool{}
		for {
			for _, row := range rows {
				id := string(row["native_id"])
				if id == "" || seen[id] {
					t.Fatalf("missing or repeated native ID: %s", row)
				}
				seen[id] = true
			}
			if token == nil {
				break
			}
			nextArgs := append(append([]string{}, listArgs...), "--cursor", *token)
			rows, token = decode(invoke(0, append([]string{"--json"}, nextArgs...)...))
			human := string(invoke(0, nextArgs...))
			if strings.Count(human, "  summary:") != len(rows) || strings.Contains(human, "More runs available.") != (token != nil) {
				t.Fatalf("unexpected human continuation: %s", human)
			}
		}
		if len(seen) != 52 {
			t.Fatalf("enumerated %d runs, want 52", len(seen))
		}
	}
	if err := json.Unmarshal(invoke(0, "--json", "clean", "--all", "--dry-run"), &clean); err != nil || clean.SelectedRuns != 52 {
		t.Fatalf("paging changed cleanup candidates: %+v (%v)", clean, err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".gaori", "runs", "standalone", "20000101T000000", "unit.raw.log")); !os.IsNotExist(err) {
		t.Fatalf("listing required or created a raw log: %v", err)
	}
}
