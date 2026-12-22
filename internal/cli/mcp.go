package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/irootkernel/gaori/internal/artifacts"
	"github.com/irootkernel/gaori/internal/config"
	"github.com/irootkernel/gaori/internal/insights"
	"github.com/irootkernel/gaori/internal/model"
	"github.com/irootkernel/gaori/internal/runner"
	"github.com/irootkernel/gaori/internal/safety"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	defaultMCPWait     = 50 * time.Second
	maxMCPWait         = 50 * time.Second
	mcpDrainWait       = 3 * time.Second
	maxMCPInvocationID = 24
	maxMCPListedRuns   = 50
)

type mcpPhase string

const (
	mcpPhaseQueued        mcpPhase = "queued"
	mcpPhaseExecuting     mcpPhase = "executing"
	mcpPhaseMaterializing mcpPhase = "materializing"
	mcpPhaseFinished      mcpPhase = "finished"
)

type mcpRunError struct {
	ExitCode int    `json:"exit_code"`
	Message  string `json:"message"`
}

type mcpSnapshot struct {
	InvocationID          string       `json:"invocation_id"`
	Revision              int64        `json:"revision"`
	Phase                 mcpPhase     `json:"phase"`
	CreatedAt             time.Time    `json:"created_at"`
	UpdatedAt             time.Time    `json:"updated_at"`
	CancellationRequested bool         `json:"cancellation_requested"`
	Changed               bool         `json:"changed"`
	Result                *runResult   `json:"result,omitempty"`
	Error                 *mcpRunError `json:"gaori_error,omitempty"`
}

type mcpInvocation struct {
	mu                   sync.Mutex
	snapshot             mcpSnapshot
	changed              chan struct{}
	cancel               context.CancelFunc
	startGate            *runner.StartGate
	done                 chan struct{}
	finalizedSummaryPath string
	mode                 model.RunMode
	commandID            string
	executingAt          time.Time
}

func (i *mcpInvocation) read() mcpSnapshot {
	i.mu.Lock()
	defer i.mu.Unlock()
	snapshot := i.snapshot
	snapshot.Changed = false
	return snapshot
}

func (i *mcpInvocation) transition(phase mcpPhase) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.snapshot.Phase == mcpPhaseFinished || i.snapshot.Phase == phase {
		return
	}
	i.snapshot.Phase = phase
	if phase == mcpPhaseExecuting && i.executingAt.IsZero() {
		i.executingAt = time.Now().UTC()
	}
	i.bumpLocked()
}

func (i *mcpInvocation) finish(result *runResult, err error, redactor *safety.Redactor, repoRoot string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.snapshot.Phase = mcpPhaseFinished
	i.snapshot.Result = result
	if result != nil {
		i.finalizedSummaryPath = canonicalMCPPath(repoRoot, result.SummaryJSON)
	}
	if err != nil {
		i.snapshot.Error = &mcpRunError{ExitCode: model.ExitCodeFor(err), Message: safeMCPErrorMessage(err, redactor)}
	}
	i.bumpLocked()
	close(i.done)
}

func canonicalMCPPath(repoRoot, path string) string {
	if !filepath.IsAbs(path) {
		path = filepath.Join(repoRoot, path)
	}
	canonical, err := filepath.EvalSymlinks(path)
	if err != nil {
		return ""
	}
	return canonical
}

func safeMCPErrorMessage(err error, redactor *safety.Redactor) string {
	if redactor != nil {
		return safety.BoundBytes(redactor.Apply(err.Error()), safety.MaxExcerptBytes)
	}
	var gaoriErr *model.GaoriError
	if model.As(err, &gaoriErr) && gaoriErr.Op != "" {
		return safety.BoundBytes(gaoriErr.Op+": request failed", safety.MaxExcerptBytes)
	}
	return "run request failed"
}

func (i *mcpInvocation) requestCancel() bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.snapshot.Phase == mcpPhaseFinished || i.snapshot.CancellationRequested {
		return false
	}
	i.snapshot.CancellationRequested = true
	i.bumpLocked()
	i.startGate.Cancel(i.cancel)
	return true
}

func (i *mcpInvocation) bumpLocked() {
	i.snapshot.Revision++
	i.snapshot.UpdatedAt = time.Now().UTC()
	close(i.changed)
	i.changed = make(chan struct{})
}

