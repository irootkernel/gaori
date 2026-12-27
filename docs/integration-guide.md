# Gaori Parent-Project Integration Guide

Status: Current source-tree integration contract; published release notes identify released behavior
Audience: Projects that invoke Gaori or consume Gaori evidence

Gaori is an optional standalone execution and evidence-compression adapter for long or noisy test commands. It lets coding agents and other consumers inspect bounded evidence without pulling complete raw output into their working context. A parent project owns which tests are required and when and why they run; Gaori owns command execution, raw-log preservation, bounded extraction, and factual artifacts for an invocation routed through it.

## Integration boundary

```text
Parent project / CI / operator
  | chooses required checks, command, version, repository, run ID, and retention policy
  v
gaori
  | executes command and records factual evidence
  v
status.json + summary.json + summary.md + excerpts + raw.log
  |
  v
Watcher / evidence consumer / human reviewer
```

Gaori is not a test gate. Its availability does not decide whether a required test runs, and using it does not create an additional required check. The wrapped command's exit code is authoritative for that execution. Parsers and rules describe evidence quality; they cannot convert failure to pass. Gaori artifacts do not grant review acceptance, waiver, final acceptance, release, or runtime-activation authority.

The default adoption model is selective: route commands through Gaori when their output is large enough that compact summaries and excerpts reduce review or conversation-context cost. A project does not need to route every test through Gaori. A parent project may require Gaori as an evidence wrapper for particular commands, but that requirement is owned by the parent project's policy rather than by Gaori.

## Supported capability matrix

| Area | Current support | Integration note |
|---|---|---|
| Configured execution | Yes | `run <command-id>` reads `.gaori/tester.yaml`. |
| Configuration preflight | Yes | `config check` validates config and all stored rules without execution or artifacts. `--sample <raw-log>` additionally reports per-pattern redaction match and replaced-byte counts without echoing sample content. |
| Ad-hoc execution | Yes | `run [--parser <label>] [--timeout-sec <seconds>] --tag <tag> [--tag <tag> ...] -- <argv...>` can run without configured commands. |
| Existing-log processing | Yes | `summarize [--parser <label>] <raw-log>` copies and summarizes a log without rerunning the command. Its inferred result is not authoritative execution metadata. |
| Failure excerpt lookup | Yes | `excerpt --summary <path> <failure-id>` validates contained references and the 16 KiB bound before reading; MCP additionally binds excerpts to the finalized invocation checksum. |
| Parsers | Tiered | Seventeen labels are available: thirteen Supported and `dart-test`, `patrol`, `dotnet-test`, plus `gradle-test` Experimental. See the [parser support matrix](parser-support.md) for verification and limitations. |
| Parser discovery | Yes | `parsers list` and `parsers detect <raw-log>` report available labels and per-label candidate counts from an existing log without executing anything, loading config, creating artifacts, or selecting a parser. JSON-only `parsers catalog` adds the code-owned support tier and stable output family for every available label. |
| Project extraction rules | Yes | Strict YAML CRUD, provenance, fixture testing, and local proposals from a verified summary failure or explicit bounded raw span. |
| Rule proposal review | Yes | `rules proposals` and `rules show --proposal <name>` list and read local candidates under `.gaori/rule-proposals/`. Promotion remains the explicit `rules create --file <path>`; nothing is activated automatically. |
| Standalone artifacts | Yes | Collision-free `.gaori/runs/standalone/<UTC-timestamp>[-NNN]/` or `<output-dir>/runs/...`. |
| Parent run artifacts | Yes | `--run-id <id>` writes only under `.gaori/runs/scoped/<id>/artifacts/test/`, using atomic ordered publication and Unix single-writer slot locking (`exit 3` on live contention). |
| Live running marker | Yes | CLI `run` and both MCP start paths write a separate, non-authoritative, bounded redacted `<command-id>.running.json` marker before opening `raw.log` and unlink it only after `status.json` publication succeeds (`ADR-0024`). Intended for read-only out-of-process cockpit observers; `status.json` remains strictly terminal. |
| Evidence cleanup | Yes | `clean [--scope standalone\|scoped\|all] [--run-id <id>] (--older-than <Nd> \| --all) [--include-incomplete] [--dry-run]` applies an explicit operator policy to default completed standalone runs or explicitly selected scoped / incomplete unlocked runs while protecting live advisory-locked runs (`ADR-0027`). |
| Run listing | Yes | `runs list` defaults to completed standalone evidence. Both output modes page rooted status and optional marker observations with a default of 20, a maximum of 50, exact-match `--context-ref <ref>` filtering, and selector-bound `--cursor` continuation. |
| Run-addressed observation | Yes | `runs show` reads terminal evidence and marker liveness (including bounded `run_ref` and recorded `context_refs`). Run-addressed `excerpt` verifies one retained failure excerpt. Both accept an expected attempt ID. |
| Correlation context refs | Yes | Repeatable CLI `--context-ref <ref>` (`run`, `summarize`), CLI-only ambient `AQUARIUM_CONTEXT`, and per-start MCP `context_refs` attach up to 16 opaque attribution refs in `status.json` (outside `status_hash`) and `.running.json`; `runs list --context-ref` filters by exact match and `version --json` advertises `"capabilities": ["context_refs"]` (`ADR-0026`). |
| Historical command insights | Yes | `runs stats <command-id>`, caller-elapsed `runs estimate <command-id> --elapsed-ms <ms>`, MCP `get_command_stats`, and session-local MCP `estimate_run` derive deterministic versioned results by scanning default standalone evidence newest-first (leaving `artifacts.ListStandalone` and MCP `list_runs` unchanged), with optional exact Git revision and dirty-state selection. Foreign commands are ignored without incrementing `skipped_runs`; wall-clock skew (`duration_ms >= 0 && !ended_at.Before(started_at)`) is accepted without skipping; non-execution `summarize` runs and individual corrupt regular-file JSON runs are skipped (`skipped_runs++`, zero `stderr` on exit-`0` reads); and symlink, non-regular-file, and path-containment violations fail closed with exit `3`. They execute nothing, create nothing, and never open raw logs. |
| Read-only status skill | Yes | The independently installed `skills/use-gaori-status/` package forwards historical or already-identified same-session questions to executable CLI/MCP calculations. It performs no arithmetic, execution, lifecycle, recovery, cleanup, or evidence inspection and is never installed by Gaori. |
| Human output | Yes | Compact console output, Markdown summary, and bounded excerpts. |
| Machine output | Yes | The nine advertised CLI observation schemas wrap JSON reads in `data` and report typed errors. `runs list` also returns `page.next_cursor`. Run and summarize JSON retain explicit artifact paths, and summary and status JSON remain separate evidence files. |
| Redacted derived evidence | Yes | Configured redaction covers surfaced metadata, summaries, status, warnings, failures, and excerpts. |
| Original raw evidence | Yes | Raw logs are preserved and intentionally not redacted. |
| Timeout | Yes | A timed-out command retains partial evidence and uses status `timed_out` with exit code `124`. |
| Operator interruption | Yes | Unix SIGINT/SIGTERM process-group behavior is covered by built-binary tests; non-Unix builds signal the direct child and have a narrower guarantee. |
| Local MCP lifecycle | Yes | `gaori mcp` provides session-local asynchronous start, bounded revision wait, terminal await, explicit cancel, bounded excerpt, completed-evidence listing, command statistics, and ephemeral live-estimate tools over STDIO. |
| Deterministic binary selection | Yes | The bundled Python 3 resolver selects an explicit environment, metadata, or versioned toolchain binary and never falls back to `PATH`. |

