package artifacts

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"syscall"

	"github.com/irootkernel/gaori/internal/model"
	"github.com/irootkernel/gaori/internal/safety"
)

// ObservationError is a stable code for a run-addressed read failure.
type ObservationError string

func (e ObservationError) Error() string { return string(e) }

const (
	ObservationInvalidArguments  ObservationError = "invalid_arguments"
	ObservationCursorInvalid     ObservationError = "cursor_invalid"
	ObservationRunNotFound       ObservationError = "run_not_found"
	ObservationIntegrityError    ObservationError = "artifact_integrity_error"
	ObservationPublishInProgress ObservationError = "publish_in_progress"
	ObservationRunNotFinished    ObservationError = "run_not_finished"
	ObservationFailureNotFound   ObservationError = "failure_not_found"
	ObservationLegacyExcerpt     ObservationError = "excerpt_unverified_legacy"
)

var errObservationChanged = errors.New("artifact changed during observation")

// ObservedRun contains either a verified terminal pair or marker start metadata.
type ObservedRun struct {
	NativeID string
	Scope    string
	RunID    string
	Status   *model.Status
	Summary  *model.Summary
	Marker   *model.RunningMarker
	Liveness string
	repoRoot string
	runDir   string
}

func (run ObservedRun) AttemptID() string {
	if run.Status != nil {
		return run.Status.AttemptID
	}
	return run.Marker.AttemptID
}

func ObserveRun(repoRoot, nativeID string) (ObservedRun, error) {
	return observeRunWithLocker(repoRoot, nativeID, defaultTryAdvisoryLock)
}

func observeRunWithLocker(repoRoot, nativeID string, locker advisoryLocker) (ObservedRun, error) {
	run := ObservedRun{NativeID: nativeID, repoRoot: repoRoot}
	var commandID string
	parts := strings.Split(nativeID, ".")
	if len(parts) == 3 && parts[0] == "scoped" &&
		safety.ValidateArtifactIdentifier("run id", parts[1]) == nil &&
		safety.ValidateArtifactIdentifier("command id", parts[2]) == nil {
		run.Scope, run.RunID, commandID = "scoped", parts[1], parts[2]
		run.runDir = path.Join(".gaori/runs/scoped", run.RunID, "artifacts/test")
	} else if _, ok := parseStandaloneRunTime(nativeID); ok {
		run.Scope = "standalone"
		run.runDir = path.Join(".gaori/runs/standalone", nativeID)
	} else {
		return ObservedRun{}, fmt.Errorf("%w: invalid native run ID", ObservationInvalidArguments)
	}

	for range 2 {
		observed, err := observeSlot(run, commandID, locker)
		if errors.Is(err, errObservationChanged) {
			continue
		}
		if errors.Is(err, ObservationRunNotFound) || errors.Is(err, ObservationPublishInProgress) || err == nil {
			return observed, err
		}
		return ObservedRun{}, fmt.Errorf("%w: %w", ObservationIntegrityError, err)
	}
	return ObservedRun{}, fmt.Errorf("%w: %w", ObservationIntegrityError, errObservationChanged)
}

