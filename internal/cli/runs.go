package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/irootkernel/gaori/internal/artifacts"
	"github.com/irootkernel/gaori/internal/config"
	"github.com/irootkernel/gaori/internal/insights"
	"github.com/irootkernel/gaori/internal/model"
)

const runsUsage = "usage: gaori runs <list|show|stats|estimate>"
const runsListOptionsUsage = " [--scope standalone|scoped|all] [--run-id <id>] [--include-running] [--tag <tag> ...] [--status <status>] [--context-ref <ref>] [--limit <1..50>] [--cursor <token>]"
const runsListUsage = "usage: gaori runs list" + runsListOptionsUsage
const runsStatsUsage = "usage: gaori runs stats <command-id> [--git-revision <full-object-id>] [--include-dirty] [--limit <1..50>]"
const runsEstimateUsage = "usage: gaori runs estimate <command-id> --elapsed-ms <1..86400000> [--git-revision <full-object-id>] [--include-dirty] [--limit <1..50>]"

const (
	runsListObservationSchema     = "gaori.runs-list/v1"
	runsStatsObservationSchema    = "gaori.runs-stats/v1"
	runsEstimateObservationSchema = "gaori.runs-estimate/v1"
)

type runsListResult struct {
	Runs        []observedRunsListRow `json:"runs"`
	SkippedRuns int                   `json:"skipped_runs"`
}

func runsCommand(opts globalOptions, args []string, stdout, stderr io.Writer, info BuildInfo) int {
	if len(args) == 0 {
		return writeObservationFailureCode(opts, stdout, stderr, info, "invalid_arguments", errors.New(runsUsage))
	}
	switch args[0] {
	case "list":
		return runsListCommand(opts, args[1:], stdout, stderr, info)
	case "show":
		return runsShowCommand(opts, args[1:], stdout, stderr, info)
	case "stats":
		return runsStatsCommand(opts, args[1:], stdout, stderr, info)
	case "estimate":
		return runsEstimateCommand(opts, args[1:], stdout, stderr, info)
	default:
		return writeObservationFailureCode(opts, stdout, stderr, info, "invalid_arguments", errors.New(runsUsage))
	}
}

type singleContextRef struct {
	value string
	set   bool
}

func (ref *singleContextRef) String() string {
	return ref.value
}

func (ref *singleContextRef) Set(value string) error {
	if ref.set {
		return errors.New("--context-ref may be specified only once")
	}
	if value == "" {
		return errors.New("--context-ref requires a non-empty value")
	}
	ref.value = value
	ref.set = true
	return nil
}

