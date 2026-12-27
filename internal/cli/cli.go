package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/irootkernel/gaori/internal/artifacts"
	"github.com/irootkernel/gaori/internal/config"
	"github.com/irootkernel/gaori/internal/extract"
	"github.com/irootkernel/gaori/internal/model"
	"github.com/irootkernel/gaori/internal/rawevidence"
	"github.com/irootkernel/gaori/internal/rules"
	"github.com/irootkernel/gaori/internal/runner"
	"github.com/irootkernel/gaori/internal/safety"
)

type globalOptions struct {
	ConfigPath    string
	RepoRoot      string
	OutputDir     string
	RunID         string
	JSON          bool
	ShowVersion   bool
	command       string
	readForbidden bool
	configSet     bool
	outputDirSet  bool
	runIDSet      bool
}

type runResult struct {
	Command         string          `json:"command"`
	Status          model.RunStatus `json:"status"`
	ExitCode        int             `json:"exit_code"`
	DurationMS      int64           `json:"duration_ms"`
	Summary         string          `json:"summary"`
	SummaryMarkdown string          `json:"summary_markdown"`
	SummaryJSON     string          `json:"summary_json"`
	StatusJSON      string          `json:"status_json"`
	RawLog          string          `json:"raw_log,omitempty"`
	Failures        int             `json:"failures"`
	Extractor       string          `json:"extractor"`
	ExtractorStatus string          `json:"extractor_status"`
	diagnostic      string
	excerpts        map[string]excerptManifestEntry
}

type excerptManifestEntry struct {
	Reference string
	SHA256    string
}

type materializationSource uint8

type extractionProcessor func(rawevidence.Snapshot, model.RunOutput, []model.Rule) (model.RunOutput, error)
type commandExecutor func(context.Context, string, string, []string, string, []string, int, io.Writer) (model.RunOutput, error)
type executionPhase string
type runtimeDeps struct {
	// lookupEnv overrides os.LookupEnv for ambient context tests; nil uses os.LookupEnv.
	lookupEnv func(string) (string, bool)
}

func defaultRuntimeDeps() runtimeDeps {
	return runtimeDeps{
		lookupEnv: os.LookupEnv,
	}
}

func (d runtimeDeps) envLookup() func(string) (string, bool) {
	if d.lookupEnv != nil {
		return d.lookupEnv
	}
	return os.LookupEnv
}

type executionObserver struct {
	phase    func(executionPhase)
	redactor func(safety.Redactor)
	// lookupEnv replaces os.LookupEnv for ambient context tests; nil uses os.LookupEnv.
	lookupEnv func(string) (string, bool)
	// openOwned replaces the rooted raw-artifact open for fault tests; nil uses
	// the production rooted helper.
	openOwned ownedOpener
	// writeStatus replaces artifacts.WriteStatusJSON for fault tests; nil uses
	// the production atomic status writer.
	writeStatus func(model.ArtifactPaths, model.Status) error
	// finishMarker replaces RunningMarkerHandle.FinishPublished for fault tests;
	// nil uses the production conditional unlink and descriptor close.
	finishMarker func(*artifacts.RunningMarkerHandle) error
}

// ownedOpener opens an artifact owned by the current invocation within root.
type ownedOpener func(root, path string, flags int, mode os.FileMode) (importFile, error)

const (
	executionPhaseExecuting     executionPhase = "executing"
	executionPhaseMaterializing executionPhase = "materializing"
)

const (
	materializationExecutedCommand materializationSource = iota
	materializationSummarizedRaw
)

func Main(args []string, stdout, stderr io.Writer) int {
	return Run(args, stdout, stderr, NewBuildInfo("gaori", "0.1.20", "unknown", "unknown"))
}

func Run(args []string, stdout, stderr io.Writer, info BuildInfo) int {
	return runWithDeps(args, stdout, stderr, info, defaultRuntimeDeps())
}

func runWithDeps(args []string, stdout, stderr io.Writer, info BuildInfo, deps runtimeDeps) int {
	opts, remaining, err := parseGlobalOptions(args)
	if err != nil {
		return writeDispatchError(opts, stdout, stderr, info, err)
	}
	if path, ok := helpRequest(remaining); ok {
		if err := writeHelp(stdout, path); err != nil {
			return writeDispatchError(opts, stdout, stderr, info, err)
		}
		return 0
	}
	if opts.JSON {
		var usage string
		switch opts.command {
		case "config":
			usage = configCheckUsage
		case "parsers":
			usage = parsersUsage
		case "runs":
			usage = runsUsage
		case "":
			// Allow the standalone version alias below.
		default:
			if !isTopLevelCommand(opts.command) {
				return writeDispatchError(opts, stdout, stderr, info, fmt.Errorf("unknown command %q", opts.command))
			}
		}
		if usage != "" && (len(remaining) < 2 || helpText[opts.command+" "+remaining[1]] == "") {
			return writeDispatchError(opts, stdout, stderr, info, errors.New(usage))
		}
	}
	if opts.ShowVersion && !isRunAddressedRead(remaining) {
		writeVersion(stdout, info, opts.JSON)
		return 0
	}
	if len(remaining) == 0 || opts.JSON && opts.command == "" {
		return writeDispatchError(opts, stdout, stderr, info, errors.New("usage: gaori [global options] <version|run|excerpt|summarize|clean|runs|config|rules|parsers|mcp>"))
	}
	if remaining[0] == "version" {
		return versionCommand(opts, remaining[1:], stdout, stderr, info)
	}
	if remaining[0] == "parsers" {
		return parsersCommand(opts, remaining[1:], stdout, stderr, info)
	}

	repoRoot, err := resolveRepoRoot(opts.RepoRoot)
	if err != nil {
		return writeDispatchError(opts, stdout, stderr, info, err)
	}
	opts.RepoRoot = repoRoot

	switch remaining[0] {
	case "run":
		return runCommand(opts, remaining[1:], stdout, stderr, runner.Execute, deps)
	case "excerpt":
		return excerptCommand(opts, remaining[1:], stdout, stderr, info)
	case "summarize":
		return summarizeCommand(opts, remaining[1:], stdout, stderr, deps)
	case "clean":
		return cleanCommand(opts, remaining[1:], stdout, stderr, time.Now().UTC())
	case "runs":
		return runsCommand(opts, remaining[1:], stdout, stderr, info)
	case "config":
		return configCommand(opts, remaining[1:], stdout, stderr, info)
	case "rules":
		return rulesCommand(opts, remaining[1:], stdout, stderr)
	case "mcp":
		return mcpCommand(opts, remaining[1:], stderr, info)
	default:
		return writeDispatchError(opts, stdout, stderr, info, fmt.Errorf("unknown command %q", remaining[0]))
	}
}

