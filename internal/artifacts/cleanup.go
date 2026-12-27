package artifacts

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/irootkernel/gaori/internal/model"
	"github.com/irootkernel/gaori/internal/safety"
)

const (
	CleanScopeStandalone = "standalone"
	CleanScopeScoped     = "scoped"
	CleanScopeAll        = "all"
)

type CleanupResult struct {
	DryRun        bool  `json:"dry_run"`
	SelectedRuns  int   `json:"selected_runs"`
	SelectedBytes int64 `json:"selected_bytes"`
	RemovedRuns   int   `json:"removed_runs"`
	RemovedBytes  int64 `json:"removed_bytes"`
	SkippedRuns   int   `json:"skipped_runs"`
}

type CleanOptions struct {
	Scope             string
	RunID             string
	Cutoff            time.Time
	HasCutoff         bool
	IncludeIncomplete bool
	DryRun            bool
}

type cleanupCandidate struct {
	path  string
	bytes int64
}

func CleanStandalone(repoRoot string, cutoff time.Time, dryRun bool) (CleanupResult, error) {
	return Clean(repoRoot, CleanOptions{
		Scope:     CleanScopeStandalone,
		Cutoff:    cutoff,
		HasCutoff: true,
		DryRun:    dryRun,
	})
}

func Clean(repoRoot string, opts CleanOptions) (CleanupResult, error) {
	return cleanWithLocker(repoRoot, opts, defaultTryAdvisoryLock)
}

func cleanWithLocker(repoRoot string, opts CleanOptions, locker advisoryLocker) (CleanupResult, error) {
	result := CleanupResult{DryRun: opts.DryRun}
	scope := opts.Scope
	if scope == "" {
		scope = CleanScopeStandalone
	}
	switch scope {
	case CleanScopeStandalone, CleanScopeScoped, CleanScopeAll:
	default:
		return result, model.NewGaoriError(model.ExitCodeConfigError, "validate cleanup scope", fmt.Errorf("unsupported cleanup scope %q", scope))
	}
	if opts.RunID != "" {
		if scope == CleanScopeStandalone {
			return result, model.NewGaoriError(model.ExitCodeConfigError, "validate cleanup run id", fmt.Errorf("--run-id requires explicit --scope scoped or --scope all"))
		}
		if err := safety.ValidateArtifactIdentifier("run id", opts.RunID); err != nil {
			return result, model.NewGaoriError(model.ExitCodeConfigError, "validate cleanup run id", err)
		}
	}
	if scope != CleanScopeStandalone && opts.HasCutoff {
		return result, model.NewGaoriError(model.ExitCodeConfigError, "validate cleanup age selector", fmt.Errorf("--older-than is supported only with --scope standalone"))
	}

	gaoriDir := filepath.Join(repoRoot, ".gaori")
	gaoriRoot, err := safety.OpenRootWithin(repoRoot, gaoriDir)
	if errors.Is(err, fs.ErrNotExist) {
		return result, nil
	}
	if err != nil {
		return result, cleanupError("inspect .gaori directory", err)
	}
	defer func() { _ = gaoriRoot.Close() }()

	candidates := make([]cleanupCandidate, 0)
	if scope == CleanScopeStandalone || scope == CleanScopeAll {
		if err := collectStandaloneCleanupCandidates(repoRoot, gaoriRoot, opts, locker, &candidates, &result.SkippedRuns); err != nil {
			return result, err
		}
	}
	if scope == CleanScopeScoped || scope == CleanScopeAll {
		if err := collectScopedCleanupCandidates(repoRoot, gaoriRoot, opts, locker, &candidates, &result.SkippedRuns); err != nil {
			return result, err
		}
	}

	for _, candidate := range candidates {
		result.SelectedRuns++
		result.SelectedBytes += candidate.bytes
	}
	if opts.DryRun {
		return result, nil
	}
	for _, candidate := range candidates {
		if err := safety.RemoveAllWithin(repoRoot, candidate.path); err != nil {
			return result, cleanupError("remove run evidence", err)
		}
		result.RemovedRuns++
		result.RemovedBytes += candidate.bytes
	}
	return result, nil
}