func runsListCommand(opts globalOptions, args []string, stdout, stderr io.Writer, info BuildInfo) int {
	if opts.configSet || opts.outputDirSet || opts.OutputDir != "" || opts.ConfigPath != "" {
		return writeObservationFailureCode(opts, stdout, stderr, info, "invalid_arguments", errors.New("runs list does not support --config or --output-dir"))
	}

	fs := flag.NewFlagSet("runs list", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var tags stringList
	var contextRef singleContextRef
	var scope, status, cursor string
	var includeRunning bool
	var limit int
	fs.StringVar(&scope, "scope", "standalone", "standalone, scoped, or all")
	fs.BoolVar(&includeRunning, "include-running", false, "include non-terminal observation markers")
	fs.Var(&tags, "tag", "tag (repeatable)")
	fs.StringVar(&status, "status", "", "status")
	fs.Var(&contextRef, "context-ref", "correlation context ref")
	fs.IntVar(&limit, "limit", artifacts.DefaultListPageLimit, "maximum runs to report")
	fs.StringVar(&cursor, "cursor", "", "continue after this cursor")
	if err := fs.Parse(args); err != nil {
		return writeObservationFailureCode(opts, stdout, stderr, info, "invalid_arguments", err)
	}
	if len(fs.Args()) != 0 {
		return writeObservationFailureCode(opts, stdout, stderr, info, "invalid_arguments", errors.New(runsListUsage))
	}
	query := artifacts.ListSelectors{Tags: tags, Status: model.RunStatus(status), ContextRef: contextRef.value, IncludeRunning: includeRunning}
	if opts.runIDSet || opts.RunID != "" {
		query.RunID = &opts.RunID
	}
	var after *string
	fs.Visit(func(value *flag.Flag) {
		switch value.Name {
		case "scope":
			selected := artifacts.ListScope(scope)
			query.Scope = &selected
		case "cursor":
			after = &cursor
		}
	})
	return observedRunsList(opts, query, &limit, after, stdout, stderr, info)
}

type observedRunsListRow struct {
	RunDir          string                 `json:"run_dir"`
	CommandID       string                 `json:"command_id"`
	Tags            []string               `json:"tags"`
	Status          *model.RunStatus       `json:"status"`
	ExitCode        *int                   `json:"exit_code"`
	ExtractorStatus *model.ExtractorStatus `json:"extractor_status"`
	FailureCount    *int                   `json:"failure_count"`
	UpdatedAt       *time.Time             `json:"updated_at"`
	SummaryMarkdown *string                `json:"summary_markdown"`
	SummaryJSON     *string                `json:"summary_json"`
	StatusJSON      *string                `json:"status_json"`
	Scope           artifacts.ListScope    `json:"scope"`
	RunID           *string                `json:"run_id"`
	NativeID        string                 `json:"native_id"`
	RunRef          string                 `json:"run_ref,omitempty"`
	Liveness        *string                `json:"liveness"`
	AttemptID       string                 `json:"attempt_id,omitempty"`
	StartedAt       *time.Time             `json:"started_at,omitempty"`
	GitRevision     string                 `json:"git_revision,omitempty"`
	GitDirty        *bool                  `json:"git_dirty,omitempty"`
	ContextRefs     []string               `json:"context_refs,omitempty"`
}

func observedRunsList(opts globalOptions, selectors artifacts.ListSelectors, limit *int, cursor *string, stdout, stderr io.Writer, info BuildInfo) int {
	if err := artifacts.ValidateListPage(selectors, limit, cursor); err != nil {
		return writeObservationFailure(opts, stdout, stderr, info, err)
	}
	snapshot, err := artifacts.ListRuns(opts.RepoRoot, selectors)
	if err != nil {
		return writeObservationFailure(opts, stdout, stderr, info, err)
	}
	listed, err := snapshot.Page(limit, cursor)
	if err != nil {
		return writeObservationFailure(opts, stdout, stderr, info, err)
	}
	if opts.JSON {
		result := runsListResult{Runs: make([]observedRunsListRow, 0, len(listed.Runs)), SkippedRuns: listed.SkippedRuns}
		for _, run := range listed.Runs {
			runRef, _ := artifacts.SelfRunRef(run.NativeID)
			var contextRefs []string
			if len(run.ContextRefs) > 0 {
				contextRefs = slices.Clone(run.ContextRefs)
			}
			row := observedRunsListRow{RunDir: run.RunDir, CommandID: run.CommandID, Tags: run.Tags,
				Scope: run.Scope, RunID: run.RunID, NativeID: run.NativeID, RunRef: runRef, AttemptID: run.AttemptID, StartedAt: run.StartedAt,
				GitRevision: run.GitRevision, GitDirty: run.GitDirty, ContextRefs: contextRefs}
			if terminal := run.Terminal; terminal != nil {
				row.Status, row.ExitCode, row.ExtractorStatus = &terminal.Status, &terminal.ExitCode, &terminal.ExtractorStatus
				row.FailureCount, row.UpdatedAt = &terminal.FailureCount, &terminal.UpdatedAt
				row.SummaryMarkdown, row.SummaryJSON, row.StatusJSON = &terminal.SummaryMarkdown, &terminal.SummaryJSON, &terminal.StatusJSON
			} else {
				row.Liveness = &run.Liveness
			}
			result.Runs = append(result.Runs, row)
		}
		return writeObservationResult(opts, stdout, stderr, info, runsListObservationSchema, result, &observationPage{NextCursor: listed.NextCursor})
	}
	if len(listed.Runs) == 0 {
		writeLine(stdout, "No runs matched")
	}
	for _, run := range listed.Runs {
		writef(stdout, "%s\t%s\t%s\ttags=%s", run.Scope, run.NativeID, run.CommandID, strings.Join(run.Tags, ","))
		if terminal := run.Terminal; terminal != nil {
			writef(stdout, "\tstatus=%s\texit=%d\textractor=%s\tfailures=%d\n  summary: %s\n",
				terminal.Status, terminal.ExitCode, terminal.ExtractorStatus, terminal.FailureCount, terminal.SummaryMarkdown)
		} else {
			writef(stdout, "\tliveness=%s\tstarted_at=%s\n", run.Liveness, run.StartedAt.Format(time.RFC3339Nano))
		}
	}
	writef(stdout, "Runs: %d (skipped=%d)\n", len(listed.Runs), listed.SkippedRuns)
	if listed.NextCursor != nil {
		writef(stdout, "More runs available. Continue with --cursor %s\n", *listed.NextCursor)
	}
	return 0
}

type runsInsightOptions struct {
	commandID    string
	gitRevision  string
	includeDirty bool
	limit        int
	elapsedMS    int64
}

func parseRunsInsightOptions(command string, args []string) (runsInsightOptions, error) {
	usage := runsStatsUsage
	if command == "estimate" {
		usage = runsEstimateUsage
	}
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return runsInsightOptions{}, fmt.Errorf("%s", usage)
	}
	opts := runsInsightOptions{commandID: args[0], limit: insights.DefaultLimit}
	fs := flag.NewFlagSet("runs "+command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&opts.gitRevision, "git-revision", "", "full Git object ID")
	fs.BoolVar(&opts.includeDirty, "include-dirty", false, "include dirty samples for the selected revision")
	fs.IntVar(&opts.limit, "limit", insights.DefaultLimit, "maximum matching runs")
	if command == "estimate" {
		fs.Int64Var(&opts.elapsedMS, "elapsed-ms", 0, "caller-observed elapsed milliseconds")
	}
	if err := fs.Parse(args[1:]); err != nil {
		return runsInsightOptions{}, err
	}
	if len(fs.Args()) != 0 {
		return runsInsightOptions{}, fmt.Errorf("%s", usage)
	}
	if opts.limit < insights.MinimumLimit || opts.limit > insights.MaximumLimit {
		return runsInsightOptions{}, fmt.Errorf("--limit must be between %d and %d", insights.MinimumLimit, insights.MaximumLimit)
	}
	if command == "estimate" && (opts.elapsedMS < 1 || opts.elapsedMS > 86400000) {
		return runsInsightOptions{}, fmt.Errorf("--elapsed-ms must be between 1 and 86400000")
	}
	return opts, nil
}

