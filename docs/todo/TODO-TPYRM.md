# TPYRM Test Pyramid, Minimal Seams, and Execution Speed Optimization Dossier

- Roadmap epic: `TPYRM`
- Owner: Gaori team
- Sequence: `TPYRM-001 -> TPYRM-002 -> TPYRM-003 -> TPYRM-004 -> TPYRM-005`
- Related authorities: root [`TESTING.md`](../../TESTING.md) (`aquarium-test-contract/v1` and legacy waiver `GAORI-AQTEST-009-001`), [`Makefile`](../../Makefile), [`.gaori/tester.yaml`](../../.gaori/tester.yaml), [`docs/specs/README.md`](../specs/README.md), [`docs/requirements-test-matrix.md`](../requirements-test-matrix.md), [`docs/implementation-tips/README.md`](../implementation-tips/README.md), and [`docs/deferred-feedback/README.md`](../deferred-feedback/README.md)

This dossier is planning guidance for an adopted internal test-engineering epic. It changes no current binary or Makefile behavior by itself, and external product contracts remain strictly invariant across every task in the sequence.

## Goal and purpose

Eliminate duplicate cross-layer branch matrices, `54` redundant E2E `gaori` binary compilations, forced single-threaded E2E serialization, and avoidable multi-second test waits across Gaori's canonical four-stage gate (`test-prepare`, `test-unit`, `test-int`, `test-e2e`) without altering any public CLI/MCP contract, Git provenance behavior, exit code, artifact schema, digest input, or `os.Root`/symlink security boundary. Sequence pure test-layer wins ahead of production edits, preserve post-mortem `.gaori/runs/` diagnostics exclusively when a test fails, and open only the minimal verified internal seams (`lookupEnv`, `mcpDrainWait`; `now` / `PreparePathsAt` omitted after re-measurement) that remain worthwhile after test-only optimization is measured.

## Measured baseline and diagnosis

Baseline measurements were captured on a clean `CTXRF`-complete tree with pinned toolchains (`scripts/dev-toolchain`: Go `1.27.1`, Python `3.14.6`, `golangci-lint` `2.13.2`). Full cold-cache serial execution of the four canonical stages took **`310.04s` (`5m 10s`)**:

| Stage | Scope and counts (Unix) | Cold elapsed | Primary measured bottleneck |
| --- | --- | --- | --- |
| `test-prepare` | `10` guardrail tests (`6` subtests), format, 2x lint, 2x vet, build | `40.90s` | `golangci-lint` default + integration (`14.85s` + `4.73s`), `go vet` default + integration (`6.62s` + `5.88s`), `./e2e` guardrail compile/link (`7.12s` wall, `0.61s` test body), `go build` (`1.70s`) |
| `test-unit` | `10` packages, `331` top-level `Test*` (`1,559` subtests), `-race -count=1` | `151.88s` | `internal/cli` (`130.02s`) and `internal/extract` (`75.21s`) serial large-buffer regex and disk loops under `-race`; remaining 8 packages take `1.22s`–`6.95s` |
| `test-int` | `1` package (`internal/cli`, `-tags=integration`), `54` `Test*` (`140` subtests), `-race -count=1` | `16.83s` | `TestRulesTestReportsCompleteFixtureResults` takes `11.70s` concurrently alongside `complete_log_integration_test.go` (`TestCompleteLogAnalysisConfiguredAndAdHoc` `~13s` max, `TestCompleteLogCrossSurfaceBoundaries` `~9.5s` max, required by `GAORI-REQ-RQLOG-009`); `8` `t.Setenv` calls in `context_refs_integration_test.go` block `t.Parallel()` |
| `test-e2e` | `1` package (`./e2e`), `65` `Test*` (`79` subtests), `-count=1 -parallel=1` | `100.43s` | `55` `buildBinary` calls compiling `./cmd/gaori` repeatedly (`57` `gaori` builds in `test-e2e` including `2` intentional `make install*` builds alongside `1` `make -n` dry run, plus `1` auxiliary `Setsid` helper build), `-parallel=1` disabling all concurrency, and `23` of `65` E2E tests lacking `t.Parallel()` |

### Top empirical bottlenecks and root causes

1. **`internal/cli.TestSummarizeIntegratedInferenceMatchesLegacy` (`108.17s`, `internal/cli/inference_test.go`)**:
   - Lacks `t.Parallel()` on both the parent test and all `17 parsers x 48 inputs = 816` subtests.
   - Each serial subtest allocates a `t.TempDir()`, writes `input.log` (up to `256 KiB`), streams through a `7`-byte (or `32,765`-byte above `4,096` bytes) chunk reader into full `executeSummarizeWithIO` (`os.Root` open, temp files, atomic renames for `raw.log`, `summary.md`, `summary.json`, `status.json`), and re-reads all JSON artifacts under `-race`.
   - `internal/extract.TestBoundedInferenceDifferential` already tests `17` parsers across chunk partitions purely in memory in `4.25s`, **except** that `cli/inference_test.go` currently holds several extra `64 KiB` whitespace/ANSI, `8,192`-line neutral, split UTF-8+ANSI, and `32,765`-byte chunk-width inputs that are not yet in `extract/inference_test.go` (`TestBoundedInferenceGrowth` exercises large generated inputs on `generic` and `vitest` only). Those inputs must move into `internal/extract` first before slimming the CLI disk loop.