func parseGlobalOptions(args []string) (globalOptions, []string, error) {
	var opts globalOptions
	var parseErr error
	recordError := func(err error) {
		if parseErr == nil {
			parseErr = err
		}
	}
	remaining := make([]string, 0, len(args))
	boundary := slices.Index(args, "--")
	if boundary < 0 {
		boundary = len(args)
	}
	commandStart := -1
	for i := 0; i < boundary; i++ {
		arg := args[i]
		name, inlineValue, hasInlineValue, known := parseGlobalOptionToken(arg)
		if !known {
			if removedName, removed := removedGlobalOptionName(arg); removed {
				recordError(fmt.Errorf("flag provided but not defined: -%s", removedName))
				continue
			}
			remaining = append(remaining, arg)
			if commandStart < 0 && !strings.HasPrefix(arg, "-") {
				commandStart = len(remaining) - 1
				opts.command = arg
			}
			if commandStart >= 0 && i+1 < boundary && commandOptionNeedsValue(arg, remaining[commandStart:]) {
				i++
				remaining = append(remaining, args[i])
			}
			continue
		}
		switch name {
		case "json", "version":
			opts.readForbidden = opts.readForbidden || name == "version"
			value := true
			if hasInlineValue {
				parsed, err := strconv.ParseBool(inlineValue)
				if err != nil {
					recordError(fmt.Errorf("invalid value %q for -%s", inlineValue, name))
					continue
				}
				value = parsed
			}
			if name == "json" {
				opts.JSON = value
			} else {
				opts.ShowVersion = value
			}
		default:
			opts.readForbidden = opts.readForbidden || name != "repo"
			value := inlineValue
			if !hasInlineValue {
				if i+1 >= boundary {
					recordError(fmt.Errorf("flag needs an argument: -%s", name))
					continue
				}
				i++
				value = args[i]
			}
			switch name {
			case "config":
				opts.ConfigPath = value
				opts.configSet = true
			case "repo":
				opts.RepoRoot = value
			case "output-dir":
				opts.OutputDir = value
				opts.outputDirSet = true
			case "run-id":
				opts.RunID = value
				opts.runIDSet = true
			}
		}
	}
	remaining = append(remaining, args[boundary:]...)
	if len(remaining) > 0 && strings.HasPrefix(remaining[0], "-") && remaining[0] != "--" && remaining[0] != "-h" && remaining[0] != "--help" {
		name := strings.TrimPrefix(strings.TrimPrefix(remaining[0], "-"), "-")
		if optionName, _, found := strings.Cut(name, "="); found {
			name = optionName
		}
		recordError(fmt.Errorf("flag provided but not defined: -%s", name))
	}
	return opts, remaining, parseErr
}

func removedGlobalOptionName(arg string) (string, bool) {
	if !strings.HasPrefix(arg, "-") || arg == "-" {
		return "", false
	}
	name := strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-")
	if optionName, _, found := strings.Cut(name, "="); found {
		name = optionName
	}
	switch name {
	case "verbose", "no-color", "lane":
		return name, true
	default:
		return "", false
	}
}

func commandOptionNeedsValue(arg string, remaining []string) bool {
	if len(remaining) == 0 || !strings.HasPrefix(arg, "-") || arg == "-" {
		return false
	}
	trimmed := strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-")
	if strings.Contains(trimmed, "=") {
		return false
	}
	switch remaining[0] {
	case "run":
		return trimmed == "tag" || trimmed == "parser" || trimmed == "timeout-sec" || trimmed == "context-ref"
	case "summarize":
		return trimmed == "tag" || trimmed == "parser" || trimmed == "context-ref"
	case "excerpt":
		return trimmed == "summary" || trimmed == "attempt-id"
	case "clean":
		return trimmed == "older-than" || trimmed == "scope"
	case "config", "runs", "rules":
		if len(remaining) < 2 {
			return false
		}
	default:
		return false
	}
	switch remaining[0] + " " + remaining[1] {
	case "config check":
		return trimmed == "sample"
	case "runs show":
		return trimmed == "attempt-id"
	case "runs list":
		return trimmed == "tag" || trimmed == "scope" || trimmed == "status" || trimmed == "context-ref" || trimmed == "limit" || trimmed == "cursor"
	case "runs stats":
		return trimmed == "git-revision" || trimmed == "limit"
	case "runs estimate":
		return trimmed == "git-revision" || trimmed == "limit" || trimmed == "elapsed-ms"
	case "rules show":
		return trimmed == "proposal"
	case "rules create", "rules update":
		return trimmed == "file"
	case "rules delete":
		return trimmed == "reason"
	case "rules test":
		return trimmed == "rule" || trimmed == "log" || trimmed == "expect-span"
	case "rules propose":
		return trimmed == "tag" || trimmed == "parser" || trimmed == "raw-log" || trimmed == "span" ||
			trimmed == "summary" || trimmed == "failure"
	default:
		return false
	}
}

func parseGlobalOptionToken(arg string) (name, value string, hasValue, known bool) {
	if !strings.HasPrefix(arg, "-") || arg == "-" {
		return "", "", false, false
	}
	trimmed := strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-")
	name, value, hasValue = strings.Cut(trimmed, "=")
	switch name {
	case "config", "repo", "output-dir", "run-id", "json", "version":
		return name, value, hasValue, true
	default:
		return "", "", false, false
	}
}