func openScopeRunsRoot(gaoriRoot *os.Root, scope string) (*os.Root, error) {
	runsRoot, err := openObservationDir(gaoriRoot, "runs")
	if err != nil {
		return nil, err
	}
	scopeRoot, err := openObservationDir(runsRoot, scope)
	_ = runsRoot.Close()
	if err != nil {
		return nil, err
	}
	return scopeRoot, nil
}

func collectStandaloneCleanupCandidates(repoRoot string, gaoriRoot *os.Root, opts CleanOptions, locker advisoryLocker, candidates *[]cleanupCandidate, skippedRuns *int) error {
	runsDir := filepath.Join(repoRoot, ".gaori", "runs", "standalone")
	runsRoot, err := openScopeRunsRoot(gaoriRoot, CleanScopeStandalone)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return cleanupError("inspect standalone runs", err)
	}
	defer func() { _ = runsRoot.Close() }()

	entries, err := readRootDirSorted(runsRoot)
	if err != nil {
		return cleanupError("inspect standalone runs", err)
	}
	for _, entry := range entries {
		if err := ensureTopLevelRunDir(runsRoot, entry.Name(), "inspect standalone run"); err != nil {
			return err
		}
		runTime, recognized := parseStandaloneRunTime(entry.Name())
		if !recognized {
			*skippedRuns++
			continue
		}
		if opts.HasCutoff && !runTime.Before(opts.Cutoff) {
			*skippedRuns++
			continue
		}
		runRoot, err := openObservationDir(runsRoot, entry.Name())
		if err != nil {
			return cleanupError("inspect standalone run", err)
		}
		eligible, err := inspectSlotEligibility(runRoot, false, opts.IncludeIncomplete, locker)
		_ = runRoot.Close()
		if err != nil {
			return err
		}
		if !eligible {
			*skippedRuns++
			continue
		}
		runPath := filepath.Join(runsDir, entry.Name())
		totalBytes, err := sumCleanupCandidateBytes(repoRoot, runPath)
		if err != nil {
			return err
		}
		*candidates = append(*candidates, cleanupCandidate{path: runPath, bytes: totalBytes})
	}
	return nil
}

func collectScopedCleanupCandidates(repoRoot string, gaoriRoot *os.Root, opts CleanOptions, locker advisoryLocker, candidates *[]cleanupCandidate, skippedRuns *int) error {
	runsDir := filepath.Join(repoRoot, ".gaori", "runs", "scoped")
	runsRoot, err := openScopeRunsRoot(gaoriRoot, CleanScopeScoped)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return cleanupError("inspect scoped runs", err)
	}
	defer func() { _ = runsRoot.Close() }()

	var names []string
	if opts.RunID != "" {
		info, err := runsRoot.Lstat(opts.RunID)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return cleanupError("inspect scoped run", err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return cleanupError("inspect scoped run", fmt.Errorf("run path %q is a symbolic link", opts.RunID))
		}
		if !info.IsDir() {
			return cleanupError("inspect scoped run", fmt.Errorf("run path %q is not a directory", opts.RunID))
		}
		names = []string{opts.RunID}
	} else {
		entries, err := readRootDirSorted(runsRoot)
		if err != nil {
			return cleanupError("inspect scoped runs", err)
		}
		for _, entry := range entries {
			if err := ensureTopLevelRunDir(runsRoot, entry.Name(), "inspect scoped run"); err != nil {
				return err
			}
			if safety.ValidateArtifactIdentifier("run id", entry.Name()) != nil {
				*skippedRuns++
				continue
			}
			names = append(names, entry.Name())
		}
	}

	for _, name := range names {
		runRoot, err := openObservationDir(runsRoot, name)
		if err != nil {
			return cleanupError("inspect scoped run", err)
		}
		slotRoot, present, err := openScopedSlotDir(runRoot)
		_ = runRoot.Close()
		if err != nil {
			return cleanupError("inspect scoped run contents", err)
		}
		eligible := false
		if present {
			eligible, err = inspectSlotEligibility(slotRoot, true, opts.IncludeIncomplete, locker)
			_ = slotRoot.Close()
			if err != nil {
				return err
			}
		} else {
			eligible = opts.IncludeIncomplete
		}
		if !eligible {
			*skippedRuns++
			continue
		}
		runPath := filepath.Join(runsDir, name)
		totalBytes, err := sumCleanupCandidateBytes(repoRoot, runPath)
		if err != nil {
			return err
		}
		*candidates = append(*candidates, cleanupCandidate{path: runPath, bytes: totalBytes})
	}
	return nil
}