func observeSlot(run ObservedRun, commandID string, locker advisoryLocker) (ObservedRun, error) {
	root, err := openObservationRoot(run.repoRoot, run.runDir)
	if errors.Is(err, fs.ErrNotExist) {
		return ObservedRun{}, ObservationRunNotFound
	}
	if err != nil {
		return ObservedRun{}, err
	}
	defer func() { _ = root.Close() }()
	if commandID == "" {
		commandID, err = standaloneObservationCommand(root)
		if err != nil {
			return ObservedRun{}, err
		}
	}
	markerName := commandID + ".running.json"
	marker, markerInfo, lock, err := probeObservationMarker(root, markerName, locker)
	if err != nil {
		return ObservedRun{}, err
	}
	status, err := readObservationStatusAfterMarker(root, commandID+".status.json", markerName, markerInfo)
	if err != nil {
		return ObservedRun{}, err
	}
	if marker == nil && status == nil {
		return ObservedRun{}, ObservationRunNotFound
	}
	terminal := observationIsTerminal(status, marker)
	// An unlocked or unsupported marker supersedes evidence from an older attempt.
	// A contended marker needs the extra hash check for ordered publication.
	if terminal || status != nil && lock == advisoryLockContended {
		summaryName := commandID + ".summary.json"
		summary, err := verifyObservationSummary(root, summaryName, path.Join(run.runDir, summaryName), *status)
		if errors.Is(err, errObservationSummaryDigest) {
			return ObservedRun{}, classifyObservationDigest(root, markerName, markerInfo, lock, locker)
		}
		if err != nil {
			return ObservedRun{}, err
		}
		if terminal {
			run.Status, run.Summary = status, &summary
			return run, nil
		}
	}
	run.Marker = marker
	run.Liveness = observationLiveness(lock)
	return run, nil
}

func observationIsTerminal(status *model.Status, marker *model.RunningMarker) bool {
	return status != nil && (marker == nil || status.AttemptID != "" && status.AttemptID == marker.AttemptID)
}

func observationLiveness(lock advisoryLockOutcome) string {
	switch lock {
	case advisoryLockContended:
		return "running"
	case advisoryLockAcquired:
		return "abandoned"
	case advisoryLockUnsupported:
		return "unknown"
	default:
		return ""
	}
}

func standaloneObservationCommand(root *os.Root) (string, error) {
	dir, err := root.Open(".")
	if err != nil {
		return "", err
	}
	defer func() { _ = dir.Close() }()
	entries, err := dir.ReadDir(-1)
	if err != nil {
		return "", err
	}
	var commandID string
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() && !entry.Type().IsRegular() {
			return "", fmt.Errorf("unexpected file type in standalone run: %q", name)
		}
		if strings.HasPrefix(name, ".") {
			continue
		}
		stem, found := strings.CutSuffix(name, ".status.json")
		if !found {
			stem, found = strings.CutSuffix(name, ".running.json")
		}
		if !found {
			continue
		}
		if !entry.Type().IsRegular() || safety.ValidateArtifactIdentifier("command id", stem) != nil {
			return "", fmt.Errorf("invalid standalone state file %q", name)
		}
		if commandID != "" && stem != commandID {
			return "", errors.New("multiple command IDs in standalone run")
		}
		commandID = stem
	}
	if commandID == "" {
		return "", ObservationRunNotFound
	}
	return commandID, nil
}

func probeObservationMarker(root *os.Root, name string, locker advisoryLocker) (*model.RunningMarker, os.FileInfo, advisoryLockOutcome, error) {
	file, info, err := openObservationFile(root, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, advisoryLockUnknown, nil
	}
	if err != nil {
		return nil, nil, advisoryLockUnknown, err
	}
	defer func() { _ = file.Close() }()
	data, err := readObservationBytes(file, safety.MaxRunningMarkerBytes)
	if err != nil {
		return nil, nil, advisoryLockUnknown, err
	}
	var marker model.RunningMarker
	if err := json.Unmarshal(data, &marker); err != nil {
		return nil, nil, advisoryLockUnknown, fmt.Errorf("decode running marker: %w", err)
	}
	if marker.AttemptID == "" || marker.TimeoutSec <= 0 || marker.StartedAt.IsZero() ||
		(marker.Mode != model.RunModeConfigured && marker.Mode != model.RunModeAdHoc) ||
		(marker.GitRevision == "") != (marker.GitDirty == nil) ||
		safety.ValidateExplicitContextRefs(marker.ContextRefs) != nil {
		return nil, nil, advisoryLockUnknown, errors.New("invalid running marker metadata")
	}
	lock, err := locker(file, false)
	if err != nil {
		return nil, nil, advisoryLockUnknown, fmt.Errorf("probe running marker lock: %w", err)
	}
	if lock == advisoryLockAcquired {
		unlockAdvisoryLock(file)
	}
	current, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) || err == nil && !os.SameFile(info, current) {
		return nil, nil, advisoryLockUnknown, errObservationChanged
	}
	return &marker, info, lock, err
}

