package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/irootkernel/gaori/internal/model"
	"github.com/irootkernel/gaori/internal/rawevidence"
)

const interruptGracePeriod = 2 * time.Second
const gitProvenanceTimeout = 5 * time.Second

type gitProvenance struct {
	revision string
	dirty    *bool
}

var gitObjectIDPattern = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

type presenceWriter struct {
	present bool
}

func (w *presenceWriter) Write(p []byte) (int, error) {
	w.present = w.present || len(p) > 0
	return len(p), nil
}

type startGateContextKey struct{}
type startMetadataContextKey struct{}
type interruptsContextKey struct{}
type stripEnvContextKey struct{}

// WithStripEnv returns a derived context instructing Execute and
// ExecuteContextOnly to strip the named environment variables from the child
// process environment without mutating the current process environment.
func WithStripEnv(ctx context.Context, names ...string) context.Context {
	var merged []string
	if existing, ok := ctx.Value(stripEnvContextKey{}).([]string); ok {
		merged = append(merged, existing...)
	}
	for _, name := range names {
		if name != "" && !slices.Contains(merged, name) {
			merged = append(merged, name)
		}
	}
	if len(merged) == 0 {
		return ctx
	}
	return context.WithValue(ctx, stripEnvContextKey{}, merged)
}

func filterEnv(env, stripNames []string) []string {
	filtered := make([]string, 0, len(env))
	for _, entry := range env {
		key, _, hasEq := strings.Cut(entry, "=")
		if hasEq && slices.Contains(stripNames, key) {
			continue
		}
		filtered = append(filtered, entry)
	}
	return filtered
}

type interruptSubscription struct {
	ch       chan os.Signal
	stopOnce sync.Once
	stopFn   func()
}

func (s *interruptSubscription) stop() {
	if s == nil {
		return
	}
	s.stopOnce.Do(func() {
		if s.stopFn != nil {
			s.stopFn()
		}
	})
}

// NotifyInterrupts registers CLI interrupt signal forwarding on ctx before
// pre-execution metadata capture and running-marker publication so a signal
// arriving in that window is forwarded cleanly rather than terminating Gaori
// via the default signal handler. Call StopInterrupts (or the returned stop
// function) as soon as child execution returns so default OS signal handling is
// restored during post-execution materialization.
func NotifyInterrupts(ctx context.Context) (context.Context, func()) {
	interrupts := make(chan os.Signal, 2)
	signal.Notify(interrupts, handledSignals()...)
	sub := &interruptSubscription{
		ch:     interrupts,
		stopFn: func() { signal.Stop(interrupts) },
	}
	return context.WithValue(ctx, interruptsContextKey{}, sub), sub.stop
}

// WithInterrupts attaches an existing interrupt signal channel (and optional
// stop callback) to ctx so CaptureStartMetadata and Execute share one signal
// subscription and StopInterrupts can release it as soon as execution returns.
func WithInterrupts(ctx context.Context, interrupts chan os.Signal, stop ...func()) context.Context {
	if interrupts == nil {
		return ctx
	}
	var stopFn func()
	if len(stop) > 0 {
		stopFn = stop[0]
	}
	return context.WithValue(ctx, interruptsContextKey{}, &interruptSubscription{
		ch:     interrupts,
		stopFn: stopFn,
	})
}

// StopInterrupts releases any interrupt subscription attached to ctx
// idempotently, restoring default OS signal handling once child execution
// finishes.
func StopInterrupts(ctx context.Context) {
	if sub, ok := ctx.Value(interruptsContextKey{}).(*interruptSubscription); ok {
		sub.stop()
	}
}

func interruptsFromContext(ctx context.Context) (chan os.Signal, bool) {
	sub, ok := ctx.Value(interruptsContextKey{}).(*interruptSubscription)
	return sub.chIfPresent(), ok && sub != nil && sub.ch != nil
}