func versionCommand(opts globalOptions, args []string, stdout, stderr io.Writer, info BuildInfo) int {
	fs := flag.NewFlagSet("version", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	jsonMode := opts.JSON
	fs.BoolVar(&jsonMode, "json", jsonMode, "json output")
	if err := fs.Parse(args); err != nil {
		writeLine(stderr, err)
		return int(model.ExitCodeConfigError)
	}
	if len(fs.Args()) != 0 {
		writeLine(stderr, "usage: gaori version [--json]")
		return int(model.ExitCodeConfigError)
	}
	writeVersion(stdout, info, jsonMode)
	return 0
}

func runCommand(opts globalOptions, args []string, stdout, stderr io.Writer, execute commandExecutor, deps runtimeDeps) int {
	parsed, err := parseRunArguments(args)
	if err != nil {
		writeLine(stderr, err)
		return int(model.ExitCodeConfigError)
	}
	if parsed.Parser.set {
		if err := config.ValidateParserLabel(parsed.Parser.value); err != nil {
			writeLine(stderr, err)
			return model.ExitCodeFor(err)
		}
		if !parsed.HasBoundary {
			writeLine(stderr, "--parser is valid only for the ad-hoc -- <command...> form")
			return int(model.ExitCodeConfigError)
		}
		if len(parsed.Tags) == 0 {
			writeLine(stderr, "--parser requires at least one --tag for an ad-hoc run")
			return int(model.ExitCodeConfigError)
		}
	}
	if parsed.Timeout.set {
		if !parsed.HasBoundary {
			writeLine(stderr, "--timeout-sec is valid only for the ad-hoc -- <command...> form")
			return int(model.ExitCodeConfigError)
		}
		if len(parsed.Tags) == 0 {
			writeLine(stderr, "--timeout-sec requires at least one --tag for an ad-hoc run")
			return int(model.ExitCodeConfigError)
		}
	}
	req := model.RunRequest{
		RepoRoot:    opts.RepoRoot,
		ConfigPath:  opts.ConfigPath,
		OutputDir:   opts.OutputDir,
		RunID:       opts.RunID,
		JSON:        opts.JSON,
		ContextRefs: parsed.ContextRefs,
		Parser:      parsed.Parser.value,
		TimeoutSec:  parsed.Timeout.value,
	}
	if len(parsed.Tags) > 0 {
		req.Mode = model.RunModeAdHoc
		req.Tags = parsed.Tags
		req.CommandArgv = append([]string(nil), parsed.Rest...)
		if len(req.CommandArgv) == 0 {
			writeLine(stderr, "ad-hoc run requires command after --")
			return int(model.ExitCodeConfigError)
		}
	} else {
		if len(parsed.Rest) != 1 {
			writeLine(stderr, "configured run requires a command id")
			return int(model.ExitCodeConfigError)
		}
		req.Mode = model.RunModeConfigured
		req.CommandID = parsed.Rest[0]
	}

	result, exitCode, err := executeRun(req, execute, deps)
	if err != nil {
		writeLine(stderr, err)
		return model.ExitCodeFor(err)
	}
	if result.diagnostic != "" {
		writeLine(stderr, result.diagnostic)
	}
	if opts.JSON {
		data, _ := json.Marshal(result)
		writeLine(stdout, string(data))
	} else {
		printRunResult(stdout, result)
	}
	return exitCode
}

func summarizeCommand(opts globalOptions, args []string, stdout, stderr io.Writer, deps runtimeDeps) int {
	fs := flag.NewFlagSet("summarize", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var tags stringList
	var parser singleRunParser
	var contextRefs stringList
	fs.Var(&tags, "tag", "tag (repeatable)")
	fs.Var(&parser, "parser", "parser")
	fs.Var(&contextRefs, "context-ref", "correlation context ref (repeatable)")
	if err := fs.Parse(args); err != nil {
		writeLine(stderr, err)
		return int(model.ExitCodeConfigError)
	}
	rest := fs.Args()
	if len(rest) != 1 {
		writeLine(stderr, "usage: gaori summarize [--parser <label>] [--tag <tag> ...] [--context-ref <ref> ...] <raw-log>")
		return int(model.ExitCodeConfigError)
	}
	if parser.set {
		if err := config.ValidateParserLabel(parser.value); err != nil {
			writeLine(stderr, err)
			return model.ExitCodeFor(err)
		}
	}
	req := model.RunRequest{
		RepoRoot:    opts.RepoRoot,
		ConfigPath:  opts.ConfigPath,
		OutputDir:   opts.OutputDir,
		RunID:       opts.RunID,
		JSON:        opts.JSON,
		ContextRefs: contextRefs,
		Tags:        tags,
		Parser:      parser.value,
	}
	result, exitCode, err := executeSummarizeWithDeps(req, rest[0], fileImportIO(), deps)
	if err != nil {
		writeLine(stderr, err)
		return model.ExitCodeFor(err)
	}
	if result.diagnostic != "" {
		writeLine(stderr, result.diagnostic)
	}
	if opts.JSON {
		data, _ := json.Marshal(result)
		writeLine(stdout, string(data))
	} else {
		printRunResult(stdout, result)
	}
	return exitCode
}

func executeRun(req model.RunRequest, execute commandExecutor, deps runtimeDeps) (runResult, int, error) {
	ctx, stop := runner.NotifyInterrupts(context.Background())
	defer stop()
	return executeRunContext(ctx, req, execute, executionObserver{lookupEnv: deps.envLookup()})
}

func executeRunContext(ctx context.Context, req model.RunRequest, execute commandExecutor, observe executionObserver) (runResult, int, error) {
	if err := safety.ValidateExplicitContextRefs(req.ContextRefs); err != nil {
		return runResult{}, 0, err
	}
	if req.Mode == model.RunModeConfigured && req.Parser != "" {
		return runResult{}, 0, model.NewGaoriError(model.ExitCodeConfigError, "validate parser", fmt.Errorf("--parser is valid only for ad-hoc runs"))
	}
	if req.Mode == model.RunModeConfigured && req.TimeoutSec != 0 {
		return runResult{}, 0, model.NewGaoriError(model.ExitCodeConfigError, "validate timeout", fmt.Errorf("--timeout-sec is valid only for ad-hoc runs"))
	}
	allowMissing := req.Mode == model.RunModeAdHoc
	cfg, _, err := config.Load(req.RepoRoot, req.ConfigPath, allowMissing)
	if err != nil {
		return runResult{}, 0, err
	}
	redactor, err := safety.NewRedactor(cfg.Redaction.Patterns)
	if err != nil {
		return runResult{}, 0, err
	}
	if observe.redactor != nil {
		observe.redactor(redactor)
	}
	var ambientRaw string
	var ambientPresent bool
	if !req.IgnoreAmbientContext {
		lookupEnv := observe.lookupEnv
		if lookupEnv == nil {
			lookupEnv = os.LookupEnv
		}
		ambientRaw, ambientPresent = lookupEnv("AQUARIUM_CONTEXT")
	}
	contextRefs, contextDiagnostic, err := safety.ResolveContextRefs(req.ContextRefs, ambientRaw, ambientPresent, redactor)
	if err != nil {
		return runResult{}, 0, err
	}
	req.ContextRefs = contextRefs

	var commandID, parser string
	var tags []string
	var argv []string
	var timeoutSec int
	if req.Mode == model.RunModeConfigured {
		cmd, ok := cfg.Commands[req.CommandID]
		if !ok {
			return runResult{}, 0, model.NewGaoriError(model.ExitCodeConfigError, "resolve command", fmt.Errorf("unknown command id %q", req.CommandID))
		}
		commandID = req.CommandID
		tags = cmd.Tags
		parser = cmd.Parser
		argv = append([]string(nil), cmd.Command...)
		timeoutSec = cmd.TimeoutSec
	} else {
		canonical, err := config.ValidateTags(req.Tags, "validate ad-hoc tags")
		if err != nil {
			return runResult{}, 0, err
		}
		commandID = generatedCommandID()
		tags = canonical
		parser = req.Parser
		if parser == "" {
			parser = "generic"
		}
		argv = append([]string(nil), req.CommandArgv...)
		timeoutSec = req.TimeoutSec
		if timeoutSec == 0 {
			timeoutSec = 600
		}
		if timeoutSec < 1 || timeoutSec > 86400 {
			return runResult{}, 0, model.NewGaoriError(model.ExitCodeConfigError, "validate timeout", fmt.Errorf("--timeout-sec must be between 1 and 86400"))
		}
	}
	if err := config.ValidateParserLabel(parser); err != nil {
		return runResult{}, 0, err
	}

	applicableRules, err := rules.LoadApplicable(req.RepoRoot, tags, parser)
	if err != nil {
		return runResult{}, 0, err
	}
	paths, err := artifacts.PreparePaths(req.RepoRoot, req.OutputDir, req.RunID, commandID)
	if err != nil {
		return runResult{}, 0, err
	}
	attemptID, err := artifacts.NewAttemptID()
	if err != nil {
		return runResult{}, 0, err
	}
	mode := req.Mode
	if mode != model.RunModeConfigured {
		mode = model.RunModeAdHoc
	}
	startMeta := runner.CaptureStartMetadata(ctx, req.RepoRoot)
	markerHandle, err := artifacts.StartRunningMarker(paths, req.RunID != "", model.RunningMarker{
		AttemptID:   attemptID,
		CommandID:   commandID,
		Tags:        tags,
		Mode:        mode,
		StartedAt:   startMeta.StartedAt,
		TimeoutSec:  timeoutSec,
		GitRevision: startMeta.GitRevision,
		GitDirty:    startMeta.GitDirty,
		ContextRefs: contextRefs,
	}, redactor)
	if err != nil {
		return runResult{}, 0, err
	}
	defer func() {
		_ = markerHandle.Close()
	}()
	rawFile, err := artifacts.OpenRawLog(paths)
	if err != nil {
		return runResult{}, 0, err
	}
	if observe.phase != nil {
		observe.phase(executionPhaseExecuting)
	}
	runCtx := runner.WithStartMetadata(ctx, startMeta)
	runOutput, runErr := execute(runCtx, req.RepoRoot, commandID, tags, parser, argv, timeoutSec, rawFile)
	// Restore default OS signal handling as soon as child execution returns so
	// post-execution extraction/materialization does not swallow SIGINT/SIGTERM.
	runner.StopInterrupts(ctx)
	closeErr := rawFile.Close()
	if closeErr != nil {
		return runResult{}, 0, model.NewGaoriError(model.ExitCodeArtifactError, "close raw log", closeErr)
	}
	if runErr != nil {
		return runResult{}, 0, runErr
	}
	if err := artifacts.ValidateRawLog(paths); err != nil {
		return runResult{}, 0, err
	}
	if observe.phase != nil {
		observe.phase(executionPhaseMaterializing)
	}
	runOutput.Metadata.AttemptID = attemptID
	rawSHA := "sha256:" + runOutput.Evidence.SHA256
	relRaw := artifacts.Rel(req.RepoRoot, paths.RawLogPath)

	openOwned := observe.openOwned
	if openOwned == nil {
		openOwned = fileImportIO().openOwned
	}
	writeStatus := observe.writeStatus
	if writeStatus == nil {
		writeStatus = artifacts.WriteStatusJSON
	}
	result, err := materializeArtifactsWithWriter(req, cfg, paths, rawSHA, relRaw, runOutput, applicableRules, materializationExecutedCommand, extract.ProcessSnapshot, openOwned, writeStatus)
	if err != nil {
		return runResult{}, 0, err
	}
	finishMarker := observe.finishMarker
	if finishMarker == nil {
		finishMarker = func(h *artifacts.RunningMarkerHandle) error {
			return h.FinishPublished()
		}
	}
	if err := finishMarker(markerHandle); err != nil {
		// status.json is already published and authoritative; never override the
		// command exit code with a post-publish marker cleanup error.
		warning := safety.BoundBytes(redactor.Apply(fmt.Sprintf("warning: running marker cleanup after status publication failed: %v", err)), safety.MaxExcerptBytes)
		result.diagnostic = appendDiagnostic(result.diagnostic, warning)
	}
	result.diagnostic = appendDiagnostic(result.diagnostic, contextDiagnostic)
	return result, exitCodeFromResult(result), nil
}

func executeSummarize(req model.RunRequest, rawLogArg string) (runResult, int, error) {
	return executeSummarizeWithIO(req, rawLogArg, fileImportIO())
}

func executeSummarizeWithIO(req model.RunRequest, rawLogArg string, files importIO) (runResult, int, error) {
	return executeSummarizeWithDeps(req, rawLogArg, files, defaultRuntimeDeps())
}

func executeSummarizeWithDeps(req model.RunRequest, rawLogArg string, files importIO, deps runtimeDeps) (result runResult, code int, resultErr error) {
	if err := safety.ValidateExplicitContextRefs(req.ContextRefs); err != nil {
		return runResult{}, 0, err
	}
	cfg, _, err := config.Load(req.RepoRoot, req.ConfigPath, true)
	if err != nil {
		return runResult{}, 0, err
	}
	redactor, err := safety.NewRedactor(cfg.Redaction.Patterns)
	if err != nil {
		return runResult{}, 0, err
	}
	var ambientRaw string
	var ambientPresent bool
	if !req.IgnoreAmbientContext {
		ambientRaw, ambientPresent = deps.envLookup()("AQUARIUM_CONTEXT")
	}
	contextRefs, contextDiagnostic, err := safety.ResolveContextRefs(req.ContextRefs, ambientRaw, ambientPresent, redactor)
	if err != nil {
		return runResult{}, 0, err
	}
	req.ContextRefs = contextRefs
	resolved := rawLogArg
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(req.RepoRoot, rawLogArg)
	}
	source, err := files.openSource(resolved)
	if err != nil {
		return runResult{}, 0, model.NewGaoriError(model.ExitCodeConfigError, "read raw log", err)
	}
	defer func() {
		if source != nil {
			resultErr = importError(resultErr, model.ExitCodeConfigError, "close source raw log", source.Close())
		}
	}()
	commandID := summarizeCommandID(resolved)
	tags := req.Tags
	if len(tags) == 0 {
		tags = []string{commandID}
	}
	tags, err = config.ValidateTags(tags, "validate summarize tags")
	if err != nil {
		return runResult{}, 0, err
	}
	parser := req.Parser
	if parser == "" {
		parser = "generic"
	}
	if err := config.ValidateParserLabel(parser); err != nil {
		return runResult{}, 0, err
	}
	applicableRules, err := rules.LoadApplicable(req.RepoRoot, tags, parser)
	if err != nil {
		return runResult{}, 0, err
	}
	paths, err := artifacts.PreparePaths(req.RepoRoot, req.OutputDir, req.RunID, commandID)
	if err != nil {
		return runResult{}, 0, err
	}
	var slotLock *artifacts.SummarizeSlotHandle
	if req.RunID != "" {
		slotLock, err = artifacts.AcquireSummarizeSlot(paths)
		if err != nil {
			return runResult{}, 0, err
		}
		defer func() {
			_ = slotLock.Close()
		}()
	}
	snapshot, failed, err := importRawLog(paths, source, parser, files)
	source = nil // importRawLog owns and closes the source on every path.
	if err != nil {
		return runResult{}, 0, err
	}
	rawSHA := "sha256:" + snapshot.SHA256
	relRaw := artifacts.Rel(req.RepoRoot, paths.RawLogPath)
	status, exitCode := model.RunStatusPassed, 0
	if failed {
		status, exitCode = model.RunStatusFailed, 1
	}
	attemptID, err := artifacts.NewAttemptID()
	if err != nil {
		return runResult{}, 0, err
	}
	runOutput := model.RunOutput{
		Metadata: model.RunMetadata{
			CommandID:   commandID,
			AttemptID:   attemptID,
			Tags:        tags,
			Parser:      parser,
			CommandArgv: []string{},
			ExitCode:    exitCode,
		},
		Status:   status,
		Evidence: snapshot,
	}
	result, err = materializeArtifactsWithExtractor(req, cfg, paths, rawSHA, relRaw, runOutput, applicableRules, materializationSummarizedRaw, extract.ProcessSnapshot, files.openOwned)
	if err != nil {
		return runResult{}, 0, err
	}
	if slotLock != nil {
		if err := slotLock.FinishPublished(); err != nil {
			msg := fmt.Sprintf("warning: stale running marker cleanup after status publication failed: %v", err)
			msg = redactor.Apply(msg)
			result.diagnostic = appendDiagnostic(result.diagnostic, safety.BoundBytes(msg, safety.MaxExcerptBytes))
		}
	}
	result.diagnostic = appendDiagnostic(result.diagnostic, contextDiagnostic)
	if result.Status == model.RunStatusInternalErr {
		return result, int(model.ExitCodeParserError), nil
	}
	return result, 0, nil
}

func appendDiagnostic(existing, extra string) string {
	if extra == "" {
		return existing
	}
	if existing == "" {
		return extra
	}
	return existing + "\n" + extra
}

func materializeArtifactsWithExtractor(req model.RunRequest, cfg model.Config, paths model.ArtifactPaths, rawSHA, relRaw string, runOutput model.RunOutput, applicableRules []model.Rule, source materializationSource, extractor extractionProcessor, openOwned ownedOpener) (runResult, error) {
	return materializeArtifactsWithWriter(req, cfg, paths, rawSHA, relRaw, runOutput, applicableRules, source, extractor, openOwned, artifacts.WriteStatusJSON)
}

func materializeArtifactsWithWriter(req model.RunRequest, cfg model.Config, paths model.ArtifactPaths, rawSHA, relRaw string, runOutput model.RunOutput, applicableRules []model.Rule, source materializationSource, extractor extractionProcessor, openOwned ownedOpener, writeStatus func(model.ArtifactPaths, model.Status) error) (runResult, error) {
	// A reload failure is an artifact error raised before any derived artifact
	// is written; it never becomes a parser miss or degraded extraction.
	snapshot, err := analysisSnapshot(paths, runOutput.Evidence, openOwned)
	if err != nil {
		return runResult{}, err
	}
	runOutput, extractionErr := extractor(snapshot, runOutput, applicableRules)
	if extractionErr != nil {
		runOutput.Failures = nil
		runOutput.Warnings = nil
		runOutput.ExtractorStatus = model.ExtractorStatusDegraded
		if source == materializationSummarizedRaw {
			runOutput.Status = model.RunStatusInternalErr
			runOutput.Metadata.ExitCode = int(model.ExitCodeParserError)
		} else if runOutput.Status == model.RunStatusPassed {
			runOutput.Status = model.RunStatusInternalErr
		}
	}
	metadata := runOutput.Metadata
	var statusDuration *int64
	if source == materializationExecutedCommand {
		if metadata.DurationMS < 0 {
			return runResult{}, model.NewGaoriError(model.ExitCodeArtifactError, "materialize artifacts", fmt.Errorf("execution duration is negative"))
		}
		statusDuration = &metadata.DurationMS
	}
	if metadata.AttemptID == "" {
		attemptID, err := artifacts.NewAttemptID()
		if err != nil {
			return runResult{}, err
		}
		metadata.AttemptID = attemptID
	}
	redactor, err := safety.NewRedactor(cfg.Redaction.Patterns)
	if err != nil {
		return runResult{}, err
	}

	summary := model.Summary{
		Status:          runOutput.Status,
		CommandID:       metadata.CommandID,
		AttemptID:       metadata.AttemptID,
		Tags:            slices.Clone(metadata.Tags),
		Parser:          metadata.Parser,
		CommandArgv:     slices.Clone(metadata.CommandArgv),
		GitRevision:     metadata.GitRevision,
		GitDirty:        metadata.GitDirty,
		ExitCode:        metadata.ExitCode,
		StartedAt:       metadata.StartedAt,
		EndedAt:         metadata.EndedAt,
		DurationMS:      metadata.DurationMS,
		RawLog:          relRaw,
		RawLogSHA256:    rawSHA,
		ExtractorStatus: runOutput.ExtractorStatus,
		Failures:        cloneFailures(runOutput.Failures),
		Warnings:        slices.Clone(runOutput.Warnings),
	}
	rawCommandID := metadata.CommandID
	scopedCommandID := ""
	if req.RunID != "" {
		scopedCommandID = rawCommandID
	}
	redactSummary(&summary, redactor, cfg.NoiseFilters)
	excerptContents, err := prepareExcerpts(redactor, cfg.NoiseFilters, snapshot, scopedCommandID, summary.Failures)
	if err != nil {
		return runResult{}, err
	}
	summary, err = artifacts.BoundSummaryEvidence(summary)
	if err != nil {
		return runResult{}, err
	}
	excerpts, err := writeExcerpts(paths, summary.Failures, excerptContents[:len(summary.Failures)])
	if err != nil {
		return runResult{}, err
	}
	if err := artifacts.WriteSummaryMarkdown(paths, summary); err != nil {
		return runResult{}, err
	}
	summarySHA, err := artifacts.WriteSummaryJSON(paths, summary)
	if err != nil {
		return runResult{}, err
	}
	redactionConfigured := len(cfg.Redaction.Patterns) > 0
	var statusContextRefs []string
	if len(req.ContextRefs) > 0 {
		statusContextRefs = slices.Clone(req.ContextRefs)
	}
	statusDoc := model.Status{
		Schema:              model.StatusSchemaV1,
		Status:              runOutput.Status,
		CommandID:           summary.CommandID,
		AttemptID:           summary.AttemptID,
		Tags:                slices.Clone(summary.Tags),
		GitRevision:         summary.GitRevision,
		GitDirty:            summary.GitDirty,
		DurationMS:          statusDuration,
		RedactionConfigured: &redactionConfigured,
		ExitCode:            metadata.ExitCode,
		ExtractorStatus:     summary.ExtractorStatus,
		SummaryPath:         artifacts.Rel(req.RepoRoot, paths.SummaryJSON),
		SummarySHA256:       summarySHA,
		RawLogPath:          relRaw,
		RawLogSHA256:        rawSHA,
		FailureSignatures:   signatureHashes(summary.Failures),
		WarningSignatures:   warningSignatureHashes(summary.Warnings),
		UpdatedAt:           time.Now().UTC(),
		ContextRefs:         statusContextRefs,
	}
	statusDoc.StatusHash = artifacts.ComputeStatusHash(statusDoc)
	if err := writeStatus(paths, statusDoc); err != nil {
		return runResult{}, err
	}

	result := runResult{
		Command:         summary.CommandID,
		Status:          runOutput.Status,
		ExitCode:        metadata.ExitCode,
		DurationMS:      metadata.DurationMS,
		Summary:         artifacts.Rel(req.RepoRoot, paths.SummaryMD),
		SummaryMarkdown: artifacts.Rel(req.RepoRoot, paths.SummaryMD),
		SummaryJSON:     artifacts.Rel(req.RepoRoot, paths.SummaryJSON),
		StatusJSON:      artifacts.Rel(req.RepoRoot, paths.StatusJSON),
		RawLog:          relRaw,
		Failures:        len(summary.Failures),
		Extractor:       string(summary.ExtractorStatus),
		ExtractorStatus: string(summary.ExtractorStatus),
		excerpts:        excerpts,
	}
	if extractionErr != nil {
		result.diagnostic = safety.BoundBytes(redactor.Apply(extractionErr.Error()), safety.MaxExcerptBytes)
	}
	return result, nil
}

// analysisSnapshot returns the complete raw text used for extraction and
// excerpts. A captured snapshot is reused only when it already holds the whole
// stream; otherwise the owned raw artifact is reread through the rooted open and
// verified against the captured byte count and SHA-256. The text stays local to
// one materialization.
func analysisSnapshot(paths model.ArtifactPaths, captured rawevidence.Snapshot, openOwned ownedOpener) (rawevidence.Snapshot, error) {
	if captured.ByteOrigin == 0 && captured.LineOffset == 0 && int64(len(captured.Text)) == captured.TotalBytes {
		captured.Oversized = false
		return captured, nil
	}
	fail := func(err error) (rawevidence.Snapshot, error) {
		return rawevidence.Snapshot{}, model.NewGaoriError(model.ExitCodeArtifactError, "reload raw log", err)
	}
	maxInt := int64(^uint(0) >> 1)
	if captured.TotalBytes < 0 || captured.TotalBytes >= maxInt {
		return fail(fmt.Errorf("captured raw size %d is not representable", captured.TotalBytes))
	}
	file, err := openOwned(paths.BoundaryDir, paths.RawLogPath, os.O_RDONLY, 0)
	if err != nil {
		return fail(err)
	}
	info, err := file.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = fmt.Errorf("raw log is not a regular file")
	}
	if err != nil {
		return fail(errors.Join(err, file.Close()))
	}
	var text strings.Builder
	text.Grow(int(captured.TotalBytes))
	digest := sha256.New()
	read, copyErr := io.Copy(io.MultiWriter(&text, digest), io.LimitReader(file, captured.TotalBytes+1))
	if err := errors.Join(copyErr, file.Close()); err != nil {
		return fail(err)
	}
	if read != captured.TotalBytes {
		return fail(fmt.Errorf("raw log size changed: read %d bytes, captured %d", read, captured.TotalBytes))
	}
	if hex.EncodeToString(digest.Sum(nil)) != captured.SHA256 {
		return fail(fmt.Errorf("raw log digest changed after capture"))
	}
	return rawevidence.Snapshot{Text: text.String(), SHA256: captured.SHA256, TotalBytes: read}, nil
}