func loadRunsInsightStats(global globalOptions, command string, args []string) (insights.CommandStats, runsInsightOptions, string, error) {
	if global.outputDirSet || global.runIDSet || global.OutputDir != "" || global.RunID != "" {
		return insights.CommandStats{}, runsInsightOptions{}, "invalid_arguments", fmt.Errorf("runs %s supports only the --repo, --config, and --json global options", command)
	}
	opts, err := parseRunsInsightOptions(command, args)
	if err != nil {
		return insights.CommandStats{}, runsInsightOptions{}, "invalid_arguments", err
	}
	cfg, _, err := config.Load(global.RepoRoot, global.ConfigPath, false)
	if err != nil {
		return insights.CommandStats{}, runsInsightOptions{}, configLoadObservationCode(global.ConfigPath, err), err
	}
	if _, ok := cfg.Commands[opts.commandID]; !ok {
		return insights.CommandStats{}, runsInsightOptions{}, "invalid_arguments", fmt.Errorf("command %q is not configured", opts.commandID)
	}
	selector, err := insights.NewSelector(opts.gitRevision, opts.includeDirty)
	if err != nil {
		return insights.CommandStats{}, runsInsightOptions{}, "invalid_arguments", err
	}
	stats, err := insights.LoadCommandStats(global.RepoRoot, opts.commandID, selector, opts.limit)
	if err != nil {
		return insights.CommandStats{}, runsInsightOptions{}, observationCodeForExit(err, "invalid_arguments"), err
	}
	return stats, opts, "", nil
}