type mcpManager struct {
	mu          sync.Mutex
	nextID      uint64
	invocations map[string]*mcpInvocation
	repoRoot    string
	configPath  string
	outputDir   string
	// drainWait overrides mcpDrainWait in tests; <= 0 uses mcpDrainWait.
	drainWait time.Duration
	// openOwned injects raw-reload faults in tests; nil uses production.
	openOwned ownedOpener
}

func (m *mcpManager) effectiveDrainWait() time.Duration {
	if m.drainWait > 0 {
		return m.drainWait
	}
	return mcpDrainWait
}

func newMCPManager(opts globalOptions) *mcpManager {
	return &mcpManager{invocations: make(map[string]*mcpInvocation), repoRoot: opts.RepoRoot, configPath: opts.ConfigPath, outputDir: opts.OutputDir}
}

func (m *mcpManager) start(req model.RunRequest) mcpSnapshot {
	m.mu.Lock()
	m.nextID++
	id := fmt.Sprintf("run-%06d", m.nextID)
	ctx, cancel := context.WithCancel(context.Background())
	startGate := runner.NewStartGate()
	ctx = runner.WithStartGate(ctx, startGate)
	ctx = runner.WithStripEnv(ctx, "AQUARIUM_CONTEXT")
	now := time.Now().UTC()
	inv := &mcpInvocation{
		snapshot:  mcpSnapshot{InvocationID: id, Revision: 1, Phase: mcpPhaseQueued, CreatedAt: now, UpdatedAt: now},
		changed:   make(chan struct{}),
		cancel:    cancel,
		startGate: startGate,
		done:      make(chan struct{}),
		mode:      req.Mode,
		commandID: req.CommandID,
	}
	m.invocations[id] = inv
	m.mu.Unlock()

	req.RepoRoot = m.repoRoot
	req.ConfigPath = m.configPath
	req.OutputDir = m.outputDir
	req.IgnoreAmbientContext = true
	go func() {
		var runRedactor *safety.Redactor
		result, _, err := executeRunContext(ctx, req, runner.ExecuteContextOnly, executionObserver{
			phase: func(phase executionPhase) {
				if phase == executionPhaseExecuting {
					inv.transition(mcpPhaseExecuting)
				} else {
					inv.transition(mcpPhaseMaterializing)
				}
			},
			redactor: func(redactor safety.Redactor) {
				runRedactor = &redactor
			},
			openOwned: m.openOwned,
		})
		if err != nil {
			inv.finish(nil, err, runRedactor, m.repoRoot)
			return
		}
		inv.finish(&result, nil, runRedactor, m.repoRoot)
	}()
	snapshot := inv.read()
	snapshot.Changed = true
	return snapshot
}