func prepareExcerpts(redactor safety.Redactor, noiseFilters []string, snapshot rawevidence.Snapshot, scopedCommandID string, failures []model.Failure) ([]string, error) {
	candidates := failures[:min(len(failures), safety.MaxSummaryFailures)]
	contents := make([]string, len(candidates))
	for i := range candidates {
		failure := &candidates[i]
		content, err := excerptContent(snapshot, failure.RawSpan)
		if err != nil {
			return nil, err
		}
		redacted := safety.FilterNoise(redactor.Apply(content), noiseFilters)
		contents[i] = strings.Clone(safety.BoundBytes(redacted, safety.MaxExcerptBytes))
		filename := failure.ID + ".log"
		if scopedCommandID != "" {
			filename = scopedCommandID + "-" + failure.ID + ".log"
		}
		failure.Excerpt = "excerpts/" + filename
		failure.ExcerptSHA256 = artifacts.SHA256([]byte(contents[i]))
	}
	return contents, nil
}

func writeExcerpts(paths model.ArtifactPaths, failures []model.Failure, contents []string) (map[string]excerptManifestEntry, error) {
	manifest := make(map[string]excerptManifestEntry, len(failures))
	for i, failure := range failures {
		if err := safety.ValidateArtifactIdentifier("failure id", failure.ID); err != nil {
			return nil, model.NewGaoriError(model.ExitCodeArtifactError, "write excerpt", err)
		}
		if !isSafeExcerptReference(failure.Excerpt) {
			return nil, model.NewGaoriError(model.ExitCodeArtifactError, "write excerpt", fmt.Errorf("unsafe excerpt reference %q", failure.Excerpt))
		}
		excerptPath := filepath.Join(paths.BaseDir, filepath.FromSlash(failure.Excerpt))
		if err := artifacts.WriteExcerpt(paths, excerptPath, contents[i]); err != nil {
			return nil, err
		}
		manifest[failure.ID] = excerptManifestEntry{Reference: failure.Excerpt, SHA256: failure.ExcerptSHA256}
	}
	return manifest, nil
}

