//go:build !integration

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/irootkernel/gaori/internal/artifacts"
	"github.com/irootkernel/gaori/internal/model"
)

func TestObservationArgumentsAndEnvelopes(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	const id = "scoped.slot.unit"
	const legacy = `{"content":"evidence","excerpt_path":"excerpts/x.log","failure_id":"--attempt-id"}` + "\n"
	if err := os.Mkdir(filepath.Join(repo, "excerpts"), 0o755); err != nil {
		t.Fatal(err)
	}
	for filename, content := range map[string]string{
		"p":              `{"failures":[{"id":"--attempt-id","excerpt":"excerpts/x.log"}]}`,
		"excerpts/x.log": "evidence",
	} {
		if err := os.WriteFile(filepath.Join(repo, filename), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name string
		args []string
		exit int
		code string
		flat string
	}{
		{"show run id", []string{"runs", "show", id, "--run-id", "other", "--json"}, 2, "invalid_arguments", ""},
		{"show config empty", []string{"runs", "--config=", "show", id, "--json"}, 2, "invalid_arguments", ""},
		{"show with version alias", []string{"runs", "show", id, "--version", "--json"}, 2, "invalid_arguments", ""},
		{"excerpt output", []string{"excerpt", id, "F001", "--output-dir=custom", "--json"}, 2, "invalid_arguments", ""},
		{"excerpt config", []string{"excerpt", "--config", "file", id, "F001", "--json"}, 2, "invalid_arguments", ""},
		{"show empty attempt", []string{"runs", "show", "--attempt-id=", id, "--json"}, 2, "invalid_arguments", ""},
		{"excerpt missing attempt", []string{"--json", "excerpt", "--attempt-id"}, 2, "invalid_arguments", ""},
		{"summary plus two", []string{"--json", "excerpt", "--summary=p", id, "F001"}, 2, "invalid_arguments", ""},
		{"summary plus attempt", []string{"--json", "excerpt", "--summary=p", "--attempt-id=x", "F001"}, 2, "invalid_arguments", ""},
		{"summary plus missing attempt", []string{"--json", "excerpt", "--summary=p", "--attempt-id"}, 2, "invalid_arguments", ""},
		{"summary value is attempt flag", []string{"--json", "excerpt", "--summary", "--attempt-id", "F001"}, 2, "", ""},
		{"positional failure ID is attempt flag", []string{"--json", "excerpt", "--summary", "p", "--", "--attempt-id"}, 0, "", legacy},
		{"legacy parse error", []string{"--json", "excerpt", "--typo", "--summary=p", "F001"}, 2, "", ""},
		{"legacy missing summary value", []string{"--json", "excerpt", "--summary"}, 2, "", ""},
		{"bare excerpt", []string{"--json", "excerpt"}, 2, "invalid_arguments", ""},
		{"unknown local flag", []string{"--json", "excerpt", "--sensitive-typo", id, "F001"}, 2, "invalid_arguments", ""},
		{"show malformed global", []string{"--json", "runs", "show", id, "--run-id"}, 2, "invalid_arguments", ""},
		{"excerpt malformed global", []string{"--json", "excerpt", id, "F001", "--repo"}, 2, "invalid_arguments", ""},
		{"malformed first global", []string{"--version=invalid", "runs", "show", id, "--json"}, 2, "invalid_arguments", ""},
		{"json after boundary", []string{"runs", "show", "--run-id", "--", id, "--json"}, 2, "", ""},
		{"human missing run", []string{"runs", "show", id}, 3, "", ""},
		{"human invalid ID", []string{"excerpt", "../bad", "F001"}, 2, "", ""},
		{"json missing run", []string{"excerpt", id, "--json", "F001"}, 3, "run_not_found", ""},
		{"invalid ID", []string{"runs", "show", "--json", "--", "../../secret"}, 2, "invalid_arguments", ""},
		{"legacy malformed global", []string{"--json", "excerpt", "--summary=p", "F001", "--run-id"}, 2, "", ""},
		{"run dispatch protected", []string{"--json", "run", "unit", "--run-id"}, 2, "", ""},
		{"summarize dispatch protected", []string{"--json", "summarize", "raw.log", "--run-id"}, 2, "", ""},
		{"mcp dispatch protected", []string{"--json", "mcp", "--run-id"}, 2, "", ""},
		{"runs list dispatch protected", []string{"--json", "runs", "list", "--run-id"}, 2, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			args := append([]string{"--repo", repo}, tc.args...)
			code := Main(args, &stdout, &stderr)
			if code != tc.exit || (code != 0) != (stderr.Len() != 0) {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, &stdout, &stderr)
			}
			if tc.code == "" {
				if stdout.String() != tc.flat {
					t.Fatalf("stdout=%q want=%q", &stdout, tc.flat)
				}
				return
			}
			fields := requireJSONFields(t, stdout.Bytes(), "schema", "tool_version", "error")
			body := requireJSONFields(t, fields["error"], "code", "retryable")
			if string(fields["schema"]) != `"gaori.error/v1"` || string(body["code"]) != strconv.Quote(tc.code) || string(body["retryable"]) != "false" {
				t.Fatalf("unexpected error envelope: %s", &stdout)
			}
		})
	}
	for _, row := range []struct {
		name, liveness string
	}{
		{"row 1", ""}, {"row 2", ""}, {"row 3", "running"}, {"row 4", "abandoned"}, {"row 5", "unknown"},
	} {
		t.Run(row.name, func(t *testing.T) {
			run := artifacts.ObservedRun{NativeID: id, Scope: "scoped", RunID: "slot", Liveness: row.liveness}
			if row.liveness == "" {
				run.Status = &model.Status{CommandID: "unit", AttemptID: "selected", Status: model.RunStatusFailed}
				run.Summary = &model.Summary{CommandArgv: []string{"secret-argv"}}
			} else {
				run.Marker = &model.RunningMarker{CommandID: "unit", AttemptID: "selected", Mode: model.RunModeConfigured}
			}
			var stdout bytes.Buffer
			if err := writeObservationEnvelope(&stdout, NewBuildInfo("gaori", "1.0.0", "", ""), runsShowObservationSchema, runsShowData(run), nil); err != nil {
				t.Fatal(err)
			}
			fields := requireJSONFields(t, stdout.Bytes(), "schema", "tool_version", "source", "data")
			source := requireJSONFields(t, fields["source"], "revision")
			if string(source["revision"]) != strconv.Quote(artifacts.SHA256(fields["data"])) {
				t.Fatalf("revision disagrees with emitted data: %s", &stdout)
			}
			var data map[string]json.RawMessage
			if err := json.Unmarshal(fields["data"], &data); err != nil {
				t.Fatal(err)
			}
			if string(data["attempt_id"]) != `"selected"` || string(data["failures"]) != `[]` || data["command_argv"] != nil {
				t.Fatalf("unexpected data: %s", fields["data"])
			}
			if row.liveness == "" {
				if string(data["status"]) != `"failed"` || string(data["liveness"]) != "null" || string(data["duration_ms"]) != "null" || data["mode"] != nil {
					t.Fatalf("terminal data: %s", fields["data"])
				}
			} else if string(data["status"]) != "null" || string(data["liveness"]) != strconv.Quote(row.liveness) || data["duration_ms"] != nil || data["timeout_sec"] == nil {
				t.Fatalf("marker data: %s", fields["data"])
			}
		})
	}
}