func (s *interruptSubscription) chIfPresent() chan os.Signal {
	if s == nil {
		return nil
	}
	return s.ch
}

// StartMetadata carries a run's start timestamp and non-blocking Git provenance
// captured once immediately before publishing <command-id>.running.json so the
// marker and final summary.json report identical values.
type StartMetadata struct {
	StartedAt   time.Time
	GitRevision string
	GitDirty    *bool
}

// CaptureStartMetadata captures started_at and non-blocking Git provenance once
// without blocking or altering command execution on provenance failure.
func CaptureStartMetadata(ctx context.Context, workDir string) StartMetadata {
	provenance := captureGitProvenance(ctx, workDir)
	return StartMetadata{
		StartedAt:   time.Now().UTC(),
		GitRevision: provenance.revision,
		GitDirty:    provenance.dirty,
	}
}

func WithStartMetadata(ctx context.Context, meta StartMetadata) context.Context {
	if meta.StartedAt.IsZero() {
		return ctx
	}
	copied := StartMetadata{
		StartedAt:   meta.StartedAt.UTC(),
		GitRevision: meta.GitRevision,
	}
	if meta.GitDirty != nil {
		dirty := *meta.GitDirty
		copied.GitDirty = &dirty
	}
	return context.WithValue(ctx, startMetadataContextKey{}, copied)
}

// StartGate linearizes an explicit caller cancellation with process start.
// If cancellation wins, the guarded command is never started. If start wins,
// cancellation waits until process creation has completed before returning.
type StartGate struct {
	mu       sync.Mutex
	canceled bool
}

func NewStartGate() *StartGate {
	return &StartGate{}
}

func WithStartGate(ctx context.Context, gate *StartGate) context.Context {
	if gate == nil {
		return ctx
	}
	return context.WithValue(ctx, startGateContextKey{}, gate)
}

func (g *StartGate) Cancel(cancel context.CancelFunc) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.canceled = true
	cancel()
}

func (g *StartGate) start(ctx context.Context, start func() error) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.canceled {
		return context.Canceled
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return start()
}

func Execute(ctx context.Context, workDir, commandID string, tags []string, parser string, argv []string, timeoutSec int, raw io.Writer) (model.RunOutput, error) {
	interrupts, ok := interruptsFromContext(ctx)
	if ok {
		defer StopInterrupts(ctx)
	} else {
		interrupts = make(chan os.Signal, 2)
		signal.Notify(interrupts, handledSignals()...)
		defer signal.Stop(interrupts)
	}
	return executeWithSignals(ctx, workDir, commandID, tags, parser, argv, timeoutSec, raw, interrupts, interruptGracePeriod)
}

func ExecuteContextOnly(ctx context.Context, workDir, commandID string, tags []string, parser string, argv []string, timeoutSec int, raw io.Writer) (model.RunOutput, error) {
	return executeWithSignals(ctx, workDir, commandID, tags, parser, argv, timeoutSec, raw, nil, interruptGracePeriod)
}