func (m *mcpManager) lookup(id string) (*mcpInvocation, error) {
	if !validMCPInvocationID(id) {
		return nil, fmt.Errorf("unknown invocation id")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	inv, ok := m.invocations[id]
	if !ok {
		return nil, fmt.Errorf("unknown invocation id")
	}
	return inv, nil
}

func validMCPInvocationID(id string) bool {
	if len(id) < len("run-")+6 || len(id) > maxMCPInvocationID || id[:len("run-")] != "run-" {
		return false
	}
	for _, char := range id[len("run-"):] {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

func (m *mcpManager) wait(ctx context.Context, id string, after int64, timeout time.Duration) (mcpSnapshot, error) {
	inv, err := m.lookup(id)
	if err != nil {
		return mcpSnapshot{}, err
	}
	inv.mu.Lock()
	current := inv.snapshot
	if after > current.Revision {
		inv.mu.Unlock()
		return mcpSnapshot{}, fmt.Errorf("after_revision %d exceeds current revision %d", after, current.Revision)
	}
	if current.Revision > after || current.Phase == mcpPhaseFinished {
		current.Changed = current.Revision > after
		inv.mu.Unlock()
		return current, nil
	}
	changed := inv.changed
	inv.mu.Unlock()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-changed:
		snapshot := inv.read()
		snapshot.Changed = true
		return snapshot, nil
	case <-timer.C:
		snapshot := inv.read()
		snapshot.Changed = false
		return snapshot, nil
	case <-ctx.Done():
		return mcpSnapshot{}, ctx.Err()
	}
}

func (m *mcpManager) await(ctx context.Context, id string) (mcpSnapshot, error) {
	inv, err := m.lookup(id)
	if err != nil {
		return mcpSnapshot{}, err
	}
	inv.mu.Lock()
	if inv.snapshot.Phase == mcpPhaseFinished {
		snapshot := inv.snapshot
		snapshot.Changed = false
		inv.mu.Unlock()
		return snapshot, nil
	}
	done := inv.done
	inv.mu.Unlock()
	select {
	case <-done:
		return inv.read(), nil
	case <-ctx.Done():
		return mcpSnapshot{}, ctx.Err()
	}
}

func (m *mcpManager) close() {
	m.mu.Lock()
	all := make([]*mcpInvocation, 0, len(m.invocations))
	for _, inv := range m.invocations {
		all = append(all, inv)
	}
	m.mu.Unlock()
	// requestCancel may wait for an in-flight process start to resolve. This
	// preserves the guarantee that shutdown never returns while a child can
	// still start outside cancellation ownership. The bounded drain begins only
	// after every invocation has crossed that start gate.
	for _, inv := range all {
		inv.requestCancel()
	}
	drainCtx, cancelDrain := context.WithTimeout(context.Background(), m.effectiveDrainWait())
	defer cancelDrain()
	waitMCPInvocations(drainCtx, all)
}

func waitMCPInvocations(ctx context.Context, all []*mcpInvocation) {
	for _, inv := range all {
		select {
		case <-inv.done:
		case <-ctx.Done():
			return
		}
	}
}

type startConfiguredInput struct {
	CommandID   string   `json:"command_id" jsonschema:"configured command identifier"`
	ContextRefs []string `json:"context_refs,omitempty" jsonschema:"optional opaque correlation context refs (up to 16)"`
}
type startAdHocInput struct {
	Argv        []string `json:"argv" jsonschema:"child argv without a shell"`
	Tags        []string `json:"tags" jsonschema:"canonical rule selector tags"`
	Parser      string   `json:"parser,omitempty" jsonschema:"built-in parser label; defaults to generic"`
	TimeoutSec  *int     `json:"timeout_sec,omitempty" jsonschema:"command timeout from 1 through 86400; defaults to 600"`
	ContextRefs []string `json:"context_refs,omitempty" jsonschema:"optional opaque correlation context refs (up to 16)"`
}
type invocationInput struct {
	InvocationID string `json:"invocation_id" jsonschema:"session-local invocation identifier"`
}
type waitInput struct {
	InvocationID  string `json:"invocation_id"`
	AfterRevision int64  `json:"after_revision"`
	TimeoutMS     *int   `json:"timeout_ms,omitempty" jsonschema:"wait timeout from 1 through 50000; defaults to 50000"`
}
type cancelOutput struct {
	Accepted bool        `json:"accepted" jsonschema:"true only when this call records the first cancellation request for an unfinished invocation; it does not guarantee a killed final result or stop artifact materialization"`
	Snapshot mcpSnapshot `json:"snapshot"`
}
type excerptInput struct {
	InvocationID string `json:"invocation_id"`
	FailureID    string `json:"failure_id"`
}
type excerptOutput struct {
	FailureID   string `json:"failure_id"`
	ExcerptPath string `json:"excerpt_path"`
	Content     string `json:"content"`
}

type commandStatsInput struct {
	CommandID    string `json:"command_id" jsonschema:"configured command identifier"`
	GitRevision  string `json:"git_revision,omitempty" jsonschema:"optional full lowercase Git object ID"`
	IncludeDirty bool   `json:"include_dirty,omitempty" jsonschema:"include dirty samples for the selected revision"`
	Limit        *int   `json:"limit,omitempty" jsonschema:"maximum matching runs from 1 through 50; defaults to 20"`
}

type runEstimateInput struct {
	InvocationID string `json:"invocation_id" jsonschema:"session-local invocation identifier"`
	GitRevision  string `json:"git_revision,omitempty" jsonschema:"optional full lowercase Git object ID"`
	IncludeDirty bool   `json:"include_dirty,omitempty" jsonschema:"include dirty samples for the selected revision"`
}

type mcpRunEstimate struct {
	Schema            string             `json:"schema"`
	InvocationID      string             `json:"invocation_id"`
	Revision          int64              `json:"revision"`
	Phase             mcpPhase           `json:"phase"`
	UnsupportedReason string             `json:"unsupported_reason,omitempty"`
	ElapsedMS         *int64             `json:"elapsed_ms,omitempty"`
	Estimate          *insights.Estimate `json:"estimate,omitempty"`
	ActualDurationMS  *int64             `json:"actual_duration_ms,omitempty"`
	Result            *runResult         `json:"result,omitempty"`
	Error             *mcpRunError       `json:"gaori_error,omitempty"`
}

// listRunsInput mirrors the `runs list` selectors. Every field carries omitempty
// because jsonschema-go marks any field without it required, which would reject a
// call with no arguments.
type listRunsInput struct {
	Tags   []string `json:"tags,omitempty" jsonschema:"canonical rule selector tags; every listed tag must be present on the run"`
	Status string   `json:"status,omitempty" jsonschema:"one terminal run status: passed, failed, timed_out, killed, or internal_error"`
	Limit  *int     `json:"limit,omitempty" jsonschema:"maximum runs to report from 1 through 50; defaults to 50"`
}

type listRunsOutput struct {
	Runs          []artifacts.RunListing `json:"runs"`
	SkippedRuns   int                    `json:"skipped_runs"`
	RunsTruncated bool                   `json:"runs_truncated" jsonschema:"true when the record cap or byte budget dropped a run these selectors would otherwise report"`
}

// mcpResponseEnvelopeBytes covers the transport wrapper the SDK adds around a
// tool result: the content array, the text-block object, the structured-content
// key, and their separators.
const mcpResponseEnvelopeBytes = 1024

// mcpResponseSize estimates the bytes a client receives for one tool result. The
// SDK carries a typed output twice, once as structured content and once as a JSON
// text fallback, and the text copy is escaped as a JSON string, so it is larger
// than the structured copy rather than equal to it.
func mcpResponseSize(out listRunsOutput) (int, error) {
	structured, err := json.Marshal(out)
	if err != nil {
		return 0, err
	}
	fallback, err := json.Marshal(string(structured))
	if err != nil {
		return 0, err
	}
	return len(structured) + len(fallback) + mcpResponseEnvelopeBytes, nil
}

// boundMCPRunListings returns the longest prefix of runs whose response fits both
// the record cap and the surfaced-evidence byte budget.
//
// The record cap alone is not a bound: listing copies command IDs, tags, and
// extractor status out of a status artifact without validating their length, so
// one hand-edited artifact could otherwise produce a very large response. The
// budget applies to the response a client receives, not to the sum of the record
// payloads, so it is measured through mcpResponseSize.
func boundMCPRunListings(runs []artifacts.RunListing, limit int) ([]artifacts.RunListing, bool) {
	if limit > len(runs) {
		limit = len(runs)
	}
	for count := limit; count > 0; count-- {
		size, err := mcpResponseSize(listRunsOutput{Runs: runs[:count], RunsTruncated: count < len(runs)})
		if err != nil {
			continue
		}
		if size <= safety.MaxSummaryBytes {
			return runs[:count], count < len(runs)
		}
	}
	return runs[:0], len(runs) > 0
}

func (m *mcpManager) commandStats(commandID, gitRevision string, includeDirty bool, limit int) (insights.CommandStats, error) {
	if m.outputDir != "" {
		return insights.CommandStats{}, fmt.Errorf("historical insights are unavailable when the server uses a caller-selected output directory")
	}
	cfg, _, err := config.Load(m.repoRoot, m.configPath, false)
	if err != nil {
		return insights.CommandStats{}, errors.New(safeMCPErrorMessage(err, nil))
	}
	if _, ok := cfg.Commands[commandID]; !ok {
		return insights.CommandStats{}, errors.New("validate insights command: request failed")
	}
	selector, err := insights.NewSelector(gitRevision, includeDirty)
	if err != nil {
		return insights.CommandStats{}, errors.New(safeMCPErrorMessage(err, nil))
	}
	stats, err := insights.LoadCommandStats(m.repoRoot, commandID, selector, limit)
	if err != nil {
		return insights.CommandStats{}, errors.New(safeMCPErrorMessage(err, nil))
	}
	if err := ensureBoundedMCPInsight(stats); err != nil {
		return insights.CommandStats{}, err
	}
	return stats, nil
}

func ensureBoundedMCPInsight(value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return errors.New("historical insight response is unavailable")
	}
	fallback, err := json.Marshal(string(encoded))
	if err != nil || len(encoded)+len(fallback)+mcpResponseEnvelopeBytes > safety.MaxSummaryBytes {
		return errors.New("historical insight response is unavailable")
	}
	return nil
}

func (m *mcpManager) estimateRun(invocationID, gitRevision string, includeDirty bool) (mcpRunEstimate, error) {
	if m.outputDir != "" {
		return mcpRunEstimate{}, fmt.Errorf("historical insights are unavailable when the server uses a caller-selected output directory")
	}
	inv, err := m.lookup(invocationID)
	if err != nil {
		return mcpRunEstimate{}, err
	}
	if _, err := insights.NewSelector(gitRevision, includeDirty); err != nil {
		return mcpRunEstimate{}, errors.New(safeMCPErrorMessage(err, nil))
	}

	inv.mu.Lock()
	snapshot := inv.snapshot
	mode := inv.mode
	commandID := inv.commandID
	executingAt := inv.executingAt
	inv.mu.Unlock()

	out := mcpRunEstimate{
		Schema:       "gaori-run-estimate.v1",
		InvocationID: snapshot.InvocationID,
		Revision:     snapshot.Revision,
		Phase:        snapshot.Phase,
	}
	if mode != model.RunModeConfigured {
		out.UnsupportedReason = "configured_runs_only"
		return out, nil
	}
	switch snapshot.Phase {
	case mcpPhaseQueued:
		return out, nil
	case mcpPhaseExecuting:
		if executingAt.IsZero() {
			return mcpRunEstimate{}, errors.New("run estimate is unavailable")
		}
		elapsedMS := time.Since(executingAt).Milliseconds()
		if elapsedMS < 1 {
			elapsedMS = 1
		}
		stats, err := m.commandStats(commandID, gitRevision, includeDirty, insights.DefaultLimit)
		if err != nil {
			return mcpRunEstimate{}, err
		}
		estimate := insights.EstimateCommand(stats, elapsedMS)
		out.ElapsedMS = &elapsedMS
		out.Estimate = &estimate
	case mcpPhaseMaterializing:
		return out, nil
	case mcpPhaseFinished:
		out.Result = snapshot.Result
		out.Error = snapshot.Error
		if snapshot.Result != nil {
			duration := snapshot.Result.DurationMS
			out.ActualDurationMS = &duration
		}
	default:
		return mcpRunEstimate{}, errors.New("run estimate is unavailable")
	}
	if err := ensureBoundedMCPInsight(out); err != nil {
		return mcpRunEstimate{}, err
	}
	return out, nil
}

func newMCPServer(manager *mcpManager, info BuildInfo) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "gaori", Version: info.Version}, &mcp.ServerOptions{Instructions: "Gaori runs selected test commands and returns factual evidence. Command status and exit_code are authoritative; extractor_status describes evidence only. Prefer await_run for terminal completion or wait_run for revision changes; do not poll the process. Cancel only with explicit user intent. Raw logs may contain unredacted values and are never returned by these tools. Gaori evidence does not grant review or final acceptance."})
	readOnly := mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true}
	write := mcp.ToolAnnotations{ReadOnlyHint: false}
	cancel := mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: boolPointer(true), OpenWorldHint: boolPointer(false)}
	mcp.AddTool(server, &mcp.Tool{Name: "start_configured_run", Description: "Start a configured Gaori test run and return immediately.", Annotations: &write}, func(_ context.Context, _ *mcp.CallToolRequest, in startConfiguredInput) (*mcp.CallToolResult, mcpSnapshot, error) {
		if in.CommandID == "" {
			return nil, mcpSnapshot{}, fmt.Errorf("command_id is required")
		}
		if err := safety.ValidateExplicitContextRefs(in.ContextRefs); err != nil {
			return nil, mcpSnapshot{}, err
		}
		return nil, manager.start(model.RunRequest{
			Mode:                 model.RunModeConfigured,
			CommandID:            in.CommandID,
			ContextRefs:          slices.Clone(in.ContextRefs),
			IgnoreAmbientContext: true,
		}), nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "start_ad_hoc_run", Description: "Start a tagged ad-hoc Gaori test run and return immediately.", Annotations: &write, InputSchema: boundedIntegerInputSchema[startAdHocInput]("timeout_sec", 1, 86400)}, func(_ context.Context, _ *mcp.CallToolRequest, in startAdHocInput) (*mcp.CallToolResult, mcpSnapshot, error) {
		if len(in.Argv) == 0 {
			return nil, mcpSnapshot{}, fmt.Errorf("argv is required")
		}
		if err := safety.ValidateExplicitContextRefs(in.ContextRefs); err != nil {
			return nil, mcpSnapshot{}, err
		}
		timeoutSec := 0
		if in.TimeoutSec != nil {
			if *in.TimeoutSec < 1 || *in.TimeoutSec > 86400 {
				return nil, mcpSnapshot{}, fmt.Errorf("timeout_sec must be between 1 and 86400")
			}
			timeoutSec = *in.TimeoutSec
		}
		return nil, manager.start(model.RunRequest{
			Mode:                 model.RunModeAdHoc,
			Tags:                 in.Tags,
			Parser:               in.Parser,
			TimeoutSec:           timeoutSec,
			CommandArgv:          in.Argv,
			ContextRefs:          slices.Clone(in.ContextRefs),
			IgnoreAmbientContext: true,
		}), nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "get_run", Description: "Read the current snapshot of a session-local Gaori run.", Annotations: &readOnly}, func(_ context.Context, _ *mcp.CallToolRequest, in invocationInput) (*mcp.CallToolResult, mcpSnapshot, error) {
		inv, err := manager.lookup(in.InvocationID)
		if err != nil {
			return nil, mcpSnapshot{}, err
		}
		return nil, inv.read(), nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "wait_run", Description: "Wait up to 50 seconds for a run revision change without cancelling the run.", Annotations: &readOnly, InputSchema: boundedIntegerInputSchema[waitInput]("timeout_ms", 1, 50000)}, func(ctx context.Context, _ *mcp.CallToolRequest, in waitInput) (*mcp.CallToolResult, mcpSnapshot, error) {
		if in.AfterRevision < 0 {
			return nil, mcpSnapshot{}, fmt.Errorf("after_revision must not be negative")
		}
		timeout := defaultMCPWait
		if in.TimeoutMS != nil {
			if *in.TimeoutMS < 1 || *in.TimeoutMS > int(maxMCPWait/time.Millisecond) {
				return nil, mcpSnapshot{}, fmt.Errorf("timeout_ms must be between 1 and 50000")
			}
			timeout = time.Duration(*in.TimeoutMS) * time.Millisecond
		}
		out, err := manager.wait(ctx, in.InvocationID, in.AfterRevision, timeout)
		return nil, out, err
	})
	mcp.AddTool(server, &mcp.Tool{Name: "await_run", Description: "Wait for a session-local Gaori run to finish without cancelling or changing the run.", Annotations: &readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in invocationInput) (*mcp.CallToolResult, mcpSnapshot, error) {
		out, err := manager.await(ctx, in.InvocationID)
		return nil, out, err
	})
	mcp.AddTool(server, &mcp.Tool{Name: "cancel_run", Description: "Record the first cancellation request for an unfinished Gaori invocation and return its current snapshot. accepted reports whether this call recorded that request; clients must wait for finished and use the final command result.", Annotations: &cancel}, func(_ context.Context, _ *mcp.CallToolRequest, in invocationInput) (*mcp.CallToolResult, cancelOutput, error) {
		inv, err := manager.lookup(in.InvocationID)
		if err != nil {
			return nil, cancelOutput{}, err
		}
		accepted := inv.requestCancel()
		return nil, cancelOutput{Accepted: accepted, Snapshot: inv.read()}, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "get_excerpt", Description: "Return one bounded redacted failure excerpt from a finished run.", Annotations: &readOnly}, func(_ context.Context, _ *mcp.CallToolRequest, in excerptInput) (*mcp.CallToolResult, excerptOutput, error) {
		inv, err := manager.lookup(in.InvocationID)
		if err != nil {
			return nil, excerptOutput{}, err
		}
		out, err := inv.excerpt(manager.repoRoot, in.FailureID)
		if err != nil {
			return nil, excerptOutput{}, fmt.Errorf("get excerpt: evidence unavailable")
		}
		return nil, out, nil
	})
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_command_stats",
		Description: "Return bounded artifact-backed statistics for one configured command without starting or changing a run.",
		Annotations: &readOnly,
		InputSchema: boundedIntegerInputSchema[commandStatsInput]("limit", insights.MinimumLimit, insights.MaximumLimit),
	}, func(_ context.Context, _ *mcp.CallToolRequest, in commandStatsInput) (*mcp.CallToolResult, insights.CommandStats, error) {
		if in.CommandID == "" {
			return nil, insights.CommandStats{}, fmt.Errorf("command_id is required")
		}
		limit := insights.DefaultLimit
		if in.Limit != nil {
			if *in.Limit < insights.MinimumLimit || *in.Limit > insights.MaximumLimit {
				return nil, insights.CommandStats{}, fmt.Errorf("limit must be between %d and %d", insights.MinimumLimit, insights.MaximumLimit)
			}
			limit = *in.Limit
		}
		stats, err := manager.commandStats(in.CommandID, in.GitRevision, in.IncludeDirty, limit)
		return nil, stats, err
	})
	mcp.AddTool(server, &mcp.Tool{
		Name:        "estimate_run",
		Description: "Read one session-local invocation phase and, only while a configured command is executing, calculate a historical estimate without changing the invocation.",
		Annotations: &readOnly,
	}, func(_ context.Context, _ *mcp.CallToolRequest, in runEstimateInput) (*mcp.CallToolResult, mcpRunEstimate, error) {
		out, err := manager.estimateRun(in.InvocationID, in.GitRevision, in.IncludeDirty)
		return nil, out, err
	})
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_runs",
		Description: "List completed standalone Gaori runs from redacted status artifacts, newest first. This is finished on-disk evidence, not session state: entries carry no invocation ID and cannot be waited on, cancelled, or passed to get_excerpt.",
		Annotations: &readOnly,
		InputSchema: boundedIntegerInputSchema[listRunsInput]("limit", 1, maxMCPListedRuns),
	}, func(_ context.Context, _ *mcp.CallToolRequest, in listRunsInput) (*mcp.CallToolResult, listRunsOutput, error) {
		// Listing reads only `.gaori/runs/standalone/`, so a server writing
		// elsewhere would report a list that systematically omits its own runs.
		if manager.outputDir != "" {
			return nil, listRunsOutput{}, fmt.Errorf("list_runs reports only default standalone evidence; this server writes to a caller-selected output directory")
		}
		limit := maxMCPListedRuns
		if in.Limit != nil {
			if *in.Limit < 1 || *in.Limit > maxMCPListedRuns {
				return nil, listRunsOutput{}, fmt.Errorf("limit must be between 1 and %d", maxMCPListedRuns)
			}
			limit = *in.Limit
		}
		// Select with no limit so truncation can be reported honestly, then bound.
		selectors, err := parseRunsListSelectors(stringList(in.Tags), in.Status, 0)
		if err != nil {
			return nil, listRunsOutput{}, errors.New(safeMCPErrorMessage(err, nil))
		}
		listed, err := artifacts.ListStandalone(manager.repoRoot)
		if err != nil {
			// Listing errors can embed an untrusted summary locator decoded from a
			// status artifact, and redaction leaves path fields literal, so the
			// message must not reach the client verbatim.
			return nil, listRunsOutput{}, errors.New(safeMCPErrorMessage(err, nil))
		}
		bounded, truncated := boundMCPRunListings(selectors.apply(listed.Runs), limit)
		return nil, listRunsOutput{Runs: bounded, SkippedRuns: listed.SkippedRuns, RunsTruncated: truncated}, nil
	})
	return server
}

