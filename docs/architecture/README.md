# Gaori Architecture

Status: Complete through `RSTAT`, `LOMEM`, `FLOG` (complete-log analysis delivered in source by FLOG-009 through FLOG-012), `LIVEM` (`RQLIV` live running marker and attempt-bound atomic publication delivered in source), `OBSRV` (`RQOBS` CLI observation profile delivered in source), and `CTXRF` (`RQCTX-001` through `RQCTX-006` correlation context-ref inputs, validation, merge, storage, MCP isolation, `runs list --context-ref`, read surfacing, and version capability advertisement delivered in source)
LOMEM (historical): its candidate used bounded state for captured execution, summarize import/inference and window materialization; its resource campaign passed on macOS arm64.
FLOG: capture, hashing and summarize import/inference stay bounded, while analysis and excerpt materialization hold the complete raw text, so their memory grows with input size (ADR-0023). Linux is unmeasured.
Scope: Standalone Gaori v0.1 architecture, including session-local STDIO MCP execution, terminal awaiting, artifact-derived run insights, the bounded capture/import pipeline, complete-log analysis, and live running-marker and attempt-bound atomic publication

This document defines Gaori's technical and artifact contracts. See the [integration guide](../integration-guide.md) for parent-project ownership, supported capability status, and rollout guidance.

## Architecture goals

Gaori is a deterministic test and log-evidence tool. It should run test commands, preserve raw output, extract bounded failure evidence, and produce compact artifacts that humans, automation, or simple no-agent watchers can consume. Gaori remains independent from external orchestration runtimes.

## Implementation baseline

- Implementation language: Go.
- Packaging target: standalone single binary named `gaori`.
- Regex engine baseline: Go `regexp` (RE2 semantics) only.
- Current parser availability and support tiers are recorded in the [parser support matrix](../parser-support.md), which renders the code-owned registry catalog (`gaori --json parsers catalog`). All seventeen labels share one registry; `dart-test`, `dotnet-test`, `gradle-test`, and `patrol` are Experimental.
- Unknown parser labels fail closed.

## Non-goals

- Gaori is not an autonomous test-writing agent.
- Gaori is not a test gate and does not decide which parent-project commands must run.
- Gaori is not a workflow authority or state ledger.
- Gaori does not emit consumer-specific evidence snapshots; downstream consumers may normalize the factual status, summary, and raw-log references.
- Gaori does not decide that a failed command passed.
- Gaori does not rely on terminal/tmux log streaming as a control plane.

## Component overview

```text
CLI
 ├─ MCP Session Registry
 │   ├─ Revision wait
 │   └─ Explicit cancellation
 ├─ Config Loader
 ├─ Command Registry
 ├─ Runner
 │   ├─ Process Executor
 │   ├─ Timeout Controller
 │   └─ Raw Log Writer
 ├─ Extraction Engine
 │   ├─ Generic Parser
 │   ├─ Parser Registry
 │   ├─ Parser Discovery
 │   ├─ Project Rules
 │   ├─ Noise Filter
 │   └─ Redactor
 ├─ Artifact Writer
 │   ├─ excerpts/*.log
 │   ├─ summary.md
 │   ├─ summary.json
 │   └─ status.json
 ├─ Cleanup Engine
 │   ├─ Completed-run selector
 │   ├─ Contained tree inspector
 │   └─ Contained remover
 ├─ Listing Engine
 │   ├─ Completed-run selector
 │   └─ Status artifact reader
 └─ Rule Manager
     ├─ CRUD
     ├─ Rule Test
     └─ Rule Propose
```

## MCP lifecycle data flow

`gaori mcp` runs an attached STDIO server. A start tool allocates an in-memory invocation in `queued`, then the shared run pipeline reports `executing` and `materializing` before the registry publishes `finished`. Start tools are marked mutating without narrowing the MCP destructive or open-world defaults, since Gaori cannot constrain child-command side effects. Every change increments a revision and wakes bounded `wait_run` calls. Terminal-only `await_run` waits directly on the same invocation's immutable completion event, returning an existing finished snapshot immediately or blocking until `finished`; it accepts only `invocation_id` and adds no Gaori-owned timeout. Waiter request cancellation is isolated from the run context, so the same invocation remains available to a later await. Only `cancel_run` or server shutdown cancels execution. `cancel_run.accepted` records whether that call won the first cancellation request for an unfinished invocation; it does not replace the authoritative final result or abandon evidence materialization, and clients still reconcile `finished`. Those execution cancellations share a start gate with process creation: cancellation that wins the gate prevents `cmd.Start`, while an established child is canceled through its process group. Shutdown first waits until every in-flight process-start gate resolves so no child can start outside cancellation ownership; after every in-flight process-start gate resolves and cancellation is delivered, all invocations share one three-second artifact-drain deadline. This start-safety wait is intentionally outside the drain budget. Empty input or EOF at a newline-delimited frame boundary closes the server through that shutdown path; malformed or truncated transport input remains an operational failure. MCP owns server signals and passes shutdown to child process groups through run-context cancellation, avoiding competing signal consumers. Final results and excerpts reuse existing redaction, containment, and artifact code. Operational error text uses the exact validated run redactor before bounding, or a safe operation-only fallback when config validation failed; raw-log bytes never enter MCP responses. The registry is discarded on server exit and is not a workflow ledger.

`list_runs` deliberately bypasses that registry. It shares the completed standalone inventory with default `gaori runs list` and returns no invocation identifier, phase, or revision: a listed run is finished on-disk evidence rather than session state, which is what keeps the ephemeral-state boundary intact (`ADR-0016`). Responses are bounded by a record cap and the surfaced-evidence byte budget because listing copies command IDs, tags, and extractor status out of a status artifact without validating their length. The bound is measured against the serialized response, which carries the typed output twice — as structured content and as an escaped JSON text fallback — so measuring only the record payloads would understate it by more than half. Listing errors pass through the same bounded non-reflective error path as invocation lookups, since a status artifact can supply a summary locator that redaction leaves literal.

`await_run` is read-only and idempotent but remains a live registry operation rather than stateless completed-evidence access. It adds no heartbeat, progress stream, durable state, or restart recovery. Hosts own their tool-call deadline, while `wait_run` remains the bounded revision and phase-observation interface.

## Data flow: configured command