func redactSummary(summary *model.Summary, redactor safety.Redactor, noiseFilters []string) {
	summary.CommandID = redactor.Apply(summary.CommandID)
	for i := range summary.Tags {
		summary.Tags[i] = redactor.Apply(summary.Tags[i])
	}
	slices.Sort(summary.Tags)
	summary.Tags = slices.Compact(summary.Tags)
	summary.Parser = redactor.Apply(summary.Parser)
	for i := range summary.CommandArgv {
		summary.CommandArgv[i] = redactor.Apply(summary.CommandArgv[i])
	}
	redactEvidence := func(text string) string {
		return strings.TrimSpace(safety.FilterNoise(redactor.Apply(text), noiseFilters))
	}
	for i := range summary.Failures {
		failure := &summary.Failures[i]
		failure.Signature = redactEvidence(failure.Signature)
		if failure.TestName != "" {
			failure.TestName = redactEvidence(failure.TestName)
		}
		if failure.File != "" {
			failure.File = strings.TrimSpace(redactor.Apply(failure.File))
		}
		for j := range failure.StackTop {
			failure.StackTop[j] = strings.TrimSpace(redactor.Apply(failure.StackTop[j]))
		}
	}
	warnings := make([]model.Warning, 0, len(summary.Warnings))
	for _, warning := range summary.Warnings {
		redacted := redactEvidence(warning.Signature)
		if redacted == "" {
			continue
		}
		warning.Signature = redacted
		warnings = append(warnings, warning)
	}
	summary.Warnings = warnings
}

