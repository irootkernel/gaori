package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/irootkernel/gaori/internal/artifacts"
	"github.com/irootkernel/gaori/internal/model"
)

const (
	runsShowObservationSchema                             = "gaori.runs-show/v1"
	excerptObservationSchema                              = "gaori.excerpt/v1"
	runsShowUsage                                         = "usage: gaori runs show [--attempt-id <uuid>] <native-id>"
	runExcerptUsage                                       = "usage: gaori excerpt [--attempt-id <uuid>] <native-id> <failure-id>"
	observationAttemptMismatch artifacts.ObservationError = "attempt_mismatch"
)

type observationFlags struct {
	operands   []string
	attempt    string
	summary    string
	attemptSet bool
	summarySet bool
}

func parseObservationFlags(command string, args []string) (observationFlags, error) {
	var values observationFlags
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&values.attempt, "attempt-id", "", "expected attempt ID")
	if command == "excerpt" {
		fs.StringVar(&values.summary, "summary", "", "summary path")
	}
	err := fs.Parse(args)
	// Keep the first error while identifying legacy summary options for the
	// version shortcut, which historically takes precedence for that form.
	for parseErr := err; parseErr != nil; parseErr = fs.Parse(args) {
		rest := fs.Args()
		if len(rest) == 0 && len(args) > 0 {
			switch args[len(args)-1] {
			case "-attempt-id", "--attempt-id":
				values.attemptSet = true
			case "-summary", "--summary":
				values.summarySet = command == "excerpt"
			}
		}
		if len(rest) == 0 || len(rest) >= len(args) {
			break
		}
		args = rest
	}
	values.operands = fs.Args()
	fs.Visit(func(option *flag.Flag) {
		switch option.Name {
		case "attempt-id":
			values.attemptSet = true
		case "summary":
			values.summarySet = true
		}
	})
	return values, err
}

func (values observationFlags) legacyExcerpt() bool {
	return values.summarySet && !values.attemptSet && len(values.operands) != 2
}

func isRunAddressedRead(args []string) bool {
	if len(args) >= 2 && args[0] == "runs" && args[1] == "show" {
		return true
	}
	if len(args) > 0 && args[0] == "excerpt" {
		values, _ := parseObservationFlags("excerpt", args[1:])
		return !values.legacyExcerpt()
	}
	return false
}

func writeDispatchError(opts globalOptions, stdout, stderr io.Writer, info BuildInfo, err error) int {
	switch opts.command {
	case "run", "summarize", "rules", "clean", "mcp", "version", "help":
		writeLine(stderr, err)
		return int(model.ExitCodeConfigError)
	default:
		return writeObservationFailureCode(opts, stdout, stderr, info, "invalid_arguments", err)
	}
}

func observationArgumentError(opts globalOptions, values observationFlags, operands int, usage string, parseErr error) error {
	switch {
	case parseErr != nil:
		return fmt.Errorf("%w: %w", artifacts.ObservationInvalidArguments, parseErr)
	case opts.readForbidden:
		return fmt.Errorf("%w: this read supports only the --repo and --json global options", artifacts.ObservationInvalidArguments)
	case values.summarySet || len(values.operands) != operands || values.attemptSet && values.attempt == "":
		return fmt.Errorf("%w: %s", artifacts.ObservationInvalidArguments, usage)
	}
	return nil
}

func loadObservationRun(repoRoot string, values observationFlags) (artifacts.ObservedRun, error) {
	run, err := artifacts.ObserveRun(repoRoot, values.operands[0])
	if err != nil {
		return artifacts.ObservedRun{}, err
	}
	if values.attemptSet && values.attempt != run.AttemptID() {
		return artifacts.ObservedRun{}, observationAttemptMismatch
	}
	return run, nil
}

func writeObservationFailure(opts globalOptions, stdout, stderr io.Writer, info BuildInfo, err error) int {
	var code artifacts.ObservationError
	if !errors.As(err, &code) {
		code = "internal_error"
	}
	return writeObservationFailureCode(opts, stdout, stderr, info, string(code), err)
}

func writeObservationFailureCode(opts globalOptions, stdout, stderr io.Writer, info BuildInfo, code string, err error) int {
	if opts.JSON {
		return writeObservationError(stdout, stderr, info, code, err)
	}
	writeLine(stderr, err)
	return lookupObservationError(code).ExitCode
}

func observationCodeForExit(err error, configError string) string {
	switch model.ErrorCode(model.ExitCodeFor(err)) {
	case model.ExitCodeConfigError:
		return configError
	case model.ExitCodeArtifactError:
		return "artifact_integrity_error"
	default:
		return "internal_error"
	}
}

type runObservationData struct {
	NativeID    string           `json:"native_id"`
	RunRef      string           `json:"run_ref,omitempty"`
	Scope       string           `json:"scope"`
	RunID       *string          `json:"run_id"`
	CommandID   string           `json:"command_id"`
	AttemptID   string           `json:"attempt_id,omitempty"`
	Tags        []string         `json:"tags"`
	Status      *model.RunStatus `json:"status"`
	Liveness    *string          `json:"liveness"`
	StartedAt   time.Time        `json:"started_at"`
	GitRevision string           `json:"git_revision,omitempty"`
	GitDirty    *bool            `json:"git_dirty,omitempty"`
	ContextRefs []string         `json:"context_refs,omitempty"`
	Failures    []model.Failure  `json:"failures"`
}