var errObservationSummaryDigest = errors.New("summary digest does not match status")

func classifyObservationDigest(root *os.Root, markerName string, previous os.FileInfo, previousLock advisoryLockOutcome, locker advisoryLocker) error {
	_, current, lock, err := probeObservationMarker(root, markerName, locker)
	if err != nil {
		return err
	}
	if lock != previousLock || (previous == nil) != (current == nil) || previous != nil && !os.SameFile(previous, current) {
		return errObservationChanged
	}
	if lock == advisoryLockContended {
		return ObservationPublishInProgress
	}
	return errObservationSummaryDigest
}

func readObservationStatusAfterMarker(root *os.Root, statusName, markerName string, markerInfo os.FileInfo) (*model.Status, error) {
	status, err := readObservationStatus(root, statusName)
	if err != nil || markerInfo == nil {
		return status, err
	}
	current, err := root.Lstat(markerName)
	if errors.Is(err, fs.ErrNotExist) || err == nil && !os.SameFile(markerInfo, current) {
		return nil, errObservationChanged
	}
	return status, err
}

func readObservationStatus(root *os.Root, name string) (*model.Status, error) {
	data, err := readObservationFile(root, name, safety.MaxStatusBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var status model.Status
	if err := json.Unmarshal(data, &status); err != nil {
		return nil, fmt.Errorf("decode run status: %w", err)
	}
	if safety.ValidateExplicitContextRefs(status.ContextRefs) != nil {
		return nil, errors.New("invalid run status context_refs")
	}
	return &status, nil
}

func verifyObservationSummary(root *os.Root, name, locator string, status model.Status) (model.Summary, error) {
	var summary model.Summary
	if !IsKnownRunStatus(status.Status) || status.StatusHash != ComputeStatusHash(status) || status.SummaryPath != locator ||
		(status.Schema != "" && status.Schema != model.StatusSchemaV1) {
		return summary, errors.New("invalid terminal status schema, status, hash or summary locator")
	}
	data, err := readObservationFile(root, name, safety.MaxSummaryBytes)
	if err != nil {
		return summary, err
	}
	if status.SummarySHA256 != SHA256(data) {
		return summary, errObservationSummaryDigest
	}
	if err := json.Unmarshal(data, &summary); err != nil {
		return summary, fmt.Errorf("decode run summary: %w", err)
	}
	if status.Status != summary.Status || status.CommandID != summary.CommandID || !slices.Equal(status.Tags, summary.Tags) ||
		status.ExitCode != summary.ExitCode || status.ExtractorStatus != summary.ExtractorStatus ||
		status.RawLogPath != summary.RawLog || status.RawLogSHA256 != summary.RawLogSHA256 ||
		!slices.Equal(status.FailureSignatures, FailureSignatureHashes(summary.Failures)) ||
		!slices.Equal(status.WarningSignatures, WarningSignatureHashes(summary.Warnings)) {
		return summary, errors.New("status metadata does not match summary")
	}
	return summary, verifyObservationMetadata(status, summary)
}

func verifyObservationMetadata(status model.Status, summary model.Summary) error {
	versioned := status.Schema == model.StatusSchemaV1
	if versioned && status.RedactionConfigured == nil {
		return errors.New("missing redaction configuration state in versioned run status")
	}
	if (versioned || status.GitRevision != "" || status.GitDirty != nil) &&
		(status.GitRevision != summary.GitRevision || (status.GitRevision == "") != (status.GitDirty == nil) ||
			(status.GitDirty == nil) != (summary.GitDirty == nil) ||
			status.GitDirty != nil && *status.GitDirty != *summary.GitDirty) {
		return errors.New("status Git provenance does not match summary")
	}
	if versioned && status.AttemptID == "" || status.AttemptID != "" && status.AttemptID != summary.AttemptID {
		return errors.New("status attempt does not match summary")
	}
	if status.DurationMS != nil && (*status.DurationMS < 0 || *status.DurationMS != summary.DurationMS) ||
		versioned && status.DurationMS == nil && len(summary.CommandArgv) != 0 {
		return errors.New("status duration does not match summary")
	}
	if versioned && slices.ContainsFunc(summary.Failures, func(failure model.Failure) bool { return failure.ExcerptSHA256 == "" }) {
		return errors.New("missing excerpt digest in versioned run summary")
	}
	return nil
}

// ReadExcerpt follows a verified summary reference and authenticates the bytes.
func (run ObservedRun) ReadExcerpt(failureID string) (model.Failure, []byte, error) {
	if run.Summary == nil {
		return model.Failure{}, nil, ObservationRunNotFinished
	}
	index := slices.IndexFunc(run.Summary.Failures, func(failure model.Failure) bool { return failure.ID == failureID })
	if index < 0 {
		return model.Failure{}, nil, ObservationFailureNotFound
	}
	failure := run.Summary.Failures[index]
	if failure.ExcerptSHA256 == "" {
		return model.Failure{}, nil, ObservationLegacyExcerpt
	}
	data, err := run.readExcerptFile(failure.Excerpt)
	if err != nil {
		return model.Failure{}, nil, fmt.Errorf("%w: %w", ObservationIntegrityError, err)
	}
	if SHA256(data) != failure.ExcerptSHA256 {
		return model.Failure{}, nil, fmt.Errorf("%w: excerpt digest does not match summary", ObservationIntegrityError)
	}
	return failure, data, nil
}

func (run ObservedRun) readExcerptFile(reference string) ([]byte, error) {
	name, ok := strings.CutPrefix(reference, "excerpts/")
	if !ok || !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, `\:`) {
		return nil, errors.New("unsafe excerpt reference")
	}
	root, err := openObservationRoot(run.repoRoot, path.Join(run.runDir, "excerpts", path.Dir(name)))
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return readObservationFile(root, path.Base(name), safety.MaxExcerptBytes)
}