func runsStatsCommand(opts globalOptions, args []string, stdout, stderr io.Writer, info BuildInfo) int {
	stats, _, code, err := loadRunsInsightStats(opts, "stats", args)
	if err != nil {
		return writeObservationFailureCode(opts, stdout, stderr, info, code, err)
	}
	if opts.JSON {
		return writeObservationResult(opts, stdout, stderr, info, runsStatsObservationSchema, stats, nil)
	}
	writeCommandStats(stdout, stats)
	return 0
}

func runsEstimateCommand(opts globalOptions, args []string, stdout, stderr io.Writer, info BuildInfo) int {
	stats, parsed, code, err := loadRunsInsightStats(opts, "estimate", args)
	if err != nil {
		return writeObservationFailureCode(opts, stdout, stderr, info, code, err)
	}
	estimate := insights.EstimateCommand(stats, parsed.elapsedMS)
	if opts.JSON {
		return writeObservationResult(opts, stdout, stderr, info, runsEstimateObservationSchema, estimate, nil)
	}
	writeCommandEstimate(stdout, estimate)
	return 0
}

func writeSelector(w io.Writer, selector insights.Selector) {
	writef(w, "Selector: policy=%s", selector.Policy)
	if selector.GitRevision != "" {
		writef(w, " revision=%s", selector.GitRevision)
	}
	writeString(w, "\n")
}

func writeRecentChange(w io.Writer, change insights.RecentChange) {
	writef(w, "Recent change: availability=%s", change.Availability)
	if change.DeltaMS != nil && change.DeltaPercent != nil {
		writef(w, " direction=%s delta_ms=%d delta_percent=%.1f%%", change.Direction, *change.DeltaMS, *change.DeltaPercent)
	}
	writeString(w, "\n")
}

func writeCommandStats(w io.Writer, stats insights.CommandStats) {
	writef(w, "Schema: %s\nCommand: %s\n", stats.Schema, stats.CommandID)
	writeSelector(w, stats.Selector)
	writef(w, "Limit: %d\nAvailability: %s\nSamples: observed=%d skipped=%d\n", stats.Limit, stats.Availability, stats.ObservedTerminalCount, stats.SkippedRuns)
	if stats.OldestSampleAt == nil || stats.NewestSampleAt == nil {
		writeLine(w, "Sample span: unavailable")
	} else {
		writef(w, "Sample span: oldest=%s newest=%s\n", stats.OldestSampleAt.Format(time.RFC3339Nano), stats.NewestSampleAt.Format(time.RFC3339Nano))
	}
	writeLine(w, "Outcomes:")
	for _, status := range []model.RunStatus{model.RunStatusPassed, model.RunStatusFailed, model.RunStatusTimedOut, model.RunStatusKilled, model.RunStatusInternalErr} {
		outcome := stats.Outcomes[string(status)]
		writef(w, "  %s: count=%d percentage=%.1f%%", status, outcome.Count, outcome.Percentage)
		if outcome.Distribution == nil {
			writeString(w, " duration=unavailable\n")
			continue
		}
		d := outcome.Distribution
		writef(w, " duration_count=%d min_ms=%d max_ms=%d mean_ms=%d median_ms=%d p80_ms=%d p90_ms=%d\n", d.Count, d.MinMS, d.MaxMS, d.MeanMS, d.MedianMS, d.P80MS, d.P90MS)
	}
	writeRecentChange(w, stats.RecentChange)
	writef(w, "Failure evidence: classified=%d unclassified=%d degraded=%d\n", stats.ClassifiedFailedRuns, stats.UnclassifiedFailedRuns, stats.DegradedFailureEvidenceRuns)
	writeLine(w, "Recurring failures:")
	if len(stats.RecurringFailures) == 0 {
		writeLine(w, "  none")
	}
	for _, failure := range stats.RecurringFailures {
		writef(w, "  signature=%q runs=%d latest=%s summary=%s failure=%s\n", failure.Signature, failure.RunCount, failure.LatestRunAt.Format(time.RFC3339Nano), failure.LatestSummaryPath, failure.LatestFailureID)
	}
}

