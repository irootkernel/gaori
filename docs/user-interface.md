# Gaori User Interface

Status: Current source-tree interface; complete through `RSTAT`, `LIVEM` (`RQLIV`), `OBSRV` (`RQOBS`), `CTXRF` (`RQCTX`), and `WFFIX`
Scope: CLI and local STDIO MCP interfaces for Gaori v0.2

This is the complete command reference. First-time users should begin with the repository [README](../README.md); parent-project owners should use the [integration guide](integration-guide.md) for ownership boundaries and adoption steps.

The complete hierarchy has built-in help. `gaori --help`, `gaori help <command>`, `<command> --help`, and `gaori help rules <subcommand>` write plain text to stdout and exit `0`. A `--help` argument after the ad-hoc `--` boundary belongs to the child command.

## Interface principles

- CLI-first and script-friendly.
- Deterministic output paths.
- Human-readable Markdown summaries plus machine-readable JSON.
- No hidden pass/fail overrides.
- Compact console output; details live in artifacts.
- Raw logs are preserved as source evidence and may contain unredacted values.
- Redaction covers surfaced command metadata and extracted failure/warning content, including argv, identifiers, tags, source paths, test names, and stack entries.
- Artifact-reference fields remain literal and usable. Do not put secrets in run IDs, command IDs, output directories, or other path components.

## Primary commands

```bash
gaori run [--context-ref <ref> ...] <command-id>
gaori run [--context-ref <ref> ...] --tag <tag> [--tag <tag> ...] -- <command...>
gaori run [--parser <parser>] [--timeout-sec <seconds>] [--context-ref <ref> ...] --tag <tag> [--tag <tag> ...] -- <command...>
gaori summarize [--parser <parser>] [--tag <tag> ...] [--context-ref <ref> ...] <raw-log>
gaori excerpt --summary <summary-path> <failure-id>
gaori excerpt [--attempt-id <uuid>] <native-id> <failure-id>
gaori clean [--scope standalone|scoped|all] [--run-id <id>] (--older-than <Nd> | --all) [--include-incomplete] [--dry-run]
gaori runs list [--scope standalone|scoped|all] [--run-id <id>] [--include-running] [--tag <tag> ...] [--status <status>] [--context-ref <ref>] [--limit <1..50>] [--cursor <token>]
gaori runs show [--attempt-id <uuid>] <native-id>
gaori runs stats <command-id> [--git-revision <full-object-id>] [--include-dirty] [--limit <1..50>]
gaori runs estimate <command-id> --elapsed-ms <1..86400000> [--git-revision <full-object-id>] [--include-dirty] [--limit <1..50>]
gaori config check [--sample <raw-log>]
gaori parsers list
gaori parsers detect <raw-log>
gaori --json parsers catalog
gaori mcp
```

## MCP server

`gaori [--repo <path>] [--config <path>] [--output-dir <path>] mcp` serves newline-delimited MCP over stdin/stdout. It rejects operands, `--json`, and `--run-id`; it does not open a socket or detach commands.

The server exposes `start_configured_run`, `start_ad_hoc_run`, `get_run`, `wait_run`, `await_run`, `cancel_run`, `get_excerpt`, `list_runs`, `get_command_stats`, and `estimate_run`. Starts return a session-local invocation ID immediately. Both start tools accept optional per-start `context_refs` (up to 16 validated opaque correlation refs); `gaori mcp` never reads ambient `AQUARIUM_CONTEXT`, accepts no server-level default ref option, and strips `AQUARIUM_CONTEXT` from every spawned child command environment (`ADR-0026`). Start tools are mutating and leave destructive/open-world hints at their conservative MCP defaults because child argv may have arbitrary effects. Omitted `start_ad_hoc_run.timeout_sec` defaults to 600 seconds and omitted `wait_run.timeout_ms` defaults to 50000 milliseconds; explicit values must be JSON integers from `1` through `86400` and `1` through `50000` respectively, and explicit `null` or zero is rejected before a run starts or wait begins. Snapshots move through `queued`, `executing`, `materializing`, and `finished` with monotonically increasing revisions. `wait_run` accepts a prior revision and remains the bounded phase/revision interface. Read-only, idempotent `await_run` accepts only `invocation_id`; it returns an existing finished snapshot immediately or waits for that invocation's terminal event without a Gaori-owned timeout. Expiry or cancellation of either wait request cancels only that waiter, never the command, and a later await of the same session-local invocation remains valid. Explicit `cancel_run` and server shutdown cancel active commands. `cancel_run.accepted` is true only when that call records the first cancellation request for an unfinished invocation; repeated requests and requests after `finished` return false. Acceptance does not guarantee a `killed` result or stop evidence materialization, especially when the child already exited, so callers must wait for `finished` and use its authoritative final status and exit code. Cancellation that wins the process-start gate prevents child creation; cancellation after start terminates the established process group. Empty stdin or stdin closed after a complete newline-delimited frame starts a clean shutdown: after every in-flight process-start gate resolves and cancellation is delivered, the server drains artifacts for at most three seconds before it exits `0`. The start-gate wait prevents late child creation and is not part of the drain deadline. Malformed or truncated final input exits `4`; SIGINT/SIGTERM follow the same shutdown ordering and exit `130`/`143`. Finished results preserve the normal command status, exit code, extractor quality, and standalone artifact paths. MCP error and evidence text is bounded and uses the validated configured redaction; failures before redaction is available expose only a safe operation message. `get_excerpt` verifies the failure ID, literal path, byte bound, and checksum recorded when the invocation finalized; stale or replaced evidence fails closed without reflecting request data. Raw-log contents are never returned through MCP.

`list_runs` is read-only and reports completed `.gaori/runs/standalone/` evidence, newest first, with the default CLI listing’s recognition and completeness rules, plus its own bounded selectors: repeatable `tags`, one terminal `status`, and an optional `limit` from `1` through `50` that defaults to `50`. Its flat JSON rows use the shared terminal status fields. CLI `runs list` adds observation fields and paging in its own envelope. Responses are bounded by both that record cap and the surfaced-evidence byte budget, and `runs_truncated` reports when either dropped a run these selectors would otherwise include. The budget applies to the serialized response rather than to the sum of the record payloads, because MCP carries a typed result twice: once as structured content and once as an escaped JSON text fallback. A listing of large records therefore reports fewer than 50 runs. Entries carry no invocation identifier, phase, or revision, because a listed run is finished on-disk evidence rather than session state: it cannot be waited on, cancelled, or passed to `get_excerpt`, so use the CLI `excerpt --summary <summary_json> <failure-id>` for a listed run's evidence. A server started with `--output-dir` rejects the listing, because standalone runs then live outside the directory the listing reads and the result would silently omit that session's own runs; `--config` is not rejected, since it never relocates evidence. Invalid selectors and unsafe or unreadable evidence fail closed with bounded messages that do not reflect request or artifact text.