2. **Repeated `>1 MiB` full-registry regex scans and serial loops under `-race` (`50.93s` combined)**:
   - `cli.TestParsersDetectScansCompleteRawLog` (`14.73s`, `internal/cli/parsers_test.go`) and `extract.TestDetectParsersScansCompleteInput` (`12.41s`, `internal/extract/detect_test.go`) scan `1,049,600`-byte fillers across all 17 regex extractors (`578` full-MiB regex passes in `extract` + `34` in `cli`), even though the former tail-window boundary being disproved is `rawevidence.WindowBytes` (`256 KiB`).
   - `cli.TestBoundedInferenceMatchesSummarizeStatus` (`12.10s`), `extract.TestBoundedInferenceGrowth` (`8.09s`), `extract.TestCargoNameMembershipMatchesLegacy` (`7.41s`), and `cli.TestSummarizePreservesSourceAliases` (`3.92s`) run heavy `-race` work without subtest parallelism. Note that `GAORI-REQ-RQLOG-014` explicitly requires the `4,096` and `16,384` distinct-candidate Cargo regressions, so those sizes must remain intact while subtests run concurrently.
   - `cli.TestRulesTestReportsCompleteFixtureResults` (`11.70s`, `internal/cli/rules_integration_test.go`) runs `rules test` 6 times serially over `>1.25 MiB` fixtures containing a `1 MiB` single physical line (`giant`). Under `GAORI-REQ-RQLOG-009` and `GAORI-REQ-RQLOG-011`, `internal/extract` unit tests cover `>1 MiB` single-physical-line rule extraction, **and** CLI `rules test` must continue proving untruncated long-signature emission once in JSON and once in human text (`GAORI-REQ-RQLOG-011`: *"complete human/JSON signatures"*).
3. **Redundant binary builds, forced `-parallel=1`, and `23` non-parallel E2E tests in `./e2e` (`100.43s`)**:
   - `buildBinary(t, root)` (`e2e/cli_e2e_test.go`) is called at `55` sites, compiling `./cmd/gaori` into a fresh `t.TempDir()` `55` separate times on top of `make build` in `test-prepare` and the `2` intentional install-target builds (`make install` + `make install-toolchain`; `make -n` is a dry run) in `TestMakeInstallTargetsAndResolver` (`58` total `gaori` compilations across `make test`).
   - Separately, `e2e/running_marker_unix_e2e_test.go:79` compiles a dedicated `Setsid: true` detached-descendant `helper` program (not `gaori`) using bare `exec.Command("go", "build", ...)` from ambient `PATH` rather than `scripts/dev-toolchain go`.
   - `Makefile` passes `-parallel=1` to `test-e2e`, and even after `-parallel=1` is lifted, `23` of the `65` E2E tests (including heavy bottlenecks `TestBinaryCompleteLogAnalysisEntrypoints` at `5.65s` and `TestBinaryBoundedPipelineLayoutsAndConsumers` at `2.98s`) currently omit `t.Parallel()` and will remain serialized unless explicitly classified and converted.
4. **Targeted global/timer couplings and post-mortem diagnostic blind spots**:
   - `internal/cli` reads `os.LookupEnv("AQUARIUM_CONTEXT")`, `time.Now().UTC()`, and hardcoded `mcpDrainWait = 3 * time.Second` (`internal/cli/mcp.go`, stalling `TestMCPCloseDrainReturnsDuringBlockedReload` for `3.35s`) directly, while `internal/cli/cli_integration_test.go` (`TestOversizedFailedRunPreservesRawLog`) invokes host `python3` from `PATH`.
   - Across `433` `t.TempDir()` call sites (`266` unit, `64` integration, `103` E2E), zero helpers preserve `.gaori/runs/` (`status.json`, `summary.json`, `raw.log`, `.running.json`) when a test fails without `-artifacts`, deleting post-mortem evidence immediately on failure.

## Scope and approach

### Execution strategy: Test-first wins, then measured minimal seams

Because over 80% of the measured runtime waste (`108.17s` duplicate CLI chunk loop, `50.93s` serial `-race` scans, `54` redundant E2E `gaori` builds, and E2E serialization) requires **zero production code changes**, `TPYRM` executes pure test-suite optimizations first (`TPYRM-001` and `TPYRM-002`), adds failure-only diagnostic artifact preservation with immediate `TESTING.md` synchronization next (`TPYRM-003`), and then re-measures before opening only the minimal `nil`/zero-default internal seams (`TPYRM-004`) that yield concrete remaining determinism or parallelization gains.

### Candidate narrow internal seams for `TPYRM-004` (external contracts 100% invariant)

Every seam introduced in `TPYRM-004` stays internal to `internal/*` and falls back to the exact existing production behavior whenever an option or dependency is `nil` or `0`:

1. **`internal/cli` environment, clock, and MCP drain seam (`runtimeDeps` and `runWithDeps`)**:
   - Preserve `cli.Main(args []string, stdout, stderr io.Writer) int` and `cli.Run(args []string, stdout, stderr io.Writer, info BuildInfo) int` (`internal/cli/cli.go`) unchanged, delegating `Run` to package-internal `runWithDeps(args, stdout, stderr, info, defaultRuntimeDeps())`.
   - `runtimeDeps` carries optional overrides only for verified needs: `lookupEnv func(string) (string, bool)` (eliminating `t.Setenv("AQUARIUM_CONTEXT")` serialization across unit/integration tests except for one real child-process env-stripping smoke), `now func() time.Time` (deterministic `clean` cutoff, `generatedCommandID`, and `UpdatedAt` testing), and `mcpDrainWait time.Duration` (plumbed into `mcpManager.drainWait`, defaulting to `3 * time.Second` when `<= 0` so `TestMCPCloseDrainReturnsDuringBlockedReload` drops from `3.35s` to `< 0.1s`).