func executeWithSignals(ctx context.Context, workDir, commandID string, tags []string, parser string, argv []string, timeoutSec int, raw io.Writer, interrupts <-chan os.Signal, gracePeriod time.Duration) (model.RunOutput, error) {
	if len(argv) == 0 {
		return model.RunOutput{}, model.NewGaoriError(model.ExitCodeConfigError, "execute command", fmt.Errorf("empty argv"))
	}

	var provenance gitProvenance
	var started time.Time
	if meta, ok := ctx.Value(startMetadataContextKey{}).(StartMetadata); ok && !meta.StartedAt.IsZero() {
		started = meta.StartedAt.UTC()
		provenance = gitProvenance{revision: meta.GitRevision, dirty: meta.GitDirty}
		if meta.GitDirty != nil {
			dirty := *meta.GitDirty
			provenance.dirty = &dirty
		}
	} else {
		provenance = inspectGitProvenance(ctx, workDir)
		started = time.Now().UTC()
	}
	runCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)
	defer cancel()
	capture := rawevidence.New(raw)
	if err := runCtx.Err(); err != nil {
		return contextDoneOutput(started, commandID, tags, parser, argv, provenance, capture, err)
	}
	select {
	case sig := <-interrupts:
		output, captureErr := completedOutput(started, commandID, tags, parser, argv, provenance, capture)
		if captureErr != nil {
			return model.RunOutput{}, captureErr
		}
		output.Status = model.RunStatusKilled
		output.Metadata.ExitCode = signalExitCode(sig)
		return output, nil
	default:
	}

	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = workDir
	if stripNames, ok := ctx.Value(stripEnvContextKey{}).([]string); ok && len(stripNames) > 0 {
		cmd.Env = filterEnv(cmd.Environ(), stripNames)
	}
	cmd.WaitDelay = gracePeriod
	prepareProcess(cmd)
	cmd.Stdout = capture
	cmd.Stderr = capture

	start := cmd.Start
	var startErr error
	if gate, ok := runCtx.Value(startGateContextKey{}).(*StartGate); ok {
		startErr = gate.start(runCtx, start)
	} else {
		startErr = start()
	}
	if startErr != nil {
		if errors.Is(startErr, context.Canceled) || errors.Is(startErr, context.DeadlineExceeded) {
			return contextDoneOutput(started, commandID, tags, parser, argv, provenance, capture, startErr)
		}
		return model.RunOutput{}, model.NewGaoriError(model.ExitCodeParserError, "execute command", startErr)
	}
	waited := make(chan error, 1)
	go func() {
		waited <- cmd.Wait()
	}()

	var status model.RunStatus
	var exitCode int
	select {
	case err := <-waited:
		_ = cleanupProcessGroup(cmd)
		if errors.Is(err, exec.ErrWaitDelay) && cmd.ProcessState != nil && cmd.ProcessState.Success() {
			err = nil
		}
		output, captureErr := completedOutput(started, commandID, tags, parser, argv, provenance, capture)
		if captureErr != nil {
			return model.RunOutput{}, captureErr
		}
		return classifyWait(output, err)
	case sig := <-interrupts:
		finishInterrupted(cmd, waited, interrupts, sig, gracePeriod)
		status = model.RunStatusKilled
		exitCode = signalExitCode(sig)
	case <-runCtx.Done():
		select {
		case sig := <-interrupts:
			finishInterrupted(cmd, waited, interrupts, sig, gracePeriod)
			status = model.RunStatusKilled
			exitCode = signalExitCode(sig)
		default:
			_ = killProcess(cmd)
			<-waited
			return contextDoneOutput(started, commandID, tags, parser, argv, provenance, capture, runCtx.Err())
		}
	}

	output, err := completedOutput(started, commandID, tags, parser, argv, provenance, capture)
	if err != nil {
		return model.RunOutput{}, err
	}
	output.Status = status
	output.Metadata.ExitCode = exitCode
	return output, nil
}

func contextDoneOutput(started time.Time, commandID string, tags []string, parser string, argv []string, provenance gitProvenance, capture *rawevidence.Capture, cause error) (model.RunOutput, error) {
	output, err := completedOutput(started, commandID, tags, parser, argv, provenance, capture)
	if err != nil {
		return model.RunOutput{}, err
	}
	if errors.Is(cause, context.DeadlineExceeded) {
		output.Status = model.RunStatusTimedOut
		output.Metadata.ExitCode = int(model.ExitCodeTimeout)
	} else {
		output.Status = model.RunStatusKilled
		output.Metadata.ExitCode = 137
	}
	return output, nil
}