```text
1. User runs `gaori run unit` (optionally with `--context-ref <ref>` or CLI ambient `AQUARIUM_CONTEXT`).
2. CLI resolves repository root and config path, and validates explicit `--context-ref` syntax, 256-byte limit, and 16-ref pre-dedup cap before execution or artifact creation.
3. Config loader validates `.gaori/tester.yaml`, then Gaori resolves `context_refs` (failing closed with exit `2` on explicit redaction collision; resolving CLI-only ambient `AQUARIUM_CONTEXT` with at most one non-echoing stderr warning, while MCP start tools accept per-start `context_refs`, ignore `AQUARIUM_CONTEXT`, and strip it from child and Git provenance probe environments).
4. Command registry resolves `unit` to command argv / canonical tags / parser / timeout.
5. CLI captures `started_at` and non-blocking Git provenance once, publishes the bounded redacted `<command-id>.running.json` marker (carrying optional `context_refs` within the 72 KiB cap) inside `os.Root` (with fixed-slot `.running.lock` serialization on `--run-id` Unix builds), and then opens the contained raw log before command execution.
6. Runner executes the command in the selected working directory using that pre-captured start metadata (preserving `AQUARIUM_CONTEXT` in CLI child environments and stripping it in MCP mode while preserving child `PWD`) and streams stdout/stderr into the raw log.
7. CLI closes and validates the contained raw log, then the extraction engine processes the complete raw text with the selected parser plus project rules: the captured snapshot when it already holds the whole stream, otherwise a rooted reread of the raw artifact verified against the streaming byte count and digest.
8. Redactor and noise filters shape surfaced artifacts; the artifact layer retains bounded deterministic failure/warning prefixes that fit both summary formats.
9. Artifact writer publishes excerpts only for retained failures, then summary Markdown, summary JSON (without `context_refs`), and status JSON (carrying optional `context_refs` outside `status_hash`) in that strict order, writing each through a same-directory hidden temporary file (`.<name>.tmp-<rand>`) and atomically renaming it inside `os.Root`, then conditionally unlinks `<command-id>.running.json` (`os.SameFile`) and releases locks.
10. CLI exits with the underlying test command status or a documented Gaori internal error code.
```

Steps 7 through 9 run only after raw-log open, streaming, close, and validation all succeed. A failure in that raw-log stage (or during materialization before `status.json` publication succeeds) exits with artifact code `3`; Gaori releases its locks without unlinking `<command-id>.running.json` and without modifying any earlier `status.json`, leaving an unlocked marker on disk so observers classify the slot as `abandoned` (`ADR-0024`, `GAORI-REQ-RQMEM-007`). Fixed `--run-id` paths may still contain artifacts from an earlier invocation, so the process exit and caller-owned run/command uniqueness remain authoritative.

On Unix, the runner starts the command in its own process group. SIGINT and SIGTERM are forwarded to the group, with a two-second grace period before remaining members are force-killed. Interrupted runs retain partial raw evidence, produce `status: killed`, and use the process-compatible exit codes `130` and `143` respectively.

## Data flow: ad-hoc command

```text
1. User runs `gaori run --parser go-test --tag go --tag unit [--context-ref <ref>] -- go test ...`.
2. CLI extracts global options from any position in the Gaori-owned prefix, preserves command-option values, then validates the parser, tags, explicit `--context-ref` values before `--`, explicit `--` boundary, and non-empty child argv (passing any post-`--` `--context-ref` unchanged to the child) before execution or artifact creation.
3. Config loader reads optional project redaction/noise settings and rules (a missing default config is allowed for ad-hoc execution), then Gaori resolves `context_refs` (merging CLI-only ambient `AQUARIUM_CONTEXT`, or ignoring and stripping it from child and Git provenance probe environments in MCP mode).
4. Tags are canonicalized, the selected parser remains exact, and applicable rules require the same parser plus all rule tags.
5. Artifact writer captures `started_at` and non-blocking Git provenance once, publishes `<command-id>.running.json` (carrying optional `context_refs`) inside `os.Root` (with fixed-slot `.running.lock` serialization on `--run-id` Unix builds), opens the contained raw log, and the runner executes the child argv unchanged with the validated ad-hoc timeout, defaulting to 600 seconds.
6. After safe raw-log close and validation, matching project rules run first; the selected built-in parser runs only when no rule produces a failure.
7. Redaction, noise filtering, evidence bounding, artifact writes (storing `context_refs` only in terminal `status.json`), and command-result handling follow the configured-command pipeline.
```

When `--parser` is omitted, step 2 selects `generic`. A specialized parser does not fall back to `generic` after a miss. Configured commands never accept a run-local parser override. The parser label is recorded in summary JSON through the existing metadata field; console, summary Markdown, status JSON, and watcher hash contracts remain unchanged.

## Data flow: summarize existing raw log