2. **`internal/artifacts` clock seam (`PreparePathsAt`)**:
   - Only if required by `TPYRM-004` clock-seam tests, export `PreparePathsAt(repoRoot, outputDir, runID, commandID string, now time.Time) (model.ArtifactPaths, error)` (promoting existing `preparePathsAt` in `internal/artifacts/artifacts.go` with its exact 5-parameter signature) while keeping `PreparePaths(repoRoot, outputDir, runID, commandID)` unchanged.
3. **Existing `internal/runner` signal-grace seam**:
   - `internal/runner` already exposes package-internal `executeWithSignals(..., gracePeriod time.Duration)` (`internal/runner/runner.go:240`), used with `50ms`–`100ms` in `runner_unix_test.go`. Do not alter `inspectGitProvenance` / `captureGitProvenance` in production.

### Explicitly excluded and out-of-scope items

- **No production Git provenance changes (`internal/runner/runner.go`)**: Setting `GIT_CONFIG_GLOBAL=/dev/null` in production would ignore user `core.excludesFile` and `safe.directory` settings, altering `git_dirty` and `gaori runs stats --git-revision` clean-only filtering (`ADR-0020`, `GAORI-REQ-RQINS-007`). Short-circuiting when `<workDir>/.git` is absent or adding a ceiling would drop provenance when `--repo` targets a subdirectory inside a Git worktree. Moreover, all `53` non-rule-fixture integration tests combined already finish in `1.96s`. Any needed Git config isolation belongs strictly in test-side fixture setup.
- **No redactor caching or lazy parser regex `sync.Once` refactoring**: Startup regex initialization across the full binary takes `~0.01s`; modifying production config/registry initialization lacks bottleneck justification and is excluded.
- **No `GAORI_TEST_BINARY` Makefile handoff**: Passing a pre-existing `bin/gaori` path into `test-e2e` risks letting a standalone `make test-e2e` invocation pass against a stale binary built from older source. Use lazy once-per-invocation `sync.OnceValues` compilation inside `e2e` `buildBinary` instead.
- **No `test-offline` target and no duplicate `go-test-*` entries in `.gaori/tester.yaml`**: `make test` is already 100% offline, and adding `go-test-*` commands to `.gaori/tester.yaml` would duplicate `UNIT_PACKAGES` and `GUARDRAIL_TEST_PATTERN` across two files while existing `generic` entries already record execution history for `gaori runs stats`.
- **No change to public `timeout_sec` integer schema (`1..86400`), scoped `excerpts/F001.log` layout, `e2e/memory` (`make test-memory`), or standard-library `testing` framework** (governed by [`docs/deferred-feedback/README.md`](../deferred-feedback/README.md) and [`TESTING.md`](../../TESTING.md)).

### Zero-duplication test pyramid, E2E parallelization classification, and failure-artifact preservation

Every behavioral contract belongs at the lowest layer capable of proving it, while **each layer retains its own boundary-appropriate Happy Path and Edge / Fail-closed coverage**:

- **`test-prepare`**: `go fmt`, default + `integration` `golangci-lint` and `go vet`, repository AST/documentation/traceability guardrails (`make guardrails`), and `make build`.
- **`test-unit`**: Domain invariants, all 17 parser/inference/rule-matching matrices (including migrated CLI-only `64 KiB` ANSI/whitespace/chunk inputs, `>1 MiB` single-physical-line rule matching, and `4,096`/`16,384` Cargo candidate equivalence), redaction/noise/path validation, CLI argument/projection/envelope branches, MCP manager lifecycle/drain tests, and `runner` signal state machines.
- **`test-int`**: Real component assembly (`cli` + `artifacts` + `rules` + `insights` + `runner`), atomic `os.Root` file publication, complete `>1 MiB` signature emission once in JSON and once in human text (`GAORI-REQ-RQLOG-011`), Unix `flock` contention and `.running.json` lifecycle, in-process STDIO pipe MCP sessions, and fault-injected partial-write recovery.
- **`test-e2e`** (unified CLI + STDIO MCP black-box stage): Lazily once-built `gaori` binary (`sync.OnceValues` inside `buildBinary` so `make guardrails` performs `0` builds, `test-e2e` performs `1` fresh build across all `55` call sites, and any compile error is reported cleanly by every calling test), real OS process groups and `SIGINT`/`SIGTERM` propagation, `WaitDelay` descendant pipe recovery, detached `Setsid` `O_CLOEXEC` helper verification (pinned to `scripts/dev-toolchain go`), child `AQUARIUM_CONTEXT` stripping, `clean --all` current-UTC-second retention (retaining its required `<= 1s` boundary sleep in `e2e/bounded_pipeline_e2e_test.go`), `make install*`, and `scripts/gaori-toolchain` / `scripts/dev-toolchain` black-box smokes.

#### Disposition of the `23` `./e2e` tests currently lacking `t.Parallel()`

Before adding `t.Parallel()` to any test below in `TPYRM-002`, verify isolated `t.TempDir()` ownership, per-command `cmd.Dir`/`cmd.Env` scoping (zero `t.Setenv`/`t.Chdir`), and absence of shared child PIDs or wall-clock collisions:

| File (`e2e/`) | Tests currently lacking `t.Parallel()` | `TPYRM-002` disposition and rationale |
| --- | --- | --- |
| `complete_log_e2e_test.go` | `TestBinaryCompleteLogAnalysisEntrypoints` (`5.65s`), `TestBinaryDenseGoCargoCandidates` (`1.65s`) | **Convert to `t.Parallel()`** (priority bottleneck): each sub-case uses its own `t.TempDir()` (`repo`, `killRepo`, `cancelRepo`) and isolated child process groups |
| `bounded_pipeline_e2e_test.go` | `TestBinaryBoundedPipelineLayoutsAndConsumers` (`2.98s`), `TestBinaryConcurrentBoundedMCPStarts` | **Convert to `t.Parallel()`** (priority bottleneck): each layout subtest allocates a dedicated `t.TempDir()` and retains its `<= 1s` `clean --all` UTC-second sleep independently |
| `documented_workflow_e2e_test.go` | `TestArchitectureJSONContractExamplesMatchFreshRunArtifacts`, `TestDocumentedCLIWorkflowAgainstFreshFixture` (`2.60s`) | **Convert to `t.Parallel()`**: reads repository docs read-only and writes all fixture/run state into `t.TempDir()` |
| `mcp_e2e_test.go` | `TestBinaryMCPExitsCleanlyOnEOF`, `TestBinaryMCPImmediateEOFIsCleanShutdown`, `TestBinaryMCPEmptyEOFIsCleanShutdown`, `TestBinaryMCPMalformedInputFails`, `TestBinaryMCPLifecycleAndBoundedEvidence` (`2.48s`) | **Convert to `t.Parallel()`**: each test spawns its own STDIO `gaori mcp` child bound to an isolated `t.TempDir()` |
| `atomic_publication_e2e_test.go` | `TestBinaryAtomicPublicationAndAttemptIDAcrossEntrypoints` (`1.72s`) | **Convert to `t.Parallel()`**: isolated `t.TempDir()` per test |
| `observation_e2e_test.go` | `TestBinaryObservationReads` (`1.60s`) | **Convert to `t.Parallel()`**: isolated `t.TempDir()` per test |
| `context_refs_e2e_test.go` | `TestBinaryContextRefsAcrossEntrypoints` | **Convert to `t.Parallel()`**: passes `AQUARIUM_CONTEXT` strictly via child `cmd.Env` (never `t.Setenv`) inside an isolated `t.TempDir()` |
| `clean_e2e_test.go` | `TestBinaryCleanContract` | **Convert to `t.Parallel()`**: isolated `t.TempDir()` per test |
| `cli_e2e_test.go` | `TestBinaryVersionHandshake`, `TestBinaryStandaloneCollisionResistance` | **Convert to `t.Parallel()`**: isolated `t.TempDir()` and child `cmd.Env` |
| `dev_toolchain_e2e_test.go` | `TestToolchainScriptDevelopmentSelection`, `TestToolchainScriptPinnedEnvironment` | **Convert to `t.Parallel()`**: copies scripts into `scratch := t.TempDir()` or runs read-only `dev-toolchain` probes with per-command `cmd.Env` |
| `install_unix_e2e_test.go` | `TestMakeInstallTargetsAndResolver` (`3.04s`) | **Keep Serial**: executes `make install` and `make install-toolchain` from `projectRoot` (`2` real Go builds plus `1` `make -n` dry run), avoiding concurrent toolchain compilation/link spikes during parallel E2E runs |
| `running_marker_unix_e2e_test.go` | `TestBinaryRunningMarkerLockContentionAndDescendantNonInheritance` (`2.52s`) | **Keep Serial**: spawns detached `Setsid: true` session descendants, sends real `SIGKILL`, and asserts non-blocking `flock` transitions best kept free of parallel scheduler load |
| `mcp_signal_unix_e2e_test.go` | `TestBinaryMCPSignalsShutDownServerAndProcessGroup`, `TestBinaryMCPEOFCancelsActiveProcessGroup` | **Keep Serial**: verifies Unix process-group `SIGINT`/`SIGTERM` forwarding and active-group shutdown timing where serial execution avoids scheduler-induced signal jitter |

- **Test-double rule**: Avoid brittle call-count/call-order mocks. Use narrow deterministic fakes (`FakeClock`, `lookupEnv` map) and minimal I/O fault stubs (`importFaultFile`, `ownedOpener`, `writeStatus` already established in `internal/cli`).
- **Failure-only diagnostic artifact retention (`TPYRM-003`)**:
  - Do nothing extra on passing tests (`if !t.Failed() { return }`), keeping passing runs 100% residue-free.
  - Detect `-artifacts` via `flag.Lookup("test.artifacts")` (`f != nil && f.Value.String() == "true"`) rather than checking whether `t.ArtifactDir()` is non-empty, because Go `1.27.1`'s `t.ArtifactDir()` always returns a non-empty path (an auto-deleted temp directory when `-artifacts` is disabled, or a persistent `<outputdir>/_artifacts/...` directory when `-artifacts` is enabled). On `t.Failed()`, copy `.gaori/runs/` diagnostic files into `t.ArtifactDir()` when `test.artifacts` is `"true"`, and otherwise into `<GAORI_TEST_ARTIFACT_DIR or os.TempDir()/gaori-failed-tests>/<UTC-stamp>-<sanitized-test>/`.
  - Log **only** the preserved directory path, each discovered `status.json` summary (`command_id`, `status`, `exit_code`, `extractor_status`), and `.running.json` presence via `t.Logf`—never auto-dump `raw.log` lines into test logs.

### Coverage traceability map (`existing test -> target verification location`)