type terminalObservationData struct {
	runObservationData
	ExitCode            int                   `json:"exit_code"`
	ExtractorStatus     model.ExtractorStatus `json:"extractor_status"`
	EndedAt             time.Time             `json:"ended_at"`
	UpdatedAt           time.Time             `json:"updated_at"`
	DurationMS          *int64                `json:"duration_ms"`
	RedactionConfigured *bool                 `json:"redaction_configured,omitempty"`
	FailureCount        int                   `json:"failure_count"`
	WarningCount        int                   `json:"warning_count"`
	FailuresTruncated   bool                  `json:"failures_truncated"`
	WarningsTruncated   bool                  `json:"warnings_truncated"`
}

type markerObservationData struct {
	runObservationData
	Mode       model.RunMode `json:"mode"`
	TimeoutSec int           `json:"timeout_sec"`
}

func runsShowData(run artifacts.ObservedRun) any {
	runRef, _ := artifacts.SelfRunRef(run.NativeID)
	base := runObservationData{
		NativeID: run.NativeID, RunRef: runRef, Scope: run.Scope, AttemptID: run.AttemptID(), Failures: []model.Failure{},
	}
	if run.RunID != "" {
		base.RunID = &run.RunID
	}
	if run.Status == nil {
		marker := run.Marker
		base.CommandID, base.Tags, base.Liveness, base.StartedAt = marker.CommandID, marker.Tags, &run.Liveness, marker.StartedAt
		base.GitRevision, base.GitDirty = marker.GitRevision, marker.GitDirty
		if len(marker.ContextRefs) > 0 {
			base.ContextRefs = slices.Clone(marker.ContextRefs)
		}
		return markerObservationData{runObservationData: base, Mode: marker.Mode, TimeoutSec: marker.TimeoutSec}
	}
	status, summary := run.Status, run.Summary
	base.CommandID, base.Tags, base.Status, base.StartedAt = status.CommandID, status.Tags, &status.Status, summary.StartedAt
	base.GitRevision, base.GitDirty = status.GitRevision, status.GitDirty
	if len(status.ContextRefs) > 0 {
		base.ContextRefs = slices.Clone(status.ContextRefs)
	}
	if summary.Failures != nil {
		base.Failures = summary.Failures
	}
	return terminalObservationData{
		runObservationData: base, ExitCode: status.ExitCode, ExtractorStatus: status.ExtractorStatus,
		EndedAt: summary.EndedAt, UpdatedAt: status.UpdatedAt, DurationMS: status.DurationMS, RedactionConfigured: status.RedactionConfigured,
		FailureCount: summary.FailureCount, WarningCount: summary.WarningCount,
		FailuresTruncated: summary.FailuresTruncated, WarningsTruncated: summary.WarningsTruncated,
	}
}

func runsShowCommand(opts globalOptions, args []string, stdout, stderr io.Writer, info BuildInfo) int {
	values, parseErr := parseObservationFlags("runs show", args)
	if err := observationArgumentError(opts, values, 1, runsShowUsage, parseErr); err != nil {
		return writeObservationFailure(opts, stdout, stderr, info, err)
	}
	run, err := loadObservationRun(opts.RepoRoot, values)
	if err != nil {
		return writeObservationFailure(opts, stdout, stderr, info, err)
	}
	if opts.JSON {
		return writeObservationResult(opts, stdout, stderr, info, runsShowObservationSchema, runsShowData(run), nil)
	}
	if run.Status != nil {
		writef(stdout, "%s\t%s\tstatus=%s\texit=%d\tfailures=%d\n", run.NativeID, run.Status.CommandID, run.Status.Status, run.Status.ExitCode, run.Summary.FailureCount)
	} else {
		writef(stdout, "%s\t%s\tliveness=%s\tattempt=%s\n", run.NativeID, run.Marker.CommandID, run.Liveness, run.Marker.AttemptID)
	}
	return 0
}

type excerptObservationData struct {
	NativeID            string `json:"native_id"`
	AttemptID           string `json:"attempt_id,omitempty"`
	FailureID           string `json:"failure_id"`
	DigestStatus        string `json:"digest_status"`
	ExcerptSHA256       string `json:"excerpt_sha256"`
	RedactionConfigured *bool  `json:"redaction_configured,omitempty"`
	Content             string `json:"content"`
}

func excerptCommand(opts globalOptions, args []string, stdout, stderr io.Writer, info BuildInfo) int {
	values, parseErr := parseObservationFlags("excerpt", args)
	if parseErr != nil {
		return writeObservationFailureCode(opts, stdout, stderr, info, "invalid_arguments", parseErr)
	}
	if values.legacyExcerpt() {
		return excerptFromSummary(opts, values.summary, values.operands, stdout, stderr, info)
	}
	if err := observationArgumentError(opts, values, 2, runExcerptUsage, parseErr); err != nil {
		return writeObservationFailure(opts, stdout, stderr, info, err)
	}
	run, err := loadObservationRun(opts.RepoRoot, values)
	if err != nil {
		return writeObservationFailure(opts, stdout, stderr, info, err)
	}
	failure, content, err := run.ReadExcerpt(values.operands[1])
	if err != nil {
		return writeObservationFailure(opts, stdout, stderr, info, err)
	}
	if opts.JSON {
		data := excerptObservationData{
			NativeID: run.NativeID, AttemptID: run.AttemptID(), FailureID: failure.ID,
			DigestStatus: "verified", ExcerptSHA256: failure.ExcerptSHA256,
			RedactionConfigured: run.Status.RedactionConfigured, Content: string(content),
		}
		return writeObservationResult(opts, stdout, stderr, info, excerptObservationSchema, data, nil)
	}
	writeString(stdout, string(content))
	return 0
}

func writeObservationResult(opts globalOptions, stdout, stderr io.Writer, info BuildInfo, schema string, data any, page *observationPage) int {
	if err := writeObservationEnvelope(stdout, info, schema, data, page); err != nil {
		return writeObservationFailure(opts, stdout, stderr, info, err)
	}
	return 0
}