func readRootDirSorted(root *os.Root) ([]os.DirEntry, error) {
	dir, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	entries, readErr := dir.ReadDir(-1)
	closeErr := dir.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	return entries, nil
}

func ensureTopLevelRunDir(runsRoot *os.Root, name, operation string) error {
	info, err := runsRoot.Lstat(name)
	if err != nil {
		return cleanupError(operation, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return cleanupError(operation, fmt.Errorf("run path %q is a symbolic link", name))
	}
	if !info.IsDir() {
		return cleanupError(operation, fmt.Errorf("run path %q is not a directory", name))
	}
	return nil
}

func openScopedSlotDir(runRoot *os.Root) (*os.Root, bool, error) {
	artifactsRoot, err := openObservationDir(runRoot, "artifacts")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	slotRoot, err := openObservationDir(artifactsRoot, "test")
	_ = artifactsRoot.Close()
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return slotRoot, true, nil
}

func inspectSlotEligibility(slotRoot *os.Root, isScoped, includeIncomplete bool, locker advisoryLocker) (bool, error) {
	entries, err := readRootDirSorted(slotRoot)
	if err != nil {
		return false, cleanupError("inspect run contents", err)
	}

	statusFiles := make(map[string]string)
	markerFiles := make(map[string]string)
	var markerCmds []string
	var lockFiles []string
	for _, entry := range entries {
		name := entry.Name()
		if isStatusArtifact(name) {
			cmd := strings.TrimSuffix(name, ".status.json")
			statusFiles[cmd] = name
		} else if isRunningMarkerArtifact(name) {
			cmd := strings.TrimSuffix(name, ".running.json")
			markerFiles[cmd] = name
			markerCmds = append(markerCmds, cmd)
		} else if isRunningLockArtifact(name) {
			lockFiles = append(lockFiles, name)
		}
	}

	// Verify every top-level status file is a regular file via non-blocking os.Root open.
	for _, name := range statusFiles {
		file, _, err := openObservationFile(slotRoot, name)
		if err != nil {
			return false, cleanupError("inspect run state file", err)
		}
		_ = file.Close()
	}

	protected := false
	allMarkersTerminal := true

	// Verify every top-level .<cmd>.running.lock is a regular file in both scopes.
	// Probe LOCK_SH|LOCK_NB contention strictly in scoped slot dirs; persistent lock
	// files returning advisoryLockUnsupported do not block cleanup alone.
	for _, name := range lockFiles {
		file, _, err := openObservationFile(slotRoot, name)
		if err != nil {
			return false, cleanupError("inspect run lock file", err)
		}
		if isScoped {
			outcome, lockErr := locker(file, false)
			if outcome == advisoryLockAcquired {
				unlockAdvisoryLock(file)
			}
			_ = file.Close()
			if lockErr != nil {
				return false, cleanupError("probe run lock file", lockErr)
			}
			if outcome == advisoryLockContended {
				protected = true
			}
		} else {
			_ = file.Close()
		}
	}

	for _, cmd := range markerCmds {
		name := markerFiles[cmd]
		file, _, err := openObservationFile(slotRoot, name)
		if err != nil {
			return false, cleanupError("inspect running marker", err)
		}
		outcome, lockErr := locker(file, false)
		if outcome == advisoryLockAcquired {
			unlockAdvisoryLock(file)
		}
		markerData, readErr := readObservationBytes(file, safety.MaxRunningMarkerBytes)
		_ = file.Close()
		if lockErr != nil {
			return false, cleanupError("probe running marker", lockErr)
		}
		if outcome == advisoryLockContended {
			protected = true
			continue
		}

		var marker model.RunningMarker
		markerValid := readErr == nil && json.Unmarshal(markerData, &marker) == nil && marker.AttemptID != ""

		terminal := false
		if markerValid {
			if statusName, hasStatus := statusFiles[cmd]; hasStatus {
				statusFile, _, statusOpenErr := openObservationFile(slotRoot, statusName)
				if statusOpenErr != nil {
					return false, cleanupError("inspect run state file", statusOpenErr)
				}
				statusData, statusReadErr := readObservationBytes(statusFile, safety.MaxStatusBytes)
				_ = statusFile.Close()
				var status model.Status
				if statusReadErr == nil && json.Unmarshal(statusData, &status) == nil {
					terminal = observationIsTerminal(&status, &marker)
				}
			}
		}

		if !terminal {
			allMarkersTerminal = false
			if outcome == advisoryLockUnsupported {
				protected = true
			}
		}
	}

	if protected {
		return false, nil
	}
	complete := len(statusFiles) > 0 && allMarkersTerminal
	if complete {
		return true, nil
	}
	return includeIncomplete, nil
}

func sumCleanupCandidateBytes(repoRoot, runPath string) (int64, error) {
	var total int64
	err := safety.WalkDirWithin(repoRoot, runPath, func(_ string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() {
			total += info.Size()
		}
		return nil
	})
	if err != nil {
		return 0, cleanupError("inspect run contents", err)
	}
	return total, nil
}

func isStatusArtifact(name string) bool {
	const suffix = ".status.json"
	if !strings.HasSuffix(name, suffix) {
		return false
	}
	commandID := strings.TrimSuffix(name, suffix)
	return safety.ValidateArtifactIdentifier("command id", commandID) == nil
}

func isRunningMarkerArtifact(name string) bool {
	const suffix = ".running.json"
	if !strings.HasSuffix(name, suffix) {
		return false
	}
	commandID := strings.TrimSuffix(name, suffix)
	return safety.ValidateArtifactIdentifier("command id", commandID) == nil
}

func isRunningLockArtifact(name string) bool {
	const prefix = "."
	const suffix = ".running.lock"
	if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, suffix) {
		return false
	}
	commandID := strings.TrimSuffix(strings.TrimPrefix(name, prefix), suffix)
	return safety.ValidateArtifactIdentifier("command id", commandID) == nil
}

func parseStandaloneRunTime(name string) (time.Time, bool) {
	const layout = "20060102T150405"
	if len(name) < len(layout) {
		return time.Time{}, false
	}
	stamp := name[:len(layout)]
	if suffix := name[len(layout):]; suffix != "" {
		if !strings.HasPrefix(suffix, "-") || len(suffix) < 4 {
			return time.Time{}, false
		}
		sequenceText := suffix[1:]
		sequence, err := strconv.ParseUint(sequenceText, 10, 64)
		if err != nil || sequence == 0 || fmt.Sprintf("%03d", sequence) != sequenceText {
			return time.Time{}, false
		}
	}
	runTime, err := time.Parse(layout, stamp)
	if err != nil {
		return time.Time{}, false
	}
	return runTime.UTC(), true
}

func cleanupError(operation string, err error) error {
	return model.NewGaoriError(model.ExitCodeArtifactError, operation, err)
}
