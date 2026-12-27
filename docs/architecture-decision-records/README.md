# Gaori Architecture Decision Records

Status: Accepted decisions through `ADR-0027`. `ADR-0021` is implemented through `LOMEM`; `ADR-0023` is accepted with its run/summarize adapter delivered in source by `FLOG-009`, its parser-detection adapter by `FLOG-010`, its authoring-tool adapter by `FLOG-011` and its replacement resource smoke by `FLOG-012`, completing `FLOG`; `ADR-0022` is reserved for the abandoned branch proposal; `ADR-0024` is accepted by Master during `LIVEM-001`, with atomic ordered publication and `attempt_id` delivered in source by `LIVEM-002` and the running-marker writer, fixed-slot serialization, and synchronized docs/skills delivered in source by `LIVEM-003`, completing `LIVEM` in source. `ADR-0025` is accepted with the nine-schema CLI cutover and public paging delivered in source and `OBSRV-007` traceability and MCP parity verified. `ADR-0026` is accepted under Master decision D56 and the `CTXRF` Execution Envelope, with inputs, validation, merge, storage, and MCP isolation delivered in source by `CTXRF-001` and observation reads, `runs list --context-ref` filtering, bounded `run_ref`/`context_refs` surfacing, and the `version --json` capability handshake delivered in source by `CTXRF-002`. `ADR-0027` is accepted by Master on 2026-12-27 and delivered in source across `WFFIX-001` through `WFFIX-005`, whole-epic validation, and Master-accepted closeout targeting `v0.2.1` (source delivery only, not a release, installation, or runtime activation).
Scope: Accepted Gaori decisions, including run-status insights, bounded-memory log processing, complete raw-log analysis, live running-marker and attempt-bound publication, the CLI observation profile, correlation context refs, and Sync Window 1 scoped excerpt namespacing, resilient insights sampling, and extended operator cleanup

## ADR status legend

- Proposed: under discussion.
- Accepted: current project baseline.
- Superseded: replaced by a later ADR.
- Rejected: recorded but not adopted.

## ADR-0001: Gaori remains standalone for v0.1

Status: Accepted
Date: 2026-06-24

### Context

Gaori must be usable as an independent test-evidence tool in arbitrary repositories. Its first milestone should not require an external orchestration runtime.

### Decision

Gaori v0.1 will be implemented as a standalone deterministic CLI. It may optionally write a fixed run-scoped artifact layout when a run ID is supplied, but it must not require an external orchestration runtime.

### Consequences

- Gaori can be developed and tested independently.
- Integrations remain optional artifact consumers.
- Documentation must not assume that an orchestration runtime is available.

## ADR-0002: Command exit status is authoritative

Status: Accepted
Date: 2026-06-24

### Context

Gaori extracts summaries from raw logs. Extraction quality may be precise, partial, degraded, or missing. A parser must not affect the truth of the executed command.

### Decision

The executed command's exit code and timeout/killed state determine pass/fail status. Rules and parsers only locate and summarize evidence. They must never convert a failing command into pass. Extraction quality is tracked separately by `extractor_status`.

`internal_error` is reserved for a Gaori evidence-pipeline failure when no authoritative non-pass command result must be retained. If extraction fails after a command exited `0`, summary and status artifacts keep `exit_code: 0`, use `status: internal_error` and `extractor_status: degraded`, and the Gaori process exits `4`. If the command already failed, timed out, or was killed, that state and exit code remain authoritative. Standalone summarize has no authoritative execution result, so an extraction internal error uses `status: internal_error` and exit code `4` in its artifacts and exits `4`.

### Consequences

- Failed commands with no matched failure span still fail.
- Specialized parser misses do not retry generic extraction.
- Extraction internal errors preserve failed, timed-out, and killed command truth while still materializing degraded artifacts when possible.
- `extractor_status: degraded` becomes a rule-mining signal, not a fallback pass path.
- CLI exit behavior remains useful in CI and scripts.

## ADR-0003: Preserve raw logs and write compact summaries

Status: Accepted
Date: 2026-06-24

### Context

Large raw logs are expensive for human and LLM review, but auditability requires preserving original evidence.

### Decision

Gaori always preserves raw logs and writes compact summary JSON, summary Markdown, status JSON, and bounded excerpts. After noise filtering and redaction, summaries retain deterministic prefixes of at most 50 failures and 50 warnings and report any record or byte-budget truncation explicitly. Noise filters affect summaries, not raw logs. Redaction applies to surfaced command metadata and extracted evidence. Raw logs remain original evidence and are not redacted by default; operators must be warned that raw logs may contain unredacted values. Stable artifact-reference fields remain literal locators so deterministic consumers can resolve them.

### Consequences

- Operators can review compact summaries first.
- Coding agents can keep complete long-form test output out of conversation context unless deeper raw evidence is necessary.
- Raw evidence remains available for audit and rule improvement.
- Summary artifacts can be consumed by automation, no-agent watchers, or humans.
- Truncated summary evidence is marked degraded without changing the authoritative command result.
- Raw-log sharing must be treated as a deliberate operator action.
- Run IDs, command IDs, output directories, and other artifact-bearing path components must not contain secrets because usable artifact references are not rewritten by redaction.

## ADR-0004: YAML project config with explicit argv command entries

Status: Accepted
Date: 2026-06-24

### Context

Different repositories use different test commands and log formats. Gaori needs predictable command definitions without hard-coding project policy.

### Decision

Gaori reads `.gaori/tester.yaml` schema v2 by default. Command entries define argv arrays, canonical tags, parser, and timeout. Rule files may live under `.gaori/tester/rules/*.yaml`. ADR-0011 supersedes this ADR's original decision that the entire `.gaori/` directory is local-only.

### Consequences

- Local setup is explicit and inspectable.
- Configured commands avoid shell-quoting ambiguity.
- Invalid config can fail closed before command execution.
- Specialized parsers and rules can be introduced incrementally.

## ADR-0005: Status JSON is the watcher boundary

Status: Accepted
Date: 2026-06-24

### Context

Long-running test execution should not require an active agent to wait for completion. Watchers need a deterministic surface.

### Decision

Gaori writes compact status JSON for polling. Configured redaction is applied to surfaced command ID, tags, and failure/warning signatures before their hashes are calculated. Watcher compatibility is defined by hashing exactly these ordered fields: `command_id`, comma-joined canonical `tags`, `status`, `exit_code`, `extractor_status`, `raw_log_sha256`, `failure_signatures`, `warning_signatures`, `summary_path`, and `raw_log_path`. Path fields remain literal references.

### Consequences

- Gaori supports no-agent polling without embedding watcher logic.
- Status fields and path references must stay stable.
- `status_hash` is calculated after redaction from the final surfaced values. FLOG-012 update: signature-hash inputs are the redacted signature text as a JSON decoder reads it from the summary (one U+FFFD per invalid UTF-8 byte).
- Full review remains outside Gaori.

## ADR-0006: Go single-binary implementation baseline

Status: Accepted
Date: 2026-06-24

### Context

Gaori needs a boring implementation baseline with straightforward process execution, deterministic file IO, YAML support, and simple binary distribution.

### Decision

Gaori v0.1 is implemented in Go and packaged as a standalone single binary named `gaori`.

### Consequences

- Local development centers on Go tooling and module layout.
- Distribution can target a single compiled binary per platform.
- Runner, artifact, and parser behavior can be implemented without a runtime dependency on Node or Python.

## ADR-0007: Regex safety uses Go RE2 plus explicit size bounds