func boundedIntegerInputSchema[T any](property string, minimum, maximum float64) *jsonschema.Schema {
	schema, err := jsonschema.For[T](nil)
	if err != nil {
		panic(err)
	}
	field := schema.Properties[property]
	field.Type = "integer"
	field.Types = nil
	field.Minimum = jsonschema.Ptr(minimum)
	field.Maximum = jsonschema.Ptr(maximum)
	return schema
}

func (i *mcpInvocation) excerpt(repoRoot, failureID string) (excerptOutput, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.snapshot.Phase != mcpPhaseFinished || i.snapshot.Result == nil {
		return excerptOutput{}, fmt.Errorf("invocation has no completed evidence")
	}
	entry, ok := i.snapshot.Result.excerpts[failureID]
	if !ok || !isSafeExcerptReference(entry.Reference) {
		return excerptOutput{}, fmt.Errorf("excerpt is not in the finalized manifest")
	}
	summaryPath := i.snapshot.Result.SummaryJSON
	if !filepath.IsAbs(summaryPath) {
		summaryPath = filepath.Join(repoRoot, summaryPath)
	}
	canonicalSummary := canonicalMCPPath(repoRoot, summaryPath)
	if canonicalSummary == "" || canonicalSummary != i.finalizedSummaryPath {
		return excerptOutput{}, fmt.Errorf("summary artifact location changed after finalization")
	}
	summaryDir := filepath.Dir(i.finalizedSummaryPath)
	excerptsDir := filepath.Join(summaryDir, "excerpts")
	if err := safety.ValidateExistingPathWithin(summaryDir, excerptsDir); err != nil {
		return excerptOutput{}, err
	}
	excerptPath := filepath.Join(summaryDir, filepath.FromSlash(entry.Reference))
	content, err := safety.ReadFileWithinBytes(excerptsDir, excerptPath, safety.MaxExcerptBytes)
	if err != nil {
		return excerptOutput{}, err
	}
	if artifacts.SHA256(content) != entry.SHA256 {
		return excerptOutput{}, fmt.Errorf("excerpt checksum mismatch")
	}
	return excerptOutput{FailureID: failureID, ExcerptPath: entry.Reference, Content: string(content)}, nil
}