func openObservationRoot(repoRoot, relative string) (*os.Root, error) {
	root, err := os.OpenRoot(repoRoot)
	if err != nil {
		return nil, err
	}
	for name := range strings.SplitSeq(relative, "/") {
		next, err := openObservationDir(root, name)
		_ = root.Close()
		if err != nil {
			return nil, err
		}
		root = next
	}
	return root, nil
}

func openObservationDir(root *os.Root, name string) (*os.Root, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("artifact path component %q is not a directory", name)
	}
	next, err := root.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	opened, err := next.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		_ = next.Close()
		return nil, fmt.Errorf("directory %q: %w", name, errors.Join(errObservationChanged, err))
	}
	return next, nil
}

func openObservationFile(root *os.Root, name string) (*os.File, os.FileInfo, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("artifact %q is not a regular file", name)
	}
	return openCheckedObservationFile(root, name, info)
}

func openCheckedObservationFile(root *os.Root, name string, info os.FileInfo) (*os.File, os.FileInfo, error) {
	// A FIFO substituted after Lstat must not block the open.
	file, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, errObservationChanged
	}
	if err != nil {
		return nil, nil, err
	}
	opened, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, nil, err
	}
	if !opened.Mode().IsRegular() {
		_ = file.Close()
		return nil, nil, fmt.Errorf("artifact %q is not a regular file", name)
	}
	if !os.SameFile(info, opened) {
		_ = file.Close()
		return nil, nil, errObservationChanged
	}
	return file, opened, nil
}

func readObservationFile(root *os.Root, name string, limit int) ([]byte, error) {
	file, _, err := openObservationFile(root, name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	return readObservationBytes(file, limit)
}

func readObservationBytes(file *os.File, limit int) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(file, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, fmt.Errorf("artifact exceeds %d bytes", limit)
	}
	return data, nil
}
