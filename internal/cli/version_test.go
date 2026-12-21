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
)

func TestVersionHumanOutput(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := Main([]string{"--version"}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("exitCode = %d, want 0", exitCode)
	}
	if got, want := stdout.String(), "gaori v0.1.20\n"; got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestVersionShortcutWithProtectedCommands(t *testing.T) {
	repo := t.TempDir()
	writeRunsInsightConfig(t, repo)
	writeRunsListStatus(t, repo, "20260801T000000", "unit", []string{"unit"}, "passed", 0)
	for _, args := range [][]string{{"run", "unit", "--version"}, {"clean", "--all", "--version"}} {
		exit, stdout, stderr := runMain(t, append([]string{"--repo", repo}, args...)...)
		if exit != 0 || stdout != "gaori v0.1.20\n" || stderr != "" {
			t.Fatalf("%v exit=%d stdout=%q stderr=%q", args, exit, stdout, stderr)
		}
	}
	if _, err := os.Stat(filepath.Join(repo, "must-not-run")); !os.IsNotExist(err) {
		t.Fatalf("version shortcut executed configured command: %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(repo, ".gaori", "runs", "standalone"))
	if err != nil || len(entries) != 1 || entries[0].Name() != "20260801T000000" {
		t.Fatalf("version shortcut mutated evidence: %v (%v)", entries, err)
	}
}

func TestVersionJSONOutput(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	info := BuildInfo{Name: "gaori", Version: "1.2.3", Commit: "abc123", BuildDate: "2026-01-01T00:00:00Z"}

	exitCode := Run([]string{"version", "--json"}, &stdout, &stderr, info)
	if exitCode != 0 {
		t.Fatalf("exitCode = %d, want 0", exitCode)
	}

	payload := requireJSONFields(t, stdout.Bytes(), "name", "version", "capabilities", "read_schemas", "errors")
	if string(payload["name"]) != `"gaori"` || string(payload["version"]) != `"v1.2.3"` || string(payload["capabilities"]) != `["context_refs"]` {
		t.Fatalf("unexpected version handshake: %s", &stdout)
	}
	var schemas []json.RawMessage
	wantSchemas := []struct {
		command, schema, target string
		remote                  bool
		flags, effects          string
	}{
		{"config check", "gaori.config-check/v1", "repo", true, `["--config","--sample"]`, ""},
		{"excerpt", "gaori.excerpt/v1", "repo", true, `["--summary"]`, `["lock"]`},
		{"parsers catalog", "gaori.parsers-catalog/v1", "none", true, "", ""},
		{"parsers detect", "gaori.parsers-detect/v1", "repo", false, "", ""},
		{"parsers list", "gaori.parsers-list/v1", "none", true, "", ""},
		{"runs estimate", "gaori.runs-estimate/v1", "repo", true, `["--config"]`, ""},
		{"runs list", "gaori.runs-list/v1", "repo", true, "", `["lock"]`},
		{"runs show", "gaori.runs-show/v1", "repo", true, "", `["lock"]`},
		{"runs stats", "gaori.runs-stats/v1", "repo", true, `["--config"]`, ""},
	}
	if err := json.Unmarshal(payload["read_schemas"], &schemas); err != nil || len(schemas) != len(wantSchemas) {
		t.Fatalf("unexpected read_schemas: %s (%v)", payload["read_schemas"], err)
	}
	for i, expected := range wantSchemas {
		keys := []string{"command", "schema", "target", "remote"}
		if expected.flags != "" {
			keys = append(keys, "local_flags")
		}
		if expected.effects != "" {
			keys = append(keys, "local_effects")
		}
		fields := requireJSONFields(t, schemas[i], keys...)
		if string(fields["command"]) != strconv.Quote(expected.command) || string(fields["schema"]) != strconv.Quote(expected.schema) ||
			string(fields["target"]) != strconv.Quote(expected.target) || string(fields["remote"]) != strconv.FormatBool(expected.remote) ||
			string(fields["local_flags"]) != expected.flags || string(fields["local_effects"]) != expected.effects {
			t.Fatalf("unexpected read declaration: %s", schemas[i])
		}
	}
	want := []observationErrorEntry{
		{"artifact_integrity_error", 3, "operator_repair", false},
		{"attempt_mismatch", 3, "refresh", false},
		{"config_invalid", 2, "operator_repair", false},
		{"config_not_found", 2, "empty", false},
		{"config_path_not_found", 2, "fix_request", false},
		{"cursor_invalid", 2, "refresh", false},
		{"excerpt_unverified_legacy", 3, "target_incompatible", false},
		{"failure_not_found", 3, "target_missing", false},
		{"input_unreadable", 2, "fix_request", false},
		{"internal_error", 4, "operator_repair", false},
		{"invalid_arguments", 2, "fix_request", false},
		{"publish_in_progress", 3, "retry", true},
		{"run_not_finished", 3, "unavailable", false},
		{"run_not_found", 3, "target_missing", false},
	}
	var entries []json.RawMessage
	if err := json.Unmarshal(payload["errors"], &entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(want) {
		t.Fatalf("errors length = %d, want %d", len(entries), len(want))
	}
	for i, entry := range entries {
		fields := requireJSONFields(t, entry, "code", "exit_code", "action_class", "retryable")
		expected := want[i]
		if string(fields["code"]) != strconv.Quote(expected.Code) || string(fields["exit_code"]) != strconv.Itoa(expected.ExitCode) ||
			string(fields["action_class"]) != strconv.Quote(expected.ActionClass) || string(fields["retryable"]) != strconv.FormatBool(expected.Retryable) {
			t.Fatalf("errors[%d] = %s, want %+v", i, entry, expected)
		}
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestVersionPrefixesAndJSONFields(t *testing.T) {
	const commit = "1234567890abcdef1234567890abcdef12345678"
	for _, version := range []string{"1.2.3", "v1.2.3", "1.2.3-dev.1234567890ab", "v1.2.3-dev.1234567890ab"} {
		for _, args := range [][]string{{"version"}, {"--version"}, {"version", "--json"}, {"--version", "--json"}} {
			t.Run(version+"/"+strings.Join(args, " "), func(t *testing.T) {
				var stdout, stderr bytes.Buffer
				info := BuildInfo{Name: "gaori", Version: version, Commit: commit}
				if code := Run(args, &stdout, &stderr, info); code != 0 || stderr.Len() != 0 {
					t.Fatalf("exit=%d stderr=%s", code, stderr.String())
				}
				want := "v" + strings.TrimPrefix(version, "v")
				if args[len(args)-1] == "--json" {
					payload := requireJSONFields(t, stdout.Bytes(), "name", "version", "capabilities", "read_schemas", "errors")
					if string(payload["name"]) != `"gaori"` || string(payload["version"]) != strconv.Quote(want) || string(payload["capabilities"]) != `["context_refs"]` {
						t.Fatalf("unexpected identity: %s", &stdout)
					}
				} else if stdout.String() != "gaori "+want+"\n" {
					t.Fatalf("unexpected human version: %q", stdout.String())
				}
			})
		}
	}
}

func TestVersionReadSchemaEntryKeys(t *testing.T) {
	for _, test := range []struct {
		name         string
		localFlags   []string
		localEffects []string
	}{
		{name: "omitted"},
		{name: "empty", localFlags: []string{}, localEffects: []string{}},
		{name: "present", localFlags: []string{"--summary"}, localEffects: []string{"lock"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			data, err := json.Marshal(readSchemaEntry{
				Command:      "excerpt",
				Schema:       "gaori.excerpt/v1",
				Target:       "repo",
				Remote:       true,
				LocalFlags:   test.localFlags,
				LocalEffects: test.localEffects,
			})
			if err != nil {
				t.Fatal(err)
			}
			keys := []string{"command", "schema", "target", "remote"}
			if test.name == "present" {
				keys = append(keys, "local_flags", "local_effects")
			}
			fields := requireJSONFields(t, data, keys...)
			if string(fields["command"]) != `"excerpt"` || string(fields["schema"]) != `"gaori.excerpt/v1"` ||
				string(fields["target"]) != `"repo"` || string(fields["remote"]) != `true` {
				t.Fatalf("unexpected schema entry: %s", data)
			}
			if test.name == "present" && (string(fields["local_flags"]) != `["--summary"]` || string(fields["local_effects"]) != `["lock"]`) {
				t.Fatalf("unexpected local policy: %s", data)
			}
		})
	}
}

func TestVersionJSONUsageError(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Main([]string{"version", "--json", "extra"}, &stdout, &stderr)
	if code != 2 || stdout.Len() != 0 || stderr.String() != "usage: gaori version [--json]\n" {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, &stdout, &stderr)
	}
}

func requireJSONFields(t *testing.T, data []byte, keys ...string) map[string]json.RawMessage {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatalf("decode JSON object %q: %v", data, err)
	}
	if len(fields) != len(keys) {
		t.Fatalf("expected exactly %v in %s", keys, data)
	}
	for _, key := range keys {
		if _, ok := fields[key]; !ok {
			t.Fatalf("missing %q in %s", key, data)
		}
	}
	return fields
}

func TestUnsupportedGlobalOptionsFailClosed(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
	}{
		{name: "verbose before command", args: []string{"--verbose", "--version"}},
		{name: "verbose after command", args: []string{"run", "--verbose", "unit", "--version"}},
		{name: "no-color after operand", args: []string{"run", "unit", "--no-color", "--version"}},
		{name: "lane after command", args: []string{"run", "--lane", "unit", "--version"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var stdout bytes.Buffer
			var stderr bytes.Buffer

			exitCode := Main(test.args, &stdout, &stderr)
			if exitCode != 2 {
				t.Fatalf("exitCode = %d, want 2", exitCode)
			}
			if stdout.Len() != 0 {
				t.Fatalf("stdout = %q, want empty", stdout.String())
			}
			if !strings.Contains(stderr.String(), "flag provided but not defined") {
				t.Fatalf("stderr = %q, want unsupported-option diagnostic", stderr.String())
			}
		})
	}
}