`get_command_stats(command_id, git_revision?, include_dirty?, limit?)` returns the same `gaori-command-stats.v1` artifact-backed contract and selector behavior as the CLI; `limit` defaults to 20 and accepts 1 through 50. `estimate_run(invocation_id, git_revision?, include_dirty?)` returns `gaori-run-estimate.v1` only for an invocation owned by the attached server. A queued run has no elapsed time or estimate. An executing configured run reports elapsed time since its first executing transition and embeds the shared `gaori-command-estimate.v1` result. A materializing run has no command ETA because execution has ended. A finished run returns its existing authoritative result and actual duration without a remaining estimate. Ad-hoc runs report `unsupported_reason: configured_runs_only`. Both tools are read-only and idempotent: they never start, wait for, wake, revise, cancel, or recover an invocation, and their timing state disappears with the server. Both reject `--output-dir`, unsafe history, and invalid selectors with bounded non-reflective errors.

## Rule commands

```bash
gaori rules list
gaori rules search [--] <query>
gaori rules show <rule-id>
gaori rules show --proposal <name>
gaori rules proposals
gaori rules create --file <rule.yaml>
gaori rules update <rule-id> --file <rule.yaml>
gaori rules delete <rule-id> --reason <reason>
gaori rules test --rule <rule-id> --log <raw-log> --expect-span <start:end>
gaori rules propose --summary <summary.json> --failure <failure-id>
gaori rules propose --tag <tag> [--tag <tag> ...] --parser <parser> --raw-log <raw-log> --span <start:end>
```

Use the explicit operand boundary when a search query is also a global option name. For example, `gaori rules search -- --json` searches for the literal `--json`; without the boundary, `--json` selects JSON output as usual.

`rules list`, `rules search`, and `rules show <rule-id>` cover active and disabled project rules under `.gaori/tester/rules/`. `rules proposals` and `rules show --proposal <name>` cover local candidates under `.gaori/rule-proposals/`; the two sets never mix. A proposal is addressed by its file name without the `.yaml` extension, because repeating the same proposal produces a new file that deliberately keeps the original rule ID. Listing a proposal does not activate it: promotion stays the existing explicit `gaori rules create --file <proposal-path>` after review. Human output reports the proposal name, tags, parser, confidence, and path, then a total; `--json` returns `proposal`, `path`, and the full `rule`.

## Configuration preflight

`gaori config check` loads and validates the selected schema-v2 config plus every stored project rule. It writes no runtime artifacts and does not execute commands or resolve executables. Human output reports the selected config, schema, safe sorted command metadata, and active/disabled rule counts. `--json` wraps those fields in `gaori.config-check/v1`. Read `data.schema_version` as an integer and `data.redaction_sample` when a sample was requested. Output omits argv and redaction definitions. Exit `2` distinguishes `config_not_found` for the default path, `config_path_not_found` for an explicit path, and `config_invalid` for invalid config or rules.

Add `--sample <raw-log>` to also measure whether the configured redaction patterns actually fire against a real log. For each pattern, identified by its 1-based position in configured order, it reports the match count and the number of bytes replaced, plus the sample size and totals; `--json` adds a `redaction_sample` object and omits that key entirely without the option, so existing consumers see an unchanged shape. Matched text, surrounding lines, byte or line offsets, and any part of a pattern definition — name, regex, or replacement — are never printed, so the check cannot become the leak it looks for. Nothing the report surfaces is passed through the sampled patterns, because a value they match would otherwise be reported as their own replacement string. Patterns are therefore identified positionally, and the sample path is reported literally like the config path beside it. Patterns are reported in configured order and counted during one ordered pass, so a pattern can legitimately report `matches: 0` because an earlier pattern already replaced its input. A configuration with no redaction patterns still exits `0` and says so explicitly, because an empty pattern list is valid configuration. Sample mode remains read-only and creates nothing. The complete sample is measured at any size, because a partial scan could report `matches: 0` for a pattern whose input it never reached; memory grows with the sample. A missing, unreadable, or non-regular sample fails with exit code `2`, checked on the path before opening and on the opened file.

## Available parser labels

`gaori parsers list` is the authoritative label inventory for the installed binary. The current source tree provides seventeen labels; see the [parser support matrix](parser-support.md) for the complete list, support tiers, verification evidence, and known limitations. `dart-test`, `dotnet-test`, `gradle-test`, and `patrol` are Experimental even though the same registry and validation paths make them selectable. `gaori --json parsers catalog` serializes each label's code-owned support tier and stable output family for machine consumers; availability remains with `parsers list`.

Applicable project rules are evaluated first. The selected parser is a fallback and runs only when no rule produces a failure. The `generic` label uses generic extraction patterns; specialized labels use only their own parser patterns and never retry generic extraction. A specialized-parser miss reports `no_match` after a pass and `degraded` after a non-pass result.

Configured runs always use the parser stored in `.gaori/tester.yaml`. Tagged ad-hoc runs default to `generic`; add exactly one `--parser <label>` or `--parser=<label>` before the `--` command boundary to select a specialized parser. At least one tag and a non-empty child command remain required. Tags select project rules and never select a parser. The selected parser is recorded in `summary.json`; the existing human console, console JSON, summary Markdown, status JSON, and watcher-hash shapes do not add a parser field.

Tagged ad-hoc runs default to a 600-second timeout. `--timeout-sec <seconds>` accepts one integer from 1 through 86400 before the explicit `--` boundary. Missing, empty, repeated, non-integer, out-of-range, tagless, boundary-less, or configured-run use fails with exit code `2` before config/rule loading, artifact creation, or execution. A child-side `--timeout-sec` after the boundary is passed through unchanged. Timeouts retain partial raw evidence and use `status: timed_out` with exit code `124`.

Existing-log summarization also defaults to `generic`; add exactly one `--parser <label>` to select the output format that produced the raw log. The selected parser controls failure inference and extraction, and exact-parser project rules remain eligible when all of their tags match. Unknown, empty, or repeated summarize parser values fail with config exit code `2` before artifact creation.

An unknown, missing, empty, or repeated parser value, a parser without the explicit ad-hoc `--` boundary, or `--parser` used with a configured command fails with config exit code `2` before config/rule loading, artifact creation, or child execution. Arguments after the boundary belong to the child, so `gaori run --parser generic --tag unit -- my-command --parser child-value` passes the child `--parser` argument through unchanged.

