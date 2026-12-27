# Gaori Requirement Specs

Status: Current source-tree requirements through `RSTAT`, retirement of the Aquarium development producer, `LOMEM`, `FLOG`, `LIVEM` (`LIVEM-001` through `LIVEM-003`), `OBSRV` (`OBSRV-001` through `OBSRV-007`), `CTXRF` (`CTXRF-001` through `CTXRF-002`), `WFFIX-002` (`GAORI-REQ-RQART-008`), and `WFFIX-003` (`GAORI-REQ-RQINS-008`), plus planned unchecked `WFFIX-004` (`GAORI-REQ-RQCLE-006`) under accepted `ADR-0027`; `RQMEM-001` through `RQMEM-010` are implemented and verified, with FLOG-009 updates to their analysis-memory and extraction-window clauses; `RQLOG-009` through `RQLOG-014` are implemented and verified (run/summarize complete analysis by FLOG-009, complete parser detection by FLOG-010, complete authoring inputs and their regular-file guards by FLOG-011, integrated verification and the resource smoke by FLOG-012) as the completed FLOG epic; under accepted `ADR-0024`, `RQLIV-001` through `RQLIV-007` are implemented and verified in source (`RQLIV-001`/`002` by `LIVEM-002`, `RQLIV-003`–`007` by `LIVEM-003`). Under accepted `ADR-0025`, `RQOBS-001` through `RQOBS-009` are complete in source, with named traceability and MCP parity verified in `OBSRV-007`. Under accepted `ADR-0026`, `RQCTX-001` through `RQCTX-006` are implemented and verified in source (`CTXRF-001` and `CTXRF-002`). Under accepted `ADR-0027`, `GAORI-REQ-RQART-008` (`WFFIX-002`) and `GAORI-REQ-RQINS-008` (`WFFIX-003`) are implemented and verified in source, while `GAORI-REQ-RQCLE-006` (`WFFIX-004`) is planned and remains unchecked until implemented and mapped in `docs/requirements-test-matrix.md`.
Scope: Gaori v0.1 standalone baseline, post-baseline hardening, portable project configuration, CLI usability, verified rule proposals, operator-directed cleanup, session-local STDIO MCP execution with terminal awaiting, long-running await guidance, the completed parser catalog plus Dart/Patrol extraction contract, implemented run-status and timing insights, adopted bounded-memory log processing, complete raw-log analysis, atomic ordered publication with per-attempt `attempt_id`, live running marker with fixed-slot serialization, the CLI observation profile, correlation context refs (`CTXRF`), and planned Sync Window 1 workflow defect fixes (`WFFIX`)
Source context: deterministic Gaori v0.1 CLI, evidence, and attached MCP behavior.

## Requirement status legend

- `[ ]` Not started
- `[~]` In progress; the roadmap owns status and its linked dossier owns delivery details
- `[x]` Complete
- `Blocked` means external decision or missing dependency prevents implementation.

Implementation note: the original v0.1 roadmap and the recorded `RQHAR` hardening requirements are implemented. A checked requirement means that specific behavior is implemented and mapped to evidence; an unchecked requirement is planned and must not be read as current binary behavior. See the [integration guide](../integration-guide.md) for the current capability matrix and explicit v0.1 boundaries. Accepted work is recorded in the [roadmap](../roadmap/README.md), active dossiers and future epic candidates in the [todo index](../todo/README.md), and small postponed findings in [deferred feedback](../deferred-feedback/README.md). The implemented [long-running await guidance](../long-running-await-guidance.md) and durable [Aquarium parser handoff](../handoffs/aquarium-test-framework-parser.md) retain their narrower authorities.

## RQCLI: Command-line interface