func cloneFailures(failures []model.Failure) []model.Failure {
	cloned := slices.Clone(failures)
	for i := range cloned {
		cloned[i].StackTop = slices.Clone(failures[i].StackTop)
	}
	return cloned
}

func excerptContent(snapshot rawevidence.Snapshot, span model.RawSpan) (string, error) {
	if snapshot.ByteOrigin < 0 || int64(span.StartByte) < snapshot.ByteOrigin || span.EndByte < span.StartByte {
		return "", model.NewGaoriError(model.ExitCodeArtifactError, "write excerpt", fmt.Errorf("raw span is outside captured window"))
	}
	start := int64(span.StartByte) - snapshot.ByteOrigin
	end := int64(span.EndByte) - snapshot.ByteOrigin
	if end > int64(len(snapshot.Text)) {
		return "", model.NewGaoriError(model.ExitCodeArtifactError, "write excerpt", fmt.Errorf("raw span is outside captured window"))
	}
	return snapshot.Text[start:end], nil
}

func signatureHashes(failures []model.Failure) []string {
	return artifacts.FailureSignatureHashes(failures)
}

func warningSignatureHashes(warnings []model.Warning) []string {
	return artifacts.WarningSignatureHashes(warnings)
}

func exitCodeFromResult(result runResult) int {
	switch result.Status {
	case model.RunStatusTimedOut:
		return int(model.ExitCodeTimeout)
	case model.RunStatusInternalErr:
		return int(model.ExitCodeParserError)
	default:
		if result.ExitCode != 0 {
			return result.ExitCode
		}
		return 0
	}
}