Parser-specific examples in this repository are backed by fixture logs under `internal/extract/testdata/`. Fixture coverage and real-runner support maturity are separate claims recorded in the [parser support matrix](parser-support.md).

`gaori parsers list` prints the same labels in ascending order from the shared registry, so it is the authoritative list for an installed binary. `gaori parsers detect <raw-log>` reports, per label, the candidate failure count and that label's own summary-heuristic verdict for an existing log. It reports candidates; it never selects a parser and never adds generic fallback.


## Global options

Recommended global options:

| Option | Purpose |
|---|---|
| `--config <path>` | Override default `.gaori/tester.yaml`. |
| `--repo <path>` | Set repository root / working directory. |
| `--output-dir <path>` | Write standalone artifacts outside `.gaori/`. |
| `--run-id <id>` | Use the fixed `.gaori/runs/scoped/<run_id>/...` run-scoped artifact layout. |
| `--json` | Print compact JSON result to stdout. |

`clean` accepts the global `--repo`, `--run-id`, and `--json` options; `--config` and `--output-dir` are rejected with exit `2`. `--scope` defaults to `standalone` (`--older-than <Nd>` or `--all`). `--scope scoped` and `--scope all` require `--all` (rejecting `--older-than <Nd>` with exit `2`) and are the only scopes that accept `--run-id <id>` (under `--scope all`, `--run-id` restricts only the scoped portion). Absent `.gaori/runs/scoped/` or absent targeted `<run-id>` yields zero scoped counts without suppressing standalone cleanup under `--scope all`. Add `--include-incomplete` to delete unlocked incomplete or `abandoned` run directories while live advisory-locked runs (and `unknown`-lock non-terminal markers) stay protected. One unit equals one run directory (`.gaori/runs/standalone/<UTC-stamp>/` or full `.gaori/runs/scoped/<run-id>/`). JSON keeps the exact 6-field `CleanupResult` (`dry_run`, `selected_runs`, `selected_bytes`, `removed_runs`, `removed_bytes`, `skipped_runs`); human output reports `standalone run(s)`, `scoped run(s)`, or `run(s)` per scope.

Global options may appear before or after a subcommand and its Gaori operands, so `gaori --json run unit` and `gaori run unit --json` are equivalent. For ad-hoc execution, the explicit `--` remains the ownership boundary: every following argument is passed to the child unchanged, including names such as `--json` or `--repo`.

Run IDs, configured command IDs, rule IDs, and tags must match `[A-Za-z0-9][A-Za-z0-9_-]*`. Invalid identifiers fail with config exit code `2`; run identifiers and tags are checked before the test command starts. Tags are sorted and deduplicated before matching or serialization.

Gaori output is plain text and does not emit ANSI color. Historical `--no-color` and `--verbose` placeholders had no executable behavior and are not supported options; either flag now fails closed with config exit code `2`.

