# OBSRV CLI Observation Profile Dossier

- Roadmap epic: `OBSRV`
- Owner: Gaori team; the Aquarium plugin's maintainers own the consumer update that gates `OBSRV-006`
- Sequence: `OBSRV-001 -> OBSRV-002 -> OBSRV-003 -> OBSRV-004 -> OBSRV-005 -> OBSRV-006 -> OBSRV-007`
- Related epics: completed [`LIVEM`](../roadmap/README.md#livem-live-running-marker-and-attempt-bound-publication) ([`ADR-0024`](../architecture-decision-records/README.md#adr-0024-live-running-marker-and-attempt-bound-atomic-publication)) supplies atomic publication, `attempt_id` and the running marker; [`CTXRF`](TODO-CTXRF.md) adds context refs to the read output
- Reserved identifiers: `ADR-0025` and the `GAORI-REQ-RQOBS-*` requirement family, both written by `OBSRV-001`

This dossier is planning guidance. It does not change current binary behavior, and nothing in it is a current contract until `OBSRV-001` records the ADR and requirements.

## Scope source

The scope comes from Master's decisions of 2026-11-28 and 2026-11-29 on the Gul single-cockpit direction. They are recorded in Appendix A (decision record) of the shared interface specification: Gul repository (`irootkernel/gul`), `docs/aquarium-interfaces/README.md`, "Aquarium interface set v1", commit `a53dd0f35e14e687559f7a7f0cc8e32e719ea712`. The D numbers below refer to that record. I4 in that set is the CLI observation profile. This registration is a plan only; it authorizes no implementation, release, push or installation.

Where this dossier and that specification disagree on a cross-tool rule, the specification wins and this dossier is corrected.

Decisions that shape this epic:

| Decision | Effect on `OBSRV` |
| --- | --- |
| D2 | Gaori's read-only `--json` outputs move onto the single I4 envelope, with errors on stdout and a `read_schemas` handshake that amends `GAORI-REQ-RQDEV-003`. `gaori run --json` and its exit-code semantics are unchanged. |
| D3 | The cutover is consumer-first: ship `read_schemas` without changing existing keys, let the named consumers update, then cut over in one release. No release emits two formats for one command. Consumers accept both shapes until the cutover and select the envelope by the exact envelope schema value registered for the command, never by the mere presence of a top-level `schema` key. |
| D4 | `--output-dir` runs are excluded from `aq:gaori:run` and from run-addressed reads. Gul does not show them. |
| D5 | Shared top-level `schema` key; typed `config_not_found`; optional `source.sequence` and `page`; local-only marking; default scope `standalone` with opt-in `liveness`; `excerpt_sha256` verification. |
| D7 | The I4 envelope is an optional profile that Gaori adopts under D2. |
| D8 | Error metadata is a static per-code table (code, exit, `action_class`, `retryable`) in the handshake. Gul never forwards message text. `message_key` is optional. |
| D16 | Gul is read-only toward Gaori. |
| D17 | ADR bodies, requirement text and current-behavior documents belong to this epic's first task. |
| D18 | Master approved Gaori's own answers: `read_schemas` lists exactly the commands that emit the envelope in that binary; `runs list` gets a bounded default and maximum in human and JSON modes and rejects `--limit 0`, amending `GAORI-REQ-RQCLI-013`; the envelope covers the D2 command list plus `runs show`; `runs list --output-dir` is dropped. |
| D29 | A read declares its cache and lock effects in the handshake entry's `local_effects`; the list is closed. |

## Goal and purpose

Give a same-user local observer one versioned, bounded and fail-closed way to read Gaori evidence through the CLI, addressed by run rather than by artifact path, and replace the flat read-only JSON shapes instead of maintaining two formats.

## Scope and approach

### Command matrix

`OBSRV-001` locks this matrix in `ADR-0025` and the `RQOBS` requirements. "Remote" is the handshake's remote-eligibility flag: an observer such as Gul invokes only remote-eligible commands, with the `--repo` target flag and non-path selectors. A path-taking flag on a remote-eligible command (`--config`) is local-only.

| Command | Envelope at cutover | Remote | Authorities to amend or govern |
| --- | --- | --- | --- |
| `version --json` | Handshake: `name`, `version`, `read_schemas`, `errors` | Yes | `GAORI-REQ-RQDEV-003` |
| `runs list --json` | Yes | Yes | `GAORI-REQ-RQCLI-013` |
| `runs show --json` (new) | Born enveloped | Yes | New `RQOBS` requirement |
| `runs stats --json` | Yes | Yes; `--config` local-only | `GAORI-REQ-RQINS-004`, `ADR-0020` |
| `runs estimate --json` | Yes | Yes; `--config` local-only | `GAORI-REQ-RQINS-004`, `ADR-0020` |
| `excerpt <run> <failure-id> --json` (new, run-addressed) | Born enveloped | Yes | `GAORI-REQ-RQCLI-005` |
| `excerpt --summary <path> <failure-id> --json` (legacy) | Yes | No; `--summary` takes a path | `GAORI-REQ-RQCLI-005` |
| `config check --json` | Yes | Yes; `--config` local-only | `GAORI-REQ-RQCLI-010`, `GAORI-REQ-RQCFG-007` |
| `config check --sample <raw-log> --json` | Yes | No; `--sample` reads a raw log | `GAORI-REQ-RQSEC-006`, `ADR-0015` |
| `parsers list --json` | Yes | Yes | `GAORI-REQ-RQCLI-014`, `ADR-0014` |
| `parsers catalog --json` | Yes | Yes | `GAORI-REQ-RQCLI-015`, `ADR-0019`, [Aquarium parser handoff](../handoffs/aquarium-test-framework-parser.md) |
| `parsers detect <raw-log> --json` | Yes | No; reads a raw log | `GAORI-REQ-RQCLI-014`, `GAORI-REQ-RQEXT-008`, `ADR-0014` |
| `rules …`, `clean`, `run`, `summarize` | No; outside I4, current JSON unchanged | No | `ADR-0002`, `ADR-0010`, `GAORI-REQ-RQCLI-009`, `GAORI-REQ-RQRUL-*`, `GAORI-REQ-RQCLE-004` |

### Envelope and handshake

- The envelope's top-level key is `schema`, a string of the form `gaori.<document>/v<major>`. Pre-existing document identifiers stay inside `data` unchanged: `gaori-command-stats.v1`, `gaori-command-estimate.v1`, `gaori-parser-catalog.v1`, and the integer `schema_version` of `config check`.
- A top-level `schema` key alone does not identify the envelope: the released flat `runs stats` and `runs estimate` documents already carry one, with the values `gaori-command-stats.v1` and `gaori-command-estimate.v1`. A dual-reading consumer takes the envelope branch only when the value is one that `read_schemas` lists for that command, of the form `gaori.<document>/v<major>`. It reads a document without the key, or with one of those two pre-envelope identifiers, as the flat shape, and treats an enveloped-form value outside its accepted range, such as an unknown major, as an unknown schema.
- `tool_version` equals the handshake `version`, including the single leading `v` that `GAORI-REQ-RQDEV-003` requires.
- Gaori omits the optional wall-clock fields `generated_at` and `source.observed_at`, so read output stays a deterministic function of on-disk state. `source.revision` is a cheap deterministic digest. Gaori has no native counter and omits `source.sequence`.
- `page` appears only on list output.
- `version --json` keeps `name` and `version` and adds `read_schemas` and `errors`, the static per-code table of `code`, `exit_code`, `action_class` and `retryable`. `read_schemas` lists exactly the commands that emit the envelope in that binary, with each entry's schema and remote eligibility and, where useful, its local-only flags. It is empty until `OBSRV-004` lands. Every entry whose invocation can probe the running marker (`runs show`, run-addressed `excerpt`, and `runs list` through `--include-running`) declares `local_effects: ["lock"]` for the probe's bounded shared lock (D29). `gaori --version` plain text and `scripts/gaori-toolchain` are unaffected.
- MCP tool outputs are not wrapped in the envelope.

### Errors

- When `--json` is in effect for an I4 command, a non-zero exit comes with an error envelope on stdout carrying a stable typed `code`. Diagnostic detail stays on stderr. No message in the envelope echoes input, so untrusted artifact paths and strings never cross a remote boundary. This matches the non-reflective MCP error path of [ADR-0016](../architecture-decision-records/README.md#adr-0016-finished-on-disk-evidence-is-readable-through-mcp-live-state-stays-session-local).
- `config check` keeps failing closed with exit `2` when `.gaori/tester.yaml` is absent (`GAORI-REQ-RQCLI-010`). The typed code `config_not_found`, class `empty` in the error table, applies to the default path only, so an observer can show "no configured commands". A missing explicit `--config` stays a distinct error.
- `retryable` is `true` only when the identical read is safe to repeat and may then succeed with no other change, such as a status and summary mismatch while a running lock is held. The error body and the handshake table agree.
- `run` and `summarize` keep their current exit-`2` output. `OBSRV-001` specifies the behavior for an error raised before the subcommand is known.

### Artifact extensions

- Additive `status.json` fields, all outside `status_hash`: a schema identifier, optional `git_revision` and `git_dirty`, nullable `duration_ms`, and `redaction_configured`. The ten `status_hash` inputs of [ADR-0005](../architecture-decision-records/README.md#adr-0005-status-json-is-the-watcher-boundary) and `GAORI-REQ-RQWAT-002` stay unchanged, and legacy unversioned artifacts stay readable without backfill. `ADR-0025` narrowly amends [ADR-0020](../architecture-decision-records/README.md#adr-0020-artifact-derived-executable-calculations-power-run-status-insights) for these fields.
- `redaction_configured` means only that at least one compiled redaction pattern was applied to surfaced fields. It makes no claim about completeness or effectiveness.
- `duration_ms` is `null`, never `0`, in `status.json` for `summarize` runs and legacy artifacts. `summary.json` currently emits a non-nullable `duration_ms` that is `0` for `summarize`; `OBSRV-001` defines the per-artifact semantics and whether an omitted field and `null` are equivalent.
- Per-failure `excerpt_sha256` in `summary.json`, authenticated transitively by `summary_sha256` in `status.json`.

### Run-addressed reads

- `runs show` and run-addressed `excerpt` take the run's native identifier as an operand, never an artifact path. The standalone form is `<UTC-stamp>[-NNN]` and the scoped form is `scoped.<run-id>.<command-id>`; `CTXRF` defines the matching `aq:gaori:run` ref.
- `runs show` validates `status_hash`, `summary_sha256`, and equality of metadata duplicated between `status.json` and `summary.json` (`git_revision`, `git_dirty`, `duration_ms`, `attempt_id`), as `insights.validateSummary` does.
- Run-addressed `excerpt` uses rooted, bounded reads, verifies the chain `status.json -> summary.json -> excerpt_sha256`, and fails closed on a mismatch. `OBSRV-001` defines the behavior for a legacy summary without the digest.
- `excerpt_sha256` also makes the pre-existing scoped excerpt collision in [deferred feedback](../deferred-feedback/README.md#scoped-run-excerpt-filename-collision-across-commands) fail closed on verified reads. It does not change the excerpt path layout.
- Both commands classify liveness from the `LIVEM` marker by the [ADR-0024 classification table](../architecture-decision-records/README.md#classification-table-and-gaori-req-rqmem-007-preservation).
- `--output-dir` evidence stays reachable only through the legacy path-addressed `excerpt`.

### Listing

- `runs list` gains `--scope standalone|scoped|all` and `--run-id`. The default scope stays `standalone`, matching `clean`. Entries carry `scope` and a nullable `run_id`.
- `status` stays terminal-or-null. Running state appears in a separate opt-in `liveness` field (`--include-running`), never as a `running` status value.
- From the cutover release, `runs list` has a bounded default and maximum page size in both human and JSON modes, rejects `--limit 0` with exit `2`, and pages with an opaque keyset cursor. Human output states when more results exist. `OBSRV-001` fixes the numbers within the interface set's limits.
- The total sort key is `(scope, sort_time, run_key, command_id)`. Cursors are bound to a digest of the active selectors. Duplicate-free paging is guaranteed for immutable standalone runs only; a scoped rerun can move between pages.
- `clean` stays under [ADR-0010](../architecture-decision-records/README.md#adr-0010-cleanup-applies-only-explicit-operator-retention-policy), and `runs stats` and `runs estimate` stay standalone-only under `ADR-0020`.

### Release safety before the cutover

Every task before `OBSRV-006` leaves the default output of existing commands byte-compatible, so a release can be cut at any point while `OBSRV-006` is blocked. New selectors and fields on existing flat output are opt-in and additive. Cursor paging, the bounded default, `--limit 0` rejection and `source.revision` become visible on `runs list` only with the envelope in `OBSRV-006`.

### MCP parity

`OBSRV-001` records one decision per existing MCP tool, so CLI changes do not drift from `ADR-0016` and `ADR-0020`:

- `list_runs`: keep the standalone-only schema and the `--output-dir` rejection, or add opt-in scope, cursor and liveness.
- `get_command_stats` and `estimate_run`: keep calculation parity with the CLI and the existing structured output shapes.
- `get_excerpt`: keep it session-only, or add a stateless run-addressed read tool that passes the statelessness rule of `ADR-0016`.

### Consumers

Updating another repository or an installed plugin needs separate authorization in its owning repository.

- Gaori source skills and their contract tests: `skills/use-gaori/` and `skills/use-gaori-status/`. Installed copies deploy separately from the binary, so the skills accept both shapes. Their dual-read update lands in `OBSRV-005` and ships in a Gaori release before the cutover release, so Gaori's own consumers also update first (D3).
- Aquarium plugin, observed in a read-only audit on 2026-11-28: `references/tool-catalog.md` (`gaori version --json`, `gaori --json config check`, `gaori --json runs list`) and `skills/test-setup/references/profiles.md` (`gaori --json parsers list`), plus any `parsers catalog` consumer tied to the Aquarium parser handoff.
- No other repository under `aquarium-tools/` was found parsing Gaori JSON.

### Security and sensitivity

- Raw logs are never exposed through a remote-eligible command.
- Summaries and excerpts are size-bounded and pass only the project's configured `redaction.patterns`. Gaori has no built-in secret scanner: empty patterns and config-free ad-hoc runs perform no redaction, unmatched secrets are not guaranteed absent (`ADR-0015`), and literal path locators stay unredacted (`ADR-0003`).
- Consumers treat derived text as untrusted, best-effort-redacted text, render it escaped, and prefer `status.json` and `runs list` metadata before loading failure details.

## Task objectives

### `OBSRV-001`

Write `ADR-0025` as `Proposed` and obtain Master's acceptance, and add planned `GAORI-REQ-RQOBS-*` requirements plus the amendments to `GAORI-REQ-RQDEV-003`, `RQCLI-005`, `RQCLI-010`, `RQCLI-013`, `RQCLI-014`, `RQCLI-015` and `RQINS-004`. Lock the command matrix, every schema name, the error-code table with its exit mapping, the page-size numbers, the unknown-schema statement, the MCP parity decisions, and the open points named above (`duration_ms` semantics, legacy summaries without `excerpt_sha256`, errors before dispatch). Cite the interface set by path, version and commit.

### `OBSRV-002`

Add the additive `status.json` fields and per-failure `excerpt_sha256`. Depends on `LIVEM-002`, which owns the publication path these fields are written through.

### `OBSRV-003`

Build the envelope and error-envelope infrastructure and extend `version --json` with `read_schemas` and the error table, leaving `name` and `version` unchanged. This is D3's first step.

### `OBSRV-004`

Add `runs show` and run-addressed `excerpt`, born enveloped, with digest-chain verification and the marker probe. Depends on `LIVEM-003`.

### `OBSRV-005`

Build the listing engine: scopes, `--run-id`, the total sort key, keyset cursors, opt-in liveness and the `source.revision` digest. Expose only opt-in, additive selectors on the existing flat `runs list` output.

Also update `skills/use-gaori/` and `skills/use-gaori-status/` to read both the flat and the enveloped shape of each D2 command they call, selecting by exact schema value. By this task `ADR-0025` has fixed every schema name and the envelope and listing code exists, so the skill contract tests can use real fixtures: both released flat `runs stats` and `runs estimate` documents, each enveloped form, and an unknown major.

### `OBSRV-006`

Move the D2 commands onto the envelope in one change intended for one release, with stdout error envelopes, the bounded `runs list` default, and synchronized `skills/use-gaori/`, `skills/use-gaori-status/`, [user interface](../user-interface.md), [integration guide](../integration-guide.md), [architecture](../architecture/README.md) and root `README.md`. The skills keep reading both shapes after the cutover, because an installed copy can meet an older binary. Blocked until both named consumer deliveries exist: the Aquarium plugin has released its dual-read update, for which Master's statement is the activation evidence, and a Gaori release already carries the dual-read source skills from `OBSRV-005`. The cutover never ships in the same release as that skill update.

### `OBSRV-007`

Complete requirement traceability, the MCP parity regression, documentation and skill readback, and the full development gate, then close the epic.

## Review items for first Tasks

An independent review of this registration left the items below for the named tasks. They are recorded under decision D31 and cited by review ID. Each is a gap the owning task must close; none is a current contract.

| Review ID | Item | Owning task | Open Master question |
| --- | --- | --- | --- |
| R1-16 | Remote delivery of an excerpt depends on a verified run-addressed read. Define the typed integrity or unavailable result, and the disposition of a legacy summary without `excerpt_sha256`, before that detail is offered to an observer. | `OBSRV-001` | None |
| R4-22, R2-24 | A verified excerpt is bound to the slot's current attempt, and failure numbering restarts with each execution, so `F001` of a later attempt can answer a selection made on an earlier one. Bind `runs show` and run-addressed `excerpt` to the selected attempt, by accepting an expected `attempt_id` or by returning the verified `attempt_id` in every response, and test two individually valid attempts that share a failure ID. | `OBSRV-001`, implemented in `OBSRV-004` | None |
| R4-19, R1-32 | The sensitivity guidance names no structured path-bearing field. `failure.file` is captured from raw output and can hold an absolute path. Name such fields in the field-sensitivity contract so an observer can keep them on the Mac side, and test a failure with an absolute filename and no configured redaction. | `OBSRV-001` | None |
| R1-39 | `git_revision` is a planned optional field, not current output. State the first read schema that carries it and what it and `git_dirty` mean for the evidence, and leave an absent value unresolved rather than joined to a commit. | `OBSRV-001` | None |

## Required actions

- Keep the executed command's exit code authoritative for `run`. Read commands describe evidence only.
- Keep every new artifact field outside the `status_hash` inputs and keep legacy artifacts readable.
- Keep every read command free of network calls and of any change to user-visible or authoritative state, bounded in output, and safe under concurrent invocation.
- Fail closed on missing, malformed, unsafe, mismatched or stale evidence, and report unknown values as `null`, never `0`.
- Keep `--run-id` reads inside the matching `.gaori/runs/scoped/<run_id>/artifacts/test/` path and safe against symlink escape.
- List a command in `read_schemas` only when that binary emits the envelope for it, and declare the `lock` effect on every entry that can probe the running marker.
- Update user-facing and integration documents in the same change as each behavior change.

## Prohibited actions

- Do not emit two JSON formats for one command in any release, and do not ship a dual-format transition release.
- Do not change `gaori run --json`, `summarize --json`, `rules` or `clean` output under this epic.
- Do not wrap MCP tool outputs in the CLI envelope.
- Do not add `runs list --output-dir`, a central run index, or discovery of external output directories. This is a recorded non-goal.
- Do not expose raw logs, or accept an artifact path, through a remote-eligible command.
- Do not echo untrusted input in a stdout error envelope.
- Do not start, cancel or control runs for an observer. If remote execution is ever revisited, only configured commands with step-up re-authentication through the execution owner or an attached per-repository `gaori mcp` session are viable; never remote ad-hoc execution or cross-process cancellation.
- Do not modify the Aquarium plugin or any other repository, and do not infer release, installation, push or runtime activation authority from this dossier.

## Acceptance

Each task completes after its roadmap verification passes. `OBSRV-006` activates only after both consumer prerequisites are confirmed. The epic completes when `ADR-0025` is accepted, the `RQOBS` requirements and amendments are implemented and mapped to named tests in the [requirements-to-test matrix](../requirements-test-matrix.md), the documents and skills are synchronized, and `make test` and `git diff --check` pass. D3 needs at least two Gaori releases: `read_schemas` and the dual-read source skills ship before the release that carries the cutover. Each release needs its own authorization. Before closeout, promote durable content to the specifications, ADRs, architecture, integration guide and user interface, then delete this dossier and replace the roadmap `Detailed SOT` link with `Canonical Outcomes` links.
