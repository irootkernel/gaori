//go:build !integration

package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"testing"
)

func TestObservationEnvelope(t *testing.T) {
	info := BuildInfo{Name: "gaori", Version: "v1.2.3"}
	const schema = "gaori.runs-list/v1"
	const message = "<data> & details"
	data := map[string]string{"message": message}
	cursor := "<next> & more"
	seenRevisions := make(map[string]bool)
	for _, test := range []struct {
		name string
		page *observationPage
	}{
		{name: "omitted"},
		{name: "last page", page: &observationPage{}},
		{name: "next page", page: &observationPage{NextCursor: &cursor}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var stdout, repeated bytes.Buffer
			for _, out := range []*bytes.Buffer{&stdout, &repeated} {
				if err := writeObservationEnvelope(out, info, schema, data, test.page); err != nil {
					t.Fatal(err)
				}
			}
			if !bytes.Equal(stdout.Bytes(), repeated.Bytes()) || !bytes.HasSuffix(stdout.Bytes(), []byte("\n")) {
				t.Fatalf("expected stable newline-terminated envelope, got %q and %q", &stdout, &repeated)
			}

			keys := []string{"schema", "tool_version", "source", "data"}
			if test.page != nil {
				keys = append(keys, "page")
			}
			fields := requireJSONFields(t, stdout.Bytes(), keys...)
			if string(fields["schema"]) != strconv.Quote(schema) || string(fields["tool_version"]) != `"v1.2.3"` {
				t.Fatalf("unexpected schema or tool version in %s", &stdout)
			}
			dataFields := requireJSONFields(t, fields["data"], "message")
			var gotMessage string
			if err := json.Unmarshal(dataFields["message"], &gotMessage); err != nil || gotMessage != message {
				t.Fatalf("message = %q, error = %v", gotMessage, err)
			}

			// Hash the raw value slices taken from stdout, including JSON escaping.
			revisionBytes := fields["data"]
			if test.page != nil {
				pageFields := requireJSONFields(t, fields["page"], "next_cursor")
				var gotCursor *string
				if err := json.Unmarshal(pageFields["next_cursor"], &gotCursor); err != nil {
					t.Fatal(err)
				}
				if test.page.NextCursor == nil {
					if gotCursor != nil {
						t.Fatalf("next_cursor = %q, want null", *gotCursor)
					}
				} else if gotCursor == nil || *gotCursor != cursor {
					t.Fatalf("next_cursor = %s, want %q", pageFields["next_cursor"], cursor)
				}
				revisionBytes = bytes.Join([][]byte{fields["data"], fields["page"]}, []byte("\n"))
			}
			want := fmt.Sprintf("sha256:%x", sha256.Sum256(revisionBytes))
			source := requireJSONFields(t, fields["source"], "revision")
			if string(source["revision"]) != strconv.Quote(want) || seenRevisions[want] {
				t.Fatalf("expected a distinct revision %s for these emitted bytes, got %s", want, source["revision"])
			}
			seenRevisions[want] = true
		})
	}
}

func TestObservationError(t *testing.T) {
	info := BuildInfo{Name: "gaori", Version: "v1.2.3"}
	var handshake bytes.Buffer
	writeVersion(&handshake, info, true)
	fields := requireJSONFields(t, handshake.Bytes(), "name", "version", "capabilities", "read_schemas", "errors")
	var entries []observationErrorEntry
	if err := json.Unmarshal(fields["errors"], &entries); err != nil {
		t.Fatal(err)
	}
	const diagnostic = "secret-token in /private/fixture/path"
	assertError := func(t *testing.T, code, wantCode string, wantRetryable bool, wantExit int) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if exit := writeObservationError(&stdout, &stderr, info, code, errors.New(diagnostic)); exit != wantExit {
			t.Fatalf("exit = %d, want %d", exit, wantExit)
		}
		if stderr.String() != diagnostic+"\n" {
			t.Fatalf("unexpected diagnostic: %q", &stderr)
		}
		envelope := requireJSONFields(t, stdout.Bytes(), "schema", "tool_version", "error")
		if string(envelope["schema"]) != `"gaori.error/v1"` || !bytes.Equal(envelope["tool_version"], fields["version"]) {
			t.Fatalf("unexpected error envelope: %s", &stdout)
		}
		body := requireJSONFields(t, envelope["error"], "code", "retryable")
		if string(body["code"]) != strconv.Quote(wantCode) || string(body["retryable"]) != strconv.FormatBool(wantRetryable) {
			t.Fatalf("unexpected error body: %s", envelope["error"])
		}
	}
	for _, entry := range entries {
		t.Run(entry.Code, func(t *testing.T) {
			assertError(t, entry.Code, entry.Code, entry.Retryable, entry.ExitCode)
		})
	}
	t.Run("unknown code", func(t *testing.T) {
		assertError(t, diagnostic, "internal_error", false, 4)
	})
}