- [x] `GAORI-REQ-RQCLI-001` Provide a standalone CLI binary named `gaori`.
- [x] `GAORI-REQ-RQCLI-002` Support configured command execution with `gaori run <command-id>`.
- [x] `GAORI-REQ-RQCLI-003` Support ad-hoc command execution with repeatable tags using `gaori run --tag <tag> [--tag <tag> ...] -- <command...>`.
- [x] `GAORI-REQ-RQCLI-004` Support raw-log summarization with one optional implemented parser and optional repeatable tags using `gaori summarize [--parser <label>] [--tag <tag> ...] <raw-log>`, defaulting the parser to `generic` and rejecting invalid parser selection before artifact creation.
- [x] `GAORI-REQ-RQCLI-005` Support verified run-addressed retrieval with `gaori excerpt [--attempt-id <uuid>] <native-id> <failure-id>` and retain the local `gaori excerpt --summary <summary-path> <failure-id>` form for local use. Both forms emit `gaori.excerpt/v1` with `--json`. The summary-addressed form reads a bounded regular summary and retains its `content`, `excerpt_path`, and `failure_id` inside `data`. See [ADR-0025](../architecture-decision-records/README.md#adr-0025-cli-observation-profile-and-enveloped-read-only-json).
- [x] `GAORI-REQ-RQCLI-006` Return process-compatible exit codes: successful test commands exit `0`, failed test commands return the underlying non-zero exit code when possible, and Gaori internal errors use distinct documented codes.
- [x] `GAORI-REQ-RQCLI-007` Allow a tagged ad-hoc run to select one implemented parser explicitly with `gaori run --parser <label> --tag <tag> [--tag <tag> ...] -- <command...>`; default omitted parser selection to `generic`, reject invalid selection or configured-command overrides before execution or artifact creation, and preserve the child argv after `--` unchanged.
- [x] `GAORI-REQ-RQCLI-008` Provide successful plain-text help for the root command, every primary command, the rules command, and every rules subcommand through `help`, `-h`, and `--help`, without consuming child arguments after the ad-hoc `--` boundary.
- [x] `GAORI-REQ-RQCLI-009` Expose unambiguous `summary_markdown`, `summary_json`, and `extractor_status` fields in run and summarize console JSON while retaining `summary` and `extractor` as compatibility aliases and leaving artifact and watcher schemas unchanged.
- [x] `GAORI-REQ-RQCLI-010` Provide `gaori config check` as a side-effect-free human and JSON preflight for the selected schema-v2 config and every stored project rule, without executing commands, resolving executables, or creating runtime artifacts.
  - Emit `gaori.config-check/v1` JSON with integer `data.schema_version`. Distinguish missing default config (`config_not_found`), missing explicit config (`config_path_not_found`), and invalid config or stored rules (`config_invalid`). Declare `--config` and `--sample` local-only under [ADR-0025](../architecture-decision-records/README.md#adr-0025-cli-observation-profile-and-enveloped-read-only-json).
- [x] `GAORI-REQ-RQCLI-011` Accept global options before or after subcommands and operands while preserving command-option values, allowing `rules search -- <query>` to escape global-option names as literal queries, and passing every argument after an ad-hoc `--` boundary to the child unchanged.
- [x] `GAORI-REQ-RQCLI-012` Allow tagged ad-hoc runs to select one `--timeout-sec` value from 1 through 86400 before the explicit child boundary, default to 600 seconds, reject configured-run use before side effects, and preserve child-side timeout arguments.
- [x] `GAORI-REQ-RQCLI-013` Provide a read-only inventory of completed standalone evidence and explicitly selected scoped evidence using bounded status and optional liveness marker reads. Apply standalone recognition and completeness rules shared with cleanup. Accept `--scope standalone|scoped|all`, `--include-running`, repeatable `--tag`, one `--status`, and `--run-id` only with explicit scoped or all scope. Report skipped runs and fail closed on unsafe or unreadable evidence. List without executing commands, opening raw logs, or creating artifacts.
  - Use `gaori.runs-list/v1` for JSON. Page both renderers with a default of 20 and a range from 1 to 50. Validate the selectors and optional `--cursor` before scanning, and reject limits outside the range with exit `2`. See [ADR-0025](../architecture-decision-records/README.md#adr-0025-cli-observation-profile-and-enveloped-read-only-json) for keyset ordering, cursor, and revision rules.
- [x] `GAORI-REQ-RQCLI-014` Provide side-effect-free parser discovery through `gaori parsers list` and `gaori parsers detect <raw-log>`, where `list` enumerates every available parser label in ascending order and `detect` reports, per label, the candidate failure count and that label's own summary-heuristic verdict for one caller-named raw log in a deterministic order that never names a recommended label, accepting only the `--repo` and `--json` global options, exiting `0` even when no label reports a candidate, and creating no artifacts.
  - Emit `gaori.parsers-list/v1` for target-less `parsers list` and `gaori.parsers-detect/v1` for repo-targeted, local-only `parsers detect`. See [ADR-0025](../architecture-decision-records/README.md#adr-0025-cli-observation-profile-and-enveloped-read-only-json).
- [x] `GAORI-REQ-RQCLI-015` Provide a target-less, read-only parser catalog that requires `--json`. Emit `gaori.parsers-catalog/v1` with `data.schema_version` equal to `gaori-parser-catalog.v1`. Accept only the read-only `--repo` and `--json` global options. Use the parser registry without loading project configuration, executing or resolving a command, selecting a parser, creating an artifact, or performing a network request. See [ADR-0025](../architecture-decision-records/README.md#adr-0025-cli-observation-profile-and-enveloped-read-only-json).

## RQDEV: Runtime version identity and retired development producer

The aquarium-dev source producer was retired on 2026-11-04. `AQDEV-001` remains a historical delivery record; retirement does not imply host detachment or downstream acceptance.

- Retired `GAORI-REQ-RQDEV-001`: the Aquarium v1 executable description Make target is no longer supported.
- Retired `GAORI-REQ-RQDEV-002`: the Aquarium committed-source build target and artifact manifest are no longer supported.
- [x] `GAORI-REQ-RQDEV-003` Prefix the version with exactly one `v` in `gaori version`, `gaori --version`, and JSON version output. Emit exactly `name`, `version`, `capabilities`, `read_schemas`, and `errors` in both JSON version forms, with `"capabilities": ["context_refs"]` under the narrow [ADR-0026](../architecture-decision-records/README.md#adr-0026-correlation-context-refs-as-opaque-attribution-hints) amendment (activated in `CTXRF-002`). Advertise the nine closed entries by command in `read_schemas` and the complete 14-entry error table sorted by `code` under [ADR-0025](../architecture-decision-records/README.md#adr-0025-cli-observation-profile-and-enveloped-read-only-json). Retain the existing plain-text, toolchain script, and internal and MCP version behavior.

## RQCFG: Project configuration

- [x] `GAORI-REQ-RQCFG-001` Read default project config from `.gaori/tester.yaml`; allow parent projects to commit portable config while keeping runtime and machine-specific `.gaori/` state ignored.
- [x] `GAORI-REQ-RQCFG-002` Allow explicit config override with a CLI flag.
- [x] `GAORI-REQ-RQCFG-003` Define schema-v2 command entries with `command` argv arrays, non-empty `tags`, `parser`, and `timeout_sec`.
- [x] `GAORI-REQ-RQCFG-004` Define noise filters that remove low-value lines from summaries without removing raw-log content.
- [x] `GAORI-REQ-RQCFG-005` Define redaction rules that apply to summary, status, and excerpt outputs.
- [x] `GAORI-REQ-RQCFG-006` Validate config before execution and fail closed on unsupported schema versions, invalid command IDs, missing or unsafe tags, unsafe timeout values, malformed redaction rules, unsupported parser labels, or invalid rule files.
- [x] `GAORI-REQ-RQCFG-007` Surface deterministic config-check metadata containing the selected config path, schema version, safe sorted command metadata, and active/disabled rule counts while omitting argv and redaction definitions.

## RQRUN: Deterministic command runner

- [x] `GAORI-REQ-RQRUN-001` Execute configured and ad-hoc commands in the target repository working directory.
- [x] `GAORI-REQ-RQRUN-002` Capture stdout and stderr while preserving ordering when possible.
- [x] `GAORI-REQ-RQRUN-003` Preserve raw logs exactly as observed before summary noise filtering.
- [x] `GAORI-REQ-RQRUN-004` Record exit code, start time, end time, duration, command argv, command ID, canonical tags, and parser.
- [x] `GAORI-REQ-RQRUN-005` Enforce per-command timeout and report `timed_out` status without claiming pass.
- [x] `GAORI-REQ-RQRUN-006` Handle interrupted/killed runs with explicit status and partial raw-log preservation.
- [x] `GAORI-REQ-RQRUN-007` Apply the validated ad-hoc timeout through the existing `timed_out`, exit `124`, and partial raw-evidence contract without changing configured command timeouts.

## RQART: Artifact outputs

- [x] `GAORI-REQ-RQART-001` Write raw log artifacts to `.gaori/runs/scoped/<run_id>/artifacts/test/<command-id>.raw.log` when a run ID is supplied.
- [x] `GAORI-REQ-RQART-002` Support standalone artifact output under `.gaori/` or a caller-specified output directory when `--run-id` is not supplied.
- [x] `GAORI-REQ-RQART-003` Write summary JSON with execution status, command ID, canonical tags, parser and argv metadata, raw-log path, raw-log SHA-256, extractor status, retained failure/warning counts, per-kind truncation indicators, failure spans, warning spans, and excerpt references.
- [x] `GAORI-REQ-RQART-004` Write summary Markdown for human review, including retained failure/warning counts and truncation state.
- [x] `GAORI-REQ-RQART-005` Write status JSON suitable for no-agent watchers.
- [x] `GAORI-REQ-RQART-006` Write failure excerpt files for bounded review without replaying full raw logs (standalone and `--output-dir` use `excerpts/<failure-id>.log`; scoped `--run-id` uses `excerpts/<command-id>-<failure-id>.log` per `GAORI-REQ-RQART-008`).
- [x] `GAORI-REQ-RQART-007` Keep all generated artifact paths stable and relative to the repository root where practical.
- [x] `GAORI-REQ-RQART-008` When `--run-id <id>` is supplied, namespace retained failure excerpt files as `excerpts/<command-id>-<failure-id>.log` using the unredacted literal validated `<command-id>` while keeping `excerpts/<failure-id>.log` for standalone and `--output-dir` runs, enforce flat single-segment `excerpts/<filename>` validation in the CLI validator `isSafeExcerptReference` (leaving `ObservedRun.readExcerptFile` on its existing `os.Root`-contained relative path check), bind excerpt writing directly to `failure.Excerpt`, and preserve zero-shim readback of legacy `excerpts/<failure-id>.log` summaries across run-addressed and local `--summary` reads—retaining `excerpt_sha256` authentication and `artifact_integrity_error` (exit `3`) on digest mismatches or legacy collisions specifically on verified run-addressed reads per `ADR-0025`, while preserving path-containment rejection across both readers ([ADR-0027](../architecture-decision-records/README.md#adr-0027-scoped-excerpt-namespacing-resilient-insights-sampling-and-extended-operator-cleanup), `WFFIX-002`).

## RQCLE: Operator-directed evidence cleanup

- [x] `GAORI-REQ-RQCLE-001` Provide `gaori clean` for explicit cleanup of completed standalone evidence under `.gaori/runs/standalone/` without deleting project config, rules, proposals, toolchain metadata, scoped runs, or caller-selected output directories.
- [x] `GAORI-REQ-RQCLE-002` Require exactly one cleanup selector, either `--older-than <Nd>` for a positive whole-day age or `--all`; fail closed with config exit code `2` when neither or both are supplied.
- [x] `GAORI-REQ-RQCLE-003` Select run age from the validated UTC standalone directory name rather than filesystem modification time, operate on a command-start snapshot, and skip incomplete or unrecognized entries.
- [x] `GAORI-REQ-RQCLE-004` Support a side-effect-free `--dry-run` and deterministic human and JSON result counts for selected, removed, and skipped runs and selected and removed regular-file bytes.
- [x] `GAORI-REQ-RQCLE-005` Fail closed with artifact exit code `3` before deletion when cleanup target validation detects a symlink, special file, containment violation, or unsafe path change.
- [ ] `GAORI-REQ-RQCLE-006` Extend `gaori clean` with `--scope standalone|scoped|all` (defaulting to `standalone`, counting and deleting one run directory per unit, accepting validated `--run-id <id>` only with explicit `scoped` or `all` scope where `--run-id` restricts only the scoped portion under `--scope all`, treating an absent `.gaori/runs/scoped/` tree or absent targeted `<run-id>` as zero scoped counts with exit `0` without suppressing standalone cleanup under `--scope all`, and requiring `--all` rather than `--older-than <Nd>` when `--scope` is `scoped` or `all`) and opt-in `--include-incomplete` for unlocked incomplete or `abandoned` run directories (classifying a directory as completed only when at least one valid `<cmd>.status.json` exists and every present `<cmd>.running.json` matches its `<cmd>.status.json`'s `attempt_id`), while protecting during command-start snapshot inspection (without adding a cross-process directory-wide writer lock per `ADR-0010` and `ADR-0024`) any directory holding a contended `LOCK_EX` lock on `*.running.json` or scoped `.*.running.lock`, or `advisoryLockUnsupported` on a non-terminal `*.running.json` marker (without blocking on `advisoryLockUnsupported` for `.*.running.lock` alone), opening scoped `artifacts/test` and top-level state files via `os.Root` non-blocking regular-file checks (exit `3` on symlink/non-regular structural or state paths), unlinking non-state nested symlinks and special files inside verified owned candidate directories safely via `os.Root.RemoveAll` without following symlinks, preserving the 6-field `CleanupResult` JSON contract and default standalone human wording, and emitting scope-accurate human wording for `scoped` and `all` ([ADR-0027](../architecture-decision-records/README.md#adr-0027-scoped-excerpt-namespacing-resilient-insights-sampling-and-extended-operator-cleanup), `WFFIX-004`).

## RQEXT: Extraction and parser behavior

- [x] `GAORI-REQ-RQEXT-001` Provide a generic parser that can identify common failure and warning patterns.
- [x] `GAORI-REQ-RQEXT-002` Provide the exact built-in parser labels `generic`, `vitest`, `pytest`, `go-test`, `playwright`, `ginkgo`, `godog`, `cargo-test`, `flutter-test`, `bun-test`, `node-test`, `jest`, `rspec`, `dotnet-test`, and `gradle-test`, resolved through one parser registry that config and rule validation share; each specialized parser uses bounded fixture-backed patterns without automatic generic fallback. Label availability is independent from its documented support tier.
- [x] `GAORI-REQ-RQEXT-003` Extract bounded failure spans with start/end line and byte offsets.
- [x] `GAORI-REQ-RQEXT-004` Extract signature, file, line, test name, stack-top entries, and excerpt path when available.
- [x] `GAORI-REQ-RQEXT-005` Report `extractor_status` as `precise`, `partial`, `degraded`, or `no_match`, with degraded evidence when surfaced records are truncated.
- [x] `GAORI-REQ-RQEXT-006` Report degraded extraction when a failed, timed-out, or killed command has no useful failure span.
- [x] `GAORI-REQ-RQEXT-007` Never use extraction rules, parser matches, or parser misses to override the executed command's exit code or authoritative non-pass status.
- [x] `GAORI-REQ-RQEXT-008` Evaluate every available parser label against one raw log through the shared parser registry, reading and scanning the complete regular file with the same ANSI handling as extraction (FLOG-010 under ADR-0023; detection memory grows with the log), and surfacing only label names, candidate counts, heuristic verdicts, and the scanned and total byte counts of the bytes actually read; parser discovery never applies project rules, selects a parser, creates artifacts, or changes any run's status, exit code, or `extractor_status`.
- [x] `GAORI-REQ-RQEXT-009` Publish one support-tier matrix for every available parser label, distinguish Supported from Experimental without changing label availability or command-result authority, record known real-runner limitations, and require real-project failing-log evidence plus complete regression coverage before promotion from Experimental.
- [x] `GAORI-REQ-RQEXT-010` Own each available parser label's support tier and stable output family in the shared code registry, expose exactly one bytewise-label-sorted catalog entry per available label, and validate automatic parity with the operator-facing support matrix without merging parser availability and maturity semantics.
- [x] `GAORI-REQ-RQEXT-011` Provide an Experimental `dart-test` parser for normal failing `package:test` output from `dart test`, extracting a bounded primary failure span and available test, repository-relative file, line, and assertion or exception metadata without aliasing to `flutter-test` or falling back to `generic`.
- [x] `GAORI-REQ-RQEXT-012` Provide an Experimental `patrol` parser for standard Patrol-owned E2E output, preferring a bounded assertion failure and otherwise the most direct terminal infrastructure diagnostic, without combining unrelated failure blocks, claiming project-wrapper signatures, adding a public failure kind, or falling back to `generic`.

## RQRUL: Rule lifecycle and CRUD

- [x] `GAORI-REQ-RQRUL-001` Provide `rules list`, `rules search`, `rules show`, `rules create`, `rules update`, `rules delete`, `rules test`, `rules propose`, and `rules proposals` command surfaces.
- [x] `GAORI-REQ-RQRUL-002` Store project rules in `.gaori/tester/rules/*.yaml`; allow reviewed active rules to be committed as portable project policy.
- [x] `GAORI-REQ-RQRUL-003` Preserve rule provenance: source run, command, raw-log checksum, source span, reason, creator, and status.
- [x] `GAORI-REQ-RQRUL-004` Support disabled rules and deletion reasons.
- [x] `GAORI-REQ-RQRUL-005` Test rules against raw-log fixtures and expected spans.
- [x] `GAORI-REQ-RQRUL-006` Detect overmatch, unsupported or invalid regex, excessive block length, and invalid capture groups.
- [x] `GAORI-REQ-RQRUL-007` Keep run-local proposed rules separate from project-local active rules.
- [x] `GAORI-REQ-RQRUL-008` Select rules only when the parser matches and every canonical rule tag is present on the run, allowing multiple active rules to inspect one raw log.
- [x] `GAORI-REQ-RQRUL-009` Allow a rule proposal to select one failure from a summary, fail closed unless the adjacent status artifact binds the exact summary checksum and metadata and the adjacent raw log matches its locator and checksum, preserve summary and span provenance, and capture only the bounded selected span while streaming the full raw-log checksum. Keep this mode mutually exclusive with legacy manual metadata and span selection.
- [x] `GAORI-REQ-RQRUL-010` Provide read-only `rules proposals` and `rules show --proposal <name>` over `.gaori/rule-proposals/`, addressing each candidate by its unique file name because proposal rule IDs repeat, preserving provenance, keeping proposals out of `rules list` and out of extraction selection, and requiring the existing explicit `rules create --file` for promotion.

## RQSEC: Safety, redaction, and fail-closed behavior

- [x] `GAORI-REQ-RQSEC-001` Redact configured secrets and sensitive values from summaries, excerpts, and status files while retaining literal artifact-reference fields required for deterministic lookup.
- [x] `GAORI-REQ-RQSEC-002` Preserve raw logs as original evidence, clearly mark that they may contain unredacted data, and avoid treating them as share-safe artifacts.
- [x] `GAORI-REQ-RQSEC-003` Fail closed on unsupported config versions, malformed config, missing command definitions, missing or unsafe tags, invalid or unsupported regex, artifact-write failure, or unsupported parser configuration.
- [x] `GAORI-REQ-RQSEC-004` Bound extracted block size, excerpt size, summary size, selected proposal span, config/rule input-file size, and surfaced evidence counts. Retain at most 50 failures and 50 warnings, reducing deterministic prefixes further when the rendered JSON or Markdown byte budget requires it by retaining the largest fitting failure prefix first and using the remaining budget for the largest warning prefix. Execution and summarize logs are analyzed completely at any size ([ADR-0023](../architecture-decision-records/README.md#adr-0023-complete-log-analysis-with-input-proportional-memory), FLOG-009): raw size alone neither rejects nor degrades extraction, and the full raw log is preserved. Rule fixture testing and legacy `rules propose --raw-log` sources are read completely at any size (FLOG-011), and non-regular inputs fail with config exit code `2`. A legacy proposal must select 1 to 256 KiB of original bytes, counted before CRLF normalization from the first selected line's start through the last selected line excluding its final LF but including a final CR, or it fails with config exit code `2` before output creation. Config YAML and stored and imported rule YAML larger than 256 KiB fail closed with config exit code `2` before decoding, command execution, or output creation. Summary-based proposal verifies the complete raw log and captures at most the selected 256 KiB failure span in the same streaming checksum pass.
- [x] `GAORI-REQ-RQSEC-005` Avoid broad fallback behavior; a specialized-parser miss reports `no_match` after a pass and `degraded` after a non-pass result, while an accepted span with missing key metadata remains `partial`.

- [x] `GAORI-REQ-RQSEC-006` Provide opt-in redaction effectiveness measurement through `gaori config check --sample <raw-log>`, reporting per configured pattern, identified by its position in configured order rather than by name, the match count and replaced byte count observed during one ordered redaction pass plus the sample size and totals, never passing any surfaced value through the sampled patterns and never emitting matched text, surrounding lines, pattern names, regexes, or replacements, remaining read-only with no artifacts, measuring the complete sample at any size (FLOG-011), and failing closed with config exit code `2` for a missing, unreadable, or non-regular sample. Omitting `--sample` leaves the existing preflight output unchanged.

## RQLOG: Complete raw-log analysis

These requirements define [FLOG](../roadmap/README.md#flog-complete-raw-log-analysis).
FLOG-009 implements RQLOG-009 and its part of RQLOG-014 in the current source tree
for configured/ad-hoc CLI runs, both MCP start paths and summarize, FLOG-010
implements RQLOG-010 for `parsers detect`, and FLOG-011 implements RQLOG-011
through RQLOG-013 and the RQLOG-014 regular-file path and descriptor guards for
rules test, legacy proposal and redaction sampling. FLOG-012 integration verification
(cross-surface regressions, the resource smoke and the full gate) completes them in the
source tree.
[Accepted ADR-0023](../architecture-decision-records/README.md#adr-0023-complete-log-analysis-with-input-proportional-memory)
owns the design; the [roadmap](../roadmap/README.md#flog-complete-raw-log-analysis) records
delivery and canonical outcomes. Reserve RQLOG-001 through RQLOG-008 from the
unimplemented design at `fed6217ae3edf22d6c92b197e0bab6ef48a2d93b`; do not reuse
or mark them completed.

Master permits analysis memory to grow with input bytes, line count and candidate
count. There is no constant-memory guarantee for analysis. Streaming capture,
hashing and safe import remain in place. Existing checked requirements and
accepted ADRs still describe current behavior until the implementing task updates
their affected clauses; preserve original LOMEM completion and measurement history.

- [x] `GAORI-REQ-RQLOG-009` Analyze complete supported raw logs in configured/ad-hoc CLI runs, both MCP start paths and summarize, including physical lines larger than 1 MiB, without a total-log/per-line analysis ceiling or a full/tail mode. Reuse existing parsers and Go regexp, preserve full-input summarize inference, and remove size-only degradation while retaining all other evidence-quality and output-truncation causes.
- [x] `GAORI-REQ-RQLOG-010` Evaluate every registered parser over the complete diagnostic input with exact candidate counts and each label's own heuristic, reporting scanned_bytes equal to total_bytes from actual successfully read bytes, and truncated false; these describe read coverage rather than an atomic snapshot of a changing source. Preserve fields, deterministic ordering, regular-file validation, config/rule independence, no automatic parser choice and no artifact creation.
- [x] `GAORI-REQ-RQLOG-011` Test rules against complete raw fixtures without total-size rejection, preserving rule-major order, exact span/count and overmatch behavior, complete human/JSON signatures and existing error classes for other failures. Keep config, stored/imported rule YAML and proposal-loading input bounds unchanged.
- [x] `GAORI-REQ-RQLOG-012` Accept a legacy proposal source regardless of total raw size, hash the complete original bytes, and select the requested lines exactly. Preserve summary/status/raw binding and stale-evidence rejection for summary-based proposals. Keep summary-based selected evidence at most 256 KiB and within its existing MaxBlockLines-2 selected-line budget. Add a legacy selected-byte guard of 1 through 256 KiB, counted on original bytes before CRLF normalization from the first selected line's start through the last selected line excluding its final LF but including a final CR. Preserve legacy selected-line acceptance and generated-rule/context clamping. Reject invalid selection with config exit 2 before writing a proposal. A selected-span limit is not a source-file analysis limit.
- [x] `GAORI-REQ-RQLOG-013` Measure redaction against the complete regular-file sample with existing ordered Go-regexp replacement and capture semantics. Report only the existing positional counts, byte counts, totals and locator; never emit matched content or pattern definitions. Preserve read-only behavior, zero-pattern behavior and omission of sample metadata when no sample was requested.
- [x] `GAORI-REQ-RQLOG-014` Preserve command-result authority, raw bytes/digests, absolute spans, containment, parser/rule semantics, support tiers, schemas, layouts, redaction-before-noise ordering, watcher hash inputs and existing output limits. Preserve timeout, kill, cancellation and the three-second shutdown drain, while explicitly replacing the old no-full-log-finalization obligation under ADR-0023. Add regular-file path and opened-descriptor checks to rules-test and legacy-proposal inputs and the missing descriptor check to sampling; reject non-regular input with config exit 2. Allow only the bounded Go/Cargo post-processing optimizations: a set of slash-delimited ancestor names for Go parent suppression and a name-membership set updated in original append order for Cargo, preserving exact output semantics, including empty-name, duplicate and late-descendant behavior, with small-input equivalence and dense 4,096 and 16,384 distinct-candidate regressions. Verify the production paths, resource smoke and ordinary gate; promote only observed results and existing named tests into completed traceability. No release, installation, runtime activation or downstream acceptance is implied.

## RQMEM: Bounded-memory log processing

The checked requirements below describe current source-tree behavior, verified
by the ordinary development gate (`make test`) and the deploy verification resource campaign (`make test-deploy` / `make test-deploy-e2e`, introduced in
FLOG-012 as `make test-memory`, which runs the complete-log resource smoke instead). The
[roadmap](../roadmap/README.md#lomem-bounded-memory-log-processing) alone owns
epic/task identity, ordering, dependencies, and status. The
[measurement record](../implementation-tips/README.md#bounded-memory-resource-campaign)
records the measured host and limits. The completed epic links its durable
canonical outcomes from the roadmap.
[ADR-0021](../architecture-decision-records/README.md#adr-0021-bound-log-memory-without-changing-evidence-semantics)
records the accepted design. Existing checked requirements stay complete for
their original scope: a bounded extraction input does not prove bounded memory
throughout capture, import, inference, or artifact materialization. Since
FLOG-009, [ADR-0023](../architecture-decision-records/README.md#adr-0023-complete-log-analysis-with-input-proportional-memory)
replaces the constant analysis-memory and tail-window clauses marked "FLOG-009
update" below; LOMEM's completion history and measurements stay valid for their
original candidate.

### Resource and compatibility contract

FLOG-009 update: raw collection, accepted-prefix hashing and safe summarize
import stay streaming with bounded I/O scratch and fixed-size digest/counter
state; the capture ring still retains at most `W = 256 KiB`. Analysis no longer
has a constant-memory guarantee: one invocation's materialization holds the
complete raw text, its line index and its candidates, so analysis memory grows
with input bytes, line count and candidate count, and `K` concurrent analyses add
their memory. Host memory and address space remain practical limits. The raw
artifact still consumes `O(N)` disk space. LOMEM's original per-invocation bound
of a `W`-sized window applied to its historical candidate.

FLOG-009 update: extraction analyzes the complete raw log with the existing
parsers and Go regexp. A captured snapshot is reused only when it already holds
the whole stream (zero byte/line origins and `N <= W`); otherwise the owned raw
artifact is reread through the rooted containment helpers and its byte count and
SHA-256 are verified against capture metadata. Preserve absolute byte and line
coordinates into the complete, unmodified raw artifact, including CRLF, ANSI
sequences, multibyte text and physical lines larger than 1 MiB. Raw size alone
never degrades extraction; other evidence-quality and output-truncation causes
still apply. No full/tail mode or new CLI/config/MCP surface is added.

`summarize` status inference is a separate compatibility obligation from failure
extraction. Its existing parser-specific failure predicates inspect the whole
input, and the generic path additionally searches its raw literal markers.
Preserve those results with bounded-memory processing of the complete input,
including a failure signal before the retained tail. Do not substitute tail-only
inference, infer status from retained failure count, change ANSI handling, or
apply each predicate independently to arbitrary chunks as though chunk edges
were file or line boundaries. Preserve the current ANSI-removal predicate's
behavior for complete, incomplete, and malformed escape sequences, including
EOF and real line boundaries; generic terminal sanitization is not an equivalent
contract. Boolean inference may stop once its result is established, but raw
copying, accepted-prefix hashing, and tail capture must still consume the complete
supported input or report the applicable I/O error. No inference grants an
executed-command result to `summarize`.

- [x] `GAORI-REQ-RQMEM-001` Keep raw collection, hashing and existing-log import streaming with bounded working state for configured and ad-hoc CLI runs, both MCP start paths, and existing-log summarization, and do not reject an otherwise supported regular-file log for its size or replace heap buffering with whole-file memory mapping. FLOG-009 update: extraction and excerpt materialization use the complete raw text and its line index ([ADR-0023](../architecture-decision-records/README.md#adr-0023-complete-log-analysis-with-input-proportional-memory)); LOMEM's original constant analysis-memory guarantee and whole-buffer/line-index prohibition applied to its historical candidate.
- [x] `GAORI-REQ-RQMEM-002` Derive the full raw SHA-256, total byte count, newline accounting, and retained tail from the same successfully accepted raw-byte stream. Preserve raw bytes exactly, hash/count only the prefix actually accepted by the destination writer, detect short writes, and publish no successful capture after an I/O failure. Bound retention even when a caller supplies a write larger than the window; chunk boundaries must not change the result.
- [x] `GAORI-REQ-RQMEM-003` Preserve parser and rule selection, local failure IDs, failure/warning ordering, metadata, and absolute raw spans, including for snapshots that carry explicit origin metadata. FLOG-009 update: run and summarize extraction covers the complete raw log and raw size alone never degrades it. FLOG-011 update: rule-fixture testing also covers the complete fixture without size rejection. Keep the config/rule input rejection contracts unchanged.
- [x] `GAORI-REQ-RQMEM-004` Materialize retained excerpts from the same analysis text used for extraction (FLOG-009 update: the complete raw text), without rereading the raw log per failure or retaining that text after materialization. Preserve redaction-before-noise-filtering behavior, excerpt integrity, literal references, 16 KiB excerpt limits, 50-record limits, 64 KiB rendered-summary limits, and post-redaction watcher/signature hashes. Apply local-to-absolute coordinate conversion exactly once and reject inconsistent spans rather than silently clamping them into unrelated bytes.
- [x] `GAORI-REQ-RQMEM-005` Stream the supported existing-log input into its preserved raw artifact with bounded memory and retain full-input summarize heuristic semantics for every registry label and the generic raw-marker path. Handle signals split across reads, long or unterminated lines, CRLF, and ANSI/multibyte boundaries without an input-length-dependent buffer. Preserve successful summarize process exit `0`, inferred artifact status/exit, absent execution provenance, and the existing internal-error distinction.
- [x] `GAORI-REQ-RQMEM-006` Preserve supported source/destination alias behavior during summarize without truncating the source before it is consumed. Identify same-file cases before destructive destination access, including hard-link and permitted symlink aliases, and use bounded-memory, contained private disk staging when necessary. Scratch raw bytes must not be exposed as completed evidence or weaken containment. Remove owned staging on ordinary completion/failure, report cleanup errors or leftovers explicitly, and never delete unrelated or original files as a recovery shortcut. Detected read/copy/close/validation errors must not publish a new completed summary/status set.
- [x] `GAORI-REQ-RQMEM-007` Preserve configured and ad-hoc argv, Git provenance, timeouts, signal forwarding, process-group cleanup, MCP phase/revision/await/cancel behavior, and raw-stage failure precedence. A raw open/write/close/validation failure keeps artifact exit `3` and creates no new derived evidence; failed imports retain their applicable config/artifact error class. Older fixed-path artifacts are never evidence that the current attempt completed. Do not add a ledger, retry or new timeout. FLOG-009 update: finalizing a captured run larger than 256 KiB rereads and verifies the complete raw log once; a reload read/close, size or digest failure is artifact exit `3` before any new derived evidence, and finalization that does not finish within the shared MCP shutdown drain is not reported as completed.
- [x] `GAORI-REQ-RQMEM-008` Keep public CLI and MCP inputs/outputs, config versions, artifact layouts and schemas, watcher hash inputs, parser catalog/support tiers, and completed-artifact consumers compatible. No installed-state migration, artifact backfill, consumer change, release, or installation is required by this implementation work.
- [x] `GAORI-REQ-RQMEM-009` Demonstrate bounded retention with deterministic component/integration regressions and isolated built-binary memory measurements for execution and summarize. Include an explicitly selected regex-based specialized parser with no failure signal, a first signal near EOF, long whitespace, and long complete, incomplete, and malformed ANSI inputs; generic or early-match measurements alone are insufficient. Record parser, scenario, expected and observed verdict, input sizes, generator shape, platform/toolchain, Gaori-only peak memory, timing, disk use, and exact candidate identity. Execute the finite scaling campaign in [`TESTING.md`](../../TESTING.md#separate-memory-campaign) in addition to the ordinary repository gate and apply its thresholds per workload without pooling parser/scenario results; total allocations or child-process memory are not substitutes for Gaori live-memory evidence. FLOG-009 update: those flat-memory thresholds qualified the historical LOMEM candidate only; complete-log analysis is not flat-memory. FLOG-012 update: `make test-deploy` (`make test-deploy-e2e`, introduced as `make test-memory`) runs the finite complete-log resource smoke in [`TESTING.md`](../../TESTING.md#separate-memory-campaign), which gates correctness and completion and observes memory without a threshold.
- [x] `GAORI-REQ-RQMEM-010` Map each newly completed requirement to implemented executable tests, preserve existing regression evidence, and promote current behavior to architecture and operator/integration guidance only after verification. Keep planned requirements out of the completed requirements-to-test matrix until their tests exist and pass; close the dossier under the established roadmap lifecycle without claiming release or runtime activation.

## RQWAT: Watcher status compatibility

- [x] `GAORI-REQ-RQWAT-001` Produce deterministic status JSON that no-agent watchers can poll without invoking an LLM.
- [x] `GAORI-REQ-RQWAT-002` Define watcher compatibility around exactly these status-hash inputs: command ID, canonical tags, status, exit code, extractor status, raw-log checksum, failure signatures, warning signatures, summary path, and raw-log path.
- [x] `GAORI-REQ-RQWAT-003` Keep watcher-facing output compact and action-oriented.

## RQMCP: Session-local MCP execution

- [x] `GAORI-REQ-RQMCP-001` Provide a local STDIO MCP server through `gaori mcp` without adding a network listener, resident daemon, or detached execution.
- [x] `GAORI-REQ-RQMCP-002` Start configured and tagged ad-hoc runs asynchronously and expose session-local `queued`, `executing`, `materializing`, and `finished` phases with a monotonically increasing revision.
- [x] `GAORI-REQ-RQMCP-003` Provide bounded `get` and revision-based `wait` operations that report live state without treating a wait timeout or cancelled wait request as cancellation of the test command.
- [x] `GAORI-REQ-RQMCP-004` Cancel an active MCP run only through an explicit cancellation operation or server shutdown, resolve every in-flight process-start gate before returning cancellation ownership, forward cancellation to an established child process group, then share one three-second artifact-drain deadline across all invocations while preserving the existing killed and partial-evidence contracts when materialization succeeds. `cancel_run.accepted` is true only when that call records the first cancellation request for an unfinished invocation; it does not predict the final command result or stop evidence materialization, so clients must wait for `finished` and use the authoritative final status and exit code.
- [x] `GAORI-REQ-RQMCP-005` Return authoritative command status and exit code independently from extractor quality, expose only redacted bounded derived evidence, and never return raw-log contents through MCP.
- [x] `GAORI-REQ-RQMCP-006` Keep MCP invocation state ephemeral to one server process; do not provide restart recovery, a durable job ledger, acceptance state, or workflow orchestration. (Cross-reference: accepted [ADR-0024](../architecture-decision-records/README.md#adr-0024-live-running-marker-and-attempt-bound-atomic-publication) adds a separate, non-authoritative on-disk running marker without an MCP invocation ID and leaves this session-local MCP boundary unchanged.)
- [x] `GAORI-REQ-RQMCP-007` Provide a read-only MCP listing of completed `.gaori/runs/standalone/` evidence that reuses the `runs list` recognition, completeness, ordering, and selector semantics for repeatable tags, one terminal status, and an optional limit from 1 through 50; source every field from redacted status artifacts, bound the serialized response a client receives — including every copy the transport carries — by both that record cap and the surfaced-evidence byte budget while reporting skipped and truncated runs explicitly, reject a caller-selected output directory that relocates standalone evidence, fail closed without reflecting request or artifact text, and return no invocation identifier, live phase, revision, or raw-log contents so the tool adds no durable job ledger, restart recovery, acceptance state, or workflow orchestration.
- [x] `GAORI-REQ-RQMCP-008` Provide a read-only, idempotent `await_run` operation that accepts only a session-local invocation identifier, returns the existing terminal snapshot immediately when the invocation is already finished, otherwise waits for that invocation's `finished` event, and treats request cancellation or host tool timeout as cancellation of the waiter only. It must not cancel or alter the test command, add a Gaori-owned await timeout, expose raw-log content, widen surfaced errors, persist live state, detach execution, recover an invocation after server restart, or change the authoritative command result; only the existing explicit cancellation operation or MCP server shutdown may cancel an active run.

## RQINS: Run-status and timing insights

### Normative calculation and selection contract

One configured command ID identifies one retained timing series. Eligible
samples are completed default standalone executions with a regular top-level
`<command-id>.status.json`, a contained adjacent summary, non-empty executed
argv, valid non-zero execution timestamps, and one known terminal status.
Ad-hoc, summarize, scoped, caller-selected-output, incomplete, malformed,
unsafe, symlinked, relocated, or integrity-inconsistent evidence is excluded or
fails closed under the artifact contract. Status hash, literal summary locator,
summary checksum, surfaced metadata, terminal values, and retained signature
hashes must agree; insights never open raw logs or create another ledger.

The default sample limit is the newest 20 matching executions and the accepted
range is 1 through 50. A selector is applied before that limit. Unscoped history
includes clean, dirty, legacy, and unavailable-provenance samples. A revision
selector requires the exact stored full lowercase 40- or 64-character object
ID and defaults to `git_dirty: false`; `include_dirty` adds dirty samples at the
same revision and is invalid without a revision. It never means dirty-only,
resolves no prefix, reads no diff, checks out nothing, and falls back to neither
another revision nor unscoped history. Two revisions require two independent
queries and no pairwise calculation.

Actual configured and ad-hoc executions capture the full `HEAD` object ID and
whether staged, unstaged, or untracked non-ignored content makes the resolved
repository root dirty immediately before child execution. Both fields are
omitted atomically for summarize, a non-worktree, an unresolved `HEAD`, or any
inspection failure; provenance unavailability never changes execution or the
command result.

All duration inputs are integer milliseconds. Calculated milliseconds round to
the nearest integer with exact halves away from zero; percentages round to one
decimal place. For sorted durations `D` of size `n`, distribution fields are
count `n`, minimum, maximum, arithmetic mean, middle-value median (or the rounded
mean of the two middle values), and nearest-rank p80 and p90 at
`ceil(0.80*n)` and `ceil(0.90*n)`. Each terminal status has its own count,
percentage, and optional distribution. Only passed durations contribute to
trends and estimates.

Recent change requires the newest ten passed durations. It compares the median
of the newest five with the median of the preceding five, returning
`delta_ms`, `delta_percent`, and `increasing`, `decreasing`, or `stable`. A
change is directional only when its absolute delta reaches the larger of 1,000
milliseconds and ten percent of the previous median. Fewer than ten passed
samples returns `insufficient_samples` without a direction or delta.

For positive elapsed time `e`, historical completed count is the number of
passed durations `d <= e`, and its percentage uses all passed samples. Mean,
median, p80, and p90 remain total-duration targets: a target greater than `e`
returns `remaining_ms = target - e`; a reached target instead returns
`target_reached: true`. An estimate needs at least five passed samples.
Conditional remaining values use exactly `R = {d - e | d in D and d > e}` and
return its mean, median, and nearest-rank p80 only with at least three residuals;
fewer returns `insufficient_samples`, and an empty set returns
`beyond_observed_max`.

Failure recurrence uses already-redacted signatures from failed command results
only. One signature contributes once per failed run. At most three records are
ordered by descending distinct run count, descending latest run time, then
ascending signature bytes, and carry the latest summary path and failure ID.
Failed runs without a retained signature are counted as unclassified;
timed-out, killed, and internal-error outcomes stay separate. None of these
statistics predicts success, establishes reliability or cause, changes command
authority, or grants workflow or acceptance authority.

- [x] `GAORI-REQ-RQINS-001` Derive command-history samples only from validated completed default standalone artifacts for one configured command ID, defaulting to the newest 20 matching executions and allowing a limit from 1 through 50, leaving scoped and caller-selected-output evidence outside the standalone scan, ignoring ad-hoc and other commands' completed directories without incrementing `SkippedRuns`, skipping non-execution `summarize`, unrecognized, status-less incomplete, or inconsistent regular-file evidence via `SkippedRuns` (failing closed with artifact exit `3` on symlink, non-regular-file, and path-containment violations per `RQINS-008`), and never opening raw logs or creating a separate statistics ledger.
- [x] `GAORI-REQ-RQINS-002` Compute deterministic status-separated count, percentage, min, max, arithmetic mean, median, nearest-rank p80 and p90, recent-five versus previous-five successful median change, elapsed-position, total-target remaining time, and conditional residual mean, median, and p80 exactly as defined by the normative contract above, returning explicit insufficient or exhausted-sample states instead of fabricated zeroes.
- [x] `GAORI-REQ-RQINS-003` Report child-command failure duration independently from success estimates, keep timed-out, killed, and internal-error outcomes distinct, and surface at most three deterministic recurring already-redacted failure signatures by distinct failed-run count plus unclassified and degraded failure-evidence counts without changing command authority or claiming reliability, cause, flakiness, or success probability.
- [x] `GAORI-REQ-RQINS-004` Provide read-only `gaori runs stats` and caller-elapsed `gaori runs estimate` commands with the optional exact `--git-revision <full-object-id>` and dependent `--include-dirty` selectors defined above; their human and JSON outputs must use the shared executable calculation engine, execute no child command, create no artifact, skip `summarize` and per-run corrupt regular-file JSON via `SkippedRuns` with zero `stderr` on exit-`0` reads (`RQINS-008`), and fail closed under the config, option, output, and symlink/non-regular/containment safety contracts.
  - Emit the standalone-only CLI JSON in `gaori.runs-stats/v1` and `gaori.runs-estimate/v1`. Preserve `gaori-command-stats.v1` and `gaori-command-estimate.v1` in `data.schema`, respectively. Declare `--config` local-only under [ADR-0025](../architecture-decision-records/README.md#adr-0025-cli-observation-profile-and-enveloped-read-only-json). The CLI and flat MCP reads share the calculation engine and exact Git selectors (`--git-revision` and `--include-dirty` in the CLI, `git_revision` and `include_dirty` in MCP). MCP `estimate_run` uses the default limit of the newest 20 matching samples.
- [x] `GAORI-REQ-RQINS-005` Provide read-only MCP `get_command_stats` and session-local `estimate_run` tools with the same optional exact Git revision and dirty-state selectors as the CLI; they must reuse the shared executable calculation engine, keep live timing ephemeral to one attached server, report queued, executing, materializing, and finished behavior explicitly, reject unsupported history locations and ad-hoc live estimates, and never poll, revise, wait for, cancel, or otherwise change an invocation.
- [x] `GAORI-REQ-RQINS-006` Provide an independently installable, automatically discoverable `use-gaori-status` skill that explains only CLI- or MCP-calculated status, duration, trend, outcome, and failure-recurrence values; it must not implement calculations, start or mutate a run, poll, retry, cancel, clean, inspect raw logs, or imply workflow, review, release, or acceptance authority.
- [x] `GAORI-REQ-RQINS-007` Add the full `git_revision` and boolean `git_dirty` snapshot to actual configured and ad-hoc command summaries when Git provenance is available immediately before execution, omit both fields for `summarize` or unavailable provenance without changing command authority, and support exact revision-scoped statistics that default to clean samples while optionally including both clean and dirty samples for the same revision. Legacy or unavailable provenance remains eligible only for unscoped history; the feature must not backfill artifacts, resolve hash prefixes, fingerprint dirty content, inspect diffs, check out revisions, or calculate a direct two-revision comparison.
- [x] `GAORI-REQ-RQINS-008` Scan `.gaori/runs/standalone/` directly newest-first during `insights.LoadCommandStats` (leaving `artifacts.ListStandalone` and MCP `list_runs` unchanged), ignore other commands' completed run directories without parsing them or incrementing `SkippedRuns` (still counting unrecognized or status-less incomplete directories), cleanly skip non-execution `summarize` artifacts and individual historical run directories for the queried command with missing, malformed, or digest/metadata-inconsistent regular-file JSON via `SkippedRuns` (with zero `stderr` output on exit-`0` reads), validate `DurationMS >= 0 && !EndedAt.Before(StartedAt)` without enforcing exact millisecond equality between wall-clock timestamps and monotonic duration, and preserve fail-closed artifact exit `3` (`artifact_integrity_error`) on symlink, non-regular-file, and path-containment violations ([ADR-0027](../architecture-decision-records/README.md#adr-0027-scoped-excerpt-namespacing-resilient-insights-sampling-and-extended-operator-cleanup), `WFFIX-003`).

## RQDOC: Documentation and operator guidance

- [x] `GAORI-REQ-RQDOC-001` Create initial docs for requirements, architecture, user interface, ADRs, roadmap, todo, and implementation notes.
- [x] `GAORI-REQ-RQDOC-002` Add CLI examples after the first executable implementation exists. See roadmap task `DOCUM-002`.
- [x] `GAORI-REQ-RQDOC-003` Add parser/rule examples based on real fixture logs. See roadmap task `RULES-003`.
- [x] `GAORI-REQ-RQDOC-004` Add release-readiness checklist before tagging Gaori v0.1.0. See roadmap task `DOCUM-003`.
- [x] `GAORI-REQ-RQDOC-005` Keep the source-distributed `use-gaori` entrypoint focused on selected-command execution, terminal results, and essential safety. Start once, preserve invocation identity, prefer terminal `await_run`, and wait on the same pending host handle under the host's waiting and communication requirements without liveness-only status polling. Re-await the same invocation after observer timeout or cancellation while its MCP session lives. Load conditional transport, log-analysis, retention, and configuration guidance before the actions it governs, and reuse verified facts and authority for unchanged scope. Preserve runtime schemas, the 50-second `wait_run` bound, cancellation, artifacts, and evidence semantics. Documentation checks do not prove host-agent behavior; functional skill verification requires Master's applicable manual scenarios. See historical task `AWAIT-006`, modernization task `SKMOD-001`, and the [long-running await guidance](../long-running-await-guidance.md).
- [x] `GAORI-REQ-RQDOC-006` Before a selected command starts through attached MCP, require connection-bound proof that its launch repository, required inherited environment, config override, and intended output directory match the selection; otherwise use the target-explicit CLI with the same selected settings before starting once. Treat an ad-hoc `command` as a generated ID and compare its redacted summary `command_argv` with retained start arguments where possible. Preserve supported config-free ad-hoc execution and selected config overrides for status queries. Keep raw-log placement, one-run identity, and the host manual verification boundary explicit. See roadmap task `SKMOD-002` and the [long-running await guidance](../long-running-await-guidance.md).

## RQHAR: Post-baseline hardening and contract closure

- [x] `GAORI-REQ-RQHAR-001` Validate every artifact-bearing identifier and reference, reject path syntax in identifiers, and fail closed when a resolved path or symlink would escape its allowed artifact boundary.
- [x] `GAORI-REQ-RQHAR-002` Plan and open raw-log artifacts before command execution, handle operator interruption signals explicitly, forward termination to the child process, and preserve bounded partial raw/status evidence with an explicit non-pass state.
- [x] `GAORI-REQ-RQHAR-003` Allocate collision-free standalone run directories so repeated executions in the same timestamp interval never overwrite earlier raw, summary, status, or excerpt artifacts.
- [x] `GAORI-REQ-RQHAR-004` Apply configured redaction consistently to surfaced summary, status, excerpt, and console-safe command metadata while preserving original raw logs and usable literal artifact references unchanged.
- [x] `GAORI-REQ-RQHAR-005` Define one fail-closed contract for specialized-parser misses and internal errors, align implementation and documentation to that contract, and test `precise`, `partial`, `degraded`, `no_match`, and any retained `internal_error` behavior.
- [x] `GAORI-REQ-RQHAR-006` Make every documented CLI option and example match executable behavior, including the disposition of `--verbose` and `--no-color`, self-contained rule examples, generated Markdown shape, and toolchain resolver/operator guidance.
- [x] `GAORI-REQ-RQHAR-007` Add end-to-end regression coverage for artifact containment, symlink escape, interruption, collision resistance, redaction boundaries, parser/error-state behavior, CLI examples, and both standalone and `--run-id` layouts before declaring hardening complete.

## RQLIV: Live running marker and attempt-bound publication

These writer-side requirements define [LIVEM](../roadmap/README.md#livem-live-running-marker-and-attempt-bound-publication) under accepted [ADR-0024](../architecture-decision-records/README.md#adr-0024-live-running-marker-and-attempt-bound-atomic-publication). `ADR-0024` also records the complete 5-row classification table (plus the absent-marker/absent-status incomplete state), the publish-window retryable hash-mismatch rule, and the reader `LOCK_SH|LOCK_NB` + `os.SameFile`/re-read protocol (`started_at` non-heartbeat); those reader behaviors belong to `OBSRV` (`RQOBS`) rather than `LIVEM`. `LIVEM-002` implemented and verified `GAORI-REQ-RQLIV-001` and `GAORI-REQ-RQLIV-002`, and `LIVEM-003` implemented and verified `GAORI-REQ-RQLIV-003` through `GAORI-REQ-RQLIV-007` in source with named test mappings in the [requirements-to-test matrix](../requirements-test-matrix.md).

- [x] `GAORI-REQ-RQLIV-001` Publish run and `summarize` derived artifacts atomically in strict order (`excerpts/*.log` -> `summary.md` -> `summary.json` -> `status.json`), writing each file through a same-directory hidden temporary file named `.<name>.tmp-<rand>` and atomically renaming it into place inside `os.Root`. Preserve artifact containment and symlink safety, exclude dot-prefixed temporary files from cleanup and listing recognition, and keep `status.json` strictly terminal (never writing `running` into `status.json`).
- [x] `GAORI-REQ-RQLIV-002` Generate a random per-execution `attempt_id` for CLI/MCP runs and `summarize` and echo it in `status.json` and `summary.json` (and in `<command-id>.running.json` for runs) outside the ten ordered `status_hash` inputs of [ADR-0005](../architecture-decision-records/README.md#adr-0005-status-json-is-the-watcher-boundary) and `GAORI-REQ-RQWAT-002`, so unchanged evidence yields an identical `status_hash`. Keep legacy completed artifacts without `attempt_id` readable without backfill. (The companion reader rule—classifying a status-to-summary hash mismatch while the marker lock is held as `running` (retryable) rather than a permanent artifact error—is recorded in `ADR-0024` for `OBSRV-004`.)
- [x] `GAORI-REQ-RQLIV-003` For configured/ad-hoc CLI `run` and both MCP start paths, write `<command-id>.running.json` inside the run artifact boundary containing bounded, redacted start metadata only (`attempt_id`, `command_id`, `tags`, `mode`, `started_at`, `timeout_sec`, and optional `git_revision` and `git_dirty`, reserving optional `context_refs` for `CTXRF-001`). Never emit an MCP `invocation_id`, static ETA, child `argv`, or unredacted values in the marker; preserve raw logs as original evidence; keep command exit code authoritative and non-control; and write no running marker for `summarize`.
- [x] `GAORI-REQ-RQLIV-004` Enforce atomic fixed-slot owner election and conditional unlink (R4-06): for fixed-path `--run-id` runs, acquire non-blocking `LOCK_EX|LOCK_NB` on hidden per-slot `.<command-id>.running.lock` (`O_CREATE|O_RDWR`, `O_CLOEXEC`, never unlinked during normal operation) inside `os.Root` before creating any marker or opening/truncating `raw.log`, failing a losing simultaneous writer closed with artifact exit `3` before opening or truncating any artifact; because writers lock `.<command-id>.running.lock` and probe existing markers with `LOCK_SH|LOCK_NB` (rather than `LOCK_EX`) while `OBSRV` readers probe only `<command-id>.running.json` with `LOCK_SH|LOCK_NB` per `ADR-0024`, concurrent reader probes never cause false writer exit `3`; after acquiring `.<command-id>.running.lock`, if `<command-id>.running.json` exists, probe it once with `LOCK_SH|LOCK_NB` and immediately close that probe descriptor (no retry or timeout, preserving `GAORI-REQ-RQMEM-007`), failing closed with artifact exit `3` before touching any artifact if a live writer holds `LOCK_EX`; otherwise create `.<command-id>.running.tmp-<rand>` (`LOCK_EX`, `O_CLOEXEC`), write the marker (using `started_at` and optional `git_revision`/`git_dirty` captured once before marker publication so marker and summary agree), and atomically rename it onto `<command-id>.running.json` inside `os.Root` **before** opening or truncating `raw.log`. Standalone and `--output-dir` runs use the same pre-raw-log temp + `LOCK_EX` + rename protocol without `.<command-id>.running.lock`. Fixed-path `--run-id` `summarize` writes no marker, participates in the same `.<command-id>.running.lock` + `LOCK_SH|LOCK_NB` (immediately closed) single-writer check **before** opening or importing the slot's destination `raw.log` (exit `3` on live contention), and unlinks any stale unlocked `<command-id>.running.json` only after `status.json` publication succeeds **while still holding `.<command-id>.running.lock`** (leaving existing markers untouched on error or unsupported locking). Keep lock descriptors close-on-exec so child commands and surviving descendants never inherit them, and for runs unlink `<command-id>.running.json` only after `status.json` publication succeeds and `os.SameFile` confirms ownership of the marker inode, then close the marker and slot lock descriptors.
- [x] `GAORI-REQ-RQLIV-005` Enforce post-publish error-path marker retention and `abandoned` classification alongside crash-after-publish terminal precedence (R4-07): unlink `<command-id>.running.json` solely upon successful `status.json` publication; on failure before marker publication, remove only the unpublished temp file and leave existing slot files untouched; on any error path after `<command-id>.running.json` is published (before `summary.json` publication or after `summary.json` publication when `status.json` write/rename fails), release locks and retain the unlocked `<command-id>.running.json` on disk without modifying or deleting any earlier `status.json`, so Classification Table Row 4 classifies the slot as `abandoned` rather than falsely reporting an earlier attempt's `status.json` as terminal (preserving `GAORI-REQ-RQMEM-007`), with subsequent reruns atomically replacing the stale marker; and preserve Classification Table Row 2 so a normal publish-to-unlink window or crash after `status.json` publication and before marker unlink classifies as terminal when `status.attempt_id == marker.attempt_id`.
- [x] `GAORI-REQ-RQLIV-006` Document and enforce platform, filesystem, crash-durability, and abandoned-directory boundaries: on `flock`-unsupported network filesystems (`ENOTSUP`/`ENOLCK`) and non-Unix builds (matching `internal/cli/mcp_signal_other.go`), write the bounded redacted marker unlocked without failing for unsupported locking and skip fixed-path `summarize` stale-marker unlink so an unprobed live marker is never deleted (`ADR-0024` records the companion `OBSRV` reader mapping of unsupported locks to `unknown`), with fixed-slot concurrent exit-`3` enforcement Unix-only; treat per-file and directory `fsync` as explicit non-goals (process-crash atomic visibility via temp+rename only) and document Windows rename-over-open-reader limits; keep `gaori clean` skipping incomplete standalone directories lacking `status.json` under [ADR-0010](../architecture-decision-records/README.md#adr-0010-cleanup-applies-only-explicit-operator-retention-policy) without silent deletion (operator manual removal or a future explicit selector under its own ADR); and keep `status.json` as the completion authority for `clean`, `runs list`, and insights. The opt-in `runs list --include-running` reports `<command-id>.running.json` as an observation of liveness.
- [x] `GAORI-REQ-RQLIV-007` Preserve the cockpit-only observation boundary (no daemon, heartbeat, durable job ledger, restart recovery, reattach, or marker/PID-based cancellation), keep `skills/use-gaori/` and `GAORI-REQ-RQDOC-005` directing coding agents to MCP `await_run` rather than polling `<command-id>.running.json` or `runs list` for liveness, synchronize `docs/architecture/README.md` JSON and publication contracts in `LIVEM-002` alongside adding `attempt_id`, synchronize `docs/architecture/README.md`, `docs/integration-guide.md`, `docs/user-interface.md`, and `skills/use-gaori/` when `LIVEM-003` activates the marker writer, and map implemented `RQLIV` requirements to named executable tests in `docs/requirements-test-matrix.md` before checking them off.

## RQOBS: CLI observation profile

These requirements define [OBSRV](../roadmap/README.md#obsrv-cli-observation-profile) under accepted [ADR-0025](../architecture-decision-records/README.md#adr-0025-cli-observation-profile-and-enveloped-read-only-json). The ADR owns the normative wire, artifact, and cutover rules. All nine requirements are implemented and verified in source. Named evidence appears in the [requirements-to-test matrix](../requirements-test-matrix.md).

- [x] `GAORI-REQ-RQOBS-001` Add versioned terminal status fields, legacy null/omission semantics, and captured Git provenance outside the watcher hash (002).
- [x] `GAORI-REQ-RQOBS-002` Write the authenticated per-failure excerpt digest while preserving publication order, summary budgets, and scoped `--run-id` command-prefixed excerpt naming (`excerpts/<command-id>-<failure-id>.log` per `GAORI-REQ-RQART-008`) (002).
- [x] `GAORI-REQ-RQOBS-003` Define deterministic success envelopes, typed non-reflective error envelopes/exit table, and staged dispatch behavior (003/004/006).
  - OBSRV-006 completes dispatch and error routing for the full read set. Evidence includes `TestObservationDispatchErrors`, `TestObservationReadErrorMapping`, and `TestBinaryDualReadSkillFixtures`.
  - Use the [typed error table and pre-dispatch boundary](../architecture-decision-records/README.md#typed-errors-and-pre-dispatch-behavior), preserving existing exit codes. With valid config, an unknown or unconfigured command ID for stats or estimate is `invalid_arguments` (exit `2`). Derive the I4 snapshot revision from the exact emitted JSON bytes of `data` and of `page` when present.
- [x] `GAORI-REQ-RQOBS-004` Add the staged closed handshake, exact schema admission, target rules, local flags/effects, and required-read completeness (003/004/006).
  - OBSRV-006 advertises all nine reads alongside the static `errors` table. `TestVersionJSONOutput`, `TestBinaryVersionHandshake`, and `TestBinaryDualReadSkillFixtures` exercise the wire and admission contracts.
  - Apply the [closed, sorted handshake and command matrix](../architecture-decision-records/README.md#i4-command-matrix-envelopes-and-handshake). Admit the intersection of declared and registered schemas, and fail closed on unknown policy keys, target mismatch, or missing required reads.
- [x] `GAORI-REQ-RQOBS-005` Implement rooted `runs show`, status/summary integrity, ADR-0024 liveness and expected/verified attempt binding (004).
  - Use the [classification-to-wire mapping](../architecture-decision-records/README.md#artifact-extensions-and-verified-run-reads), include `native_id` and verified failure rows with `excerpt_sha256` when available, and omit `command_argv` from the response.
- [x] `GAORI-REQ-RQOBS-006` Implement rooted run-addressed `excerpt`, authenticated content, typed legacy rejection, zero-shim legacy `excerpts/<failure-id>.log` readback, and expected/verified attempt binding (004).
  - Use the [run-addressed verification and flag rules](../architecture-decision-records/README.md#artifact-extensions-and-verified-run-reads). A selected failure without a legacy excerpt digest yields `excerpt_unverified_legacy`. A digest mismatch or legacy cross-command `excerpts/F001.log` collision yields `artifact_integrity_error`.
- [x] `GAORI-REQ-RQOBS-007` Add scoped listing and opt-in liveness, deterministic ordering/revision, and cutover paging, limits and cursor behavior (005/006).
  - OBSRV-006 exposes public paging and the list revision from the rooted scope and liveness engine. `TestRunsListCutover`, `TestListSnapshotPaginationAndRevision`, and `TestBinaryRunsListPaging` cover the contract. See [listing and paging](../architecture-decision-records/README.md#listing-and-paging).
- [x] `GAORI-REQ-RQOBS-008` Enforce observation-only and remote sensitivity boundaries, native-ID/I5 separation, and the preserved MCP contracts (004–007).
  - OBSRV-006 delivers the full CLI read-only contract, policy declarations, and separate MCP payload paths. OBSRV-007 verifies shared selectors and calculations, preserved flat MCP payloads, standalone-only listing, and session-local excerpt identity.
  - Use the [field sensitivity rules](../architecture-decision-records/README.md#field-sensitivity-and-unchanged-surfaces), including server-side projection by `(tool, read ID, schema)` and Mac-only paths. CTXRF owns the I5 bound at ref emission and D11/R4-21 when refs are surfaced.
- [x] `GAORI-REQ-RQOBS-009` Preserve the pre-cutover output, deliver four-host dual-read readiness before the single cutover, then synchronize affected docs and map verified requirements to named tests (005–007).
  - OBSRV-005 delivered Stage 1 flat compatibility and dual-read skills for AGY, Claude Code, Codex, and ZCode. OBSRV-006 delivered the source cutover, synchronized docs, and real binary and legacy fixtures. OBSRV-007 completed named traceability. Publication follows the consumer-first sequence in ADR-0025.

## RQCTX: Correlation context refs

These requirements define [CTXRF](../roadmap/README.md#ctxrf-correlation-context-refs) under accepted [ADR-0026](../architecture-decision-records/README.md#adr-0026-correlation-context-refs-as-opaque-attribution-hints). `CTXRF-001` (`GAORI-REQ-RQCTX-001` through `GAORI-REQ-RQCTX-004`) and `CTXRF-002` (`GAORI-REQ-RQCTX-005` and `GAORI-REQ-RQCTX-006`) are implemented and verified in source with named test mappings in the [requirements-to-test matrix](../requirements-test-matrix.md).

- [x] `GAORI-REQ-RQCTX-001` Validate correlation context refs against Interface Set v1 §7.1 grammar (`^aq:[a-z][a-z0-9]{0,31}:[a-z][a-z0-9-]{0,31}:[A-Za-z0-9][A-Za-z0-9._-]{0,186}$`), the 256-byte ref limit, the 16-ref cap, and the 4,096-byte UTF-8 `AQUARIUM_CONTEXT` JSON envelope (`{"v":1,"refs":[...]}` with strict integer `v == 1`, non-null `refs` array, no trailing data, unknown top-level keys ignored), and apply the explicit-then-ambient deduplicating merge rule (001).
- [x] `GAORI-REQ-RQCTX-002` Accept repeatable `--context-ref <ref>` on CLI `run` and `summarize` and per-start `context_refs` on MCP `start_configured_run` and `start_ad_hoc_run`, failing closed with exit `2` and non-echoing errors before execution or artifact creation on malformed, over-bound, `>16` pre-dedup explicit refs, or explicit configured redaction collisions, while ignoring malformed `AQUARIUM_CONTEXT` or dropping invalid, redacted, or excess ambient refs with a single non-echoing stderr diagnostic and keeping command exit status authoritative (001).
- [x] `GAORI-REQ-RQCTX-003` Store resolved `context_refs` only in `status.json` (outside the ten `status_hash` inputs) and `<command-id>.running.json` within the additive 8 KiB `safety.MaxContextRefsBytes` allowance above 64 KiB, keeping `summary.json`, `summary_sha256`, `BoundSummaryEvidence`, `raw_log_sha256`, failure and warning signatures, `excerpt_sha256`, and insights sample identity completely invariant; omit self `aq:gaori:run` refs for `--output-dir` runs and for scoped native IDs exceeding 187 bytes while preserving native observation; do not auto-compute `aq:git:repo:*` or `aq:git:worktree:*`; fail closed on malformed or over-cap on-disk `context_refs` while keeping legacy artifacts readable (001).
- [x] `GAORI-REQ-RQCTX-004` Preserve `AQUARIUM_CONTEXT` in CLI `gaori run` child environments while ensuring `gaori mcp` never reads `AQUARIUM_CONTEXT`, accepts no server-level default ref option, strips `AQUARIUM_CONTEXT` from every spawned child command and Git provenance probe environment without mutating global server process state, and reads no tool-specific environment variables (001).
- [x] `GAORI-REQ-RQCTX-005` Return recorded `context_refs` and bounded self `run_ref` (`"aq:gaori:run:<native-id>"` when `len(native_id) <= 187`, omitted when `> 187` per `R1-27`/`R4-18`) from `runs show` and `runs list`, add config-free single-flag `runs list --context-ref <ref>` exact-match filtering (rejecting repeated `--context-ref` with exit `2`), verify linked-worktree isolation under `--repo`, and keep MCP `list_runs` unchanged (002).
- [x] `GAORI-REQ-RQCTX-006` Advertise additive `"capabilities": ["context_refs"]` in `version --json` and `--version --json` under the narrow `ADR-0025`/`GAORI-REQ-RQDEV-003` amendment, synchronize user-interface, integration-guide, and skill documentation, complete `RQCTX` traceability, and pass the full development gate (002).

## Out of scope for v0.1 standalone setup

These are intentional current boundaries, not incomplete checked requirements or implicit roadmap commitments. Integration owners should also review [Not provided by Gaori v0.1](../integration-guide.md#not-provided-by-gaori-v01).

- External workflow orchestration, session management, or acceptance-state management.
- Selection or enforcement of the parent project's required test gates.
- Automatic issue tracker creation.
- Any rule that changes command pass/fail status.
- Live runtime state changes, credentials, secrets, or provider configuration.