func printRunResult(w io.Writer, result runResult) {
	writeLine(w, "Gaori run complete")
	writef(w, "Command: %s\n", result.Command)
	writef(w, "Status: %s\n", result.Status)
	writef(w, "Exit code: %d\n", result.ExitCode)
	writef(w, "Duration: %.1fs\n", float64(result.DurationMS)/1000)
	if result.Failures > 0 {
		writef(w, "Failures: %d\n", result.Failures)
	}
	writef(w, "Extractor: %s\n", result.Extractor)
	writef(w, "Summary: %s\n", result.Summary)
	writef(w, "Status JSON: %s\n", result.StatusJSON)
	if result.RawLog != "" {
		writef(w, "Raw log: %s\n", result.RawLog)
		writeLine(w, "Warning: raw logs may contain unredacted values; share cautiously.")
	}
}

func excerptFromSummary(opts globalOptions, summaryPath string, operands []string, stdout, stderr io.Writer, info BuildInfo) int {
	if summaryPath == "" || len(operands) != 1 {
		return writeObservationFailureCode(opts, stdout, stderr, info, "invalid_arguments", errors.New("usage: gaori excerpt --summary <summary-path> <failure-id>"))
	}
	resolved := summaryPath
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(opts.RepoRoot, summaryPath)
	}
	canonicalSummary, err := filepath.EvalSymlinks(resolved)
	if err != nil {
		return writeObservationFailureCode(opts, stdout, stderr, info, "input_unreadable", err)
	}
	summaryRoot, err := os.OpenRoot(filepath.Dir(canonicalSummary))
	if err != nil {
		return writeObservationFailureCode(opts, stdout, stderr, info, "input_unreadable", err)
	}
	defer func() { _ = summaryRoot.Close() }()
	data, err := safety.ReadRegularFileBytes(summaryRoot, filepath.Base(canonicalSummary), safety.MaxSummaryBytes)
	if err != nil {
		return writeObservationFailureCode(opts, stdout, stderr, info, "input_unreadable", err)
	}
	var summary *model.Summary
	if err := json.Unmarshal(data, &summary); err != nil {
		return writeObservationFailureCode(opts, stdout, stderr, info, "input_unreadable", err)
	}
	if summary == nil {
		return writeObservationFailureCode(opts, stdout, stderr, info, "input_unreadable", errors.New("summary must be a JSON object"))
	}
	failureID := operands[0]
	for _, failure := range summary.Failures {
		if failure.ID != failureID {
			continue
		}
		reference := failure.Excerpt
		if !isSafeExcerptReference(reference) {
			return writeObservationFailureCode(opts, stdout, stderr, info, "artifact_integrity_error", fmt.Errorf("unsafe excerpt reference %q", reference))
		}
		content, err := readSummaryExcerpt(summaryRoot, strings.TrimPrefix(reference, "excerpts/"))
		if err != nil {
			return writeObservationFailureCode(opts, stdout, stderr, info, "artifact_integrity_error", err)
		}
		if opts.JSON {
			payload := map[string]any{"failure_id": failureID, "excerpt_path": reference, "content": string(content)}
			return writeObservationResult(opts, stdout, stderr, info, excerptObservationSchema, payload, nil)
		}
		writeString(stdout, string(content))
		return 0
	}
	return writeObservationFailureCode(opts, stdout, stderr, info, "invalid_arguments", fmt.Errorf("failure id %q not found in summary", failureID))
}

func readSummaryExcerpt(summaryRoot *os.Root, name string) (data []byte, err error) {
	summaryDir := summaryRoot.Name()
	excerptsDir, err := filepath.EvalSymlinks(filepath.Join(summaryDir, "excerpts"))
	if err != nil {
		return nil, err
	}
	excerptsRel, err := filepath.Rel(summaryDir, excerptsDir)
	if err != nil {
		return nil, err
	}
	if !filepath.IsLocal(excerptsRel) {
		return nil, errors.New("excerpts directory escapes the summary directory")
	}
	excerptsRoot, err := summaryRoot.OpenRoot(excerptsRel)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, excerptsRoot.Close()) }()

	// Normalize legacy absolute symlinks to a relative path. The open through
	// excerptsRoot enforces containment even if a path changes during resolution.
	target, err := filepath.EvalSymlinks(filepath.Join(excerptsDir, filepath.FromSlash(name)))
	if err != nil {
		return nil, err
	}
	relative, err := filepath.Rel(excerptsDir, target)
	if err != nil {
		return nil, err
	}
	if !filepath.IsLocal(relative) {
		return nil, fmt.Errorf("excerpt %q escapes the excerpts directory", name)
	}
	return safety.ReadRegularFileBytes(excerptsRoot, relative, safety.MaxExcerptBytes)
}