Status: Accepted; raw-input clauses partially superseded by [ADR-0023](#adr-0023-complete-log-analysis-with-input-proportional-memory) (FLOG-009 runtime/summarize, FLOG-011 rule fixtures and legacy proposal sources)
Date: 2026-06-24

### Context

Rules, redaction, and extraction all depend on regex, but regex safety must not rely on best-effort timeouts or broad fallback behavior.

### Decision

Gaori uses Go `regexp` with RE2 semantics only. Unsupported or invalid regex fails closed. Safety is reinforced with explicit bounds on regex input, config/rule input files, extracted blocks, excerpts, and summaries. Config YAML, stored or imported rule YAML, and `rules propose --raw-log` inputs are limited to 256 KiB and rejected before decoding or whole-file processing. For runtime and summarize operations, extraction scans at most the final 256 KiB of complete lines and reports degraded evidence when the raw log is larger; rule fixture testing fails closed instead because it must inspect the complete fixture.

### Consequences

- Catastrophic-backtracking-style regex behavior is avoided by construction.
- PCRE-only features are out of scope for project-local rules.
- Validation and documentation can state a crisp supported-regex surface.
- Oversized config and rule inputs, and legacy `rules propose` selections above 256 KiB (FLOG-011), fail with config exit code `2` before commands or rule/proposal writes.
- Oversized runtime logs remain usable without weakening the input bound or changing authoritative command results.

FLOG-009 update: under ADR-0023, runtime and summarize extraction analyze the complete raw log; the final-256 KiB window, the general regex-input bound for those operations and their size-only degradation no longer apply. RE2-only regex, config/rule YAML bounds and block, excerpt and summary bounds are unchanged.

FLOG-011 update: rule fixture testing and legacy `rules propose --raw-log` sources are read completely at any size, so the complete-fixture rationale above is met by reading rather than by rejection. The legacy proposal instead limits its selected original bytes to 1 through 256 KiB, the same selected-span limit summary-based proposals keep. Both inputs must be regular files on the path and the opened descriptor.

## ADR-0008: First runnable slice requires only the generic parser

Status: Accepted
Date: 2026-06-24

### Context

The CLI, runner, and artifact pipeline are useful before fixture-backed specialized parsers exist, and implementing parser labels without evidence creates busywork.

### Decision

The first runnable Gaori implementation requires only the `generic` parser. Specialized parser labels may exist in config and CLI contracts, but unsupported labels fail closed until they are implemented from real fixture evidence.

### Consequences

- MVP scope stays focused on execution and artifact correctness.
- Specialized parsers are added against real repository evidence instead of invented formats.
- Rule proposal remains useful even before runner-specific parsers exist.

## ADR-0009: Canonical tags select local extraction rules

Status: Accepted
Date: 2026-07-21

### Context

A single execution grouping cannot express independent dimensions such as language, test level, and platform. Project rules also need a deterministic selector without becoming command definitions or pass/fail policy.

### Decision

Config schema v2 replaces the single grouping field with non-empty tags. Tags use safe identifier syntax, are sorted and deduplicated, and are surfaced as JSON arrays. A rule applies only when its parser matches exactly and all of its tags are present on the run; multiple active rules may inspect the same raw log. ADR-0011 supersedes this ADR's original decision that active rules are always local-only.

### Consequences

- Config schema v1 and the removed CLI flag fail closed without a compatibility alias.
- Broad rules can be shared while more specific tag combinations limit false positives.
- Tags affect evidence selection and watcher hashes but never authoritative command pass/fail.
- Parent projects may share reviewed config and active rules according to ADR-0011.

## ADR-0010: Cleanup applies only explicit operator retention policy

Status: Accepted
Date: 2026-08-09

### Context

Collision-free standalone runs intentionally retain raw logs and derived evidence, so repeated local use can consume material disk space and retain sensitive raw values longer than an operator needs. Gaori must provide a safe cleanup mechanism without choosing retention policy, weakening evidence creation, or deleting unrelated local state.

### Decision

Gaori will provide an operator-invoked `clean` command that applies exactly one explicit selector: a positive whole-day age or all eligible history. Omitting a selector or combining selectors fails closed. Cleanup is limited to completed run directories under `.gaori/runs/standalone/`; it does not delete config, rules, proposals, toolchain metadata, scoped runs, incomplete runs, or caller-selected output directories. Selection uses validated UTC run-directory timestamps, and deletion uses the existing repository containment boundary. Dry-run and deterministic counts let operators inspect the effect without mutation.

Raw-log preservation remains mandatory while Gaori creates evidence. An explicit successful cleanup ends retention only for the selected completed standalone runs. The parent project or operator continues to own the retention decision; Gaori does not schedule cleanup or infer a policy. (Implemented `WFFIX-004` narrow amendment under [ADR-0027](#adr-0027-scoped-excerpt-namespacing-resilient-insights-sampling-and-extended-operator-cleanup): keep default `gaori clean` completed-standalone-only, add opt-in `--scope standalone|scoped|all` [1 unit = 1 run directory], `--run-id <id>` with `scoped|all`, and `--include-incomplete` using `ADR-0024` terminal-slot completion and non-blocking live-lock protection, and unlink nested non-state symlinks/special files inside owned candidate directories via `os.Root.RemoveAll`.)

### Consequences

- Default and malformed cleanup invocations cannot delete evidence.
- Parent-owned scoped evidence and referenced external output remain untouched.
- Completed standalone evidence can be removed without deleting `.gaori/` configuration state.
- Incomplete or unrecognized entries require separate operator inspection and are not silently treated as safe cleanup targets.
- Cleanup remains a bounded standalone filesystem operation rather than a watcher, daemon, or workflow state service.

## ADR-0011: Portable project config is the only Git-tracked Gaori state

Status: Accepted
Date: 2026-08-13

### Context

When every contributor provisions Gaori commands and extraction rules independently, project test behavior can drift across machines. The config and reviewed active rules are portable project policy, while raw logs, derived evidence, proposals, and toolchain paths are local state that may contain secrets or machine-specific values.

### Decision

Parent projects may commit `.gaori/tester.yaml` and reviewed direct `.yaml` files under `.gaori/tester/rules/`. They should ignore `.gaori/` by default and re-include only those paths. `.gaori/toolchain.yaml`, `.gaori/rule-proposals/`, `.gaori/runs/`, and every other `.gaori/` path remain local-only and ignored.

Shared config and rules must not contain secrets, absolute paths, or machine-specific arguments. Rule proposals remain local until an operator reviews and explicitly creates the active rule that may then be committed.

### Consequences

- Contributors can run the same configured commands and extraction rules after checkout.
- Runtime evidence and machine-specific toolchain selection stay out of source commits.
- Projects that need local overrides use an explicit external `--config` path or tagged ad-hoc runs rather than committing machine-specific values.
- Gaori still does not initialize, distribute, stage, or commit project configuration automatically.

## ADR-0012: MCP live state is session-local and asynchronous

Status: Accepted
Date: 2026-08-14

### Context

The final `status.json` boundary in ADR-0005 is deterministic for no-agent watchers, but it cannot distinguish a running invocation from a pre-materialization failure without polling the parent process. Local coding agents need a structured way to start, observe, wait for, and explicitly cancel long-running Gaori commands. Codex supports local STDIO MCP servers, while its default MCP tool timeout makes one blocking tool call unsuitable for commands that may run for minutes or hours.

### Decision

Gaori will expose a STDIO-only MCP server with an in-memory invocation registry. A start operation returns immediately; get and revision-based wait operations expose `queued`, `executing`, `materializing`, and `finished` phases; explicit cancel and server shutdown cancel active child process groups. Wait expiry and cancellation affect only the wait request. Completed results reuse the existing command, extraction, redaction, and artifact contracts, and raw-log contents are never returned through MCP.

This live channel is scoped to one MCP server process. It does not persist running state (narrowly amended by [ADR-0024](#adr-0024-live-running-marker-and-attempt-bound-atomic-publication) solely to permit a separate, non-authoritative, lock-backed on-disk running marker carrying bounded start metadata without an MCP invocation ID; delivered in source by `LIVEM-003`), recover invocations after restart, detach commands, listen on a network socket, or own workflow and acceptance state. ADR-0016 clarifies that this session-state boundary does not restrict read-only MCP access to already-materialized on-disk evidence. ADR-0005 remains the compatibility boundary for final filesystem watchers.

### Consequences

- Coding agents can avoid operating-system process polling while retaining final status artifacts.
- MCP clients must keep the server session alive for active runs and reconcile final artifacts after a disconnect.
- Invocation revisions and phases form a new public interface, but status JSON and watcher hashes remain unchanged.
- A test failure is a successful MCP exchange containing a non-pass command result, not a protocol failure.

## ADR-0013: One parser registry owns every available parser label

Status: Accepted
Date: 2026-08-17

### Context

The eleven built-in parser labels were declared in four places: a `switch` selecting failure extraction, a second `switch` selecting the summarize failure heuristic, a `[]string` allow-list in config validation, and a `map[string]bool` allow-list in rule validation. Nothing tied the four together, so adding or renaming a label required four coordinated edits, and updating only one allow-list would let config validation and rule validation disagree about the same label. ADR-0008 deferred this boundary until specialized parsers actually existed; they now do.

### Decision

`internal/extract` will own one `parserRegistry` table keyed by parser label. Each entry binds the label to its failure extractor and its optional summarize heuristic. `internal/config` and `internal/rules` will validate labels through the exported `extract.IsKnown` rather than keeping their own copies.

This is a structural boundary only. It does not change which labels are available, how any parser matches, the absence of generic fallback after a specialized-parser miss, or the authority of the executed command's exit code. Availability through this registry is distinct from the documented support tier introduced later by ADR-0017.

### Consequences

- An available label cannot exist in extraction but be rejected by validation, or the reverse.
- Adding a parser is one registry entry plus its extractor, instead of four coordinated edits.
- `internal/config` now depends on `internal/extract`; `internal/rules` already did.
- The registry is an internal table, not a plugin interface. Parsers stay compiled in, and project-local YAML rules remain the supported extension point for project-specific evidence.

## ADR-0014: Parser discovery reports candidates and never selects a parser

Status: Accepted; diagnostic-tail clause superseded by [ADR-0023](#adr-0023-complete-log-analysis-with-input-proportional-memory) (FLOG-010)
Date: 2026-08-17

### Context

Fifteen parser labels are chosen by hand from a documentation table. ADR-0002 and ADR-0008 deliberately forbid automatic generic extraction after a specialized parser misses, so a wrong `--parser` choice ends at `extractor_status: no_match` with no next clue. A command that evaluates every label against one log sits directly on that boundary and needs its limits recorded, because the obvious way to "finish" such a command is to wire its top candidate into extraction as the fallback those ADRs reject. ADR-0013 also declared the registry an internal table, and enumerating its labels moves it closer to a public surface.

Observed registry behavior makes a single recommendation unsound. Several labels legitimately claim one log: `--- FAIL:` appears in both Go test and Godog output, Vitest's failure heuristic `^\s*FAIL\s+` matches Go's `FAIL\tpackage` lines, and the Flutter load pattern matches any line containing `Error:`. On the Ginkgo fixture three labels report a positive verdict. Raw candidate counts are also not a cross-label quality signal, because `generic` can produce more spans than the matching specialized parser.

### Decision

`gaori parsers list` enumerates registry keys in ascending order. `gaori parsers detect <raw-log>` evaluates every registry entry against one caller-named log and reports each label's candidate count, that label's own summary-heuristic verdict, the file size, and the scan bounds. Because detection reports only counts, it reads at most the final 256 KiB of complete lines rather than the whole file: both the candidate counts and the heuristic verdicts describe that window, so a diagnostic command cannot be made to hold an unbounded log in memory or run every parser pattern across it. It loads no config, applies no project rules, writes nothing, surfaces no text taken from the log, and names no recommended label.

Results are ordered by positive verdict, then descending candidate count, then label. That is display order only. Because the generic descriptor exposes no heuristic, generic cannot outrank a label that recognized the log.

Discovery output must never be wired into extraction as a fallback or used to reparse a completed run automatically. The registry stays internal: only key enumeration and whole-registry read-only evaluation are exported, parsers stay compiled in, and project-local YAML rules remain the supported extension point.

### Consequences

- Label selection becomes informed without adding fallback or changing pass/fail.
- Detect reports observations, so it exits `0` even when every label reports zero candidates.
- Emitting no log-derived text is stronger than redacting it, so detect needs no redactor and works without project config.
- Candidate counts and heuristic verdicts both describe the bounded scan window, so evidence outside that window is not reported and `truncated` says so.
- A label may still report a positive verdict with zero candidates, because a heuristic and an extractor can disagree about the same window.
- Adding a parser remains one registry entry plus its extractor; discovery follows automatically.

FLOG-010 update: under ADR-0023, detection reads and scans the complete caller-named regular file. The final-256 KiB window and its bounded-memory rationale no longer apply: candidate counts and heuristic verdicts describe every byte read, `scanned_bytes` equals `total_bytes`, both taken from the bytes actually read, and `truncated` is always false. Detection memory grows with the log. Registry evaluation, display order, regular-file checks, no config, rules, artifacts or recommended label, and exit `0` without candidates are unchanged.

## ADR-0015: Redaction effectiveness is reported as ordered-pass counts only

Status: Accepted; sample-size clauses partially superseded by [ADR-0023](#adr-0023-complete-log-analysis-with-input-proportional-memory) (FLOG-011)
Date: 2026-08-17

### Context

Gaori's worst failure mode is a secret surviving into a summary that a project commits or an agent pastes. That was unverifiable in advance: config validation only checks that pattern names are non-empty and regexes compile, and `config check` deliberately omits redaction definitions from its output. An operator learned a pattern was dead by finding a leaked value in a written summary.

Any check for this must not itself become the leak. Until now Gaori's disclosure rule was binary: raw logs are unredacted local evidence, and derived surfaced evidence is redacted. A match count is neither. It is non-redactable metadata *about* raw content, a class ADR-0003 and the raw-log handling policy do not anticipate.

### Decision

Gaori may derive exactly one class of information from raw-log content into a surface that redaction cannot protect: **aggregate match and replaced-byte counts per configured pattern, measured during one ordered redaction pass.** It must never surface matched text, surrounding lines, byte or line offsets, per-match detail, or any part of a pattern definition. No value the report surfaces is passed through the sampled patterns, because any value they match would be reported as their own replacement string. A pattern is therefore identified by its position in configured order rather than by its name, and the sample locator is reported literally like the config path beside it.

The measurement is opt-in on the existing `config check` preflight, stays read-only, creates no artifacts, and fails closed above the 256 KiB input bound rather than reporting a partial count.

FLOG-011 update: under ADR-0023 the sample is measured completely at any size, so a partial count cannot arise and the 256 KiB sample bound and its shared-limit consequence below no longer apply. The sample must be a regular file on the path and the opened descriptor. Ordered positional counts and every non-disclosure rule are unchanged.

### Consequences

- Counts are defined against sequential application, so a pattern may report zero because an earlier pattern already replaced its input.
- A report is not a guarantee that unmatched secrets are absent; it states only that configured patterns fired *n* times on that sample.
- Adding any locality to the report — line numbers, offsets, per-match detail, a prefix of a match — requires a new ADR, as does surfacing any pattern name, regex, or replacement.
- Operators map a reported position back to their own `redaction.patterns` order, which they already own.
- An oversized sample fails closed because a partial scan could report `matches: 0` for a pattern whose input the scan never saw, which is the most harmful possible output for a leak check.
- `config check` now reads one operator-named raw log, bounded by the same 256 KiB limit as `rules test` and `rules propose --raw-log`.

## ADR-0016: Finished on-disk evidence is readable through MCP; live state stays session-local

Status: Accepted
Date: 2026-08-17

### Context

ADR-0012 and `GAORI-REQ-RQMCP-006` keep live invocation state ephemeral to one server process. The `use-gaori` skill directs an attached agent to prefer MCP for a new long-running test, and separately to establish current state from `gaori --json runs list`. MCP exposed only the in-memory registry, so an MCP-attached agent could see just the invocations its own session started and the documented discovery step required falling back to the CLI. The integration guide also asks a client to reconcile the command and final artifacts after a disconnect, which was likewise impossible over MCP alone.

Reading already-materialized artifacts and retaining live state are different things, but nothing recorded that difference, so any listing tool appeared to contradict RQMCP-006.

### Decision

MCP may expose read-only tools over already-materialized on-disk evidence that the CLI already exposes, through the same code path, **when the tool is stateless**: it accepts no invocation identifier, returns none, cannot be waited on or cancelled, and cannot resume, retry, or reconcile an invocation. `list_runs` is the first such tool and reuses `artifacts.ListStandalone` and the `runs list` selectors unchanged.

ADR-0005 remains the boundary for the finished artifacts a listing reads, and ADR-0012 continues to govern live state. The live registry stays ephemeral, single-process, and non-recoverable. Gaori still adds no durable job ledger, restart recovery, acceptance state, or workflow orchestration: a listing is a bounded filesystem read of evidence that already exists, not retained state. Cross-reference: [ADR-0024](#adr-0024-live-running-marker-and-attempt-bound-atomic-publication) adds a separate, non-authoritative on-disk running marker for out-of-process observers without changing this MCP statelessness boundary or writing invocation IDs to disk.

### Consequences

- An MCP-attached agent can perform the documented discovery and post-disconnect reconciliation steps without a CLI fallback.
- Responses stay bounded by an explicit record cap and a byte budget, with truncation reported explicitly, because listing copies command IDs, tags, and extractor status out of a status artifact without validating their length.
- A listed run cannot be reattached: it carries no invocation ID, so `get_run`, `wait_run`, `cancel_run`, and `get_excerpt` stay registry-only and excerpt retrieval for a listed run stays the CLI `excerpt` command.
- Listing errors pass through the bounded non-reflective MCP error path, because a status artifact can supply an attacker-controlled summary locator that redaction deliberately leaves literal.
- MCP inherits the listing's scope — default standalone evidence only — so a server started with a caller-selected output directory rejects the listing rather than returning a result that omits its own runs.
- Future MCP read tools must pass the same statelessness test; anything that persists state, recovers an invocation, or accumulates cross-session history stays rejected.

## ADR-0017: Parser availability and support maturity are separate contracts

Status: Accepted
Date: 2026-08-17

### Context

ADR-0013 and `GAORI-REQ-RQEXT-002` established one registry for fifteen selectable parser labels. Repository fixtures prove deterministic behavior for those exact authored shapes, but fixture presence does not prove that a parser covers the normal output of every real runner version. Treating every registry entry as equally supported therefore overstates evidence and makes it impossible to ship a useful bounded parser while honestly recording incomplete ecosystem validation.

External QA on 2026-08-17 provided real failing output from Jest 30.1.3, RSpec 3.13.2, and Gradle 9.1. Jest and RSpec retained the expected file, line, and test name. Gradle found the failure and test name but did not retain the available `BookTest.java:10` location from its default concise output. A real `dotnet test` failure was not available in that environment.

### Decision

Parser **availability** remains a runtime property of the shared registry: an available label is accepted by config, rules, run, summarize, list, and detect. Parser **support maturity** is a documentation contract with two tiers:

- **Supported** means repository regression coverage exists and no known real-runner gap prevents the intended bounded failure evidence.
- **Experimental** means the label remains implemented, selectable, fixture-backed, and subject to every safety and command-result invariant, but real-project validation is incomplete or a known evidence-metadata gap remains.

`docs/parser-support.md` is the single support-tier matrix. The installed binary's `parsers list` remains the authority for availability and deliberately does not infer, serialize, or enforce maturity. `dotnet-test` and `gradle-test` are Experimental; the other thirteen labels are Supported.

Promotion requires a failing raw log from a real external project, recorded runner and command context, resolution of observed gaps, representative bounded regression coverage, the complete repository gate, and synchronized documentation. Authored examples alone cannot promote a parser.

### Consequences

- Existing config, rules, CLI output, parser discovery, and artifact schemas remain compatible.
- Experimental extraction never changes the executed command's authoritative result and never gains generic fallback.
- Operators can select Experimental labels, but must allow for incomplete metadata and bounded manual evidence review.
- A parser may move between maturity tiers without changing its label or registry entry, but every change must update the matrix and release notes.
- README and integration documents link to the matrix instead of maintaining competing full support lists.

## ADR-0018: Terminal await reduces model-driven polling without adding durable execution

Status: Accepted
Date: 2026-08-20

### Context

ADR-0012 introduced asynchronous MCP start plus revision-based `wait_run` because the default MCP tool deadline made one foreground tool call unsuitable for commands that may run for minutes or hours. The implementation wakes waits from invocation events, but each wait is capped at 50 seconds. A long command therefore requires an attached coding agent to issue repeated tool calls even when no state changed. That avoids operating-system process polling but still spends model turns and context on unchanged snapshots.

MCP progress notifications do not solve terminal waiting portably: they belong to an active request, are optional for receivers and hosts, and may themselves become surfaced context. The MCP Tasks protocol introduced in specification version 2025-11-25 models deferred results, but it is experimental and the selected Go SDK and documented Codex integration do not yet establish an interoperable Tasks path.

### Decision

Gaori will add a read-only, idempotent `await_run` MCP tool that accepts only an invocation ID. It returns immediately with the existing terminal snapshot when the invocation is already `finished`; otherwise it waits on that invocation's immutable completion event until `finished` or until the tool request context ends. The tool adds no Gaori-owned timeout argument. Hosts that want one uninterrupted wait must configure their MCP tool deadline to cover the selected command timeout and expected local evidence materialization time.

Cancelling or timing out the `await_run` request cancels only that waiter. The invocation keeps running and the same session-local ID may be awaited again. Only `cancel_run` or MCP server shutdown cancels the run context. `wait_run` remains the bounded revision/phase-observation interface; `await_run` is the terminal-only interface. Both return the same authoritative final command status and bounded redacted derived evidence, and neither changes artifact, watcher, or extractor semantics.

Although `await_run` is annotated read-only, it is a live session-registry operation governed by ADR-0012, not the stateless finished-evidence read described by ADR-0016. It cannot address an invocation from another MCP server process or recover one after restart. Cross-reference: [ADR-0024](#adr-0024-live-running-marker-and-attempt-bound-atomic-publication) adds a separate on-disk running marker for out-of-process cockpit observers only; coding agents continue using MCP `await_run` rather than polling on-disk markers.

Standard MCP Tasks migration is deferred until Tasks is no longer experimental, a stable Go SDK supports the complete server lifecycle, and the documented host can return control to the model and later deliver the result without repeated model-driven polling. When activated, standard Tasks will be the preferred path while the Gaori-specific lifecycle tools remain available for one release. Their removal requires a separate decision. Tasks adoption must preserve the session-local, non-recoverable boundary unless another approved requirement and ADR explicitly change it.

### Consequences

- A normal agent flow becomes start once, await once, then inspect bounded evidence; no model turn is needed for unchanged 50-second wait expiries.
- A host deadline can still end the waiter, but it cannot silently cancel the command; the caller reconciles the same invocation before retrying.
- Gaori does not add progress heartbeats, a resident service, detached execution, restart recovery, or a durable job ledger.
- Current CLI, status JSON, artifact layouts, watcher hashes, command-result authority, and explicit cancellation behavior remain unchanged.
- Deferred MCP Tasks work does not block delivery or completion of the terminal-await extension.

## ADR-0019: Code-owned parser catalog exposes maturity metadata without changing command authority

Status: Accepted
Date: 2026-08-22

### Context

ADR-0013 makes the shared parser registry authoritative for label availability, while ADR-0017 deliberately keeps support maturity in the documentation-only parser matrix. Aquarium consumers now need deterministic machine-readable maturity and output-family metadata before adopting additional output families. Duplicating that metadata in an unrelated CLI table would create a second registry and make drift more likely.

The current binary has fifteen available labels. `dart-test` and `patrol` are planned additions, not current behavior. Maturity metadata must therefore become machine-readable only as the corresponding implementation and verification land; a proposed decision cannot make an unavailable parser selectable.

### Decision

Augment each shared parser-registry descriptor with a support tier and stable output-family identifier. This code-owned catalog becomes the maturity-metadata source of truth, while `docs/parser-support.md` remains its required operator-facing rendering and limitation record. Repository validation will fail when registry availability, catalog metadata, or the documented matrix drift.

Expose the catalog only through `parsers catalog` with JSON enabled, using schema `gaori-parser-catalog.v1` and entries sorted by label. Each entry contains exactly `label`, `tier`, and `output_family` at minimum. The existing human and JSON `parsers list` contracts remain unchanged and continue to expose availability only.

The catalog accepts only the same read-only `--repo` and `--json` global options as parser discovery. It does not load project configuration, execute or resolve commands, select a parser, create artifacts, perform network access, or influence extraction. Invocation without JSON or with invalid operands fails closed with configuration exit code `2`.

Planned `dart-test` and `patrol` entries begin as Experimental. Their specialized parsers retain bounded scanning, redaction, ANSI handling, no generic fallback, existing `Failure.kind` behavior, and the executed command's authoritative status and exit code. The `patrol` built-in covers standard Patrol-owned output; repository-owned wrapper signatures remain project-rule concerns.

### Consequences

- Availability and maturity remain separate contracts even though one registry descriptor stores both kinds of metadata.
- Machine consumers gain a deterministic catalog without a second metadata table or a breaking change to `parsers list`.
- Documentation parity becomes executable repository validation instead of a manual synchronization convention.
- Adding or promoting a parser requires synchronized code metadata, support documentation, regression evidence, and any applicable release note.
- The catalog and its parity validation are implemented for the fifteen currently available labels. `dart-test` and `patrol` remain planned: this decision does not make them available or selectable until their roadmap tasks and requirements are implemented and verified.
- Catalog or parser evidence cannot claim review acceptance, release, installation, runtime activation, or consumer adoption.

## ADR-0020: Artifact-derived executable calculations power run-status insights

Status: Accepted
Date: 2026-08-26

### Context

Gaori already records start time, end time, duration, command result, extractor
quality, and bounded failure metadata in completed artifacts. Operators and coding
agents still lack a deterministic answer to common questions such as how long a
configured command usually takes, whether recent successful duration changed,
where a current elapsed time sits in retained history, or whether the same
failure has recurred.

An agent skill could read artifacts and calculate those values itself, but that
would make answers depend on model arithmetic, formula choice, context, and
prompt wording. A separate statistics database would make results survive
evidence cleanup but would also introduce a second durable state and retention
contract. Discovering operating-system processes or persisting live progress (narrowly
amended by [ADR-0024](#adr-0024-live-running-marker-and-attempt-bound-atomic-publication)
solely for a separate, non-authoritative, lock-backed on-disk running marker;
`status.json`, insights calculations, and live MCP estimation remain unchanged)
would conflict with the attached, session-local MCP boundary established by
ADR-0012 and ADR-0016.

### Decision

Gaori derives run-status and timing insights at read time from
validated completed default standalone artifacts. It will not add a statistics
database, compacted ledger, daemon, heartbeat, process discovery, or restart
recovery. When explicit cleanup removes source artifacts, their observations
leave the calculated history.

One shared executable calculation engine will own sample selection, outcome
distributions, arithmetic mean, median, nearest-rank percentiles, recent-window
change, elapsed-position, total-target remaining time, conditional residual
time, and recurring already-redacted failure signatures. The exact formulas,
minimum sample sizes, ordering, rounding, and unsupported states are defined once
in the RQINS contract in `docs/specs/README.md`. CLI and MCP surfaces return those values
directly; an agent skill may explain them but must not recalculate, adjust, or
invent them.

The first implementation will group default standalone configured executions by
command ID. It will exclude ad-hoc, summarize, scoped, caller-selected-output,
incomplete, and unsafe evidence, verify status-to-summary integrity, and never
open raw logs. Success estimates use only passed executions. Failed, timed-out,
killed, and internal-error durations remain separate observations, and failure
recurrence never changes or predicts the authoritative command result.

Immediately before an actual configured or ad-hoc child command starts, Gaori
captures the full `HEAD` object ID and whether staged, unstaged, or untracked
non-ignored content makes the repository dirty. These optional `git_revision`
and `git_dirty` fields are added only to the structured summary (narrowly
extended by [ADR-0024](#adr-0024-live-running-marker-and-attempt-bound-atomic-publication)
to also echo optional `git_revision` and `git_dirty` in the separate
`<command-id>.running.json` marker when available; `status.json` carries no Git
provenance in `LIVEM`). Both are omitted
for `summarize` and when provenance is unavailable; collection failure never
changes whether the child command runs or how its result is classified.

[ADR-0025](#adr-0025-cli-observation-profile-and-enveloped-read-only-json)
narrowly amends the terminal artifact shape for `OBSRV-002`: add `schema`,
the same optional `git_revision` and `git_dirty` pair, nullable `duration_ms`,
and `redaction_configured` to `status.json`, all outside `status_hash`.
Provenance capture and insights calculations retain the rules above. (Implemented
`WFFIX-003` narrow amendment under
[ADR-0027](#adr-0027-scoped-excerpt-namespacing-resilient-insights-sampling-and-extended-operator-cleanup):
`LoadCommandStats` scans `.gaori/runs/standalone/` directly without changing
`ListStandalone`, ignores other commands' directories without incrementing
`SkippedRuns`, skips non-execution `summarize` runs and per-run malformed
regular-file JSON via `SkippedRuns` with zero `stderr` noise, relaxes execution
timestamp checks to `DurationMS >= 0 && !EndedAt.Before(StartedAt)`, and
preserves fail-closed exit `3` on symlink, non-regular-file, and containment
violations.)

Revision-scoped statistics compare only the exact stored full object ID and use
clean samples by default. An explicit `include_dirty` selector adds dirty samples
with that same object ID to the clean set. Unscoped statistics retain legacy and
unavailable-provenance evidence. The selector is applied before the sample
limit, never falls back on no match, never fingerprints dirty content or opens a
diff, and does not introduce a pairwise revision-comparison formula.

Historical statistics are available through read-only CLI and MCP surfaces.
Caller-elapsed CLI estimation is a pure historical calculation and does not
attach to a process. Live MCP estimation is limited to a configured invocation
owned by the same attached server, records only its session-local executing
transition time, and must not revise, wait for, poll, cancel, or otherwise change
the invocation.

`use-gaori-status` is a separate automatically discoverable read-only skill
for historical and already-identified live status questions. Execution,
lifecycle, cancellation, recovery, and detailed evidence inspection remain with
`use-gaori`. Neither skill is installed or activated by the binary.

### Consequences

- All consumers receive identical calculations from one Go implementation.
- Existing completed summaries remain valid without backfill. New actual-run
  summaries receive an additive Git-provenance extension. `LIVEM` does not add
  Git provenance to `status.json`. The `OBSRV-002` extension above adds terminal
  status fields while preserving the ten watcher hash inputs.
- Statistics are deliberately limited by retained evidence and operator cleanup.
- Live estimates remain non-durable and cannot address a CLI process or an
  invocation from another or disconnected MCP server.
- Percentiles, trends, and estimates describe retained observations; they do not
  predict success, establish project reliability, explain a cause, or grant
  review, release, workflow, or acceptance authority.
- The source-distributed skill remains independently installed and is never
  copied or activated by the Gaori binary or its Make targets.

## ADR-0021: Bound log memory without changing evidence semantics

Status: Accepted; constant analysis-memory, tail-only materialization and no-post-exit-scan clauses superseded by [ADR-0023](#adr-0023-complete-log-analysis-with-input-proportional-memory) (FLOG-009)
Date: 2026-09-26
Implementation: Completed through [LOMEM](../roadmap/README.md#lomem-bounded-memory-log-processing). The bounded pipeline and macOS arm64 resource campaign are verified; Linux scaling remains unmeasured.

### Context

Before LOMEM, the runner wrote raw output to disk and also retained the entire
stream in `streamCapture.b`. `RunOutput.RawLogBytes` fed checksum, extraction,
and excerpt materialization, while summarize read the whole input with
`os.ReadFile`. A 256 KiB extraction tail therefore did not bound these paths'
memory use. Summarize's failure heuristic examined the full log even when
failure extraction used only its tail.
A tail-only rewrite of that heuristic would change inferred results.

### Decision

Implement one bounded raw-evidence path for captured executions and summarize.
Keep the full original log on disk, compute its SHA-256 incrementally, and retain
only a fixed-size tail plus byte/newline origins and bounded working state.
Adapt extraction and excerpts to those origins instead of carrying the full log
through the domain and CLI layers. Derive digest and retained bytes from the
same accepted stream rather than separately reading an unstable source.

Preserve the existing complete-line 256 KiB extraction window, parser/rule
semantics, absolute spans, bounded redacted artifacts, schemas, and watcher
contract. Preserve summarize's full-input failure predicates separately through
bounded-memory processing, including generic raw-marker matching and each
registry label's current ANSI and line-boundary semantics. Predicate evaluation
may use bounded replay of the completed imported artifact when a single-pass
implementation would be more complex; it must not use a whole-file buffer or
silently narrow the inspected range. Captured executions need no full-log
post-exit replay because their command result is authoritative.

Preserve supported summarize source/destination aliases by copying through
contained private disk staging when needed before destructive access to the
existing destination. This is temporary I/O state, not a new artifact schema or
job ledger. Keep ownership and cleanup bounded to the current operation.

The [RQMEM specifications](../specs/README.md#rqmem-bounded-memory-log-processing)
own the required behavior; the [architecture](../architecture/README.md#bounded-memory-log-pipeline)
owns the component boundary. LOMEM implements only memory-bounded processing
under current evidence semantics. Finding earlier failure spans, expanding the
scan window, adding a full-log extraction mode, or improving comparison,
telemetry, and MCP discovery requires separate adoption.

### Alternatives not selected

- Increasing the 256 KiB extraction limit leaves full-log retention in place and changes evidence selection.
- Keeping only a tail everywhere changes summarize's existing full-input failure verdict.
- Whole-file memory mapping moves the storage mechanism without establishing a bounded resident-memory contract.
- Adding a daemon, persistent index, automatic retry, or admission scheduler does not address the bounded standalone pipeline.

### Consequences

- Per-invocation log-processing memory depends on fixed evidence limits, not log length; concurrent invocations still require separate bounded state.
- Raw disk usage and copy time remain proportional to input size. Alias staging can temporarily require another raw-sized disk copy.
- The tail may still omit an early failure span, and oversized evidence remains degraded even when a useful match is retained.
- Normal execution can finalize from captured digest/window metadata without an additional full-log scan, preserving the existing MCP shutdown-drain boundary.
- Compatibility is covered by the named component and built-binary tests; the separate resource campaign passed on macOS arm64. The [measurement record](../implementation-tips/README.md#bounded-memory-resource-campaign) bounds that claim to the measured candidate and host; it does not establish Linux scaling, release or runtime activation.

FLOG-009 update: under ADR-0023, materialization reuses the captured window only when it already holds the complete stream; otherwise it rereads and verifies the complete raw artifact, so analysis memory grows with input size and the no-additional-scan consequence above no longer holds. Streaming capture, accepted-prefix hashing, safe summarize import and its full-input inference remain as decided here. The LOMEM measurements stay valid for their historical candidate only.

## ADR-0023: Complete-log analysis with input-proportional memory

Status: Accepted
Date: 2026-11-09
Delivery: [FLOG](../roadmap/README.md#flog-complete-raw-log-analysis)
Requirements: [RQLOG](../specs/README.md#rqlog-complete-raw-log-analysis)
Implementation: FLOG-009 delivers the run/summarize runtime adapter, FLOG-010 the parser-detection adapter and FLOG-011 the authoring-tool adapter and FLOG-012 the replacement resource smoke and integrated verification in source, completing FLOG. Acceptance records source implementation status only; it claims no installation, release or runtime activation.

### Context

The current binary preserves complete raw logs but extracts only the final
256 KiB complete-line window. Large suites can place failures before that window.
Several authoring and diagnostic surfaces also reject or truncate large raw
inputs. The abandoned FLOG design at
`fed6217ae3edf22d6c92b197e0bab6ef48a2d93b` sought complete analysis with memory
independent of bytes, longest line and candidate count. Its ADR-0022 proposed a
private Go-derived regexp executor and extensive parity/resource proof; it was
not implemented. Reserve ADR-0022 for that historical proposal rather than
reusing its number for a different decision.

Master explicitly permits input-proportional analysis memory. This removes the
need to reproduce Go regexp execution over disk-backed inputs.

### Decision

Keep streaming raw capture, accepted-prefix hashing and safe summarize import.
At shared artifact materialization, reuse captured text only when ByteOrigin and
LineOffset are zero and len(Text) equals TotalBytes.
Otherwise open the matching owned raw artifact through the existing containment
helpers, read it completely, and verify byte count and SHA-256 against capture
metadata before extraction or derived-artifact publication. A complete analysis
snapshot has zero byte/line origins and is not marked oversized. Reuse that same
text for extraction and excerpts; do not retain it in completed MCP results.

Remove raw-analysis input guards and diagnostic tail selection. Use the existing
Go regexp engine, line indexes, parser/rule precedence, deduplication, captures,
replacement semantics and output selection. Do not add a new matcher, mmap,
spill/replay framework, parser rewrite, mode, tuning flag or dependency. The
capture ring may remain a bounded fast path; its size is no longer an analysis
ceiling. Raw-input readers must retain regular-file checks for file-only surfaces
and descriptor checks, closure and rooted opens where applicable. Rules test
and legacy proposal currently lack these guards: add a regular-file check before
open and on the opened descriptor, returning config exit 2 on non-regular inputs.
Add the missing descriptor check to redaction sampling. Preserve
summarize's existing supported-source and same-file alias behavior.

Raw-log total size alone neither rejects analysis nor degrades extraction.
Existing parser-quality and output-truncation causes still apply. Preserve the
256 KiB config/rule YAML limits, 256 KiB selected proposal-span limit, block line
limits, 16 KiB excerpts, 64 KiB rendered summaries, 50 records per kind and
redaction-before-noise filtering. Separate selected-span terminology from the
obsolete general regex-input bound. The legacy selected-byte guard is newly
explicit, replacing the implicit whole-source bound. Count original selected
bytes before CRLF normalization, excluding the last selected LF but retaining
any final CR. Preserve legacy selected-line acceptance and its generated-rule
clamp; only summary mode keeps its existing MaxBlockLines-2 selection limit. Rules-test signatures retain their existing
complete output contract, even when large.

A raw reload read/close, size or digest failure is an artifact error (exit 3);
do not pass it through parser fallback or publish a new completed summary/status
set. Keep all other existing error classes and child-result facts. Preserve the
existing shared three-second MCP shutdown drain, cancellation semantics and
command timeout ownership. Complete large-log finalization is not guaranteed
inside that drain; do not claim completion before publication or silently use
tail-only analysis when time runs out. This work adds no operation scheduler or
new cancellation authority.

### Contract transition

This decision was Proposed during documentation-only planning. FLOG-009
recorded acceptance of this approved design when activating its runtime adapter;
it does not require another prototype/feasibility project or a new engine review.
Annotate the affected accepted ADR clauses at that transition, and update each
later adapter's requirements and current documentation with its implementation.

Partially supersede ADR-0007's raw regex-input/runtime-tail restrictions,
ADR-0014's diagnostic tail, ADR-0015's sample cap and ADR-0021's constant-memory,
tail-only materialization and no-post-exit-full-scan obligations as their adapters
are delivered. Preserve their other decisions. Update affected current RQSEC,
RQEXT and RQMEM clauses explicitly, retaining LOMEM's historical Done state and
measurement applicability. Until implementation, those current contracts remain
in force. Planned requirements do not enter the completed test matrix.

| Delivery task | Current clauses to replace only as that adapter activates |
|---|---|
| FLOG-009 | RQMEM Resource and compatibility contract's memory/window/degraded paragraphs (preserve the independent full-input inference paragraphs); RQMEM-001's whole-buffer/index prohibition and constant analysis-memory guarantee; RQMEM-003's runtime window/degraded clauses; RQMEM-004's bounded-window materialization; RQMEM-007's final no-full-log-finalization sentence; RQMEM-009's flat-memory qualification; RQSEC-004's runtime/summarize tail and general regex-input bound; corresponding ADR-0007/0021 clauses, including ADR-0021's no-additional-scan consequence |
| FLOG-010 | RQEXT-008's diagnostic window; corresponding ADR-0014 clause |
| FLOG-011 | RQSEC-004's raw-fixture and legacy-source caps; RQMEM-003's fixture rejection clause; RQSEC-006's sample cap; corresponding ADR-0007/0015 raw-input clauses |
| FLOG-012 | Replacement make test-memory/TESTING.md campaign and resource traceability; preserve old measurements with their original candidate applicability |

FLOG-009 explicitly marks TESTING.md's old campaign inapplicable to the new
runtime candidate; do not select it as a gate between FLOG-009 and FLOG-012.
FLOG-012 must implement and run its replacement before epic completion. Preserve
the independent YAML rejection, output limits and unchanged raw/lifecycle clauses.
Each implementing task updates its affected behavioral tests at that time;
FLOG-012 does not own delayed repair of earlier tasks' intentionally broken tests.

### Alternatives and consequences

- Raising the ceiling leaves an arbitrary blind spot; independent chunks can
  change matching, deduplication and real line/EOF semantics.
- Constant-memory complete analysis is a different, substantially larger goal.
  The abandoned executor proposal and 189-trial campaign are not prerequisites.
- Analysis memory grows with bytes, lines and candidates; concurrent analyses
  add their allocations. There is no unlimited-capacity or constant-memory
  promise. Host memory/address-space exhaustion remains possible.
- Raw collection stays streaming, but large-log analysis adds a full read after
  capture. Existing small-input results stay compatible; newly discovered early
  failures can intentionally change large-input summaries and watcher hashes.
- Input-proportional memory does not make all existing candidate processing
  efficient: Go parent suppression and Cargo name membership have quadratic
  paths. FLOG-009 replaces only those helpers with ancestor/name sets, preserving
  ordering, deduplication and late-descendant semantics. Require small-equivalence
  and dense-candidate regressions, not a new parser engine or throughput promise.
- CLI SIGINT during post-command materialization retains existing default signal
  behavior after the runner unregisters its handlers. Partial excerpts or summary
  can remain; a current status.json binding the summary marks completion. No
  new operation-wide signal controller is introduced. `TestMCPCloseDrainReturnsDuringBlockedReload`
  and `TestRawStageFailurePreservesPriorDerivedArtifacts` cover the blocked-reload
  shutdown and prior-artifact preservation.
- Replace the incompatible constant-memory campaign with the finite production
  smoke specified in [TESTING.md](../../TESTING.md#separate-memory-campaign). Record memory/time observations without
  asserting the old flat-memory threshold. Preserve old measurements as history,
  not qualification of this new behavior.

## ADR-0024: Live running marker and attempt-bound atomic publication

Status: Accepted
Date: 2026-12-05
Delivery: [LIVEM](../roadmap/README.md#livem-live-running-marker-and-attempt-bound-publication)
Requirements: [RQLIV](../specs/README.md#rqliv-live-running-marker-and-attempt-bound-publication)
Implementation: Master accepted these design decisions on 2026-12-05 during `LIVEM` planning (`LIVEM-001`). `LIVEM-002` delivered atomic ordered publication and per-execution `attempt_id` (`RQLIV-001`, `RQLIV-002`) in source, and `LIVEM-003` delivered the running-marker writer, fixed-slot owner election, R4-07 error-path retention, and synchronized docs/skills (`RQLIV-003`–`007`) in source, completing `LIVEM` in source (source delivery only, not a release, installation, or runtime activation; Row 2 publish-to-unlink crash window verified via in-process handle-close simulation and non-Unix verified via `GOOS=windows` cross-compilation plus mock-locker tests, with native Windows runtime unexecuted on macOS).

### Context

`ADR-0005` makes `status.json` the deterministic terminal boundary for watchers, and `ADR-0012`, `ADR-0016`, `ADR-0018`, and `ADR-0020` keep MCP live state session-local. Out-of-process cockpit observers (such as Gul under decisions D1, D5, D16, and D17 of the Aquarium interface set v1, `irootkernel/gul` commit `a53dd0f35e14e687559f7a7f0cc8e32e719ea712`) need to distinguish a currently running Gaori command from a finished, abandoned, or never-started one—and read fixed-path `--run-id` reruns safely without observing torn files or mistaking an older attempt's `status.json` for a new attempt's completion—without introducing a daemon, heartbeat, durable job ledger, restart recovery, reattach, or marker-based cancellation.

This ADR narrowly amends only the "does not persist running state" clause of [ADR-0012](#adr-0012-mcp-live-state-is-session-local-and-asynchronous) and the matching live-progress context statement and summary-only Git-provenance clause of [ADR-0020](#adr-0020-artifact-derived-executable-calculations-power-run-status-insights) (allowing optional `git_revision` and `git_dirty` to be echoed in the separate running marker). [ADR-0005](#adr-0005-status-json-is-the-watcher-boundary), [ADR-0010](#adr-0010-cleanup-applies-only-explicit-operator-retention-policy), [ADR-0016](#adr-0016-finished-on-disk-evidence-is-readable-through-mcp-live-state-stays-session-local), [ADR-0018](#adr-0018-terminal-await-reduces-model-driven-polling-without-adding-durable-execution), `GAORI-REQ-RQWAT-002`, `GAORI-REQ-RQMEM-007`, and `GAORI-REQ-RQMCP-006` stay in force.

### Decision

#### Classification table and `GAORI-REQ-RQMEM-007` preservation

`status.json` remains strictly terminal: Gaori never writes `running` into `status.json`, and `status.json` stays the sole completion marker for watchers, `clean`, `runs list`, insights, and `rules propose --summary`. The executed command's exit code stays authoritative; the running marker, advisory lock, and `attempt_id` describe evidence only and never alter pass/fail or act as control state.

Out-of-process state classification uses this 5-row table (`LIVEM-003` makes every writer-reachable state producible; `OBSRV-004` and `OBSRV-005` implement the reader probe and CLI surfacing):

| Marker present | Marker lock held | `status.json` present with matching `attempt_id` | Classified state |
| --- | --- | --- | --- |
| No | N/A | Yes (any valid terminal `status.json`, with or without `attempt_id`) | Terminal; `status.json` is authoritative |
| Yes | Any | Yes (`status.attempt_id == marker.attempt_id`) | Terminal; normal publish-to-unlink window or crash after publish and before unlink, so the stale marker is ignored |
| Yes | Yes | No | `running` |
| Yes | No (`LOCK_SH\|LOCK_NB` succeeded) | No, even if an older `status.json` with a different or missing `attempt_id` exists | `abandoned` |
| Yes | Lock unsupported (`ENOTSUP`, `ENOLCK`, non-Unix) | No | `unknown` |

When neither `<command-id>.running.json` nor `status.json` is present (never-started slot, pre-marker window, or incomplete standalone directory), the slot has no published run state and continues to be skipped by `clean` and completed-only `runs list`.

This preserves `GAORI-REQ-RQMEM-007` ("Older fixed-path artifacts are never evidence that the current attempt completed") across scoped reruns, crashes between `status.json` publication and marker unlink, post-publish error paths, and concurrent invocations on one fixed path.

#### Marker contents

For configured/ad-hoc CLI `run` and both MCP start paths, Gaori writes a separate, non-authoritative `<command-id>.running.json` marker inside the run's artifact directory (`.gaori/runs/scoped/<run_id>/artifacts/test/` for `--run-id`, `.gaori/runs/standalone/<UTC-timestamp>[-NNN]/` for standalone, or the allowed caller-selected output directory).

The marker carries bounded, redacted start metadata only: `attempt_id`, `command_id`, `tags`, `mode`, `started_at`, `timeout_sec`, and optional `git_revision` and `git_dirty`. [ADR-0026](#adr-0026-correlation-context-refs-as-opaque-attribution-hints) (`CTXRF-001`) adds optional `context_refs`. Capture `started_at` and optional `git_revision`/`git_dirty` once immediately before publishing `<command-id>.running.json` (before `raw.log` is opened) and pass those same values into execution and summary materialization so the marker and final `summary.json` agree on start time and Git provenance (preserving `ADR-0020`'s rule that provenance collection failure never blocks or changes command execution). The marker never carries an ephemeral MCP `invocation_id`, a static ETA (observers wanting an estimate call `runs estimate --elapsed-ms`), child `argv`, or unredacted values. Original raw logs remain preserved as unredacted evidence.

#### Atomic ordered publication and `attempt_id` (`LIVEM-002`)

Every execution generates a random per-attempt `attempt_id` and echoes it in `status.json` and `summary.json` (and in `<command-id>.running.json` for runs, delivered in `LIVEM-003`). `attempt_id` and every other additive field stay outside the ten ordered `status_hash` inputs defined by [ADR-0005](#adr-0005-status-json-is-the-watcher-boundary) and `GAORI-REQ-RQWAT-002`, so unchanged evidence produces an identical `status_hash`. Legacy completed artifacts without `attempt_id` remain readable without backfill.

All derived artifacts are published in this strict order:

1. `excerpts/*.log`
2. `summary.md`
3. `summary.json`
4. `status.json`

Each file is written to a same-directory hidden temporary file named `.<name>.tmp-<rand>` and atomically renamed into place inside `os.Root`, preserving artifact containment and symlink safety. The leading dot guarantees temporary files never match `*.status.json` or the artifact identifier patterns used by cleanup and listing.

Publish-window hash mismatch rule (for `OBSRV-004`): during a scoped rerun, the new `summary.json` exists briefly before the new `status.json` is renamed into place. A reader that observes a status-to-summary hash mismatch while the running marker lock is held must classify the slot as `running` (retryable) rather than as a permanent artifact error.

#### Writer protocol: atomic owner election and conditional unlink (`LIVEM-003`, settles R4-06)

- **Fixed-path `--run-id` runs**:
  1. Before creating any marker or opening/truncating `raw.log`, acquire a non-blocking exclusive advisory lock (`LOCK_EX|LOCK_NB`) on a hidden per-slot lock file `.<command-id>.running.lock` (`O_CREATE|O_RDWR`, `O_CLOEXEC`, never unlinked during normal operation) inside `os.Root`.
  2. Readers (`OBSRV`) probe only `<command-id>.running.json` (`LOCK_SH|LOCK_NB`) and never lock `.<command-id>.running.lock`. Concurrent readers therefore never cause a writer to suffer a false exit `3`, and two simultaneous writers on one fixed slot serialize atomically: the winner holds `.<command-id>.running.lock`, while the loser fails closed immediately with artifact exit `3` before creating, opening, or truncating any artifact.
  3. After acquiring `.<command-id>.running.lock`, if `<command-id>.running.json` already exists, probe it once with a non-blocking shared lock (`LOCK_SH|LOCK_NB`) and immediately close that probe descriptor. Because shared locks are compatible with concurrent reader `LOCK_SH|LOCK_NB` probes and incompatible with a live writer's `LOCK_EX`, this check requires no retry or timeout (preserving `GAORI-REQ-RQMEM-007`), never produces a false exit `3` from a reader, and fails closed with artifact exit `3` before touching any artifact if a live writer still holds `LOCK_EX` (for example if `.<command-id>.running.lock` was manually removed).
  4. Create hidden temporary marker `.<command-id>.running.tmp-<rand>` (`O_CLOEXEC`), take `LOCK_EX` on its open descriptor, write the bounded redacted marker JSON, and atomically rename it onto `<command-id>.running.json` inside `os.Root`. This marker rename MUST complete **before** `raw.log` is opened or truncated; the lock stays on the open inode across the rename, eliminating any create-then-lock race.
  5. Keep both the marker descriptor and the `.<command-id>.running.lock` descriptor close-on-exec (`O_CLOEXEC`, Go's default), so the child command and any surviving descendant never inherit either lock and cannot fabricate a phantom `running` state.
  6. Unlink `<command-id>.running.json` **only** after `status.json` publication succeeds and **only** after `os.SameFile` confirms the marker path still resolves to the writer's own marker inode, then close the marker descriptor and the `.<command-id>.running.lock` descriptor.
- **Standalone and `--output-dir` runs**:
  - Each standalone or `--output-dir` run allocates a unique timestamped directory via `MkdirWithin`, so fixed-slot contention does not occur. These runs use the same hidden temporary `.<command-id>.running.tmp-<rand>` + `LOCK_EX` (`O_CLOEXEC`) + atomic rename onto `<command-id>.running.json` inside `os.Root` **before** opening or truncating `raw.log`, plus post-publish `os.SameFile`-verified conditional unlink, without `.<command-id>.running.lock`.
- **Fixed-path `--run-id` `summarize`**:
  - `summarize` writes no `<command-id>.running.json` marker. On a fixed `--run-id` slot, however, it participates in steps 1–3 (`LOCK_EX|LOCK_NB` on `.<command-id>.running.lock` plus single `LOCK_SH|LOCK_NB` live-writer probe on any existing `<command-id>.running.json`), failing closed with artifact exit `3` before opening or importing `raw.log` if a live writer holds the slot. After `status.json` publication succeeds, while still holding `.<command-id>.running.lock`, `summarize` unlinks any stale unlocked `<command-id>.running.json` on that slot so an earlier abandoned run does not mask the newly published terminal `status.json` (between `status.json` rename and stale-marker unlink, a reader can briefly observe Row 4 `abandoned` until the unlink completes, after which Row 1 classifies Terminal). When locking is unsupported (`ENOTSUP`, `ENOLCK`, or non-Unix), `summarize` cannot verify that an existing marker is unlocked and therefore MUST NOT unlink it. On error before `status.json` publication, `summarize` leaves any existing `<command-id>.running.json` untouched and releases `.<command-id>.running.lock`.

#### Error-path marker retention and classification (`LIVEM-003`, settles R4-07)

Only successful `status.json` publication unlinks `<command-id>.running.json`:

- **Failure before marker publication** (for example, failing to acquire `.<command-id>.running.lock` or failing while writing/locking the temporary marker): remove only the unpublished `.<command-id>.running.tmp-<rand>` file if created, release any held lock, and leave all existing slot files untouched.
- **Any error path after `<command-id>.running.json` is published** — whether before `summary.json` publication (such as raw-log open, write, or reload failure, or extraction failure) or after `summary.json` publication when `status.json` write/rename fails: release the marker lock (and `.<command-id>.running.lock` if held) and **retain** the unlocked `<command-id>.running.json` on disk without modifying or deleting any earlier `status.json`.
- Under Classification Table Row 4, the retained unlocked marker (whose `attempt_id` matches no `status.json`, even if an older `status.json` with a different or missing `attempt_id` exists) classifies the slot as `abandoned` rather than falsely reporting the earlier attempt's `status.json` as terminal. This preserves `GAORI-REQ-RQMEM-007`.
- Subsequent fixed-path reruns atomically replace the stale unlocked marker via the R4-06 protocol above.

#### Reader protocol (recorded here; implemented in `OBSRV-004` / `OBSRV-005`)

- Open `<command-id>.running.json` rooted inside the artifact boundary and attempt a non-blocking shared lock (`LOCK_SH|LOCK_NB`). Never lock `.<command-id>.running.lock`.
- If `LOCK_SH|LOCK_NB` succeeds, release the shared lock, re-check via `os.SameFile` that `<command-id>.running.json` still resolves to the probed inode (re-probing if a concurrent rerun replaced or unlinked it), and re-read `status.json` before classifying the slot as `abandoned`, because a run can finish and publish `status.json` or start a new attempt during the probe.
- Map `ENOTSUP` and `ENOLCK` to `unknown`.
- Classify strictly from this read-time probe. `started_at` is start metadata, never a heartbeat or staleness timer (D1), so its age never transitions a run to stale or `abandoned`.

#### `summarize` behavior

`summarize` writes **no** running marker because it imports an existing raw log and runs no long-running child process. It adopts `LIVEM-002` atomic ordered publication and writes `attempt_id` in `status.json` and `summary.json` outside `status_hash`. On fixed `--run-id` slots, `summarize` participates in the R4-06 `.running.lock` + `LOCK_SH|LOCK_NB` single-writer check and post-publish stale-marker cleanup defined in the writer protocol above.

#### Platform, filesystem, crash-durability, and abandoned-directory limits

- **Network filesystems**: NFS, SMB, and some FUSE mounts do not guarantee reliable `flock` semantics. Readers map `ENOTSUP` and `ENOLCK` to `unknown`; writers encountering `ENOTSUP` or `ENOLCK` on `.<command-id>.running.lock` or marker locking proceed with the unlocked bounded redacted marker (without failing with exit `3` for unsupported locking) and cannot guarantee `flock`-based mutual exclusion on such mounts; fixed-path `--run-id` `summarize` skips stale-marker unlink when locking is unsupported so it cannot delete an unprobed live run's marker.
- **Non-Unix builds**: matching the existing build split in `internal/cli/mcp_signal_other.go`, non-Unix builds write the bounded redacted `<command-id>.running.json` marker without attempting `flock` and skip `summarize` stale-marker unlink. Readers report `unknown` when a marker is present without matching `status.json`, and fixed-slot concurrent exit-`3` enforcement is Unix-only.
- **Crash durability and Windows rename limit**: per-file `fsync` and parent-directory `fsync` are explicit non-goals. Same-directory temporary write plus atomic rename provides process-crash atomic visibility (readers never see partial files), not power-loss durability. On Windows, renaming over a destination file held open by a concurrent reader can fail due to OS sharing semantics; Gaori documents this limit rather than adding a daemon or retry coordinator.
- **Abandoned standalone directories**: under [ADR-0010](#adr-0010-cleanup-applies-only-explicit-operator-retention-policy), `gaori clean` keeps skipping incomplete standalone directories without `status.json`. Abandoned standalone directories are never deleted silently; they remain subject to explicit operator manual removal or a future explicit cleanup selector under its own ADR (adopted as opt-in `--include-incomplete` with active `LOCK_EX` and `unknown`-lock protection in [ADR-0027](#adr-0027-scoped-excerpt-namespacing-resilient-insights-sampling-and-extended-operator-cleanup), delivered in `WFFIX-004`). Neither `clean` nor `runs list`/insights treats `<command-id>.running.json` as completed evidence.

#### Cockpit-only observation boundary

The running marker exists solely for read-only out-of-process observation (D16). `skills/use-gaori/` and `GAORI-REQ-RQDOC-005` continue directing coding agents to MCP `await_run`, never to polling `<command-id>.running.json` or `runs list` for liveness.

### Consequences

- Out-of-process observers can deterministically distinguish `running`, terminal, `abandoned`, and `unknown` states without a daemon, heartbeat, process discovery, or durable ledger.
- Fixed-path `--run-id` reruns gain Unix atomic single-writer serialization (exit `3` before opening or truncating artifacts) and atomic multi-file visibility without altering watcher `status_hash` compatibility or legacy artifact readability.
- Post-publish error paths leave an unlocked marker on disk until replaced by a later rerun or manually removed, preventing older fixed-path `status.json` artifacts from masquerading as the failed attempt's terminal result.
- Current-behavior docs stay unchanged in `LIVEM-001`; `LIVEM-002` updates the `status.json`/`summary.json` schema and publication-order sections of `docs/architecture/README.md` alongside adding `attempt_id`, and `LIVEM-003` synchronizes `docs/architecture/README.md`, `docs/integration-guide.md`, `docs/user-interface.md`, and `skills/use-gaori/` when activating the marker writer.

## ADR-0025: CLI observation profile and enveloped read-only JSON

Status: Accepted
Date: 2026-12-06
Delivery: [OBSRV](../roadmap/README.md#obsrv-cli-observation-profile)
Requirements: [RQOBS](../specs/README.md#rqobs-cli-observation-profile)
Implementation: Master accepted the design on 2026-12-06 during `OBSRV-001` planning. `OBSRV-002` delivered versioned terminal `status.json` metadata and per-failure `excerpt_sha256` (`RQOBS-001`, `RQOBS-002`) in source. `OBSRV-003` supplied the envelope infrastructure and static error table. `OBSRV-004` implements `runs show`, run-addressed `excerpt`, and the two schema declarations in source (`RQOBS-005`, `RQOBS-006`). `OBSRV-005` delivers the scoped listing engine, Stage 1 flat opt-ins, and four-host dual-read source skills. `OBSRV-006` delivers public paging, all nine handshake declarations, and the single I4 CLI cutover in source. `OBSRV-007` completed named executable traceability, MCP parity regression coverage, and four-stage development verification. See the [requirements-to-test matrix](../requirements-test-matrix.md).

### Context

Out-of-process observers need a versioned way to read bounded evidence by run and distinguish attempts in a rerunnable slot. [ADR-0024](#adr-0024-live-running-marker-and-attempt-bound-atomic-publication) supplies ordered atomic publication, attempt identity, and the reader classification protocol. Gaori adopts I4 with a consumer-first transition for existing read commands. The upstream authority is `irootkernel/gul`, `docs/aquarium-interfaces/README.md`, *Aquarium interface set v1*, Rev 1.5.0, commit `2f75708eacd933c62acf1fbc62af95309bfbb529`, decisions D2–D5, D7, D8, D16–D18, D29, D31, and D51.

This decision narrowly amends the terminal status artifact shape in [ADR-0020](#adr-0020-artifact-derived-executable-calculations-power-run-status-insights). [ADR-0002](#adr-0002-command-exit-status-is-authoritative), [ADR-0005](#adr-0005-status-json-is-the-watcher-boundary), [ADR-0010](#adr-0010-cleanup-applies-only-explicit-operator-retention-policy), [ADR-0016](#adr-0016-finished-on-disk-evidence-is-readable-through-mcp-live-state-stays-session-local), [ADR-0024](#adr-0024-live-running-marker-and-attempt-bound-atomic-publication), and [`GAORI-REQ-RQWAT-002`](../specs/README.md#rqwat-watcher-status-compatibility) govern command authority, watcher compatibility, cleanup, MCP, and publication. The ten ordered `status_hash` inputs remain unchanged.

### Decision

#### I4 command matrix, envelopes, and handshake

| `command` | `schema` | `target` | `remote` | `local_flags` | `local_effects` | First envelope |
| --- | --- | --- | --- | --- | --- | --- |
| `config check` | `gaori.config-check/v1` | `repo` | `true` | `--config`, `--sample` | — | `OBSRV-006` |
| `excerpt` | `gaori.excerpt/v1` | `repo` | `true` | `--summary` | `lock` | `OBSRV-004` run-addressed, `OBSRV-006` legacy path |
| `parsers catalog` | `gaori.parsers-catalog/v1` | `none` | `true` | — | — | `OBSRV-006` |
| `parsers detect` | `gaori.parsers-detect/v1` | `repo` | `false` | — | — | `OBSRV-006` |
| `parsers list` | `gaori.parsers-list/v1` | `none` | `true` | — | — | `OBSRV-006` |
| `runs estimate` | `gaori.runs-estimate/v1` | `repo` | `true` | `--config` | — | `OBSRV-006` |
| `runs list` | `gaori.runs-list/v1` | `repo` | `true` | — | `lock` | `OBSRV-006` |
| `runs show` | `gaori.runs-show/v1` | `repo` | `true` | — | `lock` | `OBSRV-004` |
| `runs stats` | `gaori.runs-stats/v1` | `repo` | `true` | `--config` | — | `OBSRV-006` |

Successful JSON reads exit `0` and emit one `{schema, tool_version, source: {revision}, data}` document on stdout. `tool_version` equals the handshake's single-`v` `version`. Only `runs list` adds `page: {next_cursor}`. Omit `generated_at`, `source.observed_at`, and `source.sequence`. Preserve `gaori-command-stats.v1`, `gaori-command-estimate.v1`, `schema_version: "gaori-parser-catalog.v1"`, and config check's integer `schema_version` inside their respective `data` objects.

`source.revision` is `"sha256:<64 lowercase hex>"` over the exact emitted JSON bytes of `data`, followed by one newline and the exact emitted JSON bytes of `page` when present. This is the deterministic I4 read-snapshot change marker (§6.2/§6.3). Artifact integrity and identity use their own digests (`status_hash`, `summary_sha256`, `raw_log_sha256`, `excerpt_sha256`, and signature hashes). `CTXRF-001` (`ADR-0026`) owns D11/R4-21 rules when `context_refs` are surfaced.

`version --json` retains `name` and `version` and adds `read_schemas` and `errors` in `OBSRV-003`. Its plain-text version and the toolchain script retain their current behavior. [ADR-0026](#adr-0026-correlation-context-refs-as-opaque-attribution-hints) narrowly amends this handshake to include the additive root key `"capabilities": ["context_refs"]`, activated in source by `CTXRF-002` alongside `runs list --context-ref` and `run_ref`/`context_refs` surfacing. The closed Gaori `read_schemas[]` keys are `command`, `schema`, `target`, `remote`, and the optional arrays `local_flags` and `local_effects`, omitted when empty. Advertise exactly `[]` in `OBSRV-003`, `excerpt` and `runs show` in `OBSRV-004` and `OBSRV-005`, and all nine in `OBSRV-006`. Sort `read_schemas[]` by `command` and `errors[]` by `code`, both ascending. Sort `local_flags` and `local_effects` lexicographically.

Gul invokes `repo` reads with `--repo` and non-path selectors. For `target: "none"` it passes no target flag and uses a fixed neutral non-repository working directory. A missing required area read, an unrecognized policy key (R1-34), or a target that mismatches §9 makes the tool `incompatible`. The admitted set for each read is `declared ∩ registered` (R1-07/D51). Consumers select the envelope by its exact admitted `schema` value for that command. An absent key or recognized flat identifier uses the flat decoder. An envelope schema or major outside the admitted set fails closed. Interface Set §6.4 examples such as `gaori.parser-detect/v1` and `runs list` with `local_flags: ["--config"]` illustrate shape (§3.2). The matrix above defines Gaori's contract.

#### Typed errors and pre-dispatch behavior

For an enveloped JSON read, a nonzero exit emits one `{schema: "gaori.error/v1", tool_version, error: {code, retryable}}` document on stdout. Human diagnostics go to stderr. The stdout document excludes untrusted input, paths, and diagnostic text. The static `errors[]` table uses exactly `code`, `exit_code`, `action_class`, and `retryable`; each error body agrees with its table entry.

| `code` | `exit_code` | `action_class` | `retryable` | Condition |
| --- | --- | --- | --- | --- |
| `artifact_integrity_error` | 3 | `operator_repair` | `false` | Artifact integrity failure, including an excerpt digest mismatch or a scoped excerpt filename collision detected by the digest check |
| `attempt_mismatch` | 3 | `refresh` | `false` | Requested attempt differs from the verified attempt or legacy evidence lacks it |
| `config_invalid` | 2 | `operator_repair` | `false` | Invalid configuration |
| `config_not_found` | 2 | `empty` | `false` | Only the default `.gaori/tester.yaml` is missing |
| `config_path_not_found` | 2 | `fix_request` | `false` | Explicit `--config <path>` is missing |
| `cursor_invalid` | 2 | `refresh` | `false` | Invalid or stale paging cursor |
| `excerpt_unverified_legacy` | 3 | `target_incompatible` | `false` | Legacy summary lacks `excerpt_sha256` for the requested failure |
| `failure_not_found` | 3 | `target_missing` | `false` | Unknown failure ID on run-addressed `excerpt` |
| `input_unreadable` | 2 | `fix_request` | `false` | Unreadable local input to `--sample`, `parsers detect`, or `--summary` |
| `internal_error` | 4 | `operator_repair` | `false` | Gaori internal error |
| `invalid_arguments` | 2 | `fix_request` | `false` | Invalid request, including an unknown or unconfigured command ID with valid config |
| `publish_in_progress` | 3 | `retry` | `true` | `status.summary_sha256` mismatch against `summary.json` while the marker lock is held (if `summary_sha256` matches yet duplicated metadata disagrees, emit `artifact_integrity_error`) |
| `run_not_finished` | 3 | `unavailable` | `false` | Run-addressed excerpt requested for a non-terminal marker row |
| `run_not_found` | 3 | `target_missing` | `false` | No published run state for the native ID |

Existing CLI failures retain their exit codes. With valid `.gaori/tester.yaml`, an unknown or unconfigured `<command-id>` on `runs stats` or `runs estimate` is `invalid_arguments` (`fix_request`, exit `2`). A legacy `excerpt --summary <path> <failure-id>` for an unknown failure ID is also `invalid_arguments` with exit `2`. Run-addressed `excerpt` uses `failure_not_found` with exit `3` for that case. For `config check`, artifact or read failures that already exit `3` map to `artifact_integrity_error`, and exit `4` maps to `internal_error`.

At `OBSRV-006`, a pre-dispatch failure from global flag parsing or a missing or unknown subcommand emits `gaori.error/v1` (`invalid_arguments`, exit `2`) on stdout only when `--json` is present before `--` and the subcommand token identified after consuming known global options and their values before `--` is missing, unknown, or names one of the nine I4 commands. Non-I4 commands (`run`, `summarize`, `rules`, `clean`, `mcp`, `version`, `help`) never emit a stdout error envelope, and that exclusion takes precedence whenever a non-I4 subcommand is identified before a later flag-parse error. This preserves stderr-only usage errors for `run` and `summarize` and protects MCP's STDIO JSON-RPC stream. Before `OBSRV-006`, stdout error envelopes apply only to `runs show` and run-addressed `excerpt` in JSON mode.

#### Artifact extensions and verified run reads

`OBSRV-002` extends terminal `status.json` outside `status_hash`:

| Field | Contract |
| --- | --- |
| `schema` | `"gaori-status.v1"` |
| `git_revision`, `git_dirty` | An atomic pair (`string, omitempty` and `*bool, omitempty`) matching `summary.json` and the running marker. Omit both for `summarize`, a non-worktree, unresolved `HEAD`, or inspection failure. `gaori.runs-show/v1` (`OBSRV-004`) and `gaori.runs-list/v1` (`OBSRV-006`) first carry this pair. Absence stays unresolved without a live-HEAD join (R1-39). |
| `duration_ms` | Integer milliseconds ≥ 0 for executed runs and explicit `null` for `summarize`. On legacy unversioned status, omission and `null` are equivalent. `summary.json` keeps its non-nullable `duration_ms` and uses `0` for `summarize`. |
| `redaction_configured` | Boolean, true iff `len(cfg.Redaction.Patterns) > 0`. Legacy absence or `null` means unknown. This field reports configuration only. |

Write per-failure `excerpt_sha256` as `"sha256:<64 lowercase hex>"` over the published excerpt bytes in `summary.json`. Terminal `status.json` authenticates it transitively through `summary_sha256`. Keep the publication order and existing summary evidence budgets. `runs show` verifies `status_hash`, `summary_sha256`, and duplicated Git, duration, and attempt metadata. It checks `status.duration_ms == summary.duration_ms` for non-null status durations and `len(summary.command_argv) == 0` for null durations in `gaori-status.v1`. It omits `command_argv` from its output, preventing arbitrary host paths and unredacted tokens from reaching observers, including when `redaction_configured: false`.

Use the [ADR-0024 classification table](#classification-table-and-gaori-req-rqmem-007-preservation) and its [reader probe](#reader-protocol-recorded-here-implemented-in-obsrv-004--obsrv-005). Probe only the marker using `LOCK_SH|LOCK_NB`, recheck the inode with `os.SameFile`, and reread status before classifying an abandoned slot. Unsupported locking yields `unknown`. `started_at` is start metadata. The wire mapping applies after verification and expected-attempt validation:

| ADR-0024 state or verified read condition | `runs show <run>` | `excerpt <run> <failure-id>` |
| --- | --- | --- |
| Rows 1 and 2. Valid terminal status, with no marker or `status.attempt_id == marker.attempt_id` | Terminal `status`, `liveness` omitted or `null`, and verified `failures[]`. Failure rows carry `excerpt_sha256`, omitted or `null` for a legacy summary without it. | Success with `digest_status: "verified"` after checking the digest chain. Missing legacy digest yields `excerpt_unverified_legacy`. Digest mismatch yields `artifact_integrity_error`. |
| Row 3 `running`, Row 4 `abandoned`, Row 5 `unknown` | Success with `status: null`, `liveness: "running"` / `"abandoned"` / `"unknown"` respectively, start metadata (`attempt_id`, `command_id`, `tags`, `mode`, `started_at`, `timeout_sec`, optional `git_revision`/`git_dirty`), and empty or absent `failures`. | `run_not_finished` (exit `3`, `unavailable`, `retryable: false`). |
| `status.summary_sha256` mismatch against `summary.json` while the marker lock is held (matching `summary_sha256` with mismatched metadata yields `artifact_integrity_error`) | `publish_in_progress` (exit `3`, `retry`, `retryable: true`). | `publish_in_progress` (exit `3`, `retry`, `retryable: true`). |
| Neither marker nor `status.json` | `run_not_found` (exit `3`, `target_missing`, `retryable: false`). | `run_not_found` (exit `3`, `target_missing`, `retryable: false`). |

`publish_in_progress` is the retryable wire representation of ADR-0024's publish-window `running (retryable)` rule. A run-addressed excerpt verifies `status.json` → `summary.json` → `excerpt_sha256` and returns `digest_status: "verified"`, `excerpt_sha256`, `attempt_id`, `failure_id`, `redaction_configured`, and `content`. An excerpt digest mismatch, including a scoped excerpt filename collision, is `artifact_integrity_error` (exit `3`, `operator_repair`, `retryable: false`, R1-16/D8). Keep the existing excerpt path layout (delivered `WFFIX-002` narrow amendment under [ADR-0027](#adr-0027-scoped-excerpt-namespacing-resilient-insights-sampling-and-extended-operator-cleanup): namespace `--run-id` excerpts as `excerpts/<command-id>-<failure-id>.log` using literal validated `command_id` while keeping `excerpts/<failure-id>.log` for standalone/`--output-dir` runs and preserving zero-shim readback of legacy `excerpts/F001.log` summaries). Legacy path-addressed `excerpt --summary <path> <failure-id>` remains available locally.

Both run-addressed reads return the verified `attempt_id` (null or omitted only for pre-`LIVEM` artifacts) and accept optional `--attempt-id <uuid>`. A supplied ID that differs from the verified ID or is absent in legacy evidence yields `attempt_mismatch` (exit `3`, `refresh`, `retryable: false`, R2-24/R4-22). Both commands reject `--run-id`, `--output-dir`, and `--config`. For `excerpt`, combining `--summary` with two positional operands, or combining `--attempt-id` with `--summary`, yields `invalid_arguments` (exit `2`).

`runs show` returns `native_id`, with `<UTC-stamp>[-NNN]` for standalone runs and `scoped.<run-id>.<command-id>` for scoped runs. Use these same forms as operands to both run-addressed commands. Keep reads rooted and bounded to the selected worktree and run, with scoped reads inside `.gaori/runs/scoped/<run_id>/artifacts/test/`. Reject unsafe paths and symlink escapes. Run-addressed reads leave raw logs unopened. D4 excludes caller-selected `--output-dir` runs from run-addressed reads, Gul's view, and I5 `aq:gaori:run` refs ([ADR-0026](#adr-0026-correlation-context-refs-as-opaque-attribution-hints)). OBSRV preserves longer local IDs that satisfy native grammar and containment. [CTXRF](../roadmap/README.md#ctxrf-correlation-context-refs) owns I5 ref emission and enforces the native-ID limit of 187 bytes and the full `aq:gaori:run:<native-id>` limit of 256 bytes (R1-27, Interface Set §7.1).

#### Listing and paging

`OBSRV-005` adds `--scope standalone|scoped|all`, `--include-running`, and the global `--run-id <id>` selector, lifting its rejection for `runs list` and reusing `safety.ValidateArtifactIdentifier`. `--run-id` requires explicit `--scope scoped` or `--scope all`. Both `--scope standalone --run-id <id>` and bare `--run-id <id>` without `--scope` fail with exit `2` (`invalid_arguments`). Default scope is `standalone`. Completed standalone recognition stays aligned with `clean`.

Default `gaori --json runs list` in `OBSRV-005`, with none of `--scope`, `--run-id`, or `--include-running`, omits `scope`, `run_id`, `liveness`, and `native_id` and is byte-identical to `v0.1.20`. Those fields appear in `OBSRV-005` only on opt-in selector queries and always appear in enveloped `gaori.runs-list/v1` rows in `OBSRV-006`. `native_id` uses the same non-path format as `runs show`. `run_id` is nullable. `status` is terminal or `null`. With `--include-running`, non-terminal marker rows carry `status: null` and one of `"running"`, `"abandoned"`, or `"unknown"` in `liveness`. Terminal rows omit `liveness` or use `null` in flat output and use `null` in the envelope. When liveness is not requested, its enveloped value is `null`.

The total sort key is `(scope, sort_time, run_key, command_id)`, with standalone runs newest-first and deterministic tie-breaks. `OBSRV-005` builds the keyset cursor and revision digest. `OBSRV-006` exposes `--cursor <token>` (`v1.<base64url-nopad>`), binds the opaque cursor to a digest of the active selectors, and emits `source.revision`. An invalid or selector-mismatched token yields `cursor_invalid`. Keyset continuation uses the stored key even when its anchor row is removed or moves. Immutable standalone runs page without duplicates. Scoped reruns can change position between pages. At cutover, the default page size is 20 and the maximum is 50 in both human and JSON output. Limits outside 1 through 50 yield `invalid_arguments` with exit `2`. Selectors, limits, and cursors are validated before scanning. `page.next_cursor` is `null` at the end and human output signals whether more results are available. Listing excludes `--output-dir` evidence. A `runs list --output-dir` selector, a central run index, and discovery of external output directories are outside this design.

#### Field sensitivity and unchanged surfaces

| Fields or surface | Handling |
| --- | --- |
| Raw logs, `remote: false` reads, and invocations with local-only flags | Mac-side only. Exclude their output from remote delivery. |
| `failure.file`, `stack_top`, `raw_log`, `raw_log_path`, `summary_path`, `summary_json`, `summary_markdown`, `status_json`, `run_dir`, `config_path`, `sample_path`, `excerpt`, `excerpt_path`, and `recurring_failures[].latest_summary_path` | Mac-side path-bearing fields. Exclude them from remote output, including nested occurrences. |
| `command_id`, `tags`, `signature`, `test_name`, and excerpt `content` | Untrusted, best-effort-redacted text. Render escaped and inert. Flag `redaction_configured: false`. Excerpt content requires the verified run-addressed read. |

For remote reads, project through the server-side allowlist keyed by `(tool, read ID, schema)`, including nested objects and arrays. Deny remote output when no DTO is registered (R1-32, R4-19). Reads remain bounded, safe under concurrent invocation, and free of network calls and changes to user-visible or authoritative state. The matrix declares the bounded advisory `lock` effect where applicable.

Gul is a read-only observer of Gaori (D16). Observation cannot start, cancel, or otherwise control a run on an observer's behalf. If remote execution is revisited, the only viable paths are configured commands with step-up re-authentication through the execution owner or an attached per-repository `gaori mcp` session. Gaori will never support remote ad-hoc execution or cross-process cancellation.

`run`, `summarize`, `rules …`, `clean`, `mcp`, and all MCP tool outputs are outside I4. `list_runs` retains its standalone-only schema and rejects `--output-dir` under [`GAORI-REQ-RQMCP-007`](../specs/README.md#rqmcp-session-local-mcp-execution). `get_command_stats` and `estimate_run` retain the flat MCP shapes and the shared calculation engine with standalone-only historical samples. `get_excerpt` remains session-only. Command exit codes remain authoritative, `status.json` remains terminal, and coding agents use MCP `await_run` for waiting.

#### Consumer-first cutover

The named D3 consumers are Gaori's `use-gaori` and `use-gaori-status` source skills on AGY, Claude Code, Codex, and ZCode, and the four-host `irootkernel/aquarium` plugin. Gul is outside the D3 gate. Stage 1 (`OBSRV-001` through `OBSRV-005`) targets `v0.1.21`. It adds the handshake and the born-enveloped reads, preserves existing observation defaults byte-for-byte, and delivers the Gaori dual-read skills in `OBSRV-005`. Stage 2 (`OBSRV-006` and `OBSRV-007`) targets `v0.2.0`; the producer switches the existing reads in one release and emits one format per command per release.

On 2026-12-07, Master authorized linear `main` source development for `OBSRV-006` and `OBSRV-007` based on completion of Gaori `OBSRV-005` at `bc7370b` and confirmation of `irootkernel/aquarium` `EPIC-055` at `368bf071b0e92a323700f53edd1604530a1c0d99`. Stage 1 `v0.1.21` must ship both Gaori dual-read skills (`use-gaori` and `use-gaori-status`) from the pre-cutover base `bc7370b`. The four-host Aquarium plugin release must ship dual-read support and extend `supported_gaori_version` to accept `v0.2.0`. Coordinate the sequencing of that four-host dual-read update with retirement of legacy `aquarium-for-{claude,glm,grok}`. Publish Stage 2 `v0.2.0` only after both releases have shipped. Each release requires separate authorization.

### Consequences

- Legacy evidence stays readable without backfill. A remote excerpt requires a verified digest for the selected attempt.
- Observation keeps existing command authority and fails closed on incompatible schemas, unsafe evidence, and unverifiable reads. Watchers retain their terminal completion boundary.
- Consumers carry both decoders during staggered installation. Each behavior task synchronizes affected runtime documentation as it lands.

## ADR-0026: Correlation context refs as opaque attribution hints

Status: Accepted
Date: 2026-12-21
Delivery: [CTXRF](../roadmap/README.md#ctxrf-correlation-context-refs)
Requirements: [RQCTX](../specs/README.md#rqctx-correlation-context-refs)
Implementation: Master accepted decision D56 (Gul repository `irootkernel/gul`, `docs/aquarium-interfaces/README.md`, "Aquarium interface set v1", Rev 1.7.0, commit `148b86b0a2049e9e1ed99249b019032962f3218a`) on 2026-12-21, and Initiative CO's `CTXRF` Execution Envelope approval on 2026-12-21 approved the three Gaori-local decisions in sections 4, 5, and 6 below (no auto-computed Git refs, CLI child env preservation with MCP ambient strip, and narrow `ADR-0025`/`GAORI-REQ-RQDEV-003` capability amendment). `CTXRF-001` implemented the three inputs, validation, merge rule, storage, and MCP isolation in source; `CTXRF-002` delivered `runs list --context-ref` (with cursor binding), `context_refs` and bounded `run_ref` surfacing in `runs show` and `runs list`, linked-worktree isolation verification, `"capabilities": ["context_refs"]` in `version --json` and `--version --json`, synchronized documentation/skills, and complete `RQCTX` traceability in source. See the [requirements-to-test matrix](../requirements-test-matrix.md).

### Context

Out-of-process observers (such as Gul under Interface Set v1 I5, decisions D4, D5, D10–D13, D25, D31, and D56) need to correlate Gaori runs with the session, task, or other work units that triggered them without coupling Gaori to any external tool, orchestrator, or workflow ledger. [ADR-0001](#adr-0001-gaori-remains-standalone-for-v01), [ADR-0002](#adr-0002-command-exit-status-is-authoritative), [ADR-0003](#adr-0003-preserve-raw-logs-and-write-compact-summaries), [ADR-0005](#adr-0005-status-json-is-the-watcher-boundary), [ADR-0024](#adr-0024-live-running-marker-and-attempt-bound-atomic-publication), and [ADR-0025](#adr-0025-cli-observation-profile-and-enveloped-read-only-json) govern standalone boundaries, authoritative exit status, redaction, watcher stability, running markers, and CLI observation.

This ADR narrowly amends [ADR-0025](#adr-0025-cli-observation-profile-and-enveloped-read-only-json) and [`GAORI-REQ-RQDEV-003`](../specs/README.md#rqdev-runtime-version-identity-and-retired-development-producer) solely to include the additive root key `"capabilities": ["context_refs"]` in `gaori version --json` and `gaori --version --json` (activated in `CTXRF-002` alongside `runs list --context-ref`). All other watcher, redaction, containment, and MCP contracts stay in force.

### Decision

#### 1. Grammar, `AQUARIUM_CONTEXT` serialization, and canonical `aq:gaori:run` encoding

- **Reference grammar (§7.1)**: every context ref MUST satisfy `^aq:[a-z][a-z0-9]{0,31}:[a-z][a-z0-9-]{0,31}:[A-Za-z0-9][A-Za-z0-9._-]{0,186}$` and `len(ref) <= 256` UTF-8 bytes (`safety.MaxContextRefBytes = 256`, `safety.MaxContextRefNativeIDBytes = 187`). Gaori validates grammar, charset, and bounds only and never interprets, resolves, or dereferences foreign refs. Refs never contain secrets; Gaori does not scan refs for secret content—the §7.1 grammar, 256-byte bound, and configured redaction-collision check are the guard.
- **Ambient variable (`AQUARIUM_CONTEXT`)**: serialized as a UTF-8 JSON object `{"v":1,"refs":[...]}` with raw byte length `<= 4096` (`safety.MaxAmbientContextBytes = 4096`) and valid UTF-8 verified before JSON parsing. Parsing rejects trailing data, requires strict JSON integer `v == 1` (rejecting floats such as `1.0`, strings such as `"1"`, other numbers, booleans, or missing `v`), requires a non-null JSON array `refs` (`[]` allowed), and ignores unknown top-level keys. Gaori reads no tool-specific environment variables (such as `DOLGORAE_*`).
- **Canonical `aq:gaori:run` encoding**: standalone runs encode as `aq:gaori:run:<UTC-stamp>[-NNN]` (for example `aq:gaori:run:20261129T014755-001`) and scoped runs encode as `aq:gaori:run:scoped.<run-id>.<command-id>`. Ephemeral MCP invocation IDs and raw filesystem paths are never refs.
- **Merge rule and bounds (D10, D25)**: at most 16 refs per record (`safety.MaxContextRefs = 16`). Recorded refs place explicit refs first in caller-given order, then ambient refs in array order, deduplicated keeping first occurrence. Whole-variable ambient failures ignore the entire variable with one non-echoing stderr diagnostic (`warning: ignored invalid AQUARIUM_CONTEXT`). Per-element ambient failures (non-string, grammar/`>256B`, configured redaction collision) or unique ambient refs beyond the 16-ref cap are dropped individually with one non-echoing stderr diagnostic (`warning: dropped invalid, redacted, or excess ambient AQUARIUM_CONTEXT refs`); duplicates of already-kept refs are skipped silently without warning. An ambient issue never fails or alters a run or its authoritative exit code.

#### 2. Storage (`R4-21`, D56), invariant digests (D11), and byte-budget isolation

- **Storage locations**: store `context_refs` (`json:"context_refs,omitempty"`) ONLY in terminal `status.json` (outside the ten ordered `status_hash` inputs) and in `<command-id>.running.json` (preserved verbatim without redaction or sorting). `summary.json` does NOT carry `context_refs`, so `summary.json` and `summary_sha256` remain 100% byte-for-byte invariant across runs that differ only in `context_refs`.
- **Invariant integrity and identity digests**: `context_refs` NEVER enter and MUST leave strictly equal:
  1. `status_hash`
  2. `summary_sha256`
  3. `raw_log_sha256`
  4. failure `signature` (and `failure_signatures` hashes)
  5. warning `signature` (and `warning_signatures` hashes)
  6. `excerpt_sha256`
  7. insights sample identity (and all `runs stats` / `runs estimate` calculations)
  (The I4 `source.revision` hash over emitted `runs show` / `runs list` response bytes remains a read-snapshot change marker per [ADR-0025](#adr-0025-cli-observation-profile-and-enveloped-read-only-json), not an artifact integrity or identity digest.)
- **Fixed additive byte allowance**: define `safety.MaxContextRefsBytes = 8 * 1024` (8 KiB) above `safety.MaxSummaryBytes` (64 KiB), giving `safety.MaxStatusBytes = 72 KiB` for `status.json` and `safety.MaxRunningMarkerBytes = 72 KiB` for `<command-id>.running.json` read and write bounds. `summary.json`, `summary.md`, and `BoundSummaryEvidence` remain strictly at `safety.MaxSummaryBytes` (64 KiB) so correlation refs never displace failure or warning evidence.

#### 3. Self-ref omission for `--output-dir` and oversized scoped IDs (`R1-27`, `R4-18`, D4, D56)

- Omit Gaori's own `aq:gaori:run` self ref for caller-selected `--output-dir` runs (D4) and for any `scoped.<run-id>.<command-id>` whose `<native-id>` exceeds §7.1's 187-byte limit (`R1-27`/`R4-18`).
- `artifacts.SelfRunRef(nativeID)` returns `("aq:gaori:run:"+nativeID, true)` only when `len(nativeID) <= 187` and the resulting ref satisfies §7.1 grammar; otherwise it returns `("", false)`.
- `runs list` and `runs show` surface `"run_ref": "aq:gaori:run:<native-id>"` (`omitempty`) when `artifacts.SelfRunRef(nativeID)` succeeds, and omit `run_ref` when `<native-id>` exceeds 187 bytes (and `--output-dir` runs are never listed or shown by run-addressed reads per D4). Existing execution, native `runs list` and `runs show` observation (using full `native_id` without truncation), and caller-supplied `context_refs` remain intact.
- A `run_ref` is unique per worktree only; observers key a run by worktree plus `run_ref` and use any project ref for grouping only. A scoped ref names a rerunnable slot while `attempt_id` tells attempts apart.

#### 4. Optional Git project and worktree refs (§7.3)

- `aq:git:repo:<sha256>` and `aq:git:worktree:<sha256>` are optional per Interface Set §7.3. Gaori does NOT auto-compute or auto-inject them, keeping Gaori standalone while Gul computes them from `--repo`. Any valid caller-supplied `aq:git:repo:*` or `aq:git:worktree:*` ref is preserved verbatim.

#### 5. Child command environment and MCP isolation (§7.4, D13)

- Short-lived CLI `gaori run` reads `AQUARIUM_CONTEXT` and leaves `AQUARIUM_CONTEXT` in place in the spawned child command's environment (§7.4), leaving child execution inputs unchanged.
- `gaori mcp` NEVER reads `AQUARIUM_CONTEXT`, provides no server-level default ref option, accepts refs only via per-start `context_refs` on `start_configured_run` and `start_ad_hoc_run`, and strips `AQUARIUM_CONTEXT` from every spawned child command and Git provenance probe environment without mutating global server process state (D13).

#### 6. Narrow amendment to `ADR-0025` and `GAORI-REQ-RQDEV-003`

- Include the additive root key `"capabilities": ["context_refs"]` in `gaori version --json` and `gaori --version --json` (kept absent during `CTXRF-001` and activated in `CTXRF-002` when `runs list --context-ref` and read surfacing shipped).

#### 7. Explicit CLI and read boundary rules

- **Explicit inputs (`run`, `summarize`, MCP start tools)**: reject malformed syntax, `>256` bytes, `>16` explicit refs (pre-dedup), or configured redaction collision (`redactor.Apply(ref) != ref`) fail-closed with exit `2` (`ExitCodeConfigError`) and a non-echoing error message BEFORE command execution or artifact creation. On MCP start tools (`start_configured_run`, `start_ad_hoc_run`), syntax, byte-bound, and `<=16` count checks reject synchronously before invocation allocation; configured redaction-collision checks run after config load before artifact path preparation or command execution, returning exit `2` in the invocation error snapshot.
- **`runs list --context-ref <ref>` (`CTXRF-002`)**: config-free (validates §7.1 grammar and 256-byte limit only, without loading config or a redactor) and single-flag (reject repeated `--context-ref` with exit `2`, `invalid_arguments`).
- **On-disk read integrity**: malformed or over-cap (`>16` entries) `context_refs` in `status.json` or `.running.json` fail closed on read as `artifact_integrity_error` (exit `3`); legacy artifacts with absent or empty `context_refs` remain readable without backfill.
- **Unchanged MCP `list_runs`**: MCP `list_runs` keeps its standalone-only flat schema and adds no `context_refs` filter.

### Consequences

- Cross-tool observers can attribute runs without adding external tool dependencies, daemons, or workflow state to Gaori.
- `summary.json`, `summary_sha256`, `status_hash`, signatures, `excerpt_sha256`, and insights calculations stay byte- and value-invariant across attribution changes, and evidence budgets stay isolated at 64 KiB.
- Long-lived `gaori mcp` sessions cannot leak stale ambient context into artifacts or child processes.

## ADR-0027: Scoped excerpt namespacing, resilient insights sampling, and extended operator cleanup

Status: Accepted
Date: 2026-12-27
Delivery: [WFFIX](../roadmap/README.md#wffix-self-inflicted-workflow-defect-fixes-and-repository-hygiene)
Requirements: [`GAORI-REQ-RQART-008`](../specs/README.md#rqart-artifact-outputs), [`GAORI-REQ-RQINS-008`](../specs/README.md#rqins-run-status-and-timing-insights), [`GAORI-REQ-RQCLE-006`](../specs/README.md#rqcle-operator-directed-evidence-cleanup)
Implementation: Master accepted these design decisions on 2026-12-27 for Sync Window 1 (`M-04A`, targeting consolidated release `v0.2.1` ahead of `Aquarium v0.1.25`). Delivered and verified in source across `WFFIX-001` through `WFFIX-005`, whole-epic validation, and Master-accepted closeout with synchronized runtime documentation and requirement traceability in [`docs/specs/README.md`](../specs/README.md) and [`docs/requirements-test-matrix.md`](../requirements-test-matrix.md) (source delivery only, not a release, installation, or runtime activation).

### Context

Architectural audit of Gaori at `a34bd89` identified three self-inflicted P0 functional defects introduced by overly rigid path sharing and fail-closed checks, alongside repository worktree hygiene and unreleased-changelog drift:

1. **Scoped `--run-id` excerpt collisions**: Under `--run-id <id>`, top-level artifacts are command-namespaced (`<command-id>.raw.log`, `<command-id>.summary.json`, `<command-id>.status.json`), whereas `prepareExcerpts` writes `excerpts/<failure-id>.log` (`excerpts/F001.log`) without `<command-id>`. Running two failing commands under one `--run-id` overwrites `excerpts/F001.log` and causes `gaori excerpt scoped.<id>.<first-cmd> F001` to fail closed with `artifact_integrity_error` (exit `3`) under [ADR-0025](#adr-0025-cli-observation-profile-and-enveloped-read-only-json).
2. **`insights` (`runs stats` / `runs estimate` and MCP `get_command_stats` / `estimate_run`) bricking**: Running `gaori summarize path/to/unit.raw.log` writes a standalone `unit.status.json` (`duration_ms: null`) and `unit.summary.json` (`command_argv: []`, zero timestamps), causing `insights.LoadCommandStats` to abort the entire historical scan with exit `3`. In addition, `validateSummary` enforces exact millisecond equality between RFC3339 wall-clock timestamps and monotonic `duration_ms` (breaking on a `1 ms` NTP or sleep skew), and a single malformed historical run JSON file aborts all insights across healthy runs.
3. **`gaori clean` blind spots and nested-symlink abort**: Under [ADR-0010](#adr-0010-cleanup-applies-only-explicit-operator-retention-policy) and [ADR-0024](#adr-0024-live-running-marker-and-attempt-bound-atomic-publication), `gaori clean` provides no opt-in selector to remove unlocked crashed/`abandoned` standalone runs, offers no `--scope` or `--run-id` surface to clean `.gaori/runs/scoped/`, and aborts the entire cleanup before removing any directory if any candidate contains a single nested symlink or special file.

Because `Aquarium v0.1.25` (Sync Window 1) consumes Gaori's existing 10 session-local MCP tools and nine I4 CLI observation schemas, `WFFIX` must resolve these P0 defects cleanly without altering MCP tool availability, `version --json` handshake schemas, `status_hash` inputs, or Wave 4A (`v0.3.0`) architecture boundaries.

### Decision

#### 1. Flat command-prefixed scoped excerpts (`excerpts/<command-id>-<failure-id>.log`) and zero-shim legacy readback (`WFFIX-002`)

- When `--run-id <id>` is supplied (`req.RunID != ""`), format per-failure excerpt filenames as `excerpts/<command-id>-<failure-id>.log` using the **unredacted literal `metadata.CommandID`** (captured before `redactSummary` and already validated against `^[A-Za-z0-9][A-Za-z0-9_-]*$`, matching `<command-id>.summary.json` and `<command-id>.status.json` under [ADR-0003](#adr-0003-preserve-raw-logs-and-write-compact-summaries)).
- Standalone and `--output-dir` runs (`req.RunID == ""`) allocate a dedicated directory per invocation and continue writing `excerpts/<failure-id>.log`.
- Because extractor failure IDs match `^F[0-9]{3,}$` (containing zero hyphens), `<command-id>-<failure-id>.log` splits unambiguously at the final `-` even when `<command-id>` itself contains hyphens or underscores, requires zero extra directory creation per command, and keeps atomic hidden-temp publication (`.<command-id>-<failure-id>.log.tmp-<rand>`) inside `excerpts/`.
- Tighten the CLI validator `isSafeExcerptReference` (`internal/cli/cli.go`, used by `writeExcerpts`, `excerpt --summary`, and MCP `get_excerpt`) to enforce flat single-segment filenames under `excerpts/` (`strings.CutPrefix(reference, "excerpts/")`, `fs.ValidPath(name)`, `name != "."`, `!strings.ContainsAny(name, "/\\:")`), while keeping `ObservedRun.readExcerptFile` (`internal/artifacts/observation.go`) on its existing `os.Root`-contained relative path validation; bind `writeExcerpts` directly to `failure.Excerpt` after validating `failure.ID` and `isSafeExcerptReference(failure.Excerpt)` so on-disk paths and `summary.json` references share one source of truth.
- Both `ObservedRun.ReadExcerpt` (`gaori excerpt <native-id> <failure-id>`) and `excerptFromSummary` (`gaori excerpt --summary <path> <failure-id>`) continue resolving the relative `failure.Excerpt` locator stored in `summary.json` inside `excerpts/` so pre-`v0.2.1` scoped summaries recording `"excerpt": "excerpts/F001.log"` remain readable with zero compatibility branch. Consistent with [ADR-0025](#adr-0025-cli-observation-profile-and-enveloped-read-only-json), `excerpt_sha256` authentication (and `artifact_integrity_error` exit `3` on actual file tampering or legacy `excerpts/F001.log` cross-command collisions) remains specific to verified run-addressed reads (`ObservedRun.ReadExcerpt`), while local `excerpt --summary` keeps its existing path-containment read behavior unchanged.

#### 2. Resilient `insights` standalone directory scanning (`WFFIX-003`)

- `insights.LoadCommandStats` scans `.gaori/runs/standalone/` directly newest-first by validated UTC directory name—leaving `artifacts.ListStandalone` and MCP `list_runs` untouched so MCP `list_runs` retains its existing fail-closed listing contract and Wave 4A (`v0.3.0`) scanner unification is not pulled forward.
- Directory-level triage and `SkippedRuns` accounting:
  - Top-level symlink or non-directory entries under `.gaori/runs/standalone/` fail closed immediately with artifact exit `3` (`artifact_integrity_error`).
  - Unrecognized standalone directory names (not valid UTC timestamps) increment `SkippedRuns`.
  - Inside a valid UTC standalone directory, check `<commandID>.status.json` first: if `<commandID>.status.json` is absent but at least one other valid `*.status.json` filename is present (another command's run, e.g., `lint.status.json`), **ignore the directory without parsing it and without incrementing `SkippedRuns`** so unrelated broken or summarized commands never pollute or abort the queried command's stats; if zero valid `*.status.json` filenames exist (incomplete directory), increment `SkippedRuns` (preserving existing `ListStandalone` parity).
- When `<commandID>.status.json` is present:
  - Cleanly skip non-execution `summarize` runs (`(status.Schema == "gaori-status.v1" && status.DurationMS == nil)` or `len(summary.CommandArgv) == 0 && summary.StartedAt.IsZero() && summary.EndedAt.IsZero() && summary.DurationMS == 0`) by incrementing `SkippedRuns`.
  - Remove the wall-clock vs. monotonic equality trap (`summary.EndedAt.Sub(summary.StartedAt).Milliseconds() != summary.DurationMS`) from `validateSummary`; require `summary.DurationMS >= 0 && !summary.EndedAt.Before(summary.StartedAt)` (plus `*status.DurationMS == summary.DurationMS` whenever `status.DurationMS != nil`).
  - Distinguish **containment / file-type safety** from **per-run regular-file JSON corruption**:
    - Symlinks, non-regular status or summary files, and paths escaping the repository/run boundary continue to **fail closed immediately with artifact exit `3`** (`artifact_integrity_error`), preserving `GAORI-REQ-RQHAR-001`.
    - Individual historical run directories whose regular, contained `<command-id>.status.json` or `<command-id>.summary.json` is missing, truncated, syntactically malformed, or digest/metadata-inconsistent (including the 17 regular-file inconsistency cases previously asserting exit `3` in `TestLoadCommandStatsFailsClosedOnInconsistentEvidenceWithoutRawLog`) increment `SkippedRuns` and are skipped with **zero `stderr` output** on exit-`0` reads so CLI I4 JSON envelopes (`gaori.runs-stats/v1`, `gaori.runs-estimate/v1`) and MCP `get_command_stats` / `estimate_run` stay non-reflective and usable across remaining healthy history.

#### 3. Extended `gaori clean` with `--scope`, `--run-id`, `--include-incomplete`, live flock protection, and nested-symlink removal (`WFFIX-004`)

- Extend `gaori clean` with:
  - `--scope standalone|scoped|all` (default `standalone`), mirroring `runs list` scope vocabulary and registering `"scope"` in `commandOptionNeedsValue` so position-independent global options remain intact.
  - Global/command `--run-id <id>`, permitted only when `--scope` is explicitly `scoped` or `all` (failing closed with config exit `2` on default/`standalone` scope or invalid identifier syntax via `safety.ValidateArtifactIdentifier("run id", runID)`, matching `runs list`).
  - **Deletion and counting unit**: One run unit is one run directory—`.gaori/runs/standalone/<UTC-stamp>/` for standalone and the full `.gaori/runs/scoped/<run-id>/` directory (removing `artifacts/test/` and leaving no empty parent shell) for scoped. A missing `.gaori/runs/scoped/` tree or missing targeted `.gaori/runs/scoped/<run-id>/` contributes zero scoped counts (exit `0`, never an error) without suppressing standalone cleanup under `--scope all`; mirroring `runs list`, `--run-id <id>` restricts only the scoped portion when combined with `--scope all` (evaluating standalone runs normally). Unrecognized directory names under `.gaori/runs/scoped/` increment `SkippedRuns`.
  - Age selector boundary: `--scope standalone` continues requiring exactly one of `--older-than <Nd>` (derived strictly from the validated UTC standalone directory name, never filesystem `mtime`) or `--all`. Because scoped run directories use opaque `<run-id>` names rather than UTC timestamps, `--scope scoped` and `--scope all` require `--all` and reject `--older-than <Nd>` with config exit `2`.
  - **Completed vs. mixed incomplete/`abandoned` classification (`ADR-0024` aligned)**: Inspect valid state slots (`<cmd>.status.json` and `<cmd>.running.json`) inside `<runDir>` (standalone) or `<runDir>/artifacts/test` (scoped). A candidate directory is **completed** iff it contains at least one valid `<cmd>.status.json` **and every** present `<cmd>.running.json` is terminal-superseded (`status.AttemptID != "" && status.AttemptID == marker.AttemptID`, matching `observationIsTerminal`). Otherwise—including zero `*.status.json`, missing `artifacts/test/`, mixed scoped directories (e.g., `unit.status.json` alongside unlocked `lint.running.json`), or reruns leaving an unlocked/unparseable newer `running.json` alongside an older `status.json`—the directory is classified as **incomplete/`abandoned`**: skipped by default (`SkippedRuns++`, preserving 1:1 parity between `runs list` and `skills/use-gaori/references/retention.md`'s pre-run `clean --all --dry-run` advisory) and eligible only when explicit `--include-incomplete` (combinable with `--all` or standalone `--older-than <Nd>`) is passed.
- **Live-run protection within command-start snapshot inspection (`*.running.json` vs. `.*.running.lock`)**: Before selecting *any* standalone or scoped candidate directory (regardless of whether `--include-incomplete` is set or an earlier attempt's `status.json` exists):
  - Probe every top-level `<cmd>.running.json` with non-blocking `LOCK_SH|LOCK_NB` (immediately unlocking if acquired). Protect and skip (`SkippedRuns++`) on **`advisoryLockContended`** (`running`) **or** on **`advisoryLockUnsupported`** (`ENOTSUP`/`ENOLCK`/non-Unix) whenever the marker is **non-terminal** (no matching `<cmd>.status.json` with equal non-empty `attempt_id`, or unreadable/malformed marker/status JSON preventing terminal proof).
  - In scoped slot directories (`.gaori/runs/scoped/<run-id>/artifacts/test/`), also probe every existing `.<cmd>.running.lock` with `LOCK_SH|LOCK_NB` **strictly for `advisoryLockContended`** (protecting in-flight fixed-slot `summarize` runs, which write no `.running.json`, and pre-marker `run` windows). Because [ADR-0024](#adr-0024-live-running-marker-and-attempt-bound-atomic-publication) never unlinks `.*.running.lock` after completion, `advisoryLockUnsupported` on `.*.running.lock` alone MUST NOT block cleanup on non-Unix or network filesystems when no non-terminal `*.running.json` exists.
  - **Concurrency boundary**: Matching [ADR-0010](#adr-0010-cleanup-applies-only-explicit-operator-retention-policy) (`GAORI-REQ-RQCLE-003` command-start snapshot) and [ADR-0024](#adr-0024-live-running-marker-and-attempt-bound-atomic-publication) (per-slot writer locks without a daemon or directory-wide coordinator), `clean` protects every run observed as live or `unknown`-locked during inspection without introducing a cross-process directory-wide writer lock across `run`/`summarize`; operators must not concurrently start a brand-new invocation inside the exact `--run-id` directory being deleted.
- **Safe non-blocking probing and top-level vs. nested symlink handling**:
  - Keep failing closed with artifact exit `3` if `.gaori` escapes `repoRoot`, a top-level run entry under `.gaori/runs/standalone/` or `.gaori/runs/scoped/` is a symlink or non-directory, a scoped candidate's `artifacts` or `artifacts/test` structural directory is a symlink or non-directory (entered via `openObservationDir`), or a top-level state file (`*.status.json`, `*.running.json`, `.*.running.lock`) is itself a symlink or non-regular file (opened via `openObservationFile`: `os.Root` + `Lstat` + `O_RDONLY|syscall.O_NONBLOCK` + `fstat` regular check + `os.SameFile` so a substituted FIFO never blocks cleanup).
  - Inside a verified owned candidate directory, non-state nested symlinks, FIFOs, and sockets (e.g., under `excerpts/` or subdirectories) are never opened, contribute `0` regular bytes, do not abort preflight, and are safely unlinked by `safety.RemoveAllWithin` (`os.Root.RemoveAll`) without following symlinks or touching external targets.
- **Wire and human output stability**: Preserve `CleanupResult`'s exact six JSON fields (`dry_run`, `selected_runs`, `selected_bytes`, `removed_runs`, `removed_bytes`, `skipped_runs`) and default `--scope standalone` human output (`Would remove`/`Removed %d standalone run(s) (%d bytes); skipped %d run(s).`). Emit `... %d scoped run(s) ...` for `--scope scoped` and `... %d run(s) ...` for `--scope all`.

#### 4. Worktree hygiene and Sync Window 1 `v0.2.1` release consolidation (`WFFIX-001`)

- Purge leftover local ignored `internal/.omc/` and `internal/cli/.omc/` directories from Go package trees; harden `.gitignore` by making recursive `.omc/` ignoring explicit (`**/.omc/`, replacing `.omc/` which already matches nested paths) and adding `/config.yaml` (Root Kernel ecosystem standard repo-local gitignored isolation config paired with tracked `config.template.yaml`) and `/release/` (`aquarium-test-contract/v2` `RELEASE_DIR ?= release` staging directory); align `AGENTS.md` with the ten tracked Procedure v3 and Execution Group v1 files under `.podway/procedures/`.
- Consolidate the untagged `## v0.2.0 - Unreleased` and `## v0.1.21 - Unreleased` sections in `CHANGELOG.md` into a single `## v0.2.1 - Unreleased` section matching Sync Window 1's single-release plan, while keeping binary default version declarations at `0.1.20` until `M-04B` `$aquarium:release-handler` tags `v0.2.1` and leaving `AWAIT-007` deferred under downstream `Aquarium` ownership.

### Consequences

- Multi-command `--run-id` workflows retain independently verifiable per-command failure excerpts without breaking legacy `excerpts/F001.log` summaries.
- `gaori summarize`, sub-millisecond NTP/sleep clock skew, and isolated corrupted run artifacts can no longer brick historical `runs stats` or `runs estimate`, while containment and symlink escapes still fail closed with exit `3`.
- Operators can safely clean scoped runs and crashed/abandoned standalone runs without `rm -rf`, nested symlinks inside old run directories no longer wedge cleanup, and live running processes remain protected by advisory locks.
- Narrowly amends [ADR-0010](#adr-0010-cleanup-applies-only-explicit-operator-retention-policy), [ADR-0020](#adr-0020-artifact-derived-executable-calculations-power-run-status-insights), [ADR-0024](#adr-0024-live-running-marker-and-attempt-bound-atomic-publication), and [ADR-0025](#adr-0025-cli-observation-profile-and-enveloped-read-only-json) as each `WFFIX` task lands, while preserving all 10 MCP tools, all nine I4 `read_schemas`, and all ten `status_hash` inputs for `Aquarium v0.1.25`.

## Future ADR candidates

- CI integration surface.
