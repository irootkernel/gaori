package cli

import (
	"encoding/json"
	"io"

	"github.com/irootkernel/gaori/internal/artifacts"
)

//nolint:unused // OBSRV-004 connects the first observation readers.
type (
	observationEnvelope struct {
		Schema      string            `json:"schema"`
		ToolVersion string            `json:"tool_version"`
		Source      observationSource `json:"source"`
		Data        json.RawMessage   `json:"data"`
		Page        json.RawMessage   `json:"page,omitempty"`
	}

	observationSource struct {
		Revision string `json:"revision"`
	}

	observationPage struct {
		NextCursor *string `json:"next_cursor"`
	}

	observationErrorEnvelope struct {
		Schema      string               `json:"schema"`
		ToolVersion string               `json:"tool_version"`
		Error       observationErrorBody `json:"error"`
	}

	observationErrorBody struct {
		Code      string `json:"code"`
		Retryable bool   `json:"retryable"`
	}
)

type observationErrorEntry struct {
	Code        string `json:"code"`
	ExitCode    int    `json:"exit_code"`
	ActionClass string `json:"action_class"`
	Retryable   bool   `json:"retryable"`
}

// Keep this table in code order for the version handshake.
var observationErrorTable = [14]observationErrorEntry{
	{Code: "artifact_integrity_error", ExitCode: 3, ActionClass: "operator_repair"},
	{Code: "attempt_mismatch", ExitCode: 3, ActionClass: "refresh"},
	{Code: "config_invalid", ExitCode: 2, ActionClass: "operator_repair"},
	{Code: "config_not_found", ExitCode: 2, ActionClass: "empty"},
	{Code: "config_path_not_found", ExitCode: 2, ActionClass: "fix_request"},
	{Code: "cursor_invalid", ExitCode: 2, ActionClass: "refresh"},
	{Code: "excerpt_unverified_legacy", ExitCode: 3, ActionClass: "target_incompatible"},
	{Code: "failure_not_found", ExitCode: 3, ActionClass: "target_missing"},
	{Code: "input_unreadable", ExitCode: 2, ActionClass: "fix_request"},
	{Code: "internal_error", ExitCode: 4, ActionClass: "operator_repair"},
	{Code: "invalid_arguments", ExitCode: 2, ActionClass: "fix_request"},
	{Code: "publish_in_progress", ExitCode: 3, ActionClass: "retry", Retryable: true},
	{Code: "run_not_finished", ExitCode: 3, ActionClass: "unavailable"},
	{Code: "run_not_found", ExitCode: 3, ActionClass: "target_missing"},
}

//nolint:unused // OBSRV-004 connects the first observation readers.
func writeObservationEnvelope(w io.Writer, info BuildInfo, schema string, data any, page *observationPage) error {
	dataBytes, err := json.Marshal(data)
	if err != nil {
		return err
	}
	envelope := observationEnvelope{
		Schema:      schema,
		ToolVersion: info.displayVersion(),
		Data:        dataBytes,
	}
	revisionBytes := dataBytes
	if page != nil {
		envelope.Page, err = json.Marshal(page)
		if err != nil {
			return err
		}
		revisionBytes = append(append(dataBytes, '\n'), envelope.Page...)
	}
	envelope.Source.Revision = artifacts.SHA256(revisionBytes)
	return json.NewEncoder(w).Encode(envelope)
}

//nolint:unused // OBSRV-004 connects the first observation readers.
func writeObservationError(stdout, stderr io.Writer, info BuildInfo, code string, diagnostic error) int {
	var selected observationErrorEntry
	for _, entry := range observationErrorTable {
		if entry.Code == code {
			selected = entry
			break
		}
		if entry.Code == "internal_error" {
			selected = entry
		}
	}
	if diagnostic != nil {
		writeLine(stderr, diagnostic)
	}
	envelope := observationErrorEnvelope{
		Schema:      "gaori.error/v1",
		ToolVersion: info.displayVersion(),
		Error:       observationErrorBody{Code: selected.Code, Retryable: selected.Retryable},
	}
	if err := json.NewEncoder(stdout).Encode(envelope); err != nil {
		writeLine(stderr, err)
	}
	return selected.ExitCode
}