func isSafeExcerptReference(reference string) bool {
	name, ok := strings.CutPrefix(reference, "excerpts/")
	return ok && fs.ValidPath(name) && name != "." && !strings.ContainsAny(name, `/\:`)
}

func writeVersion(w io.Writer, info BuildInfo, jsonMode bool) {
	version := info.displayVersion()
	if jsonMode {
		_ = json.NewEncoder(w).Encode(versionOutput{
			Name:         info.Name,
			Version:      version,
			Capabilities: []string{"context_refs"},
			ReadSchemas: []readSchemaEntry{
				{Command: "config check", Schema: configCheckObservationSchema, Target: "repo", Remote: true, LocalFlags: []string{"--config", "--sample"}},
				{Command: "excerpt", Schema: excerptObservationSchema, Target: "repo", Remote: true, LocalFlags: []string{"--summary"}, LocalEffects: []string{"lock"}},
				{Command: "parsers catalog", Schema: parsersCatalogObservationSchema, Target: "none", Remote: true},
				{Command: "parsers detect", Schema: parsersDetectObservationSchema, Target: "repo", Remote: false},
				{Command: "parsers list", Schema: parsersListObservationSchema, Target: "none", Remote: true},
				{Command: "runs estimate", Schema: runsEstimateObservationSchema, Target: "repo", Remote: true, LocalFlags: []string{"--config"}},
				{Command: "runs list", Schema: runsListObservationSchema, Target: "repo", Remote: true, LocalEffects: []string{"lock"}},
				{Command: "runs show", Schema: runsShowObservationSchema, Target: "repo", Remote: true, LocalEffects: []string{"lock"}},
				{Command: "runs stats", Schema: runsStatsObservationSchema, Target: "repo", Remote: true, LocalFlags: []string{"--config"}},
			},
			Errors: observationErrorTable[:],
		})
		return
	}
	writef(w, "%s %s\n", info.Name, version)
}

func writeLine(w io.Writer, args ...any) {
	_, _ = fmt.Fprintln(w, args...)
}

func writef(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}

func writeString(w io.Writer, s string) {
	_, _ = io.WriteString(w, s)
}
func resolveRepoRoot(repo string) (string, error) {
	if repo == "" {
		return os.Getwd()
	}
	if filepath.IsAbs(repo) {
		return repo, nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return filepath.Join(cwd, repo), nil
}

func generatedCommandID() string {
	return fmt.Sprintf("adhoc-%s", time.Now().UTC().Format("20060102t150405"))
}

type stringList []string

func (values *stringList) String() string {
	return strings.Join(*values, ",")
}

func (values *stringList) Set(value string) error {
	*values = append(*values, value)
	return nil
}

type singleRunParser struct {
	value string
	set   bool
}

type singleRunTimeout struct {
	value int
	set   bool
}

func (timeout *singleRunTimeout) String() string {
	if !timeout.set {
		return ""
	}
	return strconv.Itoa(timeout.value)
}

func (timeout *singleRunTimeout) Set(value string) error {
	if timeout.set {
		return fmt.Errorf("--timeout-sec may be specified only once")
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 || parsed > 86400 {
		return fmt.Errorf("--timeout-sec must be an integer between 1 and 86400")
	}
	timeout.value = parsed
	timeout.set = true
	return nil
}

func (parser *singleRunParser) String() string {
	return parser.value
}

func (parser *singleRunParser) Set(value string) error {
	if parser.set {
		return fmt.Errorf("--parser may be specified only once")
	}
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("--parser requires a non-empty value")
	}
	parser.value = value
	parser.set = true
	return nil
}

type parsedRunArguments struct {
	Tags        stringList
	Parser      singleRunParser
	Timeout     singleRunTimeout
	ContextRefs stringList
	Rest        []string
	HasBoundary bool
}

func parseRunArguments(args []string) (parsedRunArguments, error) {
	if boundary := slices.Index(args, "--"); boundary >= 0 {
		prefix, err := parseRunFlags(args[:boundary])
		if err != nil {
			return parsedRunArguments{}, err
		}
		if len(prefix.Rest) == 0 {
			prefix.Rest = append([]string(nil), args[boundary+1:]...)
			prefix.HasBoundary = true
			return prefix, nil
		}
	}
	parsed, err := parseRunFlags(args)
	if err != nil {
		return parsedRunArguments{}, err
	}
	if len(parsed.Tags) == 0 && len(parsed.Rest) > 1 && !strings.HasPrefix(parsed.Rest[0], "-") && strings.HasPrefix(parsed.Rest[1], "-") {
		tailFS := flag.NewFlagSet("run", flag.ContinueOnError)
		tailFS.SetOutput(io.Discard)
		tailFS.Var(&parsed.ContextRefs, "context-ref", "correlation context ref (repeatable)")
		if err := tailFS.Parse(parsed.Rest[1:]); err != nil {
			return parsedRunArguments{}, err
		}
		parsed.Rest = append([]string{parsed.Rest[0]}, tailFS.Args()...)
	}
	return parsed, nil
}

func parseRunFlags(args []string) (parsedRunArguments, error) {
	var parsed parsedRunArguments
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Var(&parsed.Tags, "tag", "tag (repeatable)")
	fs.Var(&parsed.Parser, "parser", "parser")
	fs.Var(&parsed.Timeout, "timeout-sec", "ad-hoc timeout in seconds")
	fs.Var(&parsed.ContextRefs, "context-ref", "correlation context ref (repeatable)")
	if err := fs.Parse(args); err != nil {
		return parsedRunArguments{}, err
	}
	parsed.Rest = append([]string(nil), fs.Args()...)
	return parsed, nil
}

func summarizeCommandID(path string) string {
	base := filepath.Base(path)
	name := strings.TrimSuffix(base, filepath.Ext(base))
	name = strings.TrimSuffix(name, ".raw")
	clean := sanitizeIdentifier(name)
	if clean == "" {
		return "summarized"
	}
	return clean
}

func sanitizeIdentifier(value string) string {
	clean := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z':
			return r
		case r >= 'A' && r <= 'Z':
			return r + 32
		case r >= '0' && r <= '9':
			return r
		case r == '-' || r == '_':
			return r
		default:
			return '-'
		}
	}, value)
	return strings.Trim(clean, "-")
}
