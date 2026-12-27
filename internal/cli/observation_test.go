//go:build !integration

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/irootkernel/gaori/internal/artifacts"
	"github.com/irootkernel/gaori/internal/model"
	"github.com/irootkernel/gaori/internal/rawevidence"
	"github.com/irootkernel/gaori/internal/safety"
)

func TestObservationArgumentsAndEnvelopes(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	const id = "scoped.slot.unit"
	const legacy = `{"content":"evidence","excerpt_path":"excerpts/x.log","failure_id":"--attempt-id"}`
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
		data string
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
		{"summary value is attempt flag", []string{"--json", "excerpt", "--summary", "--attempt-id", "F001"}, 2, "input_unreadable", ""},
		{"positional failure ID is attempt flag", []string{"--json", "excerpt", "--summary", "p", "--", "--attempt-id"}, 0, "", legacy},
		{"legacy parse error", []string{"--json", "excerpt", "--typo", "--summary=p", "F001"}, 2, "invalid_arguments", ""},
		{"legacy missing summary value", []string{"--json", "excerpt", "--summary"}, 2, "invalid_arguments", ""},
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
		{"legacy malformed global", []string{"--json", "excerpt", "--summary=p", "F001", "--run-id"}, 2, "invalid_arguments", ""},
		{"run dispatch protected", []string{"--json", "run", "unit", "--run-id"}, 2, "", ""},
		{"summarize dispatch protected", []string{"--json", "summarize", "raw.log", "--run-id"}, 2, "", ""},
		{"mcp dispatch protected", []string{"--json", "mcp", "--run-id"}, 2, "", ""},
		{"runs list dispatch typed", []string{"--json", "runs", "list", "--run-id"}, 2, "invalid_arguments", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			args := append([]string{"--repo", repo}, tc.args...)
			code := Main(args, &stdout, &stderr)
			if code != tc.exit || (code != 0) != (stderr.Len() != 0) {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, &stdout, &stderr)
			}
			switch {
			case tc.data != "":
				envelope := requireObservationJSON(t, stdout.Bytes(), "gaori.excerpt/v1")
				if string(envelope["data"]) != tc.data {
					t.Fatalf("data=%s want=%s", envelope["data"], tc.data)
				}
			case tc.code != "":
				requireObservationErrorJSON(t, stdout.Bytes(), tc.code)
			default:
				if stdout.Len() != 0 {
					t.Fatalf("stdout=%q want empty", &stdout)
				}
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
			refs := []string{"aq:tool:task:show-1"}
			if row.liveness == "" {
				run.Status = &model.Status{CommandID: "unit", AttemptID: "selected", Status: model.RunStatusFailed, ContextRefs: refs}
				run.Summary = &model.Summary{CommandArgv: []string{"secret-argv"}}
			} else {
				run.Marker = &model.RunningMarker{CommandID: "unit", AttemptID: "selected", Mode: model.RunModeConfigured, ContextRefs: refs}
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
			if string(data["attempt_id"]) != `"selected"` || string(data["failures"]) != `[]` || data["command_argv"] != nil ||
				string(data["run_ref"]) != `"aq:gaori:run:`+id+`"` || string(data["context_refs"]) != `["aq:tool:task:show-1"]` {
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

func requireObservationJSON(t *testing.T, output []byte, schema string) map[string]json.RawMessage {
	t.Helper()
	keys := []string{"schema", "tool_version", "source", "data"}
	if schema == "gaori.runs-list/v1" {
		keys = append(keys, "page")
	}
	fields := requireJSONFields(t, output, keys...)
	source := requireJSONFields(t, fields["source"], "revision")
	if string(fields["schema"]) != strconv.Quote(schema) || string(fields["tool_version"]) != `"v0.1.20"` ||
		string(source["revision"]) != strconv.Quote(artifacts.ObservationRevision(fields["data"], fields["page"])) {
		t.Fatalf("unexpected observation envelope: %s", output)
	}
	return fields
}

func requireObservationErrorJSON(t *testing.T, output []byte, code string) {
	t.Helper()
	fields := requireJSONFields(t, output, "schema", "tool_version", "error")
	body := requireJSONFields(t, fields["error"], "code", "retryable")
	if string(fields["schema"]) != `"gaori.error/v1"` || string(fields["tool_version"]) != `"v0.1.20"` ||
		string(body["code"]) != strconv.Quote(code) || string(body["retryable"]) != "false" {
		t.Fatalf("unexpected error envelope for %q: %s", code, output)
	}
}

func TestObservationDispatchErrors(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		args  []string
		typed bool
	}{
		{[]string{"--json"}, true},
		{[]string{"--json", "bogus"}, true},
		{[]string{"--json", "bogus", "--help"}, true},
		{[]string{"--json", "runs list", "--help"}, true},
		{[]string{"--json", "runs", "bogus", "--help"}, true},
		{[]string{"--json", "--version", "runs", "bogus"}, true},
		{[]string{"--json", "--version", "bogus"}, true},
		{[]string{"--json", "--version", "runs list"}, true},
		{[]string{"--json", "--version", "runs"}, true},
		{[]string{"--json", "runs"}, true},
		{[]string{"--json", "parsers"}, true},
		{[]string{"--json", "config"}, true},
		{[]string{"--json", "parsers", "bogus"}, true},
		{[]string{"--json", "config", "bogus"}, true},
		{[]string{"--json", "help", "bogus"}, false},
		{[]string{"--json", "--bogus", "runs", "list"}, true},
		{[]string{"--bogus", "runs", "stats", "unit", "--git-revision", "--json"}, false},
		{[]string{"--json", "config", "check", "--repo"}, true},
		{[]string{"--json", "--version=bogus", "parsers", "list"}, true},
		{[]string{"--json", "--repo", "mcp", "bogus"}, true},
		{[]string{"--json", "--repo", "run", "--config"}, true},
		{[]string{"--json", "--config", "rules", "--bogus", "runs"}, true},
		{[]string{"--json", "--output-dir", "config", "--bogus", "mcp"}, false},
		{[]string{"--json", "--run-id=run", "--bogus", "parsers"}, true},
		{[]string{"--json", "--bogus", "mcp"}, false},
		{[]string{"--json", "--sample", "mcp"}, false},
		{[]string{"--json", "--bogus", "run", "unit"}, false},
		{[]string{"--json", "--version=bogus", "summarize", "test.log"}, false},
		{[]string{"--json", "rules", "--repo"}, false},
		{[]string{"--json", "clean", "--repo"}, false},
		{[]string{"--json", "version", "--repo"}, false},
		{[]string{"--json", "help", "--repo"}, false},
		{[]string{"--json", "mcp", "--repo"}, false},
		{[]string{"--json=false", "config", "bogus"}, false},
		{[]string{"--json", "--json=false", "config", "bogus"}, false},
		{[]string{"--json=true", "config", "bogus"}, true},
		{[]string{"runs", "bogus", "--", "--json"}, false},
		{[]string{"--json", "--", "mcp"}, true},
		{[]string{"runs", "stats", "unit", "--git-revision", "--json"}, false},
		{[]string{"runs", "stats", "unit", "--limit", "--json"}, false},
		{[]string{"runs", "stats", "unit", "--elapsed-ms", "--json"}, true},
		{[]string{"runs", "stats", "unit", "--sample", "--json"}, true},
		{[]string{"runs", "estimate", "unit", "--elapsed-ms", "--json"}, false},
		{[]string{"runs", "list", "--cursor", "--json"}, false},
		{[]string{"runs", "list", "--context-ref", "--json"}, false},
		{[]string{"--json", "config", "check", "--output-dir="}, true},
		{[]string{"--json", "config", "check", "--run-id="}, true},
		{[]string{"--json", "parsers", "list", "--config="}, true},
		{[]string{"--json", "parsers", "detect", "unit.log", "--output-dir="}, true},
		{[]string{"--json", "parsers", "catalog", "--run-id="}, true},
		{[]string{"--json", "runs", "list", "--config="}, true},
		{[]string{"--json", "runs", "list", "--output-dir="}, true},
		{[]string{"--json", "runs", "list", "--scope", "scoped", "--run-id="}, true},
		{[]string{"--json", "runs", "stats", "unit", "--output-dir="}, true},
		{[]string{"--json", "runs", "stats", "unit", "--run-id="}, true},
		{[]string{"--json", "runs", "estimate", "unit", "--elapsed-ms", "1", "--output-dir="}, true},
		{[]string{"--json", "runs", "estimate", "unit", "--elapsed-ms", "1", "--run-id="}, true},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			repo := t.TempDir()
			writeRunsInsightConfig(t, repo)
			exit, stdout, stderr := runMain(t, append([]string{"--repo", repo}, tc.args...)...)
			if exit != 2 || stderr == "" {
				t.Fatalf("exit=%d stdout=%q stderr=%q", exit, stdout, stderr)
			}
			if tc.typed {
				requireObservationErrorJSON(t, []byte(stdout), "invalid_arguments")
			} else if stdout != "" {
				t.Fatalf("protected stdout=%q", stdout)
			}
		})
	}
}

func TestObservationReadErrorMapping(t *testing.T) {
	t.Parallel()
	const malformedConfig = ".gaori/invalid-config.yaml"
	const corruptStatus = ".gaori/runs/standalone/20260801T000000/unit.status.json"
	for _, tc := range []struct {
		name          string
		args          []string
		file, content string
		symlink       bool
		exit          int
		code          string
	}{
		{"default config", []string{"config", "check"}, "", "", false, 2, "config_not_found"},
		{"explicit config", []string{"--config", "secret-name", "config", "check"}, "", "", false, 2, "config_path_not_found"},
		{"default insights config", []string{"runs", "stats", "unit"}, "", "", false, 2, "config_not_found"},
		{"explicit insights config", []string{"runs", "estimate", "unit", "--elapsed-ms", "1", "--config", "secret-name"}, "", "", false, 2, "config_path_not_found"},
		{"invalid config", []string{"--config", malformedConfig, "config", "check"}, malformedConfig, "version: bad", false, 2, "config_invalid"},
		{"invalid insights config", []string{"--config", malformedConfig, "runs", "stats", "unit"}, malformedConfig, "version: bad", false, 2, "config_invalid"},
		{"invalid stored rule", []string{"config", "check"}, ".gaori/tester/rules/bad.yaml", "rule: [", false, 2, "config_invalid"},
		{"missing sample", []string{"config", "check", "--sample", "secret-name"}, "", "", false, 2, "input_unreadable"},
		{"missing detect input", []string{"parsers", "detect", "secret-name"}, "", "", false, 2, "input_unreadable"},
		{"missing summary", []string{"excerpt", "--summary", "secret-name", "F001"}, "", "", false, 2, "input_unreadable"},
		{"nonregular summary", []string{"excerpt", "--summary", ".", "F001"}, "", "", false, 2, "input_unreadable"},
		{"malformed summary", []string{"excerpt", "--summary", "bad.json", "F001"}, "bad.json", "{", false, 2, "input_unreadable"},
		{"null summary", []string{"excerpt", "--summary", "bad.json", "F001"}, "bad.json", "null", false, 2, "input_unreadable"},
		{"oversized summary", []string{"excerpt", "--summary", "large.json", "F001"}, "large.json", strings.Repeat(" ", 65536) + "{}", false, 2, "input_unreadable"},
		{"unknown summary failure", []string{"excerpt", "--summary", "summary.json", "F001"}, "summary.json", "{}", false, 2, "invalid_arguments"},
		{"unsafe excerpt reference", []string{"excerpt", "--summary", "summary.json", "F001"}, "summary.json", `{"failures":[{"id":"F001","excerpt":"../secret-name"}]}`, false, 3, "artifact_integrity_error"},
		{"unconfigured command", []string{"runs", "stats", "secret-name"}, "", "", false, 2, "invalid_arguments"},
		{"corrupt history", []string{"runs", "stats", "unit"}, corruptStatus, "{}", true, 3, "artifact_integrity_error"},
		{"corrupt listing", []string{"runs", "list"}, corruptStatus, "{}", false, 3, "artifact_integrity_error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := t.TempDir()
			if tc.code != "config_not_found" {
				writeRunsInsightConfig(t, repo)
			}
			if tc.file != "" {
				filename := filepath.Join(repo, tc.file)
				if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
					t.Fatal(err)
				}
				if tc.symlink {
					outside := filepath.Join(t.TempDir(), "outside.json")
					if err := os.WriteFile(outside, []byte(tc.content), 0o644); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(outside, filename); err != nil {
						t.Skipf("symlink unsupported: %v", err)
					}
				} else if err := os.WriteFile(filename, []byte(tc.content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			exit, stdout, stderr := runMain(t, append([]string{"--repo", repo, "--json"}, tc.args...)...)
			if exit != tc.exit || stderr == "" {
				t.Fatalf("exit=%d stdout=%q stderr=%q", exit, stdout, stderr)
			}
			requireObservationErrorJSON(t, []byte(stdout), tc.code)
		})
	}
	t.Run("corrupt regular history skipped", func(t *testing.T) {
		repo := t.TempDir()
		writeRunsInsightConfig(t, repo)
		filename := filepath.Join(repo, corruptStatus)
		if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
		exit, stdout, stderr := runMain(t, "--repo", repo, "--json", "runs", "stats", "unit")
		if exit != 0 || stderr != "" {
			t.Fatalf("exit=%d stdout=%q stderr=%q", exit, stdout, stderr)
		}
		var stats struct {
			SkippedRuns int `json:"skipped_runs"`
		}
		if err := json.Unmarshal(requireObservationJSON(t, []byte(stdout), "gaori.runs-stats/v1")["data"], &stats); err != nil {
			t.Fatal(err)
		}
		if stats.SkippedRuns != 1 {
			t.Fatalf("skipped_runs=%d, want 1", stats.SkippedRuns)
		}
	})
}

func TestIsSafeExcerptReference(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		reference string
		want      bool
	}{
		{"excerpts/F001.log", true},
		{"excerpts/unit-F001.log", true},
		{"excerpts/a_b-c-F001.log", true},
		{"excerpts/sub/F001.log", false},
		{"excerpts/../F001.log", false},
		{"excerpts/.", false},
		{"excerpts/..", false},
		{"excerpts/", false},
		{`excerpts/a\b.log`, false},
		{"excerpts/a:b.log", false},
		{"foo/F001.log", false},
		{"/tmp/F001.log", false},
		{"", false},
	} {
		if got := isSafeExcerptReference(tc.reference); got != tc.want {
			t.Errorf("isSafeExcerptReference(%q) = %v, want %v", tc.reference, got, tc.want)
		}
	}
}

func TestPrepareAndWriteExcerptsNamespacingAndValidation(t *testing.T) {
	t.Parallel()
	redactor, err := safety.NewRedactor([]model.RedactionPattern{{
		Name: "cmd", Regex: "secret", Replace: "<redacted>",
	}})
	if err != nil {
		t.Fatal(err)
	}
	snapshot := rawevidence.Snapshot{Text: "token=secret failure\n", TotalBytes: 21}
	makeFailures := func() []model.Failure {
		return []model.Failure{{ID: "F001", RawSpan: model.RawSpan{StartByte: 0, EndByte: len(snapshot.Text)}}}
	}

	t.Run("standalone keeps excerpts/F001.log", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		paths, err := artifacts.PreparePaths(repo, "", "", "unit")
		if err != nil {
			t.Fatal(err)
		}
		failures := makeFailures()
		contents, err := prepareExcerpts(redactor, nil, snapshot, "", failures)
		if err != nil {
			t.Fatal(err)
		}
		if failures[0].Excerpt != "excerpts/F001.log" {
			t.Fatalf("standalone excerpt = %q, want excerpts/F001.log", failures[0].Excerpt)
		}
		manifest, err := writeExcerpts(paths, failures, contents)
		if err != nil {
			t.Fatal(err)
		}
		if manifest["F001"].Reference != "excerpts/F001.log" {
			t.Fatalf("manifest ref = %q", manifest["F001"].Reference)
		}
		if _, err := os.Stat(filepath.Join(paths.ExcerptsDir, "F001.log")); err != nil {
			t.Fatalf("expected standalone excerpt file: %v", err)
		}
	})

	t.Run("scoped uses unredacted literal command id", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		const rawCommandID = "cmd_secret_unit"
		paths, err := artifacts.PreparePaths(repo, "", "slot", rawCommandID)
		if err != nil {
			t.Fatal(err)
		}
		summary := model.Summary{
			CommandID: rawCommandID,
			Failures:  makeFailures(),
		}
		redactSummary(&summary, redactor, nil)
		if summary.CommandID == rawCommandID {
			t.Fatalf("expected summary.CommandID to be redacted, got %q", summary.CommandID)
		}
		contents, err := prepareExcerpts(redactor, nil, snapshot, rawCommandID, summary.Failures)
		if err != nil {
			t.Fatal(err)
		}
		wantRef := "excerpts/" + rawCommandID + "-F001.log"
		if summary.Failures[0].Excerpt != wantRef {
			t.Fatalf("scoped excerpt = %q, want %q", summary.Failures[0].Excerpt, wantRef)
		}
		manifest, err := writeExcerpts(paths, summary.Failures, contents)
		if err != nil {
			t.Fatal(err)
		}
		if manifest["F001"].Reference != wantRef {
			t.Fatalf("manifest ref = %q, want %q", manifest["F001"].Reference, wantRef)
		}
		if _, err := os.Stat(filepath.Join(paths.ExcerptsDir, rawCommandID+"-F001.log")); err != nil {
			t.Fatalf("expected scoped excerpt file %s: %v", wantRef, err)
		}
	})

	t.Run("writeExcerpts rejects invalid failure.Excerpt before writing", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		paths, err := artifacts.PreparePaths(repo, "", "slot", "unit")
		if err != nil {
			t.Fatal(err)
		}
		failures := []model.Failure{{ID: "F001", Excerpt: "excerpts/sub/F001.log"}}
		if _, err := writeExcerpts(paths, failures, []string{"body"}); err == nil || model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
			t.Fatalf("expected artifact error for nested excerpt reference, got %v", err)
		}
		entries, err := os.ReadDir(paths.ExcerptsDir)
		if err != nil || len(entries) != 0 {
			t.Fatalf("expected no written files, entries=%v err=%v", entries, err)
		}
	})
}
