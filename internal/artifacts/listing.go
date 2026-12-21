package artifacts

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/irootkernel/gaori/internal/model"
	"github.com/irootkernel/gaori/internal/safety"
	"github.com/irootkernel/gaori/internal/tagset"
)

// RunListing describes one completed command inside a standalone run directory.
// Every field is copied from the already redacted status artifact; listing never
// opens a raw log.
type RunListing struct {
	RunDir          string                `json:"run_dir"`
	CommandID       string                `json:"command_id"`
	Tags            []string              `json:"tags"`
	Status          model.RunStatus       `json:"status"`
	ExitCode        int                   `json:"exit_code"`
	ExtractorStatus model.ExtractorStatus `json:"extractor_status"`
	FailureCount    int                   `json:"failure_count"`
	UpdatedAt       time.Time             `json:"updated_at"`
	SummaryMarkdown string                `json:"summary_markdown"`
	SummaryJSON     string                `json:"summary_json"`
	StatusJSON      string                `json:"status_json"`
}

// ListResult reports the completed standalone runs and how many directories were
// skipped because they are unrecognized or still incomplete.
type ListResult struct {
	Runs        []RunListing `json:"runs"`
	SkippedRuns int          `json:"skipped_runs"`
}

// ListStandalone reads completed evidence under `.gaori/runs/standalone/` and
// returns it newest first. It applies the same containment and completeness
// rules as cleanup: an unrecognized directory name or a run without a top-level
// status artifact is skipped, while a symbolic link or special file fails closed.
func ListStandalone(repoRoot string) (ListResult, error) {
	result := ListResult{Runs: make([]RunListing, 0)}
	runsDir := filepath.Join(repoRoot, ".gaori", "runs", "standalone")
	entries, err := safety.ReadDirWithin(repoRoot, runsDir)
	if os.IsNotExist(err) {
		return result, nil
	}
	if err != nil {
		return result, listingError("inspect standalone runs", err)
	}

	for _, entry := range entries {
		if _, recognized := parseStandaloneRunTime(entry.Name()); !recognized {
			result.SkippedRuns++
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return result, listingError("inspect standalone run", err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return result, listingError("inspect standalone run", fmt.Errorf("run path %q is a symbolic link", entry.Name()))
		}
		if !info.IsDir() {
			return result, listingError("inspect standalone run", fmt.Errorf("run path %q is not a directory", entry.Name()))
		}
		runPath := filepath.Join(runsDir, entry.Name())
		listings, err := listRunDirectory(repoRoot, runPath)
		if err != nil {
			return result, err
		}
		if len(listings) == 0 {
			result.SkippedRuns++
			continue
		}
		result.Runs = append(result.Runs, listings...)
	}

	sort.SliceStable(result.Runs, func(i, j int) bool {
		if result.Runs[i].RunDir != result.Runs[j].RunDir {
			return result.Runs[i].RunDir > result.Runs[j].RunDir
		}
		return result.Runs[i].CommandID < result.Runs[j].CommandID
	})
	return result, nil
}

func listRunDirectory(repoRoot, runPath string) ([]RunListing, error) {
	entries, err := safety.ReadDirWithin(repoRoot, runPath)
	if err != nil {
		return nil, listingError("inspect standalone run contents", err)
	}
	listings := make([]RunListing, 0, 1)
	for _, entry := range entries {
		if !isStatusArtifact(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, listingError("inspect standalone run contents", err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, listingError("inspect standalone run contents", fmt.Errorf("status artifact %q is a symbolic link", entry.Name()))
		}
		if !info.Mode().IsRegular() {
			return nil, listingError("inspect standalone run contents", fmt.Errorf("status artifact %q is not a regular file", entry.Name()))
		}
		statusPath := filepath.Join(runPath, entry.Name())
		data, err := safety.ReadFileWithinBytes(repoRoot, statusPath, safety.MaxStatusBytes)
		if err != nil {
			return nil, listingError("read standalone run status", err)
		}
		var status model.Status
		if err := json.Unmarshal(data, &status); err != nil {
			return nil, listingError("decode standalone run status", err)
		}
		if err := validateListedStatus(repoRoot, runPath, entry.Name(), status); err != nil {
			return nil, err
		}
		listings = append(listings, RunListing{
			RunDir:          Rel(repoRoot, runPath),
			CommandID:       status.CommandID,
			Tags:            status.Tags,
			Status:          status.Status,
			ExitCode:        status.ExitCode,
			ExtractorStatus: status.ExtractorStatus,
			FailureCount:    len(status.FailureSignatures),
			UpdatedAt:       status.UpdatedAt,
			SummaryMarkdown: strings.TrimSuffix(status.SummaryPath, ".json") + ".md",
			SummaryJSON:     status.SummaryPath,
			StatusJSON:      Rel(repoRoot, statusPath),
		})
	}
	return listings, nil
}

// knownRunStatuses are the terminal statuses a materialized status artifact may
// report. Listing rejects anything else so a truncated or hand-edited artifact
// cannot be surfaced as a completed run.
var knownRunStatuses = []model.RunStatus{
	model.RunStatusPassed,
	model.RunStatusFailed,
	model.RunStatusTimedOut,
	model.RunStatusKilled,
	model.RunStatusInternalErr,
}

// IsKnownRunStatus reports whether value names a terminal run status.
func IsKnownRunStatus(value model.RunStatus) bool {
	return slices.Contains(knownRunStatuses, value)
}

// validateListedStatus checks the decoded artifact against the layout its own
// file name implies. Decoding alone would accept an empty object, and would
// surface an attacker- or corruption-supplied `summary_path` that escapes the
// run directory, because redaction deliberately leaves artifact references
// literal. The command ID inside the artifact is redacted while the file name is
// not, so the two are compared through the derived summary locator rather than
// directly.
func validateListedStatus(repoRoot, runPath, statusFileName string, status model.Status) error {
	if !IsKnownRunStatus(status.Status) {
		return listingError("validate standalone run status", fmt.Errorf("status artifact %q reports unsupported status %q", statusFileName, status.Status))
	}
	commandID := strings.TrimSuffix(statusFileName, ".status.json")
	expected := Rel(repoRoot, filepath.Join(runPath, commandID+".summary.json"))
	if status.SummaryPath != expected {
		return listingError("validate standalone run status", fmt.Errorf("status artifact %q references summary %q instead of %q", statusFileName, status.SummaryPath, expected))
	}
	if safety.ValidateExplicitContextRefs(status.ContextRefs) != nil {
		return listingError("validate standalone run status", fmt.Errorf("status artifact %q contains invalid context_refs", statusFileName))
	}
	return nil
}

func listingError(operation string, err error) error {
	return model.NewGaoriError(model.ExitCodeArtifactError, operation, err)
}

type ListScope string

const (
	ListScopeStandalone ListScope = "standalone"
	ListScopeScoped     ListScope = "scoped"
	ListScopeAll        ListScope = "all"
)

type ListSelectors struct {
	Scope          *ListScope
	RunID          *string
	Tags           []string
	Status         model.RunStatus
	ContextRef     string
	IncludeRunning bool
}

type ObservedListing struct {
	RunDir, NativeID, CommandID string
	Scope                       ListScope
	RunID                       *string
	Tags                        []string
	Terminal                    *RunListing
	Liveness, AttemptID         string
	StartedAt                   *time.Time
	GitRevision                 string
	GitDirty                    *bool
	ContextRefs                 []string
	key                         listSortKey
}

type ListSnapshot struct {
	Runs           []ObservedListing
	SkippedRuns    int
	selectorDigest string
	scope          ListScope
	runID          string
}

type listSelectorKey struct {
	Scope          ListScope       `json:"scope"`
	RunID          string          `json:"run_id"`
	Tags           []string        `json:"tags"`
	Status         model.RunStatus `json:"status"`
	ContextRef     string          `json:"context_ref,omitempty"`
	IncludeRunning bool            `json:"include_running"`
}

func normalizeListSelectors(selectors ListSelectors) (listSelectorKey, error) {
	key := listSelectorKey{Scope: ListScopeStandalone, Status: selectors.Status, IncludeRunning: selectors.IncludeRunning}
	if selectors.Scope != nil {
		key.Scope = *selectors.Scope
	}
	switch key.Scope {
	case ListScopeStandalone, ListScopeScoped, ListScopeAll:
	default:
		return key, fmt.Errorf("%w: unsupported scope %q", ObservationInvalidArguments, key.Scope)
	}
	if selectors.RunID != nil {
		if key.Scope == ListScopeStandalone {
			return key, fmt.Errorf("%w: --run-id requires explicit --scope scoped or --scope all", ObservationInvalidArguments)
		}
		key.RunID = *selectors.RunID
		if err := safety.ValidateArtifactIdentifier("run id", key.RunID); err != nil {
			return key, fmt.Errorf("%w: %w", ObservationInvalidArguments, err)
		}
	}
	if key.Status != "" && !IsKnownRunStatus(key.Status) {
		return key, fmt.Errorf("%w: unsupported status %q", ObservationInvalidArguments, key.Status)
	}
	if len(selectors.Tags) != 0 {
		var err error
		key.Tags, err = tagset.Canonicalize(selectors.Tags)
		if err != nil {
			return key, fmt.Errorf("%w: %w", ObservationInvalidArguments, err)
		}
	}
	if selectors.ContextRef != "" {
		if err := safety.ValidateContextRef(selectors.ContextRef); err != nil {
			return key, fmt.Errorf("%w: %w", ObservationInvalidArguments, err)
		}
		key.ContextRef = selectors.ContextRef
	}
	return key, nil
}

// ListRuns inventories the selected fixed layouts using status and optional
// marker artifacts. It never opens summaries, excerpts or raw logs.
func ListRuns(repoRoot string, selectors ListSelectors) (ListSnapshot, error) {
	return listRunsWithLocker(repoRoot, selectors, defaultTryAdvisoryLock)
}

func listRunsWithLocker(repoRoot string, selectors ListSelectors, locker advisoryLocker) (ListSnapshot, error) {
	snapshot, key, err := newListSnapshot(selectors)
	if err != nil {
		return ListSnapshot{}, err
	}
	for _, scope := range []ListScope{ListScopeStandalone, ListScopeScoped} {
		if key.Scope == ListScopeAll || key.Scope == scope {
			if err := snapshot.scanScope(repoRoot, scope, key, locker); err != nil {
				return ListSnapshot{}, listingError("inspect "+string(scope)+" runs", fmt.Errorf("%w: %w", ObservationIntegrityError, err))
			}
		}
	}
	slices.SortFunc(snapshot.Runs, func(left, right ObservedListing) int {
		return compareListSortKey(left.key, right.key)
	})
	return snapshot, nil
}

func newListSnapshot(selectors ListSelectors) (ListSnapshot, listSelectorKey, error) {
	key, err := normalizeListSelectors(selectors)
	if err != nil {
		return ListSnapshot{}, key, err
	}
	encoded, err := json.Marshal(key)
	if err != nil {
		return ListSnapshot{}, key, err
	}
	return ListSnapshot{Runs: make([]ObservedListing, 0), selectorDigest: SHA256(encoded), scope: key.Scope, runID: key.RunID}, key, nil
}

func (snapshot *ListSnapshot) scanScope(repoRoot string, scope ListScope, selectors listSelectorKey, locker advisoryLocker) error {
	base := path.Join(".gaori/runs", string(scope))
	root, err := openObservationRoot(repoRoot, base)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if scope == ListScopeScoped && selectors.RunID != "" {
		return snapshot.scanRun(repoRoot, root, base, selectors.RunID, scope, time.Time{}, selectors, locker)
	}
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		stamp, recognized := parseStandaloneRunTime(entry.Name())
		if scope == ListScopeScoped {
			recognized = safety.ValidateArtifactIdentifier("run id", entry.Name()) == nil
		}
		if (scope == ListScopeScoped || recognized) && !entry.IsDir() && !entry.Type().IsRegular() {
			return fmt.Errorf("unsafe run directory entry %q", entry.Name())
		}
		if !recognized {
			snapshot.SkippedRuns++
			continue
		}
		if err := snapshot.scanRun(repoRoot, root, base, entry.Name(), scope, stamp, selectors, locker); err != nil {
			return err
		}
	}
	return nil
}

func (snapshot *ListSnapshot) scanRun(repoRoot string, root *os.Root, base, name string, scope ListScope, stamp time.Time, selectors listSelectorKey, locker advisoryLocker) error {
	runRoot, err := openObservationDir(root, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer closeListRoot(runRoot)
	runDir := path.Join(base, name)
	var runID *string
	if scope == ListScopeScoped {
		runID = &name
		for _, component := range []string{"artifacts", "test"} {
			runRoot, err = openObservationDir(runRoot, component)
			if errors.Is(err, fs.ErrNotExist) {
				snapshot.SkippedRuns++
				return nil
			}
			if err != nil {
				return err
			}
			defer closeListRoot(runRoot)
		}
		runDir = path.Join(runDir, "artifacts/test")
	}
	entries, err := fs.ReadDir(runRoot.FS(), ".")
	if err != nil {
		return err
	}
	stems := make(map[string]struct{})
	for _, entry := range entries {
		if !entry.IsDir() && !entry.Type().IsRegular() {
			return fmt.Errorf("unsafe run artifact entry %q", entry.Name())
		}
		if isStatusArtifact(entry.Name()) {
			stems[strings.TrimSuffix(entry.Name(), ".status.json")] = struct{}{}
		} else if stem, ok := strings.CutSuffix(entry.Name(), ".running.json"); selectors.IncludeRunning && ok && safety.ValidateArtifactIdentifier("command id", stem) == nil {
			stems[stem] = struct{}{}
		}
	}
	found := false
	for _, stem := range slices.Sorted(maps.Keys(stems)) {
		row := ObservedListing{RunDir: runDir, NativeID: name, Scope: scope, RunID: runID}
		if runID != nil {
			row.NativeID = "scoped." + name + "." + stem
		}
		var err error
		for range 2 {
			err = readListingSlot(repoRoot, runRoot, stem, &row, selectors.IncludeRunning, locker)
			if !errors.Is(err, errObservationChanged) {
				break
			}
		}
		if err != nil {
			return err
		}
		if row.Terminal == nil && row.StartedAt == nil {
			continue
		}
		found = true
		if selectors.matches(row) {
			row.key = listSortKey{Scope: scope, SortTime: stamp, RunKey: name,
				Command: listCommandSortKey{Display: row.CommandID, StemSHA256: SHA256([]byte(stem))}}
			if scope == ListScopeScoped {
				if row.Terminal != nil {
					row.key.SortTime = row.Terminal.UpdatedAt.UTC()
				} else {
					row.key.SortTime = row.StartedAt.UTC()
				}
			}
			snapshot.Runs = append(snapshot.Runs, row)
		}
	}
	if !found {
		snapshot.SkippedRuns++
	}
	return nil
}

func closeListRoot(root *os.Root) { _ = root.Close() }

func (selectors listSelectorKey) matches(row ObservedListing) bool {
	if selectors.Status != "" && (row.Terminal == nil || row.Terminal.Status != selectors.Status) {
		return false
	}
	for _, tag := range selectors.Tags {
		if !slices.Contains(row.Tags, tag) {
			return false
		}
	}
	if selectors.ContextRef != "" && !slices.Contains(row.ContextRefs, selectors.ContextRef) {
		return false
	}
	return true
}

func readListingSlot(repoRoot string, root *os.Root, stem string, row *ObservedListing, includeRunning bool, locker advisoryLocker) error {
	var marker *model.RunningMarker
	var markerInfo os.FileInfo
	var lock advisoryLockOutcome
	markerName := stem + ".running.json"
	if includeRunning {
		var err error
		marker, markerInfo, lock, err = probeObservationMarker(root, markerName, locker)
		if err != nil {
			return err
		}
	}
	statusName := stem + ".status.json"
	status, err := readObservationStatusAfterMarker(root, statusName, markerName, markerInfo)
	if err != nil {
		return err
	}
	if status != nil {
		if status.Schema != "" && status.Schema != model.StatusSchemaV1 {
			return fmt.Errorf("status artifact %q reports unsupported schema %q", statusName, status.Schema)
		}
		if err := validateListedStatus(repoRoot, filepath.Join(repoRoot, filepath.FromSlash(row.RunDir)), statusName, *status); err != nil {
			return err
		}
	}
	if observationIsTerminal(status, marker) {
		if (status.GitRevision == "") != (status.GitDirty == nil) {
			return fmt.Errorf("status artifact %q has incomplete Git provenance", statusName)
		}
		row.CommandID, row.Tags, row.AttemptID = status.CommandID, status.Tags, status.AttemptID
		row.GitRevision, row.GitDirty = status.GitRevision, status.GitDirty
		if len(status.ContextRefs) > 0 {
			row.ContextRefs = slices.Clone(status.ContextRefs)
		} else {
			row.ContextRefs = nil
		}
		row.Terminal = &RunListing{
			RunDir: row.RunDir, CommandID: status.CommandID, Tags: status.Tags, Status: status.Status,
			ExitCode: status.ExitCode, ExtractorStatus: status.ExtractorStatus, FailureCount: len(status.FailureSignatures), UpdatedAt: status.UpdatedAt,
			SummaryMarkdown: strings.TrimSuffix(status.SummaryPath, ".json") + ".md",
			SummaryJSON:     status.SummaryPath, StatusJSON: path.Join(row.RunDir, statusName),
		}
	} else if marker != nil {
		row.CommandID, row.Tags, row.AttemptID = marker.CommandID, marker.Tags, marker.AttemptID
		row.GitRevision, row.GitDirty = marker.GitRevision, marker.GitDirty
		if len(marker.ContextRefs) > 0 {
			row.ContextRefs = slices.Clone(marker.ContextRefs)
		} else {
			row.ContextRefs = nil
		}
		row.StartedAt, row.Liveness = &marker.StartedAt, observationLiveness(lock)
	}
	return nil
}