Global options are position-independent within the Gaori-owned argument prefix. Integrations may use either `gaori --json run unit` or `gaori run unit --json`; arguments after an ad-hoc `--` boundary are never interpreted as Gaori globals.

## Large-log resource boundary

Captured CLI/MCP execution streams raw bytes to disk while computing the full-log
digest and retaining a 256 KiB capture window. Summarize copies with a fixed
buffer and evaluates its full-input heuristic over the owned raw artifact with
bounded reader state. Since FLOG-009 ([ADR-0023](architecture-decision-records/README.md#adr-0023-complete-log-analysis-with-input-proportional-memory)),
extraction and excerpt materialization analyze the complete raw log: a capture
larger than the window is reread once and verified against its byte count and
digest. Analysis memory therefore grows with input bytes, lines and candidates,
and concurrent analyses add their memory; host memory remains a practical limit.
A reload failure is artifact exit `3` with no new derived artifacts. The earlier
[resource campaign](implementation-tips/README.md#bounded-memory-resource-campaign)
qualified the historical LOMEM candidate only. `make test-deploy` (`make test-deploy-e2e`,
introduced in FLOG-012 as `make test-memory`)
runs a finite complete-log resource smoke that gates correctness and completion
and records Gaori-only memory without a threshold. Linux resource scaling is
unmeasured.

The implemented [LOMEM](roadmap/README.md#lomem-bounded-memory-log-processing)
pipeline covers capture, import, inference and materialization. Its
[RQMEM contract](specs/README.md#rqmem-bounded-memory-log-processing)
preserves commands, config, MCP, artifact schemas, watcher hashes and original
raw bytes. FLOG-009 keeps those contracts and replaces only the tail-selection
semantics for runs and summarize: early failures beyond the former window are now
extracted, so large-log summaries and watcher hashes can change. No integration
migration or consumer change is required. Raw disk use remains proportional to
log size. Summarize's full-input failure inference stays separate from
extraction. FLOG-010 likewise makes `parsers detect` scan the complete log, so
its counts for a large log can change; its JSON fields are unchanged.

## Not provided by Gaori v0.1

These are current boundaries, not hidden partial features:

- Selection or enforcement of the parent project's required test gates.
- Test planning, test generation, code review, or acceptance decisions.
- External orchestration, workflow/session management, or acceptance-state management.
- A resident watcher daemon, filesystem running-state heartbeat, or durable progress service. `status.json` remains strictly terminal (never `running`); while CLI `run` and both MCP start paths write a separate, non-authoritative `<command-id>.running.json` marker with a Unix advisory lock for read-only out-of-process cockpit observation (`ADR-0024`), the marker is not a heartbeat, ledger, control plane, or restart-recovery mechanism. An attached MCP client uses the ephemeral session-local lifecycle (`await_run`) rather than polling `.running.json` or `runs list` for liveness. The read-only `list_runs` tool reads finished `status.json` artifacts and is not a ledger, a heartbeat, or restart recovery.
- Automatic issue creation, release, push, install, update, or runtime activation.
- Automatic generic-parser fallback after a specialized parser misses.
- Automatic parser selection or reparsing. `parsers detect` reports candidates for a log; the operator or agent still passes `--parser <label>` explicitly, and Gaori never re-summarizes a completed run on its own.
- Redaction of the original raw log or of literal artifact-reference paths.
- Automatic promotion of `.gaori/rule-proposals/` into active project rules.
- Automatic retention, scheduled cleanup, and cleanup of caller-selected `--output-dir` directories. (Explicit operator `gaori clean` supports `--scope scoped|all`, `--run-id <id>`, and `--include-incomplete` per `ADR-0027` while protecting live advisory-locked runs.)
- Consumer-specific evidence snapshots. Consumers should use or normalize the existing status, summary, and raw-log references.
- A bundled CI-provider workflow or a cross-platform release matrix. The repository tests platform-neutral behavior plus additional Unix-only install, process-group, and signal behavior.

Adopted implementation work is recorded in `roadmap/README.md`, active dossiers and future epic candidates in `todo/README.md`, and small postponed findings in `deferred-feedback/README.md`; none of them broaden the boundaries above. The boundaries are not future commitments; a new requirement and roadmap item should be approved before broadening them.

## Portable config and local state

Keep Gaori runtime state ignored while allowing Git to track portable project config and reviewed active rules. Replace a blanket `.gaori/` entry with:

```gitignore
.gaori/*
!.gaori/tester.yaml
!.gaori/tester/
.gaori/tester/*
!.gaori/tester/rules/
.gaori/tester/rules/*
!.gaori/tester/rules/*.yaml
```

This exposes only `.gaori/tester.yaml` and direct `.yaml` files in `.gaori/tester/rules/` for source control. Commit them when they describe portable project commands and reviewed extraction policy. Keep `.gaori/toolchain.yaml`, `.gaori/rule-proposals/`, `.gaori/runs/`, and all other `.gaori/` content local. Never commit secrets, machine-specific command arguments, or an absolute `gaori.binary_path`.

Gaori does not create this ignore policy, distribute config, or stage files. The parent project owns review and source-control decisions. Use an external `--config` path or a tagged ad-hoc run for machine-specific commands instead of adding local values to shared config.

## 1. Select and verify the binary

For ordinary local use, install and verify the pinned release:

```bash
go install github.com/irootkernel/gaori@v0.1.20
gaori --version
```

For deterministic automation, prefer the bundled resolver and one explicit source:

1. `GAORI_BIN=/absolute/path/to/gaori`
2. `.gaori/toolchain.yaml` `gaori.binary_path`
3. `.gaori/toolchain.yaml` `gaori.cli_version`, resolved under `${GAORI_TOOLCHAIN_ROOT:-$HOME/.local/gaori/toolchains}`

Example portable version selection:

```yaml
schema_version: "gaori.toolchain.v1"
gaori:
  cli_version: "0.1.20"
```

Validate selection before invoking Gaori:

```bash
scripts/gaori-toolchain --toolchain-status
scripts/gaori-toolchain --version
```

The resolver requires Python 3.10 or newer, absolute executable overrides, and an exact semantic-version match for metadata-selected binaries. It deliberately does not search `PATH`.

Use `gaori version --json` or `gaori --version --json` for the CLI handshake. Both emit exactly `name`, single-`v` `version`, `capabilities` (`["context_refs"]`), `read_schemas`, and `errors`. The nine closed schema declarations are in ascending command order. The 14 error entries are in ascending code order and each has exactly `code`, `exit_code`, `action_class`, and `retryable`. Invalid version arguments exit `2` with a diagnostic on stderr. See the [ADR-0025 command matrix](architecture-decision-records/README.md#i4-command-matrix-envelopes-and-handshake), [error table](architecture-decision-records/README.md#typed-errors-and-pre-dispatch-behavior), and [ADR-0026](architecture-decision-records/README.md#adr-0026-correlation-context-refs-as-opaque-attribution-hints).

Admit CLI success envelopes by the intersection of the selected binary's `read_schemas` and the consumer's command schema table. Decode by the exact admitted top-level `schema` value and preserve supported flat forms. A binary without `read_schemas` admits no envelopes. The source skills apply this rule on AGY, Claude Code, Codex, and ZCode. See the [CLI read contract](../skills/use-gaori/references/read-json.md).

The Stage 1 `v0.1.21` source has two advertised reads and keeps existing flat output. OBSRV-006 switches all observation reads in one CLI source cutover for `v0.2.0`. (Untagged intermediate `v0.1.21` and `v0.2.0` tags were later consolidated into the single Sync Window 1 `v0.2.1` release trajectory; see [CHANGELOG.md](../CHANGELOG.md) and [ADR-0027](architecture-decision-records/README.md#adr-0027-scoped-excerpt-namespacing-resilient-insights-sampling-and-extended-operator-cleanup).) After exact schema admission, take the read payload from `data`. Legacy consumers can recognize pre-cutover shapes independently. `parsers list` and `parsers catalog` have `target: "none"` and use a neutral working directory without target flags. For `target: "repo"`, pass `--repo` with the selected worktree. A missing required read, unknown policy key, or target mismatch makes the tool incompatible. Treat `remote: false` and invocations with declared `local_flags` as Mac-only. The `lock` effect marks bounded marker probing.

## 2. Define project commands

Create `.gaori/tester.yaml`:

```yaml
version: 2
commands:
  unit:
    command: ["go", "test", "./..."]
    tags: [go, unit]
    parser: go-test
    timeout_sec: 600
  e2e:
    command: ["pnpm", "playwright", "test"]
    tags: [e2e, web]
    parser: playwright
    timeout_sec: 1800
noise_filters:
  - "Browserslist: caniuse-lite is outdated"
redaction:
  patterns:
    - name: credential
      regex: '(?i)(token|api[_-]?key)=\S+'
      replace: '$1=<redacted>'
```

Integration rules:

- Use argv arrays, not a shell command string. Add `sh -c` explicitly only when shell behavior is required.
- Choose the specialized parser only when the command emits that runner's output. Use `generic` for other output.
- Set `timeout_sec` from `1` to `86400`; invalid config fails before execution.
- Command IDs, run IDs, rule IDs, and tags must match `[A-Za-z0-9][A-Za-z0-9_-]*`.
- Config and rule files accept one YAML document, reject unknown fields, and use Go RE2 regex syntax.
- Config YAML and stored/imported rule YAML are limited to 256 KiB; oversized inputs fail with config exit code `2` before commands or rule/proposal writes. `rules test` fixtures, legacy `rules propose --raw-log` sources and `config check --sample` read the complete regular file at any size; a legacy proposal's selected span must be 1 to 256 KiB of original bytes. `rules propose --summary ... --failure ...` first binds the exact summary to its matching adjacent status artifact, then may checksum a larger adjacent raw log as a stream while capturing only the selected bounded failure span.
- Tags are sorted and deduplicated. A rule applies when its parser matches and all of its tags are present on the run; multiple active rules may apply to one raw log.

### Run dynamically selected commands

Use a tagged ad-hoc run when a coding agent or operator selects a narrow command that is not practical to predeclare:

```bash
gaori run --parser go-test --tag go --tag unit -- \
  go test ./internal/usecase/hook -run TestReconcileRewrite -count=1
```

The caller chooses both the command and parser. Omitting `--parser` preserves the `generic` default. Tags select project rules and do not select a parser; applicable rules still require an exact parser match and all of their tags. A specialized-parser miss never retries generic extraction and never changes the child command's authoritative result.

Explicit parser selection is valid only before the `--` boundary of a tagged ad-hoc run. It cannot override a configured command. Missing, empty, repeated, or unsupported parser values and configured-command misuse fail with exit code `2` before child execution or completed evidence creation. A child argument named `--parser` after the boundary is passed through unchanged.

Ad-hoc execution can operate without `.gaori/tester.yaml`. In that case Gaori still preserves raw output and applies the selected built-in parser, but the redaction and noise filters defined in that config file are unavailable. Project extraction rules live separately under `.gaori/tester/rules/` and still apply whenever their parser and all their tags match the run. Parent guidance should distinguish this from configured command execution, which requires the local config.

## 3. Choose an invocation layout

Use standalone mode for local or independent automation:

```bash
gaori run unit
```

Use a parent-owned run ID when evidence must attach to an existing parent run:

```bash
run_id=parent-run-001
gaori --run-id "$run_id" run unit
```

The parent must create a safe identifier before invocation; Gaori validates it and creates the artifact directory. Do not derive run IDs from secrets or untrusted path fragments. Standalone mode allocates a new directory for every operation, but `--run-id` uses fixed filenames: invoking the same command ID again under the same run ID replaces that command's prior artifacts. The parent owns run/command uniqueness and retry retention.

Use compact JSON on stdout when the caller needs returned artifact paths:

```bash
run_id=parent-run-001
gaori --json --run-id "$run_id" run unit
```

The Gaori process exits with the test command's non-zero code when available. Callers must capture output and artifact paths without treating every non-zero Gaori process as an infrastructure failure.

### Apply an explicit standalone retention policy

Preview before applying the parent project's chosen age:

```bash
gaori clean --older-than 30d --dry-run
gaori clean --older-than 30d
```

Use `--all` only when all eligible runs in the selected scope are intentionally disposable. Under default `--scope standalone`, omitting both `--older-than <Nd>` and `--all` (or supplying both) fails with exit code `2` and deletes nothing; `--scope scoped` and `--scope all` require `--all` and reject `--older-than <Nd>` with exit code `2`. Add `--run-id <id>` only with explicit `--scope scoped` or `--scope all` (under `--scope all`, it restricts only the scoped portion), and `--include-incomplete` to delete unlocked incomplete or `abandoned` runs while live advisory-locked runs and `unknown`-lock non-terminal markers stay protected during command-start inspection. Non-state nested symlinks/special files inside a verified owned run directory are unlinked via `os.Root.RemoveAll` without following them; top-level symlinks, symlinked scoped `artifacts`/`test`, symlinked/non-regular top-level state files, and `.gaori` escapes still fail closed with exit `3`. Project config/rules/proposals/toolchain metadata and `--output-dir` evidence are never touched. `--json` returns deterministic selection, deletion, byte, and skipped counts. The parent still owns the retention policy and coordination with evidence consumers.

## 4. Consume artifacts by purpose

With `--run-id`, artifacts are written under:

```text
.gaori/runs/scoped/<run_id>/artifacts/test/<command-id>.status.json
.gaori/runs/scoped/<run_id>/artifacts/test/<command-id>.summary.json
.gaori/runs/scoped/<run_id>/artifacts/test/<command-id>.summary.md
.gaori/runs/scoped/<run_id>/artifacts/test/<command-id>.raw.log
.gaori/runs/scoped/<run_id>/artifacts/test/<command-id>.running.json   # non-authoritative; present while running, briefly during publish-to-unlink, or abandoned
.gaori/runs/scoped/<run_id>/artifacts/test/.<command-id>.running.lock # hidden Unix fixed-slot writer lock
.gaori/runs/scoped/<run_id>/artifacts/test/excerpts/<command-id>-<failure-id>.log
```

Derived artifacts are published atomically via same-directory hidden temporary files (`os.Root` rename) in strict order: `excerpts/*.log` -> `summary.md` -> `summary.json` -> `status.json`. Scoped `--run-id` runs name excerpts `excerpts/<command-id>-<failure-id>.log` using the unredacted literal `<command-id>` while standalone and `--output-dir` runs keep `excerpts/<failure-id>.log`; legacy scoped summaries recording `excerpts/<failure-id>.log` remain readable without backfill (run-addressed `excerpt` retains `excerpt_sha256` authentication). Every run and `summarize` execution echoes a random per-execution `attempt_id` in `summary.json` and `status.json` (and in `<command-id>.running.json` for runs) outside the ten `status_hash` inputs; legacy artifacts without `attempt_id` remain readable without backfill.

New terminal status artifacts use `schema: gaori-status.v1`. They echo the captured Git pair when available and record whether any redaction patterns were configured. Status `duration_ms` matches the summary for executions and is `null` for `summarize`, whose summary keeps `0`. The status `summary_sha256` covers each retained failure's `excerpt_sha256`, which hashes the exact published excerpt bytes. Legacy artifacts can omit these additions.

Consume them in this order:

1. Use the process exit code as the immediate execution result.
2. Poll `status.json` for compact, deterministic state and deduplication.
3. Read `summary.json` for structured evidence or `summary.md` for human review.
4. Read bounded excerpts for individual failures.
5. Open or transmit the raw log only under the parent project's sensitive-data policy.

Do not rewrite artifact-reference fields before resolving them. Redaction intentionally leaves those paths literal while redacting surfaced command metadata and extracted content.

## 5. Interpret result and evidence quality separately

The parent project should model three dimensions:

| Dimension | Fields | Meaning |
|---|---|---|
| Command result | `status`, `exit_code` | Authoritative execution outcome |
| Evidence quality | `extractor_status` | `precise`, `partial`, `degraded`, or `no_match` |
| Evidence completeness | `failures_truncated`, `warnings_truncated` | Whether the summary omitted records of that kind |

Important cases:

- A failed, timed-out, or killed command stays non-pass even if extraction is `degraded`.
- A specialized-parser miss after a passing command is `passed` plus `no_match`.
- A run or summarize raw log of any size is extracted completely; raw size alone never reports `degraded`, and a passing command remains `passed` with exit code `0`.
- Summary JSON retains at most 50 failures and 50 warnings. `failure_count` and `warning_count` equal the retained array lengths; a true truncation field means additional records were omitted by the record or byte budget and the evidence quality is `degraded`.
- An extraction internal error after a passing command leaves artifact `exit_code: 0`, sets artifact `status: internal_error`, and makes Gaori exit `4`.
- `summarize` has no authoritative process result; inferred status is evidence interpretation only.

See the [architecture extraction policy](architecture/README.md#failure-and-degraded-extraction-policy) for the full state table.

## 6. Poll without an agent

`status.json` is the stable terminal watcher boundary. Gaori materializes it last in strict atomic order after command execution and extraction finish; it never writes `running` into `status.json` and emits no heartbeat. For read-only out-of-process cockpit observers, CLI `run` and both MCP start paths separately publish a non-authoritative, bounded redacted `<command-id>.running.json` marker before opening `raw.log` and unlink it conditionally (`os.SameFile`) only after `status.json` publication succeeds (`ADR-0024`). On Unix, fixed-path `--run-id` runs and `summarize` serialize writers via `.<command-id>.running.lock` plus a single non-blocking `LOCK_SH|LOCK_NB` probe on any existing marker, failing a contending invocation closed with artifact exit `3` before opening or truncating any artifact. `summarize` writes no running marker and unlinks any stale unlocked marker on a fixed `--run-id` slot only after `status.json` publication succeeds (skipped when advisory locking is unsupported).

A raw-log open, streaming, close, validation, or later materialization failure exits with artifact code `3` and does not publish a new `status.json`. On any error path after `<command-id>.running.json` is published, Gaori releases its locks and retains the unlocked `<command-id>.running.json` on disk without modifying or deleting any earlier `status.json`, so an out-of-process observer classifies the fixed slot as `abandoned` rather than mistaking an older attempt's `status.json` for the failed attempt's completion (`GAORI-REQ-RQMEM-007`). A subsequent fixed-path rerun atomically replaces the stale marker. Coding agents still rely on MCP `await_run` (or parent process state for CLI) and must not poll `<command-id>.running.json` or `runs list` for liveness.

A watcher that suppresses duplicate notifications must hash exactly this ordered input set:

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

Gaori also writes `status_hash` from these final, redacted surfaced values; `attempt_id` and any other additive fields stay outside these ten ordered inputs so unchanged evidence produces an identical `status_hash`. Each `failure_signatures` and `warning_signatures` entry is the SHA-256 of the redacted signature text as a JSON decoder reads it from the summary, with one U+FFFD per invalid UTF-8 byte; the field set and formula are unchanged. A run whose signature contained invalid UTF-8 therefore gets a different `status_hash` than earlier builds produced, while valid UTF-8 runs are unchanged. A parent watcher owns polling frequency, notification policy, retries, retention, and any transition into an external state store.

An attached coding agent may instead use `gaori mcp` after verifying, from host evidence tied to the running connection, that the server's launch repository, required inherited environment, selected config, and intended output directory match the selected check. An explicit absolute output directory may be outside the repository; verify the raw-log destination before starting. A shared command ID, server version, changed host configuration, or agent shell environment does not prove that binding. When it cannot be established, use a new CLI invocation with an explicit canonical `--repo`, selected overrides, and required environment before any start. A config-free ad-hoc run does not need `config check`; its returned `command` is a generated ID, so compare the redacted summary `command_argv` with the retained start arguments where possible. Once a run starts, retain its original invocation or process identity rather than rerunning it to switch transports. For a correctly bound MCP server, start a run, then call `await_run` with only the returned invocation ID when terminal completion is the next required event. `await_run` has no Gaori-owned timeout; host cancellation or timeout ends only that waiter, and the same session-local invocation may be awaited again. Use `wait_run` with the returned revision when bounded phase or revision observation is required. Omit ad-hoc and wait timeouts for their 600-second and 50-second defaults; explicit values must be non-null positive JSON integers within the advertised schema bounds. Use `cancel_run` only for explicit cancellation. Its `accepted: true` means that call recorded the first cancellation request for an unfinished invocation; it does not guarantee a `killed` final result or stop evidence materialization. Repeated requests and requests after `finished` return false, and every caller must wait for `finished` before consuming the authoritative status and exit code. This avoids OS process polling but does not create durable state. Closing stdin at a newline-delimited frame boundary cancels active runs with exit `0`: after every in-flight process-start gate resolves and cancellation is delivered, the server drains artifacts for at most three seconds. The gate wait prevents late child creation and is not part of that drain budget. A truncated final frame exits `4`, while SIGINT/SIGTERM use the same shutdown ordering and exit `130`/`143`. If the MCP server disconnects, reconcile the command and final artifacts before retrying; a new server cannot recover the old invocation ID.

For read-only timing questions, call `get_command_stats` for a configured command or call `estimate_run` once for an invocation already owned by the same attached server. The live tool records only the first executing transition time: queued and materializing runs have no ETA, executing configured runs use the shared historical calculation, and finished runs return the authoritative result and actual duration. Ad-hoc estimates are explicitly unsupported. Insight calls do not poll, wake a waiter, increment a revision, or affect cancellation, and a new MCP server cannot recover their invocation identity or elapsed-time origin.

### Run-addressed observation

Use `runs show [--attempt-id <uuid>] <native-id>` to read a default standalone or scoped slot. Use `excerpt [--attempt-id <uuid>] <native-id> <failure-id>` for verified retained content. Send the last observed attempt ID when following a failure in a rerunnable slot. A different attempt requires refreshing the selection. The local `excerpt --summary` form shares `gaori.excerpt/v1` and carries `data.excerpt_path` instead of run and digest metadata.

The success envelope has `schema`, `tool_version`, `source.revision`, and `data`. For `runs list`, the revision hashes the exact emitted `data` bytes, a newline, and the exact emitted `page` bytes. Other reads hash only their emitted `data` bytes. Continue with `page.next_cursor` and the same normalized selectors until the cursor is `null`. The cursor stores the last ordering key, so continuation works when the anchor is removed or moves. Scoped reruns can cross page boundaries. On `cursor_invalid`, refresh from the first page. See the [CLI listing contract](user-interface.md#run-listing-notes).

Error stdout has exactly `schema`, `tool_version`, and `error` with `code` and `retryable`. Use the real exit and the handshake table. For `runs show` and run-addressed `excerpt`, `publish_in_progress` is retryable and requires a verified summary digest mismatch while the marker lock is held. For those reads and `runs list`, instability that persists across one retry yields `artifact_integrity_error`. A marker's liveness describes a read-time advisory lock probe. Completion stays on MCP `await_run` or the CLI process handle.

MCP stays on JSON-RPC. `list_runs` returns a flat, standalone-only inventory, `get_command_stats` and `estimate_run` retain their flat payloads, and `get_excerpt` remains session-local.

For remote delivery, project each admitted `(tool, read ID, schema)` through a registered server-side allowlist, including nested arrays and objects. Deny delivery without a registered DTO. Keep path-bearing fields such as `run_dir`, `summary_json`, `config_path`, `sample_path`, `failure.file`, `stack_top`, `failure.excerpt`, and `recurring_failures[].latest_summary_path` on the Mac. Escape and render untrusted text inertly, including verified run-addressed excerpt `content`, and surface `redaction_configured: false`. See the [ADR-0025 sensitivity table](architecture-decision-records/README.md#field-sensitivity-and-unchanged-surfaces).

### Correlation context refs

Gaori implements Interface Set v1 I5 correlation context refs as opaque attribution hints under accepted [ADR-0026](architecture-decision-records/README.md#adr-0026-correlation-context-refs-as-opaque-attribution-hints) (Gul repository `irootkernel/gul`, `docs/aquarium-interfaces/README.md`, "Aquarium interface set v1", Rev 1.7.0, D56, commit `148b86b0a2049e9e1ed99249b019032962f3218a`):

- **Handshake advertisement**: `gaori version --json` and `gaori --version --json` advertise `"capabilities": ["context_refs"]` alongside `name`, `version`, `read_schemas`, and `errors`. Plain-text `version` is unchanged.
- **Inputs and MCP isolation (D13)**: CLI `run` and `summarize` accept repeatable `--context-ref <ref>` and read CLI-only ambient `AQUARIUM_CONTEXT` (`{"v":1,"refs":[...]}` up to 4,096 UTF-8 bytes, strict integer `v == 1`); CLI `gaori run` leaves `AQUARIUM_CONTEXT` in the child environment. `gaori mcp` accepts optional per-start `context_refs` on `start_configured_run` and `start_ad_hoc_run`, never reads `AQUARIUM_CONTEXT`, provides no server-level default ref option, and strips `AQUARIUM_CONTEXT` from every spawned child command environment. Gaori reads no tool-specific environment variables.
- **Validation, merge, and storage (D10, D11, D25, R4-21)**: every ref matches §7.1 grammar (`^aq:[a-z][a-z0-9]{0,31}:[a-z][a-z0-9-]{0,31}:[A-Za-z0-9][A-Za-z0-9._-]{0,186}$`) and `<= 256` UTF-8 bytes. Explicit refs fail closed with exit `2` (non-echoing) before execution or artifact creation when malformed, `> 256` bytes, `> 16` explicit refs, or altered by configured redaction. Resolved refs merge explicit first then ambient, deduplicated up to 16 refs; ambient errors never fail a run and emit at most one non-echoing stderr warning. Refs are stored only in `status.json` (outside `status_hash`) and `<command-id>.running.json` within a 72 KiB cap (`64 KiB` + `8 KiB` additive allowance), leaving `summary.json`, `summary_sha256`, `raw_log_sha256`, signatures, `excerpt_sha256`, and insights calculations strictly invariant. Gaori does not auto-compute `aq:git:repo:*` or `aq:git:worktree:*` (§7.3).
- **Observation filtering and bounded self-refs (D4, R1-27, R4-18)**: `runs list --context-ref <ref>` is a single-value, config-free exact-match filter across standalone, scoped, and `--include-running` marker rows, bound into keyset `--cursor` continuation (`cursor_invalid` on mismatch or omission). Both `runs list` and `runs show` surface recorded `context_refs` (`omitempty`) and bounded `run_ref` (`"aq:gaori:run:<native-id>"` when `len(native_id) <= 187`, omitted when `> 187`, while keeping full `native_id` observable). A `run_ref` is unique per worktree only: observers key a run by worktree plus `run_ref`, use any project ref for grouping only, and use `attempt_id` to distinguish attempts within a rerunnable scoped slot. Caller-selected `--output-dir` runs get no `aq:gaori:run` ref and stay excluded from observation reads (D4). Runs are scoped per invoking worktree under `--repo`; two linked worktrees holding the same scoped run ID and command ID remain isolated. MCP `list_runs` keeps its flat standalone-only contract without `context_refs` filtering.

## 7. Integrate another evidence consumer

Treat Gaori output as factual test evidence only. A consumer should:

- preserve the command result and `extractor_status` independently;
- inspect truncation fields before treating the retained failure/warning arrays as complete;
- preserve resolvable status, summary, and raw-log references;
- normalize references on the consumer side when its schema differs;
- not infer review, waiver, final, or acceptance state from Gaori artifacts.

Gaori remains standalone and imposes no evidence-consumer runtime dependency.

## Rollout checklist

- [ ] Identify the long or noisy commands that benefit from Gaori; do not turn this list into an additional test gate.
- [ ] Pin and verify one Gaori version.
- [ ] Ignore `.gaori/` runtime state and re-include only `.gaori/tester.yaml` and reviewed `.gaori/tester/rules/*.yaml`.
- [ ] Commit portable project config and active rules after confirming they contain no secrets, absolute paths, or machine-specific arguments.
- [ ] Exercise one passing and one failing command through Gaori.
- [ ] Exercise one dynamically selected tagged command with its explicit parser, including a child `--parser` passthrough probe when the parent tool uses that argument.
- [ ] Exercise timeout handling for at least one long-running command.
- [ ] Confirm the selected parser recognizes the parent project's real logs; treat `degraded` as a rule/parser improvement signal.
- [ ] Confirm tags are not being used as implicit parser selectors and that specialized parser misses do not fall back to `generic`.
- [ ] Confirm redaction in summary, status, excerpts, and console output using representative secrets.
- [ ] Confirm raw-log storage and sharing follow the parent project's sensitive-data policy.
- [ ] Verify the caller preserves underlying exit codes and does not treat parser quality as pass/fail.
- [ ] If using `--run-id`, verify all paths stay inside the matching run and the consumer resolves literal references unchanged.
- [ ] If polling, contract-test the status fields and ordered watcher hash inputs.
- [ ] Record which component owns retries, notifications, acceptance, and retention; when using `gaori clean`, record the explicit selector and consumer-coordination policy.

## Compatibility and upgrades

Pin Gaori by semantic version and run the parent project's passing/failing integration fixtures before upgrading. Changes to config, status/summary fields, exit semantics, parser behavior, redaction boundaries, or artifact layouts require synchronized updates to requirements, architecture, user documentation, and executable contract tests in this repository.

### Schema v2 tag migration

Schema v2 is a breaking replacement for the single-lane contract:

| Schema v1 surface | Schema v2 replacement |
|---|---|
| `version: 1` | `version: 2` |
| command or rule `lane: unit` | `tags: [unit]`, optionally with additional selector dimensions |
| `run --lane unit -- <command...>` | `run --tag unit [--tag <tag> ...] -- <command...>` |
| `rules propose --lane unit ...` | `rules propose --tag unit [--tag <tag> ...] ...` |
| summary/status `"lane": "unit"` | canonical JSON array `"tags": ["unit"]` |
| lane-derived ad-hoc command IDs | `adhoc-<UTC timestamp>` command IDs independent of tags |

There is no v1 decoder or `--lane` compatibility alias. Old config, rule fields, and CLI flags fail closed with config exit code `2` before command execution. Consumers that hash status fields must insert comma-joined canonical tags immediately after `command_id` in the ordered watcher input.

For exact CLI syntax and a complete tested rule fixture, see the [CLI reference](user-interface.md). For JSON shapes and path-safety semantics, see the [architecture](architecture/README.md).

## Development builds

Use the root `make build`, `make install`, and `make install-toolchain` targets for supported source development and installation. Gaori no longer exposes the aquarium-dev producer targets. The CLI and session-local STDIO MCP interfaces and both native skills remain supported independently of that retired development channel.

Aquarium owns retirement of shared manager enrollment, command selectors, generations, launcher, and MCP infrastructure. Removing Gaori's source producer does not detach or delete host-managed state. No Gaori controller, resident service, or Haepari resource is required by this removal.

Source-checkout development and release-helper execution use the pinned
[development toolchains](development-toolchains.md). The Gaori binary does not
acquire these development dependencies.