func mcpCommand(opts globalOptions, args []string, stderr io.Writer, info BuildInfo) int {
	if len(args) != 0 {
		writeLine(stderr, "usage: gaori [--repo <path>] [--config <path>] [--output-dir <path>] mcp")
		return int(model.ExitCodeConfigError)
	}
	if opts.JSON || opts.RunID != "" {
		writeLine(stderr, "mcp does not accept --json or --run-id")
		return int(model.ExitCodeConfigError)
	}
	manager := newMCPManager(opts)
	serverCtx, cancelServer := context.WithCancel(context.Background())
	defer cancelServer()
	managerClosed := make(chan struct{})
	go func() {
		<-serverCtx.Done()
		manager.close()
		close(managerClosed)
	}()
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, mcpShutdownSignals()...)
	defer signal.Stop(interrupts)
	receivedSignal := make(chan os.Signal, 1)
	serverFinished := make(chan struct{})
	go func() {
		select {
		case sig := <-interrupts:
			receivedSignal <- sig
			cancelServer()
		case <-serverFinished:
		}
	}()

	input := &mcpEOFReader{reader: os.Stdin, onEOF: cancelServer}
	transport := &mcp.IOTransport{Reader: input, Writer: mcpNoCloseWriter{Writer: os.Stdout}}
	err := newMCPServer(manager, info).Run(serverCtx, transport)
	close(serverFinished)
	cancelServer()
	<-managerClosed
	select {
	case sig := <-receivedSignal:
		return mcpSignalExitCode(sig)
	default:
	}
	if input.cleanEOF() {
		return 0
	}
	if err != nil {
		writeLine(stderr, err)
		return int(model.ExitCodeParserError)
	}
	return 0
}

type mcpEOFReader struct {
	reader       io.ReadCloser
	onEOF        func()
	eofOnce      sync.Once
	sawEOF       atomic.Bool
	partialFrame atomic.Bool
}

func (r *mcpEOFReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	for _, b := range p[:n] {
		switch b {
		case '\n':
			r.partialFrame.Store(false)
		case ' ', '\t', '\r':
		default:
			r.partialFrame.Store(true)
		}
	}
	if err == io.EOF {
		r.sawEOF.Store(true)
		r.eofOnce.Do(func() {
			if r.onEOF != nil {
				r.onEOF()
			}
		})
	}
	return n, err
}

func (r *mcpEOFReader) cleanEOF() bool {
	return r.sawEOF.Load() && !r.partialFrame.Load()
}

func (r *mcpEOFReader) Close() error { return r.reader.Close() }

type mcpNoCloseWriter struct{ io.Writer }

func (mcpNoCloseWriter) Close() error { return nil }

func boolPointer(value bool) *bool { return &value }
