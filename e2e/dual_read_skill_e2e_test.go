package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irootkernel/gaori/internal/artifacts"
	"github.com/irootkernel/gaori/internal/insights"
)

const (
	executionReadSkill = "skills/use-gaori/references/read-json.md"
	statusReadSkill    = "skills/use-gaori-status/SKILL.md"
)

type skillReadFormat struct {
	envelope, flat string
}

func readSkillFormats(t *testing.T, root, file string) map[string]skillReadFormat {
	t.Helper()
	text := readAwaitDocument(t, root, file)
	for _, clause := range []string{"intersection of its `read_schemas` and this command table", "without `read_schemas` admits no envelopes",
		"exact admitted top-level `schema` value", "`schema` key alone does not select", "exact `gaori.error/v1`", "actual exit code",
		"undeclared, wrong-command, unknown-major, or malformed", "MCP tool outputs", "outside I4", "`run --json`", "`summarize --json`", "`rules`", "`clean`"} {
		if !strings.Contains(text, clause) {
			t.Errorf("%s missing clause %q", file, clause)
		}
	}
	formats := make(map[string]skillReadFormat)
	for line := range strings.SplitSeq(text, "\n") {
		if !strings.HasPrefix(line, "| `") {
			continue
		}
		columns := strings.Split(strings.Trim(line, "|"), "|")
		if len(columns) != 3 {
			t.Fatalf("%s invalid format row %q", file, line)
		}
		command := strings.ReplaceAll(strings.TrimSpace(columns[0]), "`", "")
		if _, exists := formats[command]; exists {
			t.Fatalf("%s duplicate format for %s", file, command)
		}
		flat := strings.TrimSpace(columns[2])
		if strings.HasPrefix(flat, "Unversioned top level") {
			flat = ""
		}
		formats[command] = skillReadFormat{envelope: strings.Trim(strings.TrimSpace(columns[1]), "`"), flat: strings.Trim(flat, "`")}
	}
	return formats
}

type skillReadDeclaration struct {
	Command string `json:"command"`
	Schema  string `json:"schema"`
}

type skillReadHandshake struct {
	Version     string                 `json:"version"`
	ReadSchemas []skillReadDeclaration `json:"read_schemas"`
}

// decodeSkillFixture exercises documented routing for real and pre-cutover CLI documents.
func decodeSkillFixture(command string, format skillReadFormat, handshake skillReadHandshake, stdout []byte, exit int) (string, json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(stdout, &fields); err != nil || fields == nil {
		return "", nil, fmt.Errorf("invalid stdout object: %s", stdout)
	}
	var schema string
	if raw, ok := fields["schema"]; ok {
		if err := json.Unmarshal(raw, &schema); err != nil || schema == "" {
			return "", nil, fmt.Errorf("invalid schema value %s", raw)
		}
	}
	wireCommand := command
	if strings.HasPrefix(wireCommand, "excerpt") {
		wireCommand = "excerpt"
	}
	admitted := false
	for _, declared := range handshake.ReadSchemas {
		if declared.Command == wireCommand && declared.Schema == format.envelope {
			admitted = true
			break
		}
	}
	versionMatches := string(fields["tool_version"]) == fmt.Sprintf("%q", handshake.Version)
	if exit != 0 && admitted && schema == "gaori.error/v1" && versionMatches {
		var body struct {
			Code      string `json:"code"`
			Retryable *bool  `json:"retryable"`
		}
		if err := json.Unmarshal(fields["error"], &body); err == nil && body.Code != "" && body.Retryable != nil {
			return "error", fields["error"], nil
		}
	}
	if exit == 0 && admitted && schema == format.envelope && versionMatches {
		var source struct {
			Revision string `json:"revision"`
		}
		if err := json.Unmarshal(fields["source"], &source); err == nil && bytes.HasPrefix(fields["data"], []byte{'{'}) &&
			source.Revision == artifacts.ObservationRevision(fields["data"], fields["page"]) {
			if format.flat != "" && format.flat != "Envelope only" {
				var data struct {
					Schema string `json:"schema"`
				}
				if err := json.Unmarshal(fields["data"], &data); err != nil || data.Schema != format.flat {
					return "", nil, fmt.Errorf("invalid inner schema for %s", command)
				}
			}
			if command == "runs list" {
				var page map[string]json.RawMessage
				var nextCursor *string
				if err := json.Unmarshal(fields["page"], &page); err != nil || json.Unmarshal(page["next_cursor"], &nextCursor) != nil {
					return "", nil, fmt.Errorf("invalid list page")
				}
			} else if _, present := fields["page"]; present {
				return "", nil, fmt.Errorf("unexpected page")
			}
			return "envelope", fields["data"], nil
		}
	}
	if exit == 0 && format.flat != "Envelope only" && schema == format.flat {
		return "flat", bytes.TrimSpace(stdout), nil
	}
	return "", nil, fmt.Errorf("cannot decode %s schema %q at exit %d", command, schema, exit)
}