| Existing test (current location & baseline cost) | Planned action | Retained / replacement verification location |
| --- | --- | --- |
| `cli.TestSummarizeIntegratedInferenceMatchesLegacy` (`internal/cli`, `108.17s`) | Migrate unique inputs first, then slim CLI matrix + parallelize | First add CLI-unique `64 KiB` whitespace/ANSI, `8,192`-line neutral, split UTF-8+ANSI, and `32,765`-byte chunk-width cases to `extract.TestBoundedInferenceDifferential` across all 17 parsers; then slim `cli.TestSummarizeIntegratedInferenceMatchesLegacy` to representative parser families + `t.Parallel()` to verify CLI file-import and atomic publication wiring |
| `extract.TestDetectParsersScansCompleteInput` (`12.41s`) & `cli.TestParsersDetectScansCompleteRawLog` (`14.73s`) | Right-size filler above `256 KiB` + split duties | `extract.TestDetectParsersScansCompleteInput` verifies all 17 labels at `head` and `eof` across `rawevidence.WindowBytes + 8 KiB` (`>256 KiB`, disproving 256 KiB window truncation) with `t.Parallel()`; `cli.TestParsersDetectScansCompleteRawLog` verifies JSON + human CLI projection over one representative `>256 KiB` file |
| `cli.TestRulesTestReportsCompleteFixtureResults` (`test-int`, `11.70s`) | Retain 1x JSON + 1x human `>1 MiB` signature check in CLI; push extra large-line branches to Unit | Ensure `extract.TestProcessRulesAnalyzesCompleteInput` (`internal/extract`) covers `>1 MiB` single-physical-line matching and late overmatch (`GAORI-REQ-RQLOG-009`, `RQLOG-011`), **and** retain one JSON and one human-text assertion of the untruncated `>1 MiB` `signature` in `cli.TestRulesTestReportsCompleteFixtureResults` (`GAORI-REQ-RQLOG-011`) while moving redundant giant-buffer repetitions to smaller fixtures |
| `cli.TestBoundedInferenceMatchesSummarizeStatus` (`12.10s`), `extract.TestBoundedInferenceGrowth` (`8.09s`), `extract.TestCargoNameMembershipMatchesLegacy` (`7.41s`), `cli.TestSummarizePreservesSourceAliases` (`3.92s`) | Parallelize subtests while preserving normative sizes | Add `t.Parallel()` across independent subtests; preserve both `4,096` and `16,384` distinct-candidate Cargo regressions required by `GAORI-REQ-RQLOG-014` |
| `cli.TestOversizedFailedRunPreservesRawLog` (`cli_integration_test.go`) | Remove host `python3` dependency | Replace `python3` `300,000`-byte emitter with a pure Go test helper or deterministic POSIX emitter |
| `./e2e` `buildBinary` (`55` call sites) & `running_marker_unix_e2e_test.go:79` auxiliary helper build (`1` site) | Lazy `sync.OnceValues` `gaori` build + pin auxiliary helper to `scripts/dev-toolchain` | `buildBinary` compiles `./cmd/gaori` once per E2E test binary execution via `sync.OnceValues` (`0` builds during `make guardrails`, `1` fresh build during `make test-e2e`, reporting any build error cleanly to every caller), cleaned up in `TestMain`; `running_marker_unix_e2e_test.go:79` keeps its `Setsid` helper program build via `scripts/dev-toolchain go build`; `TestMakeInstallTargetsAndResolver` keeps its `2` real `make install*` builds |
| `cli.TestMCPCloseDrainReturnsDuringBlockedReload` (`3.35s`) & `context_refs_integration_test.go` (`8` `t.Setenv` calls) | Re-measure, then apply minimal `TPYRM-004` seams if justified | Inject `mcpDrainWait` (`50ms` in unit test, `3s` default) and `lookupEnv` seam for parallel in-process `AQUARIUM_CONTEXT` branch coverage while retaining one non-parallel subprocess env-stripping test |

## Task objectives

### `TPYRM-001`

Eliminate unit and integration test bottlenecks with **zero production code modifications**:
- Port every CLI-only inference input and chunk-width boundary from `internal/cli/inference_test.go` into `internal/extract.TestBoundedInferenceDifferential` across all 17 parsers first, verify it passes, and then slim and parallelize `cli.TestSummarizeIntegratedInferenceMatchesLegacy`.
- Right-size `extract.TestDetectParsersScansCompleteInput` (`264 KiB` > `rawevidence.WindowBytes`) with subtest `t.Parallel()` and slim duplicate 17-parser passes in `cli.TestParsersDetectScansCompleteRawLog`.
- Confirm or add explicit `>1 MiB` single-physical-line rule coverage in `internal/extract` (`GAORI-REQ-RQLOG-009`, `RQLOG-011`), and slim redundant giant-buffer repetitions in `cli.TestRulesTestReportsCompleteFixtureResults` while **retaining one JSON output check and one human-text output check for the untruncated `>1 MiB` signature** (`GAORI-REQ-RQLOG-011`).
- Add subtest `t.Parallel()` to `cli.TestBoundedInferenceMatchesSummarizeStatus`, `extract.TestBoundedInferenceGrowth`, `extract.TestCargoNameMembershipMatchesLegacy` (keeping both `4,096` and `16,384` candidate counts intact per `GAORI-REQ-RQLOG-014`), and `cli.TestSummarizePreservesSourceAliases`.
- Replace ambient host `python3` in `cli.TestOversizedFailedRunPreservesRawLog` (no `chmod 0000` permission test exists in the repository, so no `UID 0` chmod guard was needed).

Verify with `make test-prepare`, `make test-unit`, and `make test-int` (`-race -count=1`), recording observed before/after timings (wall-clock measurements are observations, not rigid pass/fail gates).

### `TPYRM-002`