func writeCommandEstimate(w io.Writer, estimate insights.Estimate) {
	writef(w, "Schema: %s\nCommand: %s\n", estimate.Schema, estimate.CommandID)
	writeSelector(w, estimate.Selector)
	writef(w, "Elapsed: %d ms\nSuccessful samples: %d\nAvailability: %s\n", estimate.ElapsedMS, estimate.SuccessfulSampleCount, estimate.Availability)
	if estimate.HistoricalCompletedCount == nil || estimate.HistoricalCompletedPercent == nil {
		writeLine(w, "Historical completed: unavailable")
	} else {
		writef(w, "Historical completed: count=%d percentage=%.1f%%\n", *estimate.HistoricalCompletedCount, *estimate.HistoricalCompletedPercent)
	}
	writeLine(w, "Targets:")
	for _, name := range []string{"mean", "median", "p80", "p90"} {
		target, ok := estimate.Targets[name]
		if !ok {
			writef(w, "  %s: unavailable\n", name)
			continue
		}
		writef(w, "  %s: target_ms=%d", name, target.TargetMS)
		if target.TargetReached {
			writeString(w, " reached=true\n")
		} else {
			writef(w, " remaining_ms=%d\n", target.RemainingMS)
		}
	}
	writef(w, "Conditional remaining: availability=%s count=%d", estimate.Conditional.Availability, estimate.Conditional.Count)
	if estimate.Conditional.Availability == insights.Available {
		writef(w, " mean_ms=%d median_ms=%d p80_ms=%d", estimate.Conditional.MeanMS, estimate.Conditional.MedianMS, estimate.Conditional.P80MS)
	}
	writeString(w, "\n")
	writeRecentChange(w, estimate.RecentChange)
}

type runsListSelectors struct {
	tags   []string
	status model.RunStatus
	limit  int
}

func parseRunsListSelectors(tags stringList, status string, limit int) (runsListSelectors, error) {
	selectors := runsListSelectors{limit: limit}
	if len(tags) > 0 {
		canonical, err := config.ValidateTags(tags, "validate run listing tags")
		if err != nil {
			return runsListSelectors{}, err
		}
		selectors.tags = canonical
	}
	if status != "" {
		if !artifacts.IsKnownRunStatus(model.RunStatus(status)) {
			return runsListSelectors{}, model.NewGaoriError(model.ExitCodeConfigError, "validate run listing status",
				fmt.Errorf("unsupported status %q", status))
		}
		selectors.status = model.RunStatus(status)
	}
	if limit < 0 {
		return runsListSelectors{}, model.NewGaoriError(model.ExitCodeConfigError, "validate run listing limit",
			fmt.Errorf("--limit must not be negative"))
	}
	return selectors, nil
}

func (s runsListSelectors) apply(runs []artifacts.RunListing) []artifacts.RunListing {
	selected := make([]artifacts.RunListing, 0, len(runs))
	for _, run := range runs {
		if s.status != "" && run.Status != s.status {
			continue
		}
		if !hasAllTags(run.Tags, s.tags) {
			continue
		}
		selected = append(selected, run)
		if s.limit > 0 && len(selected) == s.limit {
			break
		}
	}
	return selected
}

func hasAllTags(runTags, required []string) bool {
	for _, tag := range required {
		if !slices.Contains(runTags, tag) {
			return false
		}
	}
	return true
}