```text
1. User runs `gaori summarize [--parser <label>] [--context-ref <ref>] fixtures/unit.raw.log`.
2. CLI validates the optional parser (defaulting it to `generic`) and any explicit `--context-ref` values, and resolves the repository root, config path, and raw-log path before artifact creation.
3. Config loader validates optional redaction/noise config and project rules, then Gaori resolves explicit `--context-ref` and ambient `AQUARIUM_CONTEXT` refs (failing closed with exit `2` on explicit redaction collision).
4. Gaori infers `command_id` from the raw-log basename and uses it as a single tag when the caller does not supply `--tag` values.
5. Artifact writer reserves a standalone run directory, or uses the fixed `--run-id` layout (acquiring `.<command-id>.running.lock` plus a single `LOCK_SH|LOCK_NB` probe on any existing marker on Unix, failing closed with exit `3` on live contention without writing any running marker), and copies the original raw bytes into it.
6. Extraction engine applies the selected parser plus exact-parser, all-tag matching project rules to the copied evidence.
7. Redactor and noise filters shape surfaced artifacts; the artifact layer retains bounded deterministic failure/warning prefixes that fit both summary formats.
8. Artifact writer publishes excerpts only for retained failures, then summary Markdown, summary JSON (without `context_refs`), and status JSON (carrying optional `context_refs` outside `status_hash`) in the same artifact layout and strict atomic order (`excerpts/*.log` -> `summary.md` -> `summary.json` -> `status.json`) through same-directory hidden temporary files and atomic renames inside `os.Root`. On fixed `--run-id` slots where advisory locking is supported, `summarize` unlinks any stale unlocked `<command-id>.running.json` after `status.json` publication succeeds while still holding `.<command-id>.running.lock`.
9. CLI exits `0` when summarization succeeds because no test command was executed in this mode.
```

## Current materialization boundary

Extraction and excerpt creation share one immutable analysis
`rawevidence.Snapshot` that holds the complete raw text (FLOG-009,
[ADR-0023](../architecture-decision-records/README.md#adr-0023-complete-log-analysis-with-input-proportional-memory)).
`internal/cli` `analysisSnapshot` reuses the captured snapshot only when its byte
and line origins are zero and its text length equals the total byte count.
Otherwise it opens the owned raw artifact through the rooted containment helper,
requires a regular descriptor, reads it completely and verifies the byte count
and SHA-256 against capture metadata. Any reload open, read, close, size or digest
failure is artifact exit `3`, raised before excerpts, summaries or status are
written and never converted into a parser miss or degraded extraction.
`extract.ProcessSnapshot` checks that raw origins fit the span representation;
`absoluteSpan` still converts published raw byte/line spans. Source-file line
numbers and test metadata are unchanged, and raw size alone never degrades
extraction.

Excerpt materialization slices those absolute byte spans from the same
analysis text and rejects spans outside it. For up to 50 candidate failures,
it applies redaction, noise filtering, and the excerpt byte limit before
hashing the exact bytes and selecting the summary prefix. Only the selected
prefix's excerpts are written. No excerpt rereads the raw artifact, and the
analysis text is not retained after materialization.

The runner returns `RunOutput.Evidence`, containing only the immutable capture
window, origins, full byte count and accepted-prefix SHA-256. Configured/ad-hoc
CLI runs and both MCP start tools share this path. CLI uses that digest only
after raw close and containment validation. For a raw log larger than the
256 KiB window, materialization performs one verified complete reread; there is
no separate post-exit hash pass or per-excerpt rescan. Capture state becomes unreachable after finalization;
finished MCP invocations retain the existing compact result and references.

The summarize importer opens its source once and copies with a 32 KiB buffer
through the same capture. Readable pipes and devices retain the previous import
behavior; only the owned raw destination must be a regular file for replay.
It opens the destination without truncation and
compares descriptor identities first. Same-file, hard-link and contained-symlink
aliases consume the source into an exclusive private scratch file before the
original destination inode is truncated. Scratch stays under the selected
artifact boundary with mode `0600`; cleanup removes only its owned entry.

After copying, source/raw/scratch closes and scratch cleanup must succeed before
bounded full-input inference reopens the owned artifact. Descriptor and rooted
path identity, size and modification time are checked before and after replay.
The replay descriptor closes before materialization. Source open/read/close
errors use config exit `2`; destination, staging, replay and cleanup failures
use artifact exit `3`, which takes precedence over a simultaneous source error.
Cleanup failure reports the scratch name and uncertainty about removal. No new
derived artifacts are published after these failures. Existing fixed-path
artifacts may remain from an older attempt.

`TestSummarizePreservesSourceAliases` passed before and after the transition.
`TestSummarizeImportOutputBoundaries`, `TestSummarizeImportFailuresDoNotPublish`
and `TestSummarizeInferenceUsesOwnedImport` pin containment, failure closure,
descriptor cleanup and the single source-open contract.
`internal/extract.TestBoundedInferenceDifferential` compares all 17 registry labels
against capped legacy fixtures in memory, including early/late signals, `64 KiB`
long whitespace, ANSI, and split UTF-8+ANSI inputs, plus chunk-width partitions
(`32,765` bytes) on the representative and large-input matrices, while
`TestSummarizeIntegratedInferenceMatchesLegacy` verifies four representative parser
families (`generic`, `vitest`, `go-test`, `patrol`) through
the file importer and atomic artifact publication path. The whole-log `RawLogBytes`
field and production `extract.Process` and `artifacts.WriteRawLog` adapters
have been removed. Extraction fixtures adapt to snapshots only in test code;
the old CLI inference function remains a capped test oracle. Since FLOG-010,
parser detection reads and scans the complete raw log. The separate
[resource campaign](../implementation-tips/README.md#bounded-memory-resource-campaign)
records the verified macOS arm64 result; Linux remains unmeasured.

`TestBinaryBoundedPipelineLayoutsAndConsumers` exercises configured/ad-hoc
execution and summarize with oversized input through standalone, scoped and
relative/external output layouts. It verifies original bytes, hashes, absolute
spans, redacted excerpts, rule-proposal provenance, listing, historical stats
and cleanup. `TestBinaryConcurrentBoundedMCPStarts` checks both start paths
behind a shared child barrier, distinct outcomes and identities, bounded full
MCP replies, redacted excerpts and finished-await stability.

`TestRawStageFailurePreservesPriorDerivedArtifacts` pins stale fixed-path
behavior: an unsuccessful new raw stage leaves older derived bytes unchanged,
so artifact presence cannot prove completion of that attempt.
`TestLaterArtifactFailurePreservesPartialMaterialization` verifies that later
Markdown, summary JSON, and status failures retain preceding writes in strict
publication order (`excerpts/*.log` -> `summary.md` -> `summary.json` -> `status.json`)
with artifact error precedence and temporary-file cleanup;
materialization is not a rollback transaction.

`TestExecuteReturnsBoundedEvidenceAndFullDigest` checks retained runner state
and full raw integrity. `TestExecutedWindowArtifactsAcrossRunModes` covers
pass/fail with early and late signals above 256 KiB in both execution modes,
both found by complete analysis.
`TestConcurrentMCPStartsIsolateCapturedEvidence` holds both real children at a
shared barrier and verifies distinct terminal artifacts and repeat awaits.
`TestExecutionRawCloseFailurePrecedesRunError` pins close-error precedence and
absence of new derived artifacts; existing write-fault, timeout, signal,
cancellation, waiter and shutdown regressions remain in force.

`TestProcessWindowOrigins` pins every parser's metadata and absolute spans over
original, CRLF, ANSI/multibyte and unterminated fixtures; it passed before and
after the boundary refactor. `TestProcessSnapshotWithoutWholeLog` exercises a
rule and warning using only bounded text and nonzero origins.
`TestMaterializeCapturedWindowIntegrity` independently checks original raw bytes,
raw and summary digests, and retained excerpt bytes/digests for every parser.
Existing rule-only input limits, redaction/prefix tests and artifact contracts
remain in force.

## Bounded-memory log pipeline

Implementation state is owned by [LOMEM](../roadmap/README.md#lomem-bounded-memory-log-processing).
This section describes the implemented pipeline. Captured execution and
existing-log import/inference share bounded evidence. The separate built-binary
[resource campaign](../implementation-tips/README.md#bounded-memory-resource-campaign)
passed on macOS arm64; Linux resource scaling remains unmeasured.
[ADR-0021](../architecture-decision-records/README.md#adr-0021-bound-log-memory-without-changing-evidence-semantics)
and [RQMEM](../specs/README.md#rqmem-bounded-memory-log-processing) own its decision
and required behavior.

### Shared evidence boundary

Use one small internal raw-evidence component shared by the runner and summarize
importer. Its concrete package/type names are implementation choices, not public
APIs. Keep process control in `internal/runner`, rooted file ownership in
`internal/artifacts`/`internal/safety`, parser predicates in the shared registry,
and orchestration of these components in `internal/cli`. Do not introduce a
storage-plugin interface or a new persistent service.

The bounded evidence value carries only:

- Full accepted byte count and streaming SHA-256.
- Retained original bytes, limited to the 256 KiB window, with sufficient bounded boundary state to discard a partial leading line.
- The absolute starting byte and preceding newline count for that window.
- Whether the original input exceeded the capture window (since FLOG-009 no longer an extraction bound) and any capture error needed by the existing error path.

A producer updates hash, counters, and tail for the same successfully written
prefix while preserving the runner's serialization of stdout/stderr writes.
Internal copy buffers must have a fixed size; a large caller write must not
cause retained capacity to grow. Final snapshots may copy the bounded window,
but must not alias a whole-log backing buffer. Log state is invocation-local and
must not remain in a finished MCP registry entry after artifact finalization.
Internal `RunOutput` consumers use `Evidence`; no whole-log byte field remains.
No corresponding artifact field is added.

`internal/rawevidence.Capture` implements the shared accumulator and is wired
into the runner and summarize importer. It serializes raw writes and accounts only for the
accepted prefix. Its fixed ring holds 256 KiB plus one preceding boundary byte;
snapshots own immutable strings of at most 256 KiB and retain no caller buffer.
Snapshot construction uses at most two additional window-sized copies plus one
boundary byte. Byte and newline counters and SHA-256 state remain fixed-size.
The first write error remains attached to subsequent snapshots. The producer
still owns closing and validating its raw artifact before publication. Since
FLOG-009 the window is only a fast path for analysis: a larger capture is reread
and verified at materialization, so analysis memory grows with input size.

### Execution path

1. Keep config/rule validation, artifact-path preparation, and raw-log open before child execution.
2. Stream child output into the raw artifact and the bounded evidence accumulator; retain the existing process, timeout, signal, and start-gate ownership.
3. On successful raw close and containment validation, pass the immutable digest/window metadata into materialization. If the window does not hold the whole stream, reread the complete raw artifact once and verify its byte count and digest (FLOG-009).
4. Parse the complete raw text with zero origins; translate selected spans to absolute raw coordinates at one defined boundary.
5. Apply the existing redaction, noise filtering, retained-prefix selection, and output bounds. Resolve each retained excerpt against the same analysis text with checked origin conversion.
6. Publish excerpts, `summary.md`, `summary.json`, and `status.json` in that strict order via same-directory hidden temporary files (`.<name>.tmp-<rand>`) and atomic renames inside `os.Root`, echoing a per-execution `attempt_id` in `summary.json` and `status.json`. The terminal MCP snapshot retains the usual compact result, not a raw capture buffer.

### Existing-log path

Open the supported input once and stream its original bytes into the preserved
raw artifact, updating the same digest/window state. Before a destination open
could truncate the source, compare file identity through the existing path
boundaries. For same-file, hard-link, and allowed symlink aliases, first consume
the source into private staging under the selected artifact boundary, then use
the existing destination-writing semantics. Close descriptors and remove only
owned scratch files on ordinary exit paths. A cleanup failure is reported; an
unavoidable scratch remnant is not a completed run and must never trigger broad
cleanup or deletion of the original source.

Evaluate the existing summarize failure predicate over the entire imported
input without retaining it. Keep this logical full-input boolean analysis
separate from bounded failure-span extraction. Parser-owned incremental
predicates or bounded reader-based replay over the owned completed artifact are
acceptable; fixed overlapping chunks are not a proof of equivalence for
arbitrarily long lines, whitespace, ANSI sequences, or anchored regexes. Do not
add a second label registry. Verify generic raw-marker behavior separately from
specialized visible-text predicates. Inference does not create execution argv,
Git provenance, or real command timings.

If replay is used, read the owned copied artifact rather than reopening the
caller-named source; preserve descriptor/path integrity checks and fail closed
on detected evidence changes. Retain the applicable read/copy/close error
classes. No new derived completion is published after failed raw import. The
same bounded materializer then writes the existing artifacts, and successful
summarize still exits `0` regardless of its inferred artifact verdict.

#### Selected inference strategy

`extract.SummarizeIndicatesFailure` is the bounded replay helper used by the
production summarize importer. The parser registry
owns one compiled failure predicate per specialized label, shared by the
existing string evaluator and the reader evaluator. Literal alternatives are
quoted, and each regex alternative keeps its own inline flags. Generic parser
detection still has no registry heuristic; summarize's generic predicate
searches the original raw markers without ANSI removal.

The specialized reader removes exactly `\x1b\[[0-?]*[ -/]*[@-~]` at the byte
level, then decodes UTF-8 and calls Go's `regexp.MatchReader`. Lookahead stores
offsets rather than pending ANSI bytes. A complete sequence is skipped; a
malformed or EOF-incomplete candidate emits its original ESC and replays from
the following byte. A fixed byte cache reuses retained bytes during replay;
only replay outside that cache seeks and refills, so dense short malformed
candidates do not repeatedly discard prefetched input. Later escape starts are
still recognized. Because valid
parameter and intermediate bytes cannot contain ESC, a failed candidate body
is replayed once. This trades bounded additional reads for constant retained
state, including arbitrarily long incomplete candidates.

The helper uses two 32 KiB buffers, scalar cursor/error state, and regex state
bounded by the compiled predicate. The generic reader needs one 32 KiB buffer.
Non-EOF read and seek errors remain sticky even when buffered bytes produce an
early match. The importer finishes raw copying, hashing, tail capture and raw
validation before replay, and applies containment and error checks to the owned
artifact. No captured execution needs this full-input replay.

`TestSummarizePredicateCharacterization` pins the original predicate branches.
`TestBoundedInferenceDifferential`, `TestANSIReaderMatchesVisibleText`, and
`TestBoundedInferenceMatchesSummarizeStatus` compare capped fixtures with current
string and CLI oracles across read partitions and byte boundaries.
`TestBoundedInferenceGrowth` checks generated 64 KiB, 256 KiB and 1 MiB inputs
with fixed reader construction bounds, including no-signal, late-signal,
whitespace and complete/incomplete/malformed ANSI cases.
`TestANSIReplayReadVolume` bounds underlying reads on dense malformed and nested
escape sequences; the ANSI oracle also covers every byte class. Buffer-size
assertions alone do not measure whole-process retained memory.
`TestCaptureMatchesBoundedTail` and
the capture tests cover accepted-prefix integrity, origins, retention and
snapshot ownership. These component checks complement `TestBinaryMemoryCampaign`,
which, since FLOG-012, separately runs the finite complete-log resource smoke:
nine built-binary invocations and a concurrent MCP session that gate
correctness and completion and observe Gaori-only memory without a threshold.

### Resource and failure boundaries

Raw disk use remains linear in input size; alias staging can temporarily double
raw storage. A fixed-size window may be copied or indexed several times, but
neither total log length nor a single long line may enlarge the live raw input,
visible-text transformation, line-index, or regex working input. Full-input
heuristic evaluation must use bounded state rather than assembling such input.

Keep the existing behavior for short writes, raw close errors, extraction
internal errors, failed artifact materialization, stale fixed `--run-id` files,
redacted diagnostics, concurrent runs, waiter cancellation, and the shared
three-second MCP artifact-drain deadline. Streaming capture does not authorize
changes to filesystem race guarantees or to the accepted check-then-open
limitation documented in the implementation guidance.

## Artifact layout

When a run ID is supplied:

```text
.gaori/runs/scoped/<run_id>/artifacts/test/<command-id>.raw.log
.gaori/runs/scoped/<run_id>/artifacts/test/<command-id>.summary.json
.gaori/runs/scoped/<run_id>/artifacts/test/<command-id>.summary.md
.gaori/runs/scoped/<run_id>/artifacts/test/<command-id>.status.json
.gaori/runs/scoped/<run_id>/artifacts/test/<command-id>.running.json
.gaori/runs/scoped/<run_id>/artifacts/test/.<command-id>.running.lock
.gaori/runs/scoped/<run_id>/artifacts/test/excerpts/<command-id>-<failure-id>.log
```

Standalone mode may write to:

```text
.gaori/runs/standalone/<UTC-timestamp>[-NNN]/<command-id>.raw.log
.gaori/runs/standalone/<UTC-timestamp>[-NNN]/<command-id>.summary.json
.gaori/runs/standalone/<UTC-timestamp>[-NNN]/<command-id>.summary.md
.gaori/runs/standalone/<UTC-timestamp>[-NNN]/<command-id>.status.json
.gaori/runs/standalone/<UTC-timestamp>[-NNN]/<command-id>.running.json
.gaori/runs/standalone/<UTC-timestamp>[-NNN]/excerpts/<failure-id>.log
```

Standalone run directories are reserved atomically. The timestamp-only name is tried first, followed by zero-padded numeric suffixes on collision, so configured, ad-hoc, and summarize operations cannot reuse an existing standalone directory. Explicit `--run-id` paths are fixed compatibility paths and do not use this suffix allocator.

Failure IDs such as `F001` are summary-local identifiers. Excerpt lookup is deterministic through summary context, not by assuming failure IDs are globally unique.
The summary stores each excerpt as a summary-directory-relative reference: `excerpts/<failure-id>.log` (such as `excerpts/F001.log`) for standalone and `--output-dir` runs, and `excerpts/<command-id>-<failure-id>.log` using the unredacted literal validated `metadata.CommandID` when `--run-id` is supplied. Artifact-bearing identifiers use `[A-Za-z0-9][A-Za-z0-9_-]*`; the CLI validator `isSafeExcerptReference` enforces flat single-segment filenames under `excerpts/` (while `ObservedRun.readExcerptFile` keeps `os.Root`-contained relative path validation), `writeExcerpts` binds directly to `failure.Excerpt`, and canonical containment checks reject absolute paths, traversal, cross-run references, dangling links, and symlinks that resolve outside the selected boundary. Legacy scoped summaries recording `excerpts/<failure-id>.log` remain readable with zero compatibility branch across both run-addressed and local `--summary` reads; verified run-addressed reads retain `excerpt_sha256` authentication and fail with `artifact_integrity_error` (exit `3`) on tampered digests or legacy cross-command collisions.

The containment boundary depends on the operation:

- Default standalone and `--run-id` artifact writes are contained by the repository root.
- `--output-dir` artifact writes are contained by the caller-selected output directory, whether that directory is relative or absolute.
- Default `summarize` writes are contained by the repository root and copy the input raw evidence into a newly reserved `.gaori/runs/standalone/` directory before materializing derived artifacts.
- Excerpt reads are contained by the canonical `<summary-dir>/excerpts/` directory.
- Project rules and rule proposals are contained by the repository root.
- Cleanup reads and removes only explicitly selected `.gaori/runs/standalone/` (default) or `.gaori/runs/scoped/` run directories contained by the repository root.

Absolute `--output-dir` and `--summary` inputs remain valid where documented; the absolute-path rejection applies to artifact-bearing identifiers and embedded excerpt references. Symlinks whose canonical targets remain inside the applicable boundary are allowed, while dangling links and links that resolve outside it fail closed.

## Data flow: clean run evidence

```text
1. User runs `gaori clean --older-than 30d`, or explicitly selects `--all` (default `--scope standalone`), optionally with `--scope scoped|all`, `--run-id <id>`, or `--include-incomplete`.
2. CLI rejects missing, conflicting, or invalid selectors (including `--run-id` without explicit `scoped|all` and `--older-than` outside `standalone`) before filesystem inspection.
3. Cleanup snapshots direct `.gaori/runs/standalone/` and/or `.gaori/runs/scoped/` entries inside `os.Root` containment, failing closed (exit `3`) on top-level symlinks, non-directories, symlinked scoped `artifacts`/`test` dirs, or symlinked/non-regular top-level state files (`*.status.json`, `*.running.json`, `.*.running.lock`) opened with `O_NONBLOCK`.
4. Unrecognized names, out-of-cutoff standalone timestamps, incomplete/mixed/`abandoned` runs (unless `--include-incomplete`), and any run protected by a contended `LOCK_EX` lock on `*.running.json` or scoped `.*.running.lock` — or `advisoryLockUnsupported` on a non-terminal `*.running.json` — are skipped (`skipped_runs++`).
5. Regular-file bytes are summed without opening non-state nested symlinks, FIFOs, or sockets; all preflight completes before any deletion.
6. Dry-run returns deterministic counts without mutation; otherwise each preflighted run directory is removed via `os.Root.RemoveAll`, which unlinks nested symlinks/special files without following them.
```

Cleanup does not load project config, infer retention, or add a cross-process directory-wide writer lock (`ADR-0010`, `ADR-0024`, `ADR-0027`). It never targets caller-selected `--output-dir` directories. Raw-log preservation remains mandatory during evidence creation; explicit operator cleanup ends retention only for successfully removed run directories.

## Data flow: page CLI run evidence

1. CLI validates the scope, tags, status, optional single `--context-ref <ref>` (config-free §7.1 grammar and 256-byte limit check; repeated or empty values fail with `invalid_arguments` exit `2`), `--run-id`, page limit, and optional cursor before scanning. `--run-id` requires explicit scoped or all scope. The default page size is 20 and the maximum is 50.
2. `artifacts.ListRuns` reads bounded status and optional marker files through rooted directories. Default standalone recognition follows cleanup. A different marker attempt can supersede an older status when liveness is requested. The shared marker probe maps lock contention, acquisition, and unsupported locking to `running`, `abandoned`, and `unknown`. A detected slot change prompts one retry. Repeat instability yields `artifact_integrity_error`. Recorded `context_refs` are copied from `status.json` (terminal) or `.running.json` (marker) and filtered by exact match when `--context-ref` is set.
3. The engine sorts by scope, descending UTC time and run key, then ascending displayed command ID and stem digest. Standalone uses the directory timestamp. Scoped marker and terminal rows use `started_at` and `updated_at`, respectively.
4. Both renderers page the sorted snapshot. The opaque v1 cursor binds normalized selectors (including `context_ref` when set) into `selectors_sha256` alongside the last ordering key without serializing the unredacted standalone command stem; reusing a cursor with a different or omitted `--context-ref` yields `cursor_invalid` (exit `2`). Continuation uses that key even when its anchor row is removed or moves. A scoped rerun may cross a page boundary.
5. `gaori.runs-list/v1` returns `data.runs`, `data.skipped_runs`, and nullable `page.next_cursor`. Each row surfaces `run_ref` (`"aq:gaori:run:<native-id>"` when `len(native_id) <= 187`, omitted when `> 187` per `R1-27`/`R4-18` and D4) and recorded `context_refs` (`omitempty`). The revision hashes the emitted `data` bytes, one newline, and the emitted `page` bytes. Other observations hash the emitted `data` bytes alone.

OBSRV-006 moves the existing JSON CLI observations onto the one I4 format with nine declarations and the closed error table, and CTXRF-002 activates `"capabilities": ["context_refs"]` on `version --json` and `--version --json` ([ADR-0026](../architecture-decision-records/README.md#adr-0026-correlation-context-refs-as-opaque-attribution-hints)). Consumers admit the exact command and schema from the handshake and their registered contracts. The handshake declares repository targeting, remote eligibility, local flags, and lock effects. Remote consumers project the nested payload through a registered DTO and keep Mac-only paths local. See the [ADR-0025 command matrix and projection policy](../architecture-decision-records/README.md#adr-0025-cli-observation-profile-and-enveloped-read-only-json).

MCP `list_runs` still calls the standalone-only `artifacts.ListStandalone` inventory (`ADR-0026 §7` keeps MCP `list_runs` unchanged without `context_refs` filtering), while historical insights scan `.gaori/runs/standalone/` directly newest-first (`ADR-0027 §2`). The MCP inventory and insights payloads stay flat, and MCP `get_excerpt` stays session-local. CLI listing leaves summaries, excerpts, and raw logs unopened. Verified `runs show` additionally checks summary integrity.

## Data flow: derive historical command insights

```text
1. User selects a configured command through CLI `runs stats` or `runs estimate`, or attached MCP `get_command_stats`; MCP `estimate_run` additionally binds the query to one existing session-local invocation.
2. The selected surface validates the config, exact optional Git selector, dependent dirty policy, sample limit, and any elapsed bound without resolving or executing the command.
3. The shared insights engine scans `.gaori/runs/standalone/` directly newest-first via `os.Root` containment (leaving `artifacts.ListStandalone` and MCP `list_runs` untouched), fails closed (exit `3`) on top-level or artifact symlink, non-regular-file, or path-containment violations, ignores other commands' completed run directories without parsing them or incrementing `skipped_runs`, and counts unrecognized or status-less incomplete directories in `skipped_runs`.
4. For the queried command, non-execution `summarize` runs and missing, truncated, malformed, oversized, or digest/metadata-inconsistent regular-file status/summary JSON are skipped via `skipped_runs` with zero `stderr` output on exit-`0` reads. Duration validation enforces `duration_ms >= 0 && !ended_at.Before(started_at)` (and matching `status.duration_ms` when present) without requiring exact wall-clock millisecond equality; raw logs are never opened.
5. Revision and dirty policy filter eligible samples before the newest 1 through 50 are selected.
6. One integer-millisecond calculation engine produces the human and versioned JSON statistics or estimate result without writing state.
```

The engine keeps terminal outcomes separate and uses successful durations only
for trends and estimates. Empty, undersized, or exhausted samples carry explicit
availability states. It is a read-only view over retained artifacts rather than
a statistics database, process observer, prediction service, test gate, or
workflow authority; explicit cleanup naturally removes samples from later views.

For a live MCP estimate, the existing invocation stores only its first
`executing` transition time. An explicit `estimate_run` call reads the current
phase without changing revision, waiter, cancellation, or result state. It
returns no ETA while queued or materializing, embeds the shared historical
estimate only while a configured command is executing, and returns the existing
authoritative result and actual duration after finish. Ad-hoc runs report
`configured_runs_only`; a disconnected server cannot recover the invocation.

The source-distributed `use-gaori-status` skill selects these read-only CLI or
MCP calculations and explains returned fields without arithmetic. It owns no
runtime component and is not installed by the binary. Execution, lifecycle,
recovery, and detailed evidence inspection remain with `use-gaori`.

## Data flow: detect parser candidates

```text
1. User runs `gaori parsers detect <raw-log>`, or `gaori parsers list` for labels only.
2. CLI rejects `--config`, `--output-dir`, and `--run-id` before filesystem access, and requires a regular file so a special file fails closed instead of blocking the open.
3. Discovery reads only the named raw log. No config, redaction, noise filter, or project rule is loaded.
4. The complete file is read from disk and scanned, with the same ANSI handling as extraction, and the line index is built once for every label.
5. Each registry entry reports its candidate failure count and its own summary heuristic over the complete input.
6. Candidates are ordered by positive verdict, then descending count, then label, and reported with the scanned and total byte counts of the bytes read and a `truncated` flag that is always false.
```

Discovery shares the parser registry with extraction so a supported label cannot exist in one and be missing from the other. It reports only label names, counts, verdicts, and byte totals, never text taken from the log, so it needs no redactor and writes nothing. It is a selection aid, not a parser selector, not generic fallback, and not a decision about which parser is correct.

The JSON-only `parsers catalog` reads the same registry descriptors for their code-owned support tier and stable output family, emitting one bytewise-label-sorted entry per available label in `gaori.parsers-catalog/v1.data.parsers`. The inner `data.schema_version` remains `gaori-parser-catalog.v1`. It shares discovery's side-effect boundary — no config, no execution, no artifacts — and adds no parser selection.

## Config model

Default config path:

```text
.gaori/tester.yaml
```

`config check` reuses strict config loading and full stored-rule validation as a read-only preflight. It does not resolve command executables or enter the runner/artifact pipeline. Its surfaced command IDs and tags pass through configured redaction, while argv and redaction definitions are not returned.

Minimal shape:

```yaml
version: 2
commands:
  unit:
    command:
      - pnpm
      - vitest
      - run
    tags: [unit, web]
    parser: generic
    timeout_sec: 600
noise_filters:
  - "Browserslist: caniuse-lite is outdated"
redaction:
  patterns:
    - name: token
      regex: "(?i)(token|api[_-]?key)=\\S+"
      replace: "$1=<redacted>"
```

Tags are canonicalized by sorting and removing duplicates. They select project rules rather than commands: the parser must match exactly and every rule tag must be contained in the run tags. Multiple active rules can therefore apply to one raw log. Tags never alter the authoritative command exit code.

## Summary JSON contract

The summary JSON should be stable enough for downstream tools while remaining implementation-friendly:

```yaml
status: failed | passed | timed_out | killed | internal_error
command_id: unit
attempt_id: 550e8400-e29b-41d4-a716-446655440000
tags:
  - go
  - unit
parser: generic
command_argv:
  - pnpm
  - vitest
  - run
exit_code: 1
started_at: 2026-06-24T01:01:44.578Z
ended_at: 2026-06-24T01:02:03Z
duration_ms: 18422
raw_log: .gaori/runs/standalone/20260624T010203/unit.raw.log
raw_log_sha256: sha256:...
extractor_status: precise | partial | degraded | no_match
failure_count: 2
warning_count: 4
failures_truncated: false
warnings_truncated: false
failures:
  - id: F001
    kind: test_failure
    signature: "TypeError: Cannot read properties of undefined"
    file: src/foo.test.ts
    line: 42
    test_name: "renders empty state"
    raw_span:
      start_line: 1842
      end_line: 1917
      start_byte: 88211
      end_byte: 92108
    excerpt: excerpts/F001.log
    excerpt_sha256: sha256:...
    stack_top:
      - src/foo.ts:42
      - src/foo.test.ts:19
warnings:
  - id: W001
    signature: "deprecated API"
    raw_span:
      start_line: 712
      end_line: 718
```

`failure_count` and `warning_count` are the lengths of the retained arrays. After redaction and noise filtering, Gaori keeps the first 50 records of each kind. If either rendered summary file would exceed 64 KiB, including the final JSON newline, Gaori retains the largest fitting failure prefix first and uses the remaining budget for the largest warning prefix. The corresponding truncation field becomes `true`, `extractor_status` becomes `degraded`, and only retained failures receive excerpt files. A truncation field of `false` means no records of that kind were omitted by these summary budgets. `attempt_id` is a random per-execution lowercase UUIDv4 echoed identically in `summary.json` and `status.json` for every run and `summarize` execution; it stays outside the `status_hash` inputs, and legacy artifacts written without `attempt_id` remain readable without backfill.

Each retained failure carries `excerpt_sha256` in `sha256:<64 lowercase hex>` form over the exact published excerpt bytes. The JSON budget includes these digests, and `status.summary_sha256` covers the exact written summary bytes, including its final newline. Older summaries can omit `excerpt_sha256`. Summary `duration_ms` is an integer and is `0` for `summarize`.

## Console JSON contract

`run` and `summarize` return compact invocation results through `--json`. `summary_markdown` and `summary_json` distinguish the human and structured artifacts, and `extractor_status` names the evidence-quality value consistently with artifact schemas. The pre-existing `summary` and `extractor` keys remain compatibility aliases. These additions do not alter summary JSON, status JSON, or watcher-hash inputs.

## Status JSON contract

Status JSON is for no-agent polling. The following example shows an execution outside a Git worktree.

```yaml
schema: gaori-status.v1
status: failed | passed | timed_out | killed | internal_error
command_id: unit
attempt_id: 550e8400-e29b-41d4-a716-446655440000
tags:
  - go
  - unit
duration_ms: 18422
redaction_configured: false
exit_code: 1
extractor_status: precise | partial | degraded | no_match
summary_path: .gaori/runs/standalone/20260624T010203/unit.summary.json
summary_sha256: sha256:...
raw_log_path: .gaori/runs/standalone/20260624T010203/unit.raw.log
raw_log_sha256: sha256:...
failure_signatures:
  - sha256:...
warning_signatures:
  - sha256:...
updated_at: 2026-06-24T01:02:03Z
status_hash: sha256:...
```

New terminal artifacts use `schema: gaori-status.v1`. For executions, `duration_ms` is a non-negative integer number of milliseconds matching the summary. Materialization fails with artifact exit `3` before publishing derived files if the execution duration is negative. For `summarize`, status `duration_ms` is explicitly `null`.

The optional `git_revision` and `git_dirty` fields form an atomic pair copied from the same start metadata as the summary and running marker. Gaori omits both for `summarize` or when Git provenance is unavailable. `redaction_configured` reports whether the config contains any redaction patterns. An absent or null legacy flag means unknown.

The optional `context_refs` array (`omitempty`, up to 16 validated opaque refs under [ADR-0026](../architecture-decision-records/README.md#adr-0026-correlation-context-refs-as-opaque-attribution-hints)) records explicit-then-ambient correlation attribution hints in `status.json` (outside `status_hash` inputs) and `<command-id>.running.json`. `summary.json` never carries `context_refs`, keeping `summary.json`, `summary_sha256`, `BoundSummaryEvidence`, `raw_log_sha256`, failure and warning signatures, `excerpt_sha256`, and insights sample identity strictly invariant. To prevent refs from displacing evidence, `status.json` read and write bounds use `safety.MaxStatusBytes` (`safety.MaxSummaryBytes` 64 KiB + `safety.MaxContextRefsBytes` 8 KiB = 72 KiB), while `summary.json`, `summary.md`, and `BoundSummaryEvidence` remain strictly bounded at 64 KiB. On-disk malformed or over-cap (`>16`) `context_refs` fail closed with exit `3` (`artifact_integrity_error`), while legacy artifacts without `context_refs` remain readable without backfill.

Historical insights require matching Git provenance, attempt ID, and execution duration for versioned artifacts and skip unsupported status schemas, non-execution `summarize` artifacts, and inconsistent regular-file JSON via `skipped_runs` (while symlink, non-regular-file, and path-containment violations fail closed with artifact exit `3`). Legacy unversioned artifacts stay readable without backfill. Insights check legacy metadata when present and treat omitted and null legacy durations identically.

### Watcher hash input set

No-agent watchers should suppress duplicate notifications by hashing exactly this ordered field set:

1. `command_id`
2. comma-joined canonical `tags`
3. `status`
4. `exit_code`
5. `extractor_status`
6. `raw_log_sha256`
7. `failure_signatures`
8. `warning_signatures`
9. `summary_path`
10. `raw_log_path`

Other fields (including `attempt_id` and `context_refs`) may be present for convenience, attempt correlation, or attribution, but watcher compatibility is defined strictly by the ten ordered fields above so unchanged evidence produces an identical `status_hash`. Legacy completed artifacts without `attempt_id` or `context_refs` remain readable without backfill.

## Running marker contract

For configured/ad-hoc CLI `run` and both MCP start paths (`start_configured_run`, `start_ad_hoc_run`), Gaori writes a separate, non-authoritative `<command-id>.running.json` marker inside the run artifact directory before opening or truncating `raw.log` ([ADR-0024](../architecture-decision-records/README.md#adr-0024-live-running-marker-and-attempt-bound-atomic-publication)). `summarize` never writes a running marker.

```yaml
attempt_id: 550e8400-e29b-41d4-a716-446655440000
command_id: unit
tags:
  - go
  - unit
mode: configured | ad_hoc
started_at: 2026-06-24T01:01:44.578Z
timeout_sec: 600
git_revision: 0123456789abcdef0123456789abcdef01234567 # optional
git_dirty: false                                       # optional
```

- **Bounded redacted metadata only**: configured redaction applies to `command_id` and `tags` (sorted and deduplicated), while optional `context_refs` (up to 16 pre-validated opaque refs under [ADR-0026](../architecture-decision-records/README.md#adr-0026-correlation-context-refs-as-opaque-attribution-hints)) are preserved verbatim without redaction or sorting. Marker payloads are bounded to `safety.MaxRunningMarkerBytes` (`safety.MaxSummaryBytes` 64 KiB + `safety.MaxContextRefsBytes` 8 KiB = 72 KiB) so correlation refs never displace metadata or summary evidence. The marker never carries an ephemeral MCP `invocation_id`, static ETA, child `command_argv`, or unredacted values. `started_at` and optional `git_revision`/`git_dirty` are captured once immediately before publishing the marker and passed into execution so the marker and final `summary.json` report identical start time and Git provenance (provenance failure never blocks execution).
- **Fixed-slot writer serialization and conditional unlink (R4-06)**: on Unix, fixed-path `--run-id` runs acquire `LOCK_EX|LOCK_NB` on `.<command-id>.running.lock` (`O_CREATE|O_RDWR`, `O_CLOEXEC`, never unlinked during normal operation) inside `os.Root` before creating any marker or opening/truncating `raw.log`, then probe any existing `<command-id>.running.json` once with `LOCK_SH|LOCK_NB` (immediately closed, compatible with concurrent reader `LOCK_SH` probes, failing closed with exit `3` on live contention). Runs then create `.<command-id>.running.tmp-<16hex>` (`O_CREATE|O_EXCL|O_RDWR`, `O_CLOEXEC`), take `LOCK_EX` on its open descriptor, write the marker, and atomically rename it onto `<command-id>.running.json` inside `os.Root` before opening `raw.log`. Standalone and `--output-dir` runs use the same pre-raw-log temp + `LOCK_EX` + rename flow without `.<command-id>.running.lock`. Both descriptors remain close-on-exec so child commands and surviving descendants never inherit locks. `<command-id>.running.json` is unlinked only after `status.json` publication succeeds and `os.SameFile` confirms the marker path still resolves to the writer's own inode. Fixed-path `--run-id` `summarize` joins the `.running.lock` + `LOCK_SH|LOCK_NB` check (exit `3` on live contention) and unlinks any stale unlocked marker only after `status.json` publication succeeds while still holding `.running.lock`.
- **Error-path marker retention (R4-07)**: failures before marker publication remove only the unpublished temp file and leave existing slot files untouched. Any error after `<command-id>.running.json` is published (before `summary.json` or when `status.json` publication fails) releases locks and retains the unlocked `<command-id>.running.json` on disk without touching any earlier `status.json`, so observers classify the slot as `abandoned` rather than falling back to an older attempt's `status.json` (`GAORI-REQ-RQMEM-007`). Subsequent reruns atomically replace the stale marker.
- **Platform, filesystem, durability, and retention limits**: on `flock`-unsupported network filesystems (`ENOTSUP`/`ENOLCK`) and non-Unix builds, Gaori writes the bounded redacted marker unlocked without failing with exit `3` and skips fixed-path `summarize` stale-marker unlink so an unprobed live marker cannot be deleted; fixed-slot concurrent exit-`3` enforcement is Unix-only. Per-file and directory `fsync` are explicit non-goals (temp+rename gives process-crash atomic visibility only), and Windows rename-over-open-reader OS sharing limits apply. `gaori clean`, `runs list`, and historical insights never treat `<command-id>.running.json` as completed evidence and continue skipping incomplete directories without `status.json` by default (`gaori clean` removes unlocked incomplete/`abandoned` runs only with explicit `--include-incomplete`, while protecting live `LOCK_EX`-held runs and `unknown`-lock non-terminal markers during command-start inspection per `ADR-0027`).

## Run-addressed observation

The `internal/artifacts` reader resolves the native ID inside the worktree's default standalone tree or scoped `artifacts/test` slot. It uses `os.Root` and regular-file checks for bounded state reads and never opens a raw log. Standalone discovery requires one command stem across top-level status and marker files. The shared nonblocking lock probe reads only the visible marker and releases any acquired lock before checking inode identity with `os.SameFile`. The reader checks the marker inode again after reading status. It re-observes once on replacement or unlink and returns `artifact_integrity_error` if the read remains unstable.

A terminal read verifies `status_hash`, the expected summary locator, the digest of the exact summary bytes, and duplicated metadata. `gaori-status.v1` requires a nonempty matching attempt, digest-bearing failure rows, and strict provenance and duration checks. The reader checks for a publish-window digest mismatch under a held marker. Matching-digest metadata disagreement or a terminal digest mismatch without a held marker fails as `artifact_integrity_error`. An unlocked marker for a different attempt remains `abandoned` even after a failed status publish leaves replaced summary bytes behind.

The CLI binds an optional expected attempt after verification. `runs show` projects explicit fields without argv—including bounded `run_ref` (`"aq:gaori:run:<native-id>"` when `len(native_id) <= 187`, omitted when `> 187`) and recorded `context_refs` (`omitempty`, from `status.json` or `.running.json`)—and `excerpt` verifies a referenced file under the run's `excerpts/` directory against its stored digest. Both use the ADR-0025 observation envelopes in JSON mode. See the [reader and wire contracts](../architecture-decision-records/README.md#artifact-extensions-and-verified-run-reads) and [ADR-0026](../architecture-decision-records/README.md#adr-0026-correlation-context-refs-as-opaque-attribution-hints).

## Failure and degraded extraction policy

Command execution status is authoritative. Parser quality only affects evidence quality.

- `exit_code == 0` and no internal error: command passed.
- A failed command retains its non-zero exit code even if no parser matched a span.
- Timed-out and killed commands retain their original status and process-compatible exit code.
- Any authoritative non-pass result with no useful span retains its status and exit code with `extractor_status: degraded`.
- Execution and summarize logs are extracted from the complete raw log at any size (FLOG-009). Spans retain absolute line and byte offsets into the full raw log, and raw size alone never reports `extractor_status: degraded`.
- Failure or warning record truncation always reports `extractor_status: degraded`; command status and exit code remain authoritative.
- Rule fixture testing, legacy `rules propose --raw-log` sources and `config check --sample` read the complete regular file through `safety.ReadRegularFile`, checking the path before opening and the opened descriptor (FLOG-011). Legacy proposals bound only their selected original bytes to 1 through 256 KiB.
- Config YAML, project rule YAML, and `rules create/update --file` YAML are read through a 256 KiB preflight bound. Oversized inputs fail with config exit code `2` before YAML decoding, command execution, or rule/proposal writes.
- Summary-based rule proposal requires matching adjacent regular `.summary.json`, `.status.json`, and `.raw.log` artifacts. The status hash, summary checksum, locators, surfaced metadata, and signature hashes must match before the raw log is streamed. It rejects symlinks, cross-directory locators, stale or replaced artifacts, duplicate failure IDs, and inconsistent line/byte spans before writing. The selected failure span and its line-boundary bytes are captured from the same stream that computes the full raw-log checksum, with the selected proposal-span (256 KiB) and rule-line budgets enforced.
- Parser or rule matches and misses never convert an authoritative non-pass result into pass.
- Project rules run before the selected parser. When no rule matches, a specialized parser uses only its own patterns and never retries generic extraction.
- Tagged ad-hoc runs may select that parser explicitly; configured runs continue to use only their configured parser.

| Extraction outcome | Artifact status / exit code | Extractor status | Gaori CLI exit code |
|---|---|---|---:|
| Specialized parser miss after command pass | `passed` / `0` | `no_match` | `0` |
| Specialized parser miss after command failure, timeout, or kill | original status / original exit code | `degraded` | original exit code |
| Evidence truncation after command pass | `passed` / `0` | `degraded` | `0` |
| Evidence truncation after command failure, timeout, or kill | original status / original exit code | `degraded` | original exit code |
| Extraction internal error after command pass | `internal_error` / `0` | `degraded` | `4` |
| Extraction internal error after command failure, timeout, or kill | original status / original exit code | `degraded` | original exit code |
| Extraction internal error during standalone summarize | `internal_error` / `4` | `degraded` | `4` |

Parser discovery reports per-label candidate counts and heuristic verdicts for an existing raw log. It does not change this policy, does not apply project rules, and does not select a parser; a specialized parser still never retries generic extraction.

When extraction fails internally, Gaori preserves the raw log and writes empty failure/warning collections plus summary and status artifacts whenever those writes remain safe. The bounded, configured-redaction-aware diagnostic is emitted on stderr and is not added to the JSON schemas. Configuration, pre-execution, and artifact-write failures retain their existing fatal-error behavior.

## Raw-log handling policy

- Raw logs are preserved as original source evidence.
- Raw logs are not redacted by default.
- The only information Gaori derives from raw-log content into a surface redaction cannot protect is an aggregate match and replaced-byte count per configured pattern, reported by `config check --sample`. Matched text, surrounding lines, byte or line offsets, per-match detail, and pattern definitions are never surfaced (`ADR-0015`).
- Summaries, excerpts, status JSON, and console-safe surfaced text apply configured redaction to command metadata and extracted evidence, including command argv, identifiers, tags, failure source paths, signatures, test names, stack entries, and warnings.
- Artifact-reference fields such as `raw_log`, `summary_path`, `raw_log_path`, and excerpt references remain literal locators so watchers, automation, and operators can resolve them. Operators must not place secrets in artifact-bearing identifiers or paths.
- Status signature hashes and `status_hash` are computed from the final redacted metadata and signatures. Each `failure_signatures` and `warning_signatures` entry is the SHA-256 of the final redacted signature text as a JSON decoder reads it from the summary, so an invalid UTF-8 byte counts as one U+FFFD; the summary, raw log, spans and excerpts are unchanged. Canonical comma-joined tags follow `command_id` in the ordered watcher field set, and the field set and `status_hash` formula are unchanged.
- Documentation and CLI output should warn that raw logs may contain unredacted secrets or sensitive values and should be shared cautiously.

## Extension points

- Project-local YAML extraction rules.
- Parser registry entries for specialized runners.
- Rule proposal from a generated summary failure or an explicit raw-log span.
- Optional fixed run-scoped output layout when a run ID is supplied.
- Future shared parser promotion after repeated cross-project evidence.