Implement lazy once-built E2E binary sharing, convert the `19` eligible non-parallel E2E tests to `t.Parallel()`, tighten E2E harness polling, and enable parallel `test-e2e` together with synchronized `Makefile` and `TESTING.md` updates:
- Update `buildBinary(t, root)` in `e2e/cli_e2e_test.go` to compile `./cmd/gaori` lazily once via `sync.OnceValues(func() (string, error))` using `scripts/dev-toolchain go build` into a package-scoped temporary directory (so every calling test checks the returned error and reports the real build failure rather than failing on an empty path), and update `TestMain` (preserving `_ = os.Unsetenv("AQUARIUM_CONTEXT")`) to remove that directory after `m.Run()` returns so `make guardrails` builds `gaori` `0` times and `make test-e2e` builds fresh source exactly `1` time across all `55` `buildBinary` call sites.
- Keep the `Setsid: true` auxiliary helper build in `e2e/running_marker_unix_e2e_test.go:79`, switching only its compiler invocation from bare `go` to `filepath.Join(root, "scripts", "dev-toolchain")` `"go", "build"`.
- Apply the 23-test E2E disposition table above: verify temp-dir/process/clock isolation and add `t.Parallel()` to the `19` designated tests (starting with `TestBinaryCompleteLogAnalysisEntrypoints` and `TestBinaryBoundedPipelineLayoutsAndConsumers`), while leaving `TestMakeInstallTargetsAndResolver`, `TestBinaryRunningMarkerLockContentionAndDescendantNonInheritance`, `TestBinaryMCPSignalsShutDownServerAndProcessGroup`, and `TestBinaryMCPEOFCancelsActiveProcessGroup` intentionally serial.
- Audit shell `sleep` polling barriers: the `3` remaining short (`10–20 ms`) cross-process synchronization loops (`e2e/runner_waitdelay_unix_e2e_test.go:18`, `e2e/bounded_pipeline_e2e_test.go:219`, `e2e/running_marker_unix_e2e_test.go:367`) were reviewed and intentionally retained for deterministic signal/barrier synchronization without timing risk, alongside the required `<= 1s` UTC second-boundary sleep before `clean --all` in `e2e/bounded_pipeline_e2e_test.go:168`. Slim any pure offline flag-error sub-loops in `./e2e` already covered in `internal/cli` only when `docs/requirements-test-matrix.md` and `e2eTestPatternText` stay 100% intact.
- In the **same task**, update `Makefile` `test-e2e` from `-parallel=1` to bounded parallel execution (for example `-parallel=4`) and update `TESTING.md` (`Test Frameworks`, `Language Diagnostics`, and a `GAORI-AQTEST-009-001` revalidation review note recording that the waived unit/integration layers are unchanged while the E2E harness runner flag changed from `-parallel=1` to bounded parallel execution).

Verify `make test-prepare`, `scripts/dev-toolchain go test -count=3 -parallel=4 ./e2e -skip "$GUARDRAIL_TEST_PATTERN"` (`0` flakes), and `make test-e2e` (recording observed timing).

### `TPYRM-003`

Add failure-only post-mortem artifact preservation across key CLI, runner, and E2E repository fixtures and synchronize `TESTING.md` in the same task:
- Provide a `NewRepoDir(t)` (or `PreserveRunsOnFailure(t, repoDir)`) helper that leaves passing tests completely clean (`if !t.Failed() { return }`) and on failure checks `flag.Lookup("test.artifacts")` (`Value.String() == "true"`) to copy `.gaori/runs/` artifacts into `t.ArtifactDir()` when `-artifacts` is enabled, or into `<GAORI_TEST_ARTIFACT_DIR or os.TempDir()/gaori-failed-tests>/<UTC-stamp>-<sanitized-test>/` otherwise.
- Emit a compact `t.Logf` diagnostic containing **only** the preserved path, discovered `status.json` summary fields (`command_id`, `status`, `exit_code`, `extractor_status`), and `.running.json` presence—never auto-dump `raw.log` lines.
- If a new internal helper package (such as `internal/testkit`) is introduced, append `./internal/testkit` to `UNIT_PACKAGES` in `Makefile` in this same task so `make test-unit` executes its unit tests.
- In this **same task**, update `TESTING.md` (`E2E Environment` teardown rules and diagnostics guidance) to document failure-only artifact preservation, `t.ArtifactDir()` (`-artifacts`/`-outputdir`), `GAORI_TEST_ARTIFACT_DIR`, default fallback path, and manual cleanup of preserved failure directories.

Verify pass-time zero-residue cleanup and simulated-failure preservation/logging (both `-artifacts` off and on) in unit tests, then pass `make test-prepare`, `make test-unit`, `make test-int`, and `make test-e2e`.

### `TPYRM-004`

Re-measure suite timings after `TPYRM-001` through `TPYRM-003` and introduce **only** the minimal `nil`/zero-default internal seams in `internal/cli` (and `internal/artifacts` if needed) that eliminate remaining forced waits or `t.Setenv` serialization:
- Candidate seams: `lookupEnv` (allowing `context_refs_integration_test.go` ambient-ref branches to run in parallel in-process while keeping one non-parallel subprocess env-stripping test), `mcpDrainWait` (`mcpManager.drainWait`, defaulting to `3 * time.Second`, cutting `TestMCPCloseDrainReturnsDuringBlockedReload` from `3.35s` to `< 0.1s`), and `now` (via `cli.Run(args, stdout, stderr, info BuildInfo)` -> `runWithDeps` and `preparePathsAt(repoRoot, outputDir, runID, commandID, now)` if needed for deterministic clock boundary unit tests).
- Omit any candidate seam whose measured wall-clock or determinism benefit is negligible after `TPYRM-001`–`003`.

Verify `nil`/zero-default production parity with focused unit tests and pass a complete `make test` gate.

### `TPYRM-005`