func TestBinaryDualReadSkillFixtures(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	formats := readSkillFormats(t, root, executionReadSkill)
	maps.Copy(formats, readSkillFormats(t, root, statusReadSkill))
	bin := buildBinary(t, root)
	repo := t.TempDir()
	configDir := filepath.Join(repo, ".gaori")
	if err := os.Mkdir(configDir, 0o755); err != nil {
		t.Fatal(err)
	}
	config := `version: 2
commands:
  unit:
    command: ["sh", "-c", "sleep 0.05"]
    tags: [unit]
    parser: generic
    timeout_sec: 10
  fail:
    command: ["sh", "-c", "echo 'TypeError: fixture failure'; echo 'src/app.go:12'; exit 1"]
    tags: [unit]
    parser: generic
    timeout_sec: 10
`
	if err := os.WriteFile(filepath.Join(configDir, "tester.yaml"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	invoke := func(exit int, args ...string) []byte {
		t.Helper()
		return invokeObservationBinary(t, bin, repo, exit, append([]string{"--json"}, args...)...)
	}
	var stage2 skillReadHandshake
	if err := json.Unmarshal(invoke(0, "version"), &stage2); err != nil || len(stage2.ReadSchemas) != 9 {
		t.Fatalf("cutover handshake: %+v, %v", stage2, err)
	}
	stage1 := skillReadHandshake{Version: "v0.1.21", ReadSchemas: []skillReadDeclaration{
		{Command: "excerpt", Schema: "gaori.excerpt/v1"},
		{Command: "runs show", Schema: "gaori.runs-show/v1"},
	}}
	withoutHandshake := skillReadHandshake{Version: "v0.1.20"}
	for range 5 {
		invoke(0, "run", "unit")
	}
	var failed binaryRunResult
	if err := json.Unmarshal(invoke(1, "run", "fail"), &failed); err != nil || failed.Failures == 0 {
		t.Fatalf("failed run fixture: %+v, %v", failed, err)
	}
	nativeID := filepath.Base(filepath.Dir(failed.StatusJSON))
	assertDecode := func(command, want string, handshake skillReadHandshake, raw []byte, exit int) json.RawMessage {
		t.Helper()
		branch, payload, err := decodeSkillFixture(command, formats[command], handshake, raw, exit)
		if err != nil || branch != want {
			t.Fatalf("%s branch %q, want %q: %v", command, branch, want, err)
		}
		return payload
	}
	show := invoke(0, "runs", "show", nativeID)
	showData := assertDecode("runs show", "envelope", stage2, show, 0)
	var observed struct {
		AttemptID string `json:"attempt_id"`
		Failures  []struct {
			ID string `json:"id"`
		} `json:"failures"`
	}
	if err := json.Unmarshal(showData, &observed); err != nil || observed.AttemptID == "" || len(observed.Failures) == 0 {
		t.Fatalf("show fixture: %s, %v", showData, err)
	}
	failureID := observed.Failures[0].ID
	runExcerpt := invoke(0, "excerpt", "--attempt-id", observed.AttemptID, nativeID, failureID)
	if data := assertDecode("excerpt (run-addressed)", "envelope", stage2, runExcerpt, 0); !bytes.Contains(data, []byte(`"digest_status":"verified"`)) {
		t.Fatalf("run-addressed excerpt: %s", data)
	}
	badRun := invoke(2, "runs", "show", "invalid")
	if data := assertDecode("runs show", "error", stage2, badRun, 2); string(data) != `{"code":"invalid_arguments","retryable":false}` {
		t.Fatalf("typed error: %s", data)
	}
	enveloped := map[string][]byte{
		"config check":      invoke(0, "config", "check"),
		"runs list":         invoke(0, "runs", "list"),
		"excerpt --summary": invoke(0, "excerpt", "--summary", failed.SummaryJSON, failureID),
		"parsers list":      invoke(0, "parsers", "list"),
		"parsers detect":    invoke(0, "parsers", "detect", failed.RawLog),
		"parsers catalog":   invoke(0, "parsers", "catalog"),
		"runs stats":        invoke(0, "runs", "stats", "unit"),
		"runs estimate":     invoke(0, "runs", "estimate", "unit", "--elapsed-ms", "1"),
	}
	flat := map[string][]byte{
		"config check":      []byte(`{"config_path":".gaori/tester.yaml","schema_version":2,"command_count":0,"rule_count":0,"active_rule_count":0,"disabled_rule_count":0,"commands":[]}`),
		"runs list":         []byte(`{"runs":[],"skipped_runs":0}`),
		"excerpt --summary": []byte(`{"content":"fixture failure","excerpt_path":"excerpts/F001.log","failure_id":"F001"}`),
		"parsers list":      []byte(`{"parsers":["generic"]}`),
		"parsers detect":    []byte(`{"parsers":[{"parser":"generic","failures":0,"indicates":false}],"recognized":0,"scanned_bytes":5,"total_bytes":5,"truncated":false}`),
		"parsers catalog":   []byte(`{"schema_version":"gaori-parser-catalog.v1","parsers":[]}`),
		"runs stats":        []byte(`{"schema":"gaori-command-stats.v1","command_id":"unit","observed_terminal_count":0,"availability":"no_matching_samples"}`),
		"runs estimate":     []byte(`{"schema":"gaori-command-estimate.v1","command_id":"unit","elapsed_ms":1,"successful_sample_count":0,"availability":"insufficient_samples"}`),
	}
	for command, output := range flat {
		for _, handshake := range []skillReadHandshake{stage1, withoutHandshake} {
			got := assertDecode(command, "flat", handshake, output, 0)
			if !bytes.Equal(got, output) {
				t.Errorf("%s changed legacy payload: %s", command, got)
			}
		}
	}
	for command, output := range enveloped {
		enveloped[command] = assertDecode(command, "envelope", stage2, output, 0)
	}
	for command, expected := range map[string]string{
		"config check":      `"schema_version":2`,
		"parsers catalog":   `"schema_version":"gaori-parser-catalog.v1"`,
		"excerpt --summary": `"excerpt_path":"excerpts/`,
		"runs list":         `"runs":[`,
		"parsers list":      `"parsers":[`,
		"parsers detect":    `"truncated":false`,
	} {
		if !bytes.Contains(enveloped[command], []byte(expected)) {
			t.Errorf("%s data did not contain %s: %s", command, expected, enveloped[command])
		}
	}
	var stats insights.CommandStats
	var estimate insights.Estimate
	if err := json.Unmarshal(enveloped["runs stats"], &stats); err != nil || stats.Schema != "gaori-command-stats.v1" || stats.ObservedTerminalCount != 5 {
		t.Fatalf("real enveloped stats: %+v, %v", stats, err)
	}
	if err := json.Unmarshal(enveloped["runs estimate"], &estimate); err != nil || estimate.Schema != "gaori-command-estimate.v1" || estimate.SuccessfulSampleCount != 5 || estimate.Availability != insights.Available {
		t.Fatalf("real enveloped estimate: %+v, %v", estimate, err)
	}
	wrap := func(schema string, data, page json.RawMessage) []byte {
		t.Helper()
		fields := map[string]any{"schema": schema, "tool_version": stage2.Version,
			"source": map[string]string{"revision": artifacts.ObservationRevision(data, page)}, "data": data}
		if page != nil {
			fields["page"] = page
		}
		output, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		return output
	}
	for _, tc := range []struct {
		command   string
		handshake skillReadHandshake
		output    []byte
	}{
		{"runs stats", stage2, wrap("gaori.runs-stats/v2", bytes.TrimSpace(flat["runs stats"]), nil)},
		{"runs stats", stage2, wrap("gaori.runs-estimate/v1", bytes.TrimSpace(flat["runs stats"]), nil)},
		{"runs stats", stage2, wrap("gaori.runs-stats/v1", flat["runs estimate"], nil)},
		{"runs stats", stage2, []byte(`{"schema":"gaori.runs-stats/v1","tool_version":"v0.2.0","data":null}`)},
		{"runs stats", skillReadHandshake{Version: stage2.Version, ReadSchemas: stage1.ReadSchemas}, wrap("gaori.runs-stats/v1", bytes.TrimSpace(flat["runs stats"]), nil)},
		{"runs list", stage2, wrap("gaori.runs-list/v1", bytes.TrimSpace(flat["runs list"]), json.RawMessage(`{"next_cursor":false}`))},
		{"runs show", skillReadHandshake{Version: stage2.Version}, show},
		{"runs show", stage2, showData},
		{"excerpt (run-addressed)", stage1, flat["excerpt --summary"]},
	} {
		if _, _, err := decodeSkillFixture(tc.command, formats[tc.command], tc.handshake, tc.output, 0); err == nil {
			t.Errorf("%s accepted invalid response %s", tc.command, tc.output)
		}
	}
}