Schema v1, `lane` fields, and `--lane` are not compatibility aliases. They fail closed with config exit code `2`; see the [schema-v2 migration guide](integration-guide.md#schema-v2-tag-migration) for the required replacements and artifact changes.

## Version and toolchain selection

Use either version surface to inspect a selected binary:

```bash
gaori --version
gaori version --json
```

Both human commands print `gaori v<version>`. `gaori version --json` and `gaori --version --json` return the same object with exactly `name`, `version`, `capabilities` (`["context_refs"]`), `read_schemas`, and `errors`. The `version` string includes exactly one `v` prefix, including development versions such as `v0.2.1-dev.<sha12>`. The handshake advertises all nine observation reads in command order and the 14 errors in code order. See the [command matrix](architecture-decision-records/README.md#i4-command-matrix-envelopes-and-handshake), [observation error table](architecture-decision-records/README.md#typed-errors-and-pre-dispatch-behavior), and [ADR-0026](architecture-decision-records/README.md#adr-0026-correlation-context-refs-as-opaque-attribution-hints).

For deterministic automation, the bundled `scripts/gaori-toolchain` resolver uses this precedence:

1. Absolute executable path from `GAORI_BIN`.
2. Absolute `gaori.binary_path` in `.gaori/toolchain.yaml`.
3. `gaori.cli_version` resolved as `${GAORI_TOOLCHAIN_ROOT:-$HOME/.local/gaori/toolchains}/v<version>/bin/gaori`.

The resolver never falls back to `PATH`. It verifies that the selected path is executable and that `--version` succeeds. When `gaori.cli_version` accompanies a metadata-selected binary, the reported semantic version must match exactly. Missing Gaori metadata, unsupported schema versions, relative or non-executable paths, malformed versions, and version mismatches fail closed.

An explicit local binary can be inspected without editing generated metadata:

```bash
GAORI_BIN=/absolute/path/to/gaori scripts/gaori-toolchain --toolchain-status
```

Versioned selection uses local metadata such as:

```yaml
schema_version: "gaori.toolchain.v1"
gaori:
  cli_version: "0.2.1"
```

An absolute override may be recorded with an optional version assertion:

```yaml
schema_version: "gaori.toolchain.v1"
gaori:
  cli_version: "0.2.1"
  binary_path: "/absolute/path/to/gaori"
```

If `.gaori/toolchain.yaml` omits the `gaori` block, set `GAORI_BIN` or add explicit local Gaori metadata. Toolchain metadata is machine-specific and should remain ignored. Parent projects may commit portable `.gaori/tester.yaml` and reviewed `.gaori/tester/rules/*.yaml`; proposals, runs, and every other `.gaori/` path remain local-only. See the [integration guide](integration-guide.md#portable-config-and-local-state) for the exact Git ignore pattern.

## Tested setup fixture

The examples below are grounded in the current automated tests. They use this minimal fixture:

```bash
mkdir -p .gaori/tester fixtures
cat > .gaori/tester.yaml <<'YAML'
version: 2
commands:
  unit:
    command: ["sh", "test.sh"]
    tags: [generic, unit]
    parser: generic
    timeout_sec: 10
redaction:
  patterns:
    - name: token
      regex: 'token=[^ ]+'
      replace: 'token=<redacted>'
YAML

cat > test.sh <<'SH'
#!/bin/sh
echo 'noise: start'
echo 'TypeError: token=secret failed'
echo 'src/foo.test.ts:42:13'
echo '✗ renders empty state'
echo
exit 1
SH
chmod +x test.sh

cat > fixtures/unit.raw.log <<'LOG'
noise: start
TypeError: token=secret failed
src/foo.test.ts:42:13
✗ renders empty state

LOG

cat > fixtures/vitest.raw.log <<'LOG'
 RUN  v1.6.0 /repo

 ❯ src/foo.test.ts (1)
   × renders empty state 8ms

 FAIL  src/foo.test.ts > renders empty state
 AssertionError: expected false to be true
 ❯ src/foo.ts:42:13
LOG

cat > fixtures/generic-v1.yaml <<'YAML'
id: generic-v1
tags: [generic, unit]
parser: generic
status: active
provenance:
  created_by: tester
  source_run: local-unit
  source_command: unit
  source_log_sha256: sha256:abc
  source_span:
    start_line: 2
    end_line: 4
  reason: fixture-backed rule
match:
  start:
    regex: '^TypeError:'
  end:
    any_of:
      - regex: '^$'
    max_block_lines: 20
  include_context:
    before: 0
    after: 0
extract:
  file_line:
    regex: '(?P<file>[^\s:]+\.ts):(?P<line>\d+)'
  test_name:
    regex: '^\s*[✗×]\s+(?P<test>.+)$'
confidence: medium
YAML

sed \
  -e 's/reason: fixture-backed rule/reason: fixture-backed rule updated/' \
  -e 's/confidence: medium/confidence: high/' \
  fixtures/generic-v1.yaml > fixtures/generic-v1-update.yaml
```

## Tested command examples

Configured run with deterministic artifact paths:

```bash
gaori --config .gaori/tester.yaml --run-id example-run run unit
# exits 1 because the fixture command fails
# writes .gaori/runs/scoped/example-run/artifacts/test/unit.raw.log
# writes .gaori/runs/scoped/example-run/artifacts/test/unit.summary.json
# writes .gaori/runs/scoped/example-run/artifacts/test/unit.summary.md
# writes .gaori/runs/scoped/example-run/artifacts/test/unit.status.json
# writes .gaori/runs/scoped/example-run/artifacts/test/excerpts/unit-F001.log
```

Ad-hoc run without project config commands:

```bash
gaori run --parser generic --tag generic --tag unit -- sh test.sh
# exits 1 because the fixture command fails
```

Summarize an existing raw log without rerunning the command:

```bash
gaori --run-id summarize-example summarize fixtures/unit.raw.log
# copies .gaori/runs/scoped/summarize-example/artifacts/test/unit.raw.log
# writes .gaori/runs/scoped/summarize-example/artifacts/test/unit.summary.json
# writes .gaori/runs/scoped/summarize-example/artifacts/test/unit.summary.md
# writes .gaori/runs/scoped/summarize-example/artifacts/test/unit.status.json
# writes .gaori/runs/scoped/summarize-example/artifacts/test/excerpts/unit-F001.log
```

Deterministic excerpt lookup after either `run` or `summarize`:

```bash
gaori excerpt --summary .gaori/runs/scoped/summarize-example/artifacts/test/unit.summary.json F001
```

Compact JSON output for scripts:

```bash
gaori --output-dir evidence --json summarize fixtures/unit.raw.log
```

Run and summarize JSON expose `summary_markdown`, `summary_json`, `status_json`, `raw_log`, and `extractor_status`. Use `summary_json` with `excerpt --summary`. The legacy `summary` and `extractor` fields remain aliases for `summary_markdown` and `extractor_status`; artifact JSON and watcher-hash inputs are unchanged.

Measure redaction coverage against an existing raw log without creating evidence:

```bash
gaori config check --sample fixtures/unit.raw.log
```

Enumerate parser labels and diagnose an existing raw log without creating evidence:

```bash
gaori parsers list
gaori parsers detect fixtures/vitest.raw.log
gaori --json parsers catalog
```

Preview completed standalone evidence cleanup:

```bash
gaori clean --all --dry-run
```

Fixture-backed rule workflow examples:

```bash
gaori rules create --file fixtures/generic-v1.yaml
gaori rules list
gaori rules search fixture-backed
gaori rules show generic-v1
gaori rules test --rule generic-v1 --log fixtures/unit.raw.log --expect-span 2:5
gaori rules update generic-v1 --file fixtures/generic-v1-update.yaml
gaori rules propose --tag generic --tag unit --parser generic --raw-log fixtures/unit.raw.log --span 2:4
gaori rules delete generic-v1 --reason "superseded by v2"
```

For project rules, `max_block_lines` counts the matched block including its start line. The matched block plus `include_context.before` and `include_context.after` must not exceed 160 lines; overbroad or overflow-sized values fail closed with config exit code `2`.

The summary form derives parser, tags, command identity, checksum, and the exact line/byte span from one generated failure. It requires matching regular summary, status, and raw-log files with the same basename and directory. The status hash, recorded summary checksum, locators, metadata, and signature hashes must match before Gaori streams the raw log. Symlinks, stale or replaced artifacts, duplicate failure IDs, cross-directory references, and inconsistent spans fail without writing. The selected span is bounded to 256 KiB and 158 lines while the complete raw-log checksum is streamed. Summary mode and the legacy manual metadata/span mode are mutually exclusive.

For an existing generated failure summary:

```bash
gaori rules propose --summary .gaori/runs/standalone/20260814T010203/unit.summary.json --failure F001
```

Config YAML, stored rule YAML, and `rules create/update --file` inputs may be at most 256 KiB. Larger files fail with config exit code `2` before a command runs or a rule/proposal is created or replaced. `rules test` fixtures and legacy `rules propose --raw-log` sources are read completely at any size, and memory grows with the log; a missing, unreadable, or non-regular log fails with config exit code `2`. `rules test` reports every match through EOF, so a late second match is an overmatch with its exact count. A legacy proposal must select 1 to 256 KiB of original bytes, counted before CRLF normalization from the first selected line's start through the last selected line excluding its final LF but including a final CR; otherwise it fails with config exit code `2` before any proposal is written. Legacy selections have no line limit; the generated rule still clamps `max_block_lines` to 158.

Tags are rule selectors, not command selectors or automatic rule generators. The parser must match exactly, and every tag declared by a rule must be present on the run. For a run tagged `[go, unit]`, rules tagged `[go]`, `[unit]`, and `[go, unit]` are applicable, while `[integration]` is not. All applicable active rules inspect the raw log first; the selected parser runs only when those rules produce no failure. `rules propose` writes only a local candidate under `.gaori/rule-proposals/`; an operator must review, test, and explicitly create it before it becomes active under `.gaori/tester/rules/`.

## Clean mode notes

- Exactly one selector is required. `--older-than <Nd>` accepts a positive whole number of 24-hour days and is limited to the default `standalone` scope; `--all` selects all eligible history and is required for `--scope scoped` and `--scope all`. Missing, repeated, empty, zero, negative, malformed, overflowing, or combined selectors fail with config exit code `2` before inspection or deletion.
- Standalone run age comes from the validated UTC directory name `YYYYMMDDTHHMMSS[-NNN...]`, not mtime. A run at the cutoff is retained, and `--all` retains standalone directories stamped in the command's current UTC second.
- By default, only complete run directories are eligible, and incomplete or unrecognized entries are counted as skipped. Add `--include-incomplete` to also select unlocked incomplete or `abandoned` run directories while protecting live advisory-locked runs and non-terminal markers when advisory locks are unsupported.
- Cleanup targets `.gaori/runs/standalone/` by default, `.gaori/runs/scoped/` under `--scope scoped` (optionally restricted by `--run-id <id>`), or both under `--scope all` (where `--run-id <id>` restricts only the scoped portion and absent scoped targets contribute zero scoped counts). It never removes `.gaori/tester.yaml`, rules, proposals, toolchain metadata, or artifacts created through `--output-dir`.
- Candidate trees are fully inspected before deletion. Non-state nested symlinks, FIFOs, and sockets inside verified owned run directories are unlinked without following targets, while `.gaori` escapes, top-level symlinks or non-directories, symlinked scoped `artifacts`/`test` directories, non-regular top-level state files, and unsafe path changes fail with artifact exit code `3`; `--dry-run` performs the same selection and validation without deletion.
- Human output reports selected or removed `standalone run(s)`, `scoped run(s)`, or `run(s)`, regular-file bytes, and skipped entries. `--json` emits exactly `dry_run`, `selected_runs`, `selected_bytes`, `removed_runs`, `removed_bytes`, and `skipped_runs`.

## Correlation context refs

Attach opaque cross-tool attribution hints (such as `aq:<tool>:<kind>:<native-id>`) without coupling Gaori to external tools ([ADR-0026](architecture-decision-records/README.md#adr-0026-correlation-context-refs-as-opaque-attribution-hints)):

- **Inputs**: pass repeatable `--context-ref <ref>` on CLI `run` (before `--` for ad-hoc runs; args after `--` belong to the child) and `summarize`, pass per-start `context_refs` on MCP `start_configured_run` and `start_ad_hoc_run`, or set CLI-only ambient `AQUARIUM_CONTEXT='{"v":1,"refs":[...]}'` (UTF-8 JSON up to 4,096 bytes, strict integer `v == 1`, non-null `refs` array, unknown top-level keys ignored). Gaori reads no tool-specific variables (such as `DOLGORAE_*`). CLI `gaori run` leaves `AQUARIUM_CONTEXT` in the child environment, while `gaori mcp` ignores `AQUARIUM_CONTEXT` and strips it from every spawned child command.
- **Validation and merge**: every ref must match `^aq:[a-z][a-z0-9]{0,31}:[a-z][a-z0-9-]{0,31}:[A-Za-z0-9][A-Za-z0-9._-]{0,186}$` and be at most 256 UTF-8 bytes. Refs must never contain secrets; Gaori does not scan refs for secret content—the §7.1 grammar, 256-byte bound, and configured redaction-collision check are the guard. Explicit refs are capped at 16 (pre-dedup) and rejected fail-closed with exit code `2` and a non-echoing diagnostic before execution or artifact creation if malformed, oversized, over-cap, or altered by a configured redaction pattern. Recorded refs merge explicit refs first, then ambient refs, deduplicated keeping first occurrence up to 16 refs. Ambient problems never fail or alter a run: an invalid `AQUARIUM_CONTEXT` envelope is ignored with one non-echoing stderr warning, and invalid, redacted, or excess ambient refs are dropped individually with one non-echoing stderr warning.
- **Storage and bounds**: `context_refs` are stored only in `status.json` (outside `status_hash` inputs) and `<command-id>.running.json` within a 72 KiB cap (`64 KiB` + `8 KiB` additive allowance). `summary.json`, `summary_sha256`, failure/warning signatures, `excerpt_sha256`, and insights calculations stay invariant. Scoped native IDs longer than 187 bytes omit Gaori's own `run_ref` while remaining natively observable in `runs list` and `runs show`; caller-selected `--output-dir` runs emit no `aq:gaori:run` ref and remain excluded from run-addressed reads. Malformed or over-cap on-disk `context_refs` fail closed with exit code `3` (`artifact_integrity_error`).

## Run listing notes

- The default inventories completed `.gaori/runs/standalone/` evidence newest first using the same timestamp and top-level status recognition as cleanup. Use `--scope scoped` for `.gaori/runs/scoped/<run-id>/artifacts/test/` or `--scope all` for both, with standalone rows first. `--run-id <id>` requires explicit `scoped` or `all` scope and restricts the scoped portion. Caller-selected output trees are excluded.
- Unrecognized or incomplete directories count toward `data.skipped_runs`. Unsafe, unreadable, or malformed evidence, incomplete terminal Git provenance, and evidence that keeps changing across a retry fail with `artifact_integrity_error` (exit `3`). Listing reads bounded status and optional marker files and creates no artifacts.
- Use `--include-running` to add cockpit marker observations. A terminal status wins when the marker is absent or its attempt matches. A different attempt reports `running`, `abandoned`, or `unknown` according to the marker lock. Use MCP `await_run` or the CLI process handle for command completion.
- Page size defaults to 20 in both output modes. `--limit <1..50>` changes the page size. `--status` matches terminal `passed`, `failed`, `timed_out`, `killed`, or `internal_error` rows. Repeat `--tag` to require every named tag. Pass a single `--context-ref <ref>` to filter by exact match across terminal and marker `context_refs` (config-free §7.1 grammar and 256-byte check only; repeated, empty, malformed, or oversized values fail with `invalid_arguments` exit `2`). Invalid limits, selectors, `--config`, and `--output-dir` yield `invalid_arguments` (exit `2`).
- Continue with the opaque `--cursor <token>` from `page.next_cursor`, using the same selectors (including `--context-ref`) and repository. An empty, malformed, or selector-mismatched cursor yields `cursor_invalid` (exit `2`). Restart at the first page on that error. At exhaustion, `next_cursor` is `null`. Human output prints `No runs matched` for an empty page and `More runs available. Continue with --cursor <token>` when another page exists. Terminal rows include a `summary:` line.
- `gaori.runs-list/v1` carries `data.runs` as an array and `data.skipped_runs` as a count. Rows always carry `scope`, non-path `native_id`, nullable `run_id`, and nullable `liveness`. Rows also emit `run_ref` (`"aq:gaori:run:<native-id>"` when `len(native_id) <= 187`, omitted when `> 187`) and recorded `context_refs` (`omitempty`). Terminal rows add status, exit code, extractor status, failure count, update time, and artifact locators. Marker rows include `started_at` and use `null` for those terminal fields. An observed `attempt_id` is reported when available. The captured `git_revision` and `git_dirty` appear together when present, including `git_dirty: false`. MCP `list_runs` retains its separate completed standalone shape without `context_refs` filtering.

```bash
gaori --json runs list --scope scoped --run-id parent-run-001 --limit 10
gaori --json runs list --scope scoped --run-id parent-run-001 --limit 10 --cursor '<next_cursor>'
gaori --json runs list --scope all --include-running --context-ref aq:dolgorae:session:example
gaori runs list --scope all --include-running
```

An empty page has this JSON shape.

```json
{"schema":"gaori.runs-list/v1","tool_version":"v0.2.1","source":{"revision":"sha256:81de950e8d0b7b4782624c00b3c3ff7e09d784fcb0205ceff5008467c5621041"},"data":{"runs":[],"skipped_runs":0},"page":{"next_cursor":null}}
```

## JSON observation

With `--json`, successful observation reads emit one object with `schema`, `tool_version`, `source.revision`, and `data`. Only `runs list` adds `page`. The version equals the handshake's `version`. The revision hashes the emitted `data` bytes and, for listing, a newline followed by the emitted `page` bytes. Read payload fields inside `data`.

Observation failures write one `gaori.error/v1` object with `tool_version` and `error` containing only `code` and `retryable`. A human diagnostic goes to stderr. Use the process exit and the handshake's error table. Only `publish_in_progress` is retryable. Malformed global options and missing or unknown command paths use `invalid_arguments` when JSON is requested before `--`. Requests identifying `run`, `summarize`, `rules`, `clean`, `mcp`, `version`, or explicit `help` keep usage errors on stderr.

## Run-addressed observation

The native ID is the timestamp directory name `YYYYMMDDTHHMMSS[-NNN...]` for a default standalone run or `scoped.<run-id>.<command-id>` for a scoped run. Both reads accept `--repo` and `--json`. `--run-id`, `--output-dir` and `--config` are invalid for these reads. The reader stays inside the selected worktree and run, excludes custom output directories and leaves raw logs unopened.

```bash
gaori --json runs show scoped.example-run.unit
gaori excerpt scoped.example-run.unit F001
```

`runs show` returns verified terminal evidence or marker liveness (`running`, `abandoned`, `unknown`). Terminal rows carry `liveness: null`. Marker rows carry `status: null` and an empty failure list. Both terminal and marker JSON responses include bounded `run_ref` (`"aq:gaori:run:<native-id>"` when `len(native_id) <= 187`, omitted when `> 187`) and recorded `context_refs` (`omitempty`). An unlocked marker with an older terminal artifact is `abandoned`. Filesystems without supported advisory locks report `unknown` for a marker without matching status. `excerpt` verifies the selected failure's digest before returning text and requires terminal evidence.

Use `--attempt-id <uuid>` to bind a read to the `attempt_id` returned by `runs show`. A different or missing legacy attempt yields exit `3` with `attempt_mismatch`. Retryable `publish_in_progress` (exit `3`) requires a verified mismatch between `status.summary_sha256` and the digest of `summary.json` while the marker lock is held. If the read still changes across one retry, it yields `artifact_integrity_error` (exit `3`). Other exit `3` errors include `run_not_found`, `run_not_finished`, `failure_not_found`, and `excerpt_unverified_legacy`. Invalid requests exit `2`. In JSON mode these reads emit `gaori.runs-show/v1`, `gaori.excerpt/v1`, or `gaori.error/v1` on stdout. Diagnostics go to stderr.

`excerpt --summary <path> <failure-id>` reads a local regular summary of at most 64 KiB. It prints the same excerpt text in human mode and returns `content`, `excerpt_path`, and `failure_id` inside `gaori.excerpt/v1.data` in JSON mode. Unreadable or malformed summaries yield `input_unreadable` (exit `2`). An absent failure ID in a readable summary yields `invalid_arguments` (exit `2`). Unsafe references or failed bounded excerpt reads yield `artifact_integrity_error` (exit `3`). Combining `--summary` with `--attempt-id` or with two operands is invalid. Local failure rows can carry absolute paths. `redaction_configured: false` reports an absence of configured patterns. See the [remote projection rules](integration-guide.md#run-addressed-observation).

## Historical statistics and estimates

- `runs stats` and `runs estimate` require a command ID present in the selected schema-v2 config. They accept only the `--repo`, `--config`, and `--json` global options; `--run-id` and `--output-dir` fail with config exit code `2`. The config validates command eligibility but does not partition history: completed runs under the same repository and command ID can contribute even when they used a different config.
- Both commands scan `.gaori/runs/standalone/` directly newest-first and inspect only validated completed default standalone status and adjacent summary artifacts for the queried command ID (leaving `artifacts.ListStandalone` and MCP `list_runs` unchanged). Other commands' completed run directories are ignored without parsing or incrementing `skipped_runs`; scoped, caller-selected-output, and ad-hoc evidence are excluded; unrecognized, status-less incomplete, non-execution `summarize`, and per-run missing/malformed/oversized/inconsistent regular-file JSON directories increment `skipped_runs` with zero `stderr` output on exit-`0` reads. Duration validation tolerates wall-clock vs. monotonic skew (`duration_ms >= 0 && !ended_at.Before(started_at)`). Raw logs are never opened; no child executes; no executable resolves; no artifacts are created; and no cleanup or network request occurs.
- The default limit is 20 and the accepted range is 1 through 50. Selection is applied before the newest matching runs are limited. `--git-revision` requires a full lowercase 40- or 64-character object ID and selects only stored `git_dirty: false` samples by default. `--include-dirty` is valid only with that revision and then includes both clean and dirty samples for the same object ID. Missing provenance is eligible only for an unscoped query, and no revision match returns `no_matching_samples` without fallback.
- `runs stats` returns `gaori.runs-stats/v1` with `data.schema` equal to `gaori-command-stats.v1`. The payload includes the selector and limit, sample and skipped counts, sample span, terminal-status counts, percentages and optional distributions, recent successful change, classified, unclassified and degraded failed-run counts, and up to three recurring already-redacted failure signatures.
- `runs estimate` requires positive caller-supplied `--elapsed-ms` from 1 through 86400000. It does not observe a process. The `gaori.runs-estimate/v1` JSON envelope carries `data.schema: "gaori-command-estimate.v1"` and reports elapsed time, successful sample count, availability, historical completed position, mean/median/p80/p90 total targets, conditional remaining distribution, and the same recent-change record. Fewer than five successful samples returns `insufficient_samples`; exhausted residual history returns `beyond_observed_max`.
- Human output presents the same executable-calculated facts as JSON. Invalid config, command IDs, selectors, limits, elapsed values, or options exit `2`; symlink, non-regular-file, and path-containment violations fail closed with artifact exit code `3`.

## Read-only status skill

`skills/use-gaori-status/SKILL.md` is an independently installable,
automatically discoverable agent skill for questions about historical duration,
outcomes, recent change, recurring failures, or an already-known invocation in
the same attached MCP session. It forwards to `get_command_stats`, `estimate_run`,
or CLI `gaori --json --repo <target-root> runs stats` and caller-elapsed
`gaori --json --repo <target-root> runs estimate`
for the selected repository, carrying any selected `--config` override into
the CLI query. An MCP query requires connection-bound proof of the same
repository and selected config. The skill explains only the versioned
calculations returned by Gaori, including the repository-and-command-ID history
scope described above. A CLI estimate requires a caller-provided elapsed value; it
does not observe a live invocation. The skill may place two independently
revision-scoped results side by side but performs no pairwise or other arithmetic.

The skill never starts, awaits, polls, retries, cancels, cleans, summarizes, or
recovers a run; changes config or rules; opens evidence or raw logs; or claims
workflow, review, release, or acceptance authority. Execution, lifecycle,
recovery, and detailed evidence inspection remain with `use-gaori`. Neither
skill is installed or activated by the binary or a Make target.

## Parser discovery notes

- `parsers list`, `parsers detect`, and `parsers catalog` are read-only. They execute no command, resolve no executable, load no config, load no project rules, and create no artifacts. They accept only the `--repo` and `--json` global options; `--config`, `--output-dir`, and `--run-id` fail with config exit code `2`.
- `parsers list` prints every available label in ascending order, then a total. `gaori.parsers-list/v1` puts the labels in `data.parsers`. This command needs no repository target.
- `parsers catalog` is JSON-only: `--json` is required, and without it the command writes no stdout and fails with config exit code `2` plus bounded usage guidance on stderr. Extra operands also fail with exit code `2`. The target-less `gaori.parsers-catalog/v1` envelope contains `data.schema_version` (exactly `gaori-parser-catalog.v1`) and `data.parsers`, exactly one entry per available label carrying `label`, `tier` (`supported` or `experimental`), and `output_family` (a stable lowercase identifier), sorted by label in ascending bytewise order. The catalog is the code-owned source of truth for support-tier metadata; `parsers list` continues to represent availability only.
- `parsers detect` opens only the raw log named on the command line and reads the whole file; memory grows with the log. A relative path resolves against the selected repository root; an absolute path is used as given. A missing, unreadable, or non-regular path yields `input_unreadable` (exit `2`).
- Output contains only label names, counts, verdicts, and byte totals. It never contains matched text, signatures, test names, file paths from inside the log, spans, or line numbers, so no redaction is applied and no config is required. To see what a label actually extracts, run `gaori summarize --parser <label> <raw-log>`.
- `failures` counts candidate failure records over the complete log, and `indicates` is the label's own summary heuristic over that same input. `indicates` is `false` for a label that has no heuristic, which is the case for `generic`. A label may still report `indicates: true` with `failures: 0`, because a heuristic and an extractor can disagree about the same log.
- Results are ordered by positive verdict, then descending `failures`, then label. **This is display order only.** Several labels can legitimately report a candidate or a positive verdict for one log — `--- FAIL:` appears in both Go test and Godog output, and Vitest's failure heuristic matches Go's `FAIL\t<package>` lines — so `detect` never names a recommended label. The operator or agent still selects `--parser <label>` explicitly. Because `generic` has no heuristic, it can never outrank a label that recognized the log.
- `detect` does not apply project rules. At run time applicable rules are evaluated before the selected parser, so a rule may produce evidence that a candidate count does not predict.
- `scanned_bytes` and `total_bytes` are both the number of bytes actually read, and `truncated` is always `false`. They describe what was read, not an atomic snapshot of a file that changes during the read. Detection and a run's extraction both cover the complete log.
- `detect` exits `0` even when every label reports zero candidates, and says so explicitly. It reports observations, not a result.
- `gaori.parsers-detect/v1` puts `parsers`, `recognized`, `scanned_bytes`, `total_bytes`, and `truncated` inside `data`. Each candidate carries `parser`, `failures`, and `indicates`. Detection is local-only.
- A run that reported `extractor_status: no_match` means the selected label produced no candidate span. Running `parsers detect` on that run's `<command-id>.raw.log` shows which other labels would have produced candidates. It does not re-run the command, re-summarize, or change the completed run's artifacts.
- Discovery reports what each label would find. It does not decide which parser is correct, which check was required, or whether a result is accepted.

## Running marker and fixed-slot notes

- All `run` invocations (standalone, `--output-dir`, and fixed `--run-id`) write a separate, non-authoritative, bounded redacted `<command-id>.running.json` marker inside the run directory before opening `raw.log` and unlink it only after `status.json` publication succeeds (`ADR-0024`). If the marshaled running marker would exceed 72 KiB (`64 KiB` + `8 KiB` additive allowance for optional `context_refs`), `run` fails closed with artifact exit `3` before opening `raw.log`. On fixed `--run-id` slots, Unix builds serialize concurrent `run` and `summarize` invocations via `.<command-id>.running.lock` plus a single `LOCK_SH|LOCK_NB` probe on any existing marker, failing a contending invocation closed with artifact exit `3` before opening or truncating any artifact. On any error path after the marker is published and before `status.json` publication succeeds, `run` releases its locks and retains the unlocked `<command-id>.running.json` on disk without modifying any earlier `status.json`, leaving the slot classified as `abandoned` until a later rerun replaces it. If unlinking the marker fails after `status.json` publication has already succeeded, Gaori emits a bounded warning on stderr and preserves the authoritative command exit code.

## Summarize mode notes

- `summarize` writes no `<command-id>.running.json` marker. On a fixed `--run-id` slot, it still fails with exit `3` when a live writer holds the slot, leaves any existing marker untouched on error or unsupported locking (`ENOTSUP`/`ENOLCK`/non-Unix), and unlinks any stale unlocked `<command-id>.running.json` only after `status.json` publication succeeds while holding `.<command-id>.running.lock`.
- `summarize <raw-log>` uses the `generic` parser plus any matching project rules.
- When tags are omitted, Gaori infers `command_id` from the raw-log basename and uses that command ID as a single tag. For example, `unit.raw.log` produces `command_id: unit` and `tags: [unit]`. Repeat `--tag` to provide an explicit selector set instead.
- Because original execution metadata is unavailable, summarize infers `status` and `exit_code` from raw-log evidence. Use `run` when authoritative execution metadata is required.
- Summarize streams the source and preserves full-input status inference using bounded replay of the owned raw artifact. Source/destination aliases use private disk staging before replacement; detected import failures publish no new completed summary/status set. Import and inference use bounded memory; extraction then analyzes the complete copied raw log, so its memory grows with input size, and disk use grows with the copy.
- Summarize extracts from the complete copied raw log at any size, including failures before the final 256 KiB. Raw size alone never reports `extractor_status: degraded`; the artifacts retain inferred status and exit code, and the command exits `0` unless another error occurs. If the copied raw log cannot be reread or no longer matches its captured size and SHA-256, summarize fails with artifact exit code `3` and publishes no new summary or status.
- Summary artifacts retain at most 50 failures and 50 warnings after redaction and noise filtering. The count fields equal retained array lengths; `failures_truncated` or `warnings_truncated` reports omitted evidence and makes `extractor_status` degraded without changing the command result.
- The versioned terminal status records `duration_ms: null` for `summarize`, and the summary records `duration_ms: 0`. Each retained failure's `excerpt_sha256` covers its published excerpt, and status `summary_sha256` covers the summary containing those digests.
- If extraction fails internally, summarize still preserves the copied raw log and writes degraded `internal_error` summary/status artifacts with exit code `4`; the diagnostic is emitted on stderr.
- Without `--run-id` or `--output-dir`, summarize copies the input raw log into a newly allocated `.gaori/runs/standalone/<UTC-timestamp>[-NNN]/` directory and writes derived artifacts there. `--output-dir` uses the same collision-free allocation under `<output-dir>/runs/`; `--run-id` retains the fixed run-scoped layout. The original input remains unchanged.
- Each summarize operation stores a complete raw-log copy in its artifact directory, so repeated summarization increases local storage usage in proportion to the source log size.
- Summary JSON stores excerpt references relative to the summary directory: standalone and `--output-dir` runs write `excerpts/<failure-id>.log` (such as `excerpts/F001.log`), while `--run-id <id>` runs write `excerpts/<command-id>-<failure-id>.log` using the unredacted literal `<command-id>` so multiple failing commands under one run ID do not collide. The CLI validator enforces flat single-segment filenames under `excerpts/`. Legacy scoped summaries recording `excerpts/<failure-id>.log` remain readable via both run-addressed `excerpt` (keeping `excerpt_sha256` verification) and local `excerpt --summary`. An absolute `--summary` input remains valid, while absolute, traversal, nested, cross-run, dangling, symlink-escaping, and oversized embedded references fail with artifact exit code `3`.
- Inferred `command_id` and tag values are redacted in summary, status, and console metadata. The copied raw-log and derived artifact references retain their literal filenames so they remain resolvable.

## Exit code guidance

| Condition | CLI exit code |
|---|---:|
| Test command passed | `0` |
| Test command failed | underlying command exit code when available |
| Test command timed out | documented timeout code, recommended `124` |
| Test command interrupted by SIGINT/SIGTERM on Unix | `130` / `143`, with `status: killed` |
| Gaori config error | documented internal code, recommended `2` |
| Gaori artifact write error | documented internal code, recommended `3` |
| Fixed-path `--run-id` live slot contention (`run` or `summarize` on Unix) | `3`, before opening or truncating any artifact |
| Raw log of any size without a failure span after a passing test command | CLI `0`; artifacts use `passed` / `0` with `extractor_status: no_match` (size never degrades extraction) |
| Raw-log reread or integrity failure during materialization | `3`; no new summary or status is published |
| Evidence truncation after a passing test command | CLI `0`; artifacts use `passed` / `0` with `extractor_status: degraded` |
| Evidence truncation after a failing test command | underlying command exit code and status with `extractor_status: degraded` |
| Extraction internal error after a passing test command | CLI `4`; artifacts retain command exit `0` with `status: internal_error` |
| Extraction internal error after a failed, timed-out, or killed command | original command exit code and status |
| Extraction internal error during `summarize` | CLI and artifact exit code `4` with `status: internal_error` |
| Other Gaori parser/rule internal error | documented internal code, recommended `4` |
| Successful `summarize`, `excerpt`, or `clean` | `0` |
| Successful `parsers list` or `parsers detect`, including when no label reports a candidate | `0` |
| Successful `parsers catalog` with `--json` | `0` |
| `parsers catalog` without `--json`, or with an extra operand | `2` |
| Missing, unreadable, or non-regular `parsers detect` raw log | `2` |
| Missing, unreadable, or non-regular `config check --sample` raw log | `2` |
| Missing, unreadable, or non-regular `rules test` or legacy `rules propose --raw-log` raw log | `2` |
| Legacy `rules propose --raw-log` selection outside 1 to 256 KiB of original bytes | `2`, with no proposal written |
| Missing, conflicting, or invalid cleanup selector (including `--run-id` outside explicit `scoped\|all` or `--older-than` outside `standalone`) | `2`, with no cleanup side effect |
| Unsafe cleanup target (top-level symlink/non-dir, symlinked scoped `artifacts`/`test`, symlinked/non-regular top-level state file, or `.gaori` escape) or cleanup filesystem failure | `3` |

An owned raw-artifact open, write, close, or validation failure—or Unix fixed-path `--run-id` live slot contention—uses artifact exit code `3`. A summarize source open, read, or close failure uses config exit code `2`, unless an artifact failure takes precedence. A mid-copy source-read failure or destination write/close failure may leave a partial raw log, but that invocation does not write new excerpts, summary/status artifacts, or their hashes; for `run`, an error after `<command-id>.running.json` is published releases locks and retains the unlocked marker on disk without touching any earlier `status.json` (`abandoned` classification). Because fixed `--run-id` paths can retain artifacts from an earlier invocation, callers must use the process exit and their own run/command uniqueness policy rather than artifact presence alone.

## Markdown summary shape

```markdown
# Gaori Summary: unit

Status: failed
Exit code: 1
Duration: 0.0s
Extractor: precise
Failures: 1 (truncated: false)
Warnings: 0 (truncated: false)
Raw log: .gaori/runs/scoped/summarize-example/artifacts/test/unit.raw.log
Raw log SHA-256: sha256:...

## Failures

### F001: TypeError: token=<redacted> failed

- File: src/foo.test.ts:42
- Test: renders empty state
- Excerpt: excerpts/unit-F001.log

## Notes

Command exit code is authoritative. Extraction rules only summarize evidence.
```