Complete quantitative before/after benchmarking, self-hosted `gaori` telemetry verification, durable documentation promotion, and closeout preparation:
- Measure observed cold-cache and warm-cache timings across all four stages (`test-prepare`, `test-unit`, `test-int`, `test-e2e`) via `scripts/dev-toolchain`.
- Dogfood `./bin/gaori run test-unit` / `test-int` / `test-e2e` against existing `.gaori/tester.yaml` commands and verify historical aggregation via `./bin/gaori runs stats`.
- Promote durable contributor testing/seam notes and measured before/after figures to `docs/implementation-tips/README.md` (and any final benchmark cross-reference in `TESTING.md`), and verify `make test`, Markdown link/anchor checks, and `git --no-pager diff --check`. Epic closeout (deleting `docs/todo/TODO-TPYRM.md`, updating `docs/todo/README.md` and `docs/README.md`, replacing `Detailed SOT` with `Canonical Outcomes` in `docs/roadmap/README.md`, and replacing the four `TPYRM-001`..`TPYRM-004` dossier links in `docs/roadmap/README.md` with durable canonical links) follows whole-epic validation and Master's acceptance.

## Review items and guardrail traps

Each item below is a verified repository guardrail or specification constraint that the owning task must honor before committing:

| Item | Constraint and required handling | Owning task |
| --- | --- | --- |
| `GAORI-REQ-RQINS-007` & `ADR-0020` Git provenance invariance | Never modify `inspectGitProvenance` / `captureGitProvenance` (`internal/runner/runner.go`) to strip global Git config, set a ceiling, or short-circuit on missing `<workDir>/.git`. Keep production Git provenance behavior 100% untouched. | All tasks |
| `GAORI-REQ-RQLOG-009`, `011`, `014` coverage invariants | Migrate CLI-only `64 KiB` ANSI/whitespace/chunk inputs to `internal/extract` **before** slimming `cli/inference_test.go`; retain `>1 MiB` single-physical-line rule coverage in `internal/extract` **plus** one JSON and one human-text untruncated long-signature assertion in `cli.TestRulesTestReportsCompleteFixtureResults` (`RQLOG-011`); preserve both `4,096` and `16,384` Cargo distinct-candidate counts in `TestCargoNameMembershipMatchesLegacy` (`RQLOG-014`). | `TPYRM-001` |
| Shared E2E binary build failure propagation (`sync.OnceValues`) | Use `sync.OnceValues(func() (string, error))` inside `buildBinary` rather than calling `t.Fatal` inside `sync.Once.Do`, so every parallel test observes and reports the build error cleanly instead of failing with an empty path. | `TPYRM-002` |
| Go `1.27.1` `-artifacts` detection (`flag.Lookup("test.artifacts")`) | `t.ArtifactDir()` returns a non-empty auto-deleted temp directory when `-artifacts` is unset. Check `flag.Lookup("test.artifacts")` (`Value.String() == "true"`) directly to decide between `t.ArtifactDir()` and the failure-only fallback directory. | `TPYRM-003` |
| `Makefile` `UNIT_PACKAGES` explicit allowlist | `Makefile` lists `UNIT_PACKAGES` explicitly rather than `./internal/...`. Any new internal package with `*_test.go` must be added to `UNIT_PACKAGES` in the same task. | `TPYRM-003` |
| `TestRepositoryTestStageClassification` (`e2e/audit_regression_e2e_test.go`) | Enforces exact `Makefile` target ordering (`test-prepare` -> `format`, `test-unit` -> `test-int`, `test-int` -> `test-e2e`, `test-e2e` -> `clean`) and trailing `\t@echo "[test] <stage> complete"` markers, plus `e2eTestPatternText` / `guardrailTestPatternText` on every `Test*(t *testing.T)` in `./e2e`. | `TPYRM-002`, `TPYRM-003` |
| `TestRequirementTraceabilityMatrixCoversCompletedRequirements` | Verifies every `GAORI-REQ-*` (`139` completed requirements) resolves to an existing runnable `Test*` function across the repo. Preserve cited `Test*` names or update `docs/requirements-test-matrix.md` in the same commit. | `TPYRM-001`, `TPYRM-002`, `TPYRM-004` |
| `TestRepositoryUsesGaoriIdentity` | Rejects any case-insensitive occurrence of the pre-v0.1.6 five-letter identity substring in any non-ignored file. | All tasks |
| `TestMain` ambient `AQUARIUM_CONTEXT` cleanup & parallel safety | Preserve `_ = os.Unsetenv("AQUARIUM_CONTEXT")` in both `e2e/cli_e2e_test.go` and `internal/cli/cli_test_helpers_test.go` `TestMain` functions, and never combine `t.Parallel()` with `t.Setenv` or `t.Chdir`. | `TPYRM-001`, `TPYRM-002`, `TPYRM-004` |
| `TESTING.md` same-task synchronization | Update `TESTING.md` in `TPYRM-002` (E2E `-parallel` runner flag and `GAORI-AQTEST-009-001` waiver review note) **and** in `TPYRM-003` (teardown vs failure-only artifact preservation, `GAORI_TEST_ARTIFACT_DIR`, and manual cleanup) in the exact task that changes each behavior. | `TPYRM-002`, `TPYRM-003`, `TPYRM-005` |

## Quantitative observations and structural checks