func finishInterrupted(cmd *exec.Cmd, waited <-chan error, interrupts <-chan os.Signal, sig os.Signal, gracePeriod time.Duration) {
	if err := signalProcess(cmd, sig); err != nil {
		_ = killProcess(cmd)
		<-waited
		return
	}
	timer := time.NewTimer(gracePeriod)
	select {
	case <-waited:
		timer.Stop()
		// Wait reaps the command leader; its process group may still contain descendants.
		_ = killProcess(cmd)
	case <-interrupts:
		timer.Stop()
		_ = killProcess(cmd)
		<-waited
	case <-timer.C:
		_ = killProcess(cmd)
		<-waited
	}
}

func completedOutput(started time.Time, commandID string, tags []string, parser string, argv []string, provenance gitProvenance, capture *rawevidence.Capture) (model.RunOutput, error) {
	evidence, err := capture.Snapshot()
	if err != nil {
		return model.RunOutput{}, model.NewGaoriError(model.ExitCodeArtifactError, "write raw log", err)
	}
	ended := time.Now().UTC()
	return model.RunOutput{
		Metadata: model.RunMetadata{
			CommandID:   commandID,
			Tags:        append([]string(nil), tags...),
			Parser:      parser,
			CommandArgv: append([]string(nil), argv...),
			GitRevision: provenance.revision,
			GitDirty:    provenance.dirty,
			StartedAt:   started,
			EndedAt:     ended,
			DurationMS:  ended.Sub(started).Milliseconds(),
		},
		Evidence: evidence,
	}, nil
}

func captureGitProvenance(ctx context.Context, workDir string) gitProvenance {
	probeCtx, cancel := context.WithTimeout(ctx, gitProvenanceTimeout)
	defer cancel()
	if interrupts, ok := interruptsFromContext(ctx); ok {
		done := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sig := <-interrupts:
				cancel()
				select {
				case interrupts <- sig:
				default:
				}
			case <-done:
			}
		}()
		defer func() {
			close(done)
			wg.Wait()
		}()
	}
	return inspectGitProvenance(probeCtx, workDir)
}

func inspectGitProvenance(ctx context.Context, workDir string) gitProvenance {
	probeCtx, cancel := context.WithTimeout(ctx, gitProvenanceTimeout)
	defer cancel()

	var childEnv []string
	if stripNames, ok := ctx.Value(stripEnvContextKey{}).([]string); ok && len(stripNames) > 0 {
		childEnv = filterEnv(os.Environ(), stripNames)
	}

	revCmd := exec.CommandContext(probeCtx, "git", "-C", workDir, "rev-parse", "--verify", "HEAD^{commit}")
	if childEnv != nil {
		revCmd.Env = childEnv
	}
	revisionBytes, err := revCmd.Output()
	if err != nil {
		return gitProvenance{}
	}
	revision := string(bytes.TrimSpace(revisionBytes))
	if !gitObjectIDPattern.MatchString(revision) {
		return gitProvenance{}
	}
	dirtyOutput := &presenceWriter{}
	statusCommand := exec.CommandContext(probeCtx, "git", "-C", workDir, "status", "--porcelain=v1", "-z", "--untracked-files=normal", "--ignored=no")
	if childEnv != nil {
		statusCommand.Env = childEnv
	}
	statusCommand.Stdout = dirtyOutput
	if err := statusCommand.Run(); err != nil {
		return gitProvenance{}
	}
	dirty := dirtyOutput.present
	return gitProvenance{revision: revision, dirty: &dirty}
}

func classifyWait(output model.RunOutput, err error) (model.RunOutput, error) {
	if err == nil {
		output.Status = model.RunStatusPassed
		output.Metadata.ExitCode = 0
		return output, nil
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if ws, ok := exitErr.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			output.Status = model.RunStatusKilled
			output.Metadata.ExitCode = signalExitCode(ws.Signal())
		} else {
			output.Status = model.RunStatusFailed
			output.Metadata.ExitCode = exitErr.ExitCode()
		}
		return output, nil
	}

	return model.RunOutput{}, model.NewGaoriError(model.ExitCodeParserError, "execute command", err)
}