Wall-clock timings are recorded as before/after observations rather than rigid numeric pass/fail gates (per Master's direction to avoid over-verification or compromising `GAORI-REQ-RQLOG-009` coverage); structural invariants (`gaori` compilation count, zero E2E flakes across `-count=3`, `139` traceability rows, and `RQLOG`/`RQINS` coverage) remain strict gates.

| Metric | Baseline (Before, cold) | Observed final (`TPYRM-005`, `-count=1`) | Structural invariant / Verification method |
| --- | --- | --- | --- |
| `gaori` binary compilations during `make test` | `58` (`1` prepare + `55` `buildBinary` + `2` `make install*` tests; plus `1` auxiliary `Setsid` helper build) | `4` (`1` prepare + `1` lazy `sync.OnceValues` `buildBinary` + `2` `make install*`; `0` builds during `make guardrails`, plus `1` pinned `Setsid` helper build) | Strict invariant: `4` `gaori` builds (`0` during `make guardrails`) |
| `cli.TestSummarizeIntegratedInferenceMatchesLegacy` elapsed | `108.17s` | `1.65s` isolated package wall (`~0.63s` test body, `-race -count=1`, `TPYRM-001`) | Full 17-parser matrix verified in `internal/extract.TestBoundedInferenceDifferential` |
| `cli.TestRulesTestReportsCompleteFixtureResults` elapsed | `11.70s` | `2.88s` isolated package wall (`1.70s` `pass/json`, `1.64s` `pass/human`, `-race -count=1`, `TPYRM-001`) | Retains 1x JSON + 1x human untruncated `>1 MiB` signature check (`GAORI-REQ-RQLOG-011`) |
| `cli.TestMCPCloseDrainReturnsDuringBlockedReload` elapsed | `3.08s` (`4.44s` pkg, post-`TPYRM-003`) | `0.10s` (`1.43s` pkg, `drainWait=50ms`, `3s` production default verified, `TPYRM-004`) | `nil`/zero-default parity verified in `internal/cli/seams_test.go`; `lookupEnv` parallelized `TestCLIContextRefsRunAndSummarize` (`0.46s` serial -> `0.11s` across 10 parallel subtests, keeping non-parallel subprocess env tests); `now` / `PreparePathsAt` omitted because `cleanCommand` already takes `now time.Time` and `artifacts.preparePathsAt` already has unit tests with zero clock sleeps in `internal/artifacts` |
| Stage wall-clock (`test-prepare` / `test-unit` / `test-int` / `test-e2e`) | `40.90s` / `151.88s` / `16.83s` / `100.43s` | Cold: `18.61s` / `31.44s` / `12.41s` / `12.16s`; Warm: `4.74s` / `17.76s` / `12.01s` / `11.91s` (`-count=3 -parallel=4` `33.05s`, `0` flakes recorded in `TPYRM-002`; self-hosted `./bin/gaori run` & `runs stats` verified in `TPYRM-005`) | Stage runs via `scripts/dev-toolchain`; promoted to `docs/implementation-tips/README.md` |
| Total `make test` wall-clock | `310.04s` cold | `74.61s` cold (`4.16x` faster) / `46.42s` warm (`6.68x` faster) | Full cold and warm `make test` runs verified at `TPYRM-005` |

## Required actions

- Preserve 100% of external CLI flags, STDIO MCP tool schemas, Git provenance capture (`inspectGitProvenance`), exit codes (`0`, `1`, `2`, `3`, `128+signal`), `status.json` / `summary.json` / `.running.json` schemas, `status_hash` and `summary_sha256` digest inputs, and `os.Root`/symlink containment guarantees.
- Migrate unique test inputs to `internal/extract` **before** slimming upper-layer CLI/integration matrices, retain 1x JSON and 1x human `>1 MiB` signature assertions in `cli.TestRulesTestReportsCompleteFixtureResults` (`GAORI-REQ-RQLOG-011`), and preserve `4,096` and `16,384` Cargo candidates (`GAORI-REQ-RQLOG-014`).
- Keep every `TPYRM-004` internal seam `nil`- and zero-value safe against the exact existing signatures (`cli.Run(args, stdout, stderr, info BuildInfo)` and `preparePathsAt(repoRoot, outputDir, runID, commandID, now)`).
- Preserve `.gaori/runs/` diagnostic artifacts exclusively on `t.Failed()` (branching via `flag.Lookup("test.artifacts")`), update `TESTING.md` teardown guidance in `TPYRM-003`, log only the preserved path and compact `status.json` / `.running.json` status without dumping `raw.log` contents, and clean up 100% of temporary state on pass.
- Route all Go and linter invocations in tests (`running_marker_unix_e2e_test.go` included) through `scripts/dev-toolchain`.

## Prohibited actions

- Do not modify `inspectGitProvenance` / `captureGitProvenance` in `internal/runner/runner.go` or alter Git global-config / subdirectory discovery semantics.
- Do not pass `GAORI_TEST_BINARY` from `Makefile` into `test-e2e` or trigger `gaori` builds during `make guardrails`.
- Do not replace the `Setsid` helper program compilation in `e2e/running_marker_unix_e2e_test.go:79` with the `gaori` binary or remove the required `<= 1s` UTC second-boundary sleep before `clean --all` in `e2e/bounded_pipeline_e2e_test.go`.
- Do not add undefined `test-offline` Make targets, duplicate `go-test-*` command definitions in `.gaori/tester.yaml`, or speculative redactor/regex lazy-init production refactors.
- Do not introduce third-party mocking/testing dependencies, modify `e2e/memory` (`make test-memory`), or infer release, tag, installation, or external repository mutation authority from this dossier.

## Acceptance

Each task moves to `Done` only after its focused verification and the affected canonical `make` stages pass with zero regressions. The epic completes when `TPYRM-001` through `TPYRM-005` are `Done`, `make test` passes cleanly, `-count=3` parallel `./e2e` runs exhibit zero sporadic failures, self-hosted `./bin/gaori run` and `./bin/gaori runs stats` succeed against `.gaori/tester.yaml`, `git --no-pager diff --check` is empty, and before/after cold and warm timings are recorded in `docs/implementation-tips/README.md`. On closeout, promote durable testing and seam guidance to `TESTING.md` and `docs/implementation-tips/README.md`, remove `TPYRM` from `docs/todo/README.md`, delete `docs/todo/TODO-TPYRM.md`, and replace `Detailed SOT` in `docs/roadmap/README.md` with `Canonical Outcomes` links.
