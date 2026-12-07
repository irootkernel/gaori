# OBSRV CLI Observation Profile Dossier

- Roadmap epic: `OBSRV`
- Owner: Gaori team. The four-host `irootkernel/aquarium` plugin maintainers own the consumer update required for Stage 2 publication.
- Sequence: `OBSRV-001 -> OBSRV-002 -> OBSRV-003 -> OBSRV-004 -> OBSRV-005 -> OBSRV-006 -> OBSRV-007`
- Related epics: completed [`LIVEM`](../roadmap/README.md#livem-live-running-marker-and-attempt-bound-publication) ([`ADR-0024`](../architecture-decision-records/README.md#adr-0024-live-running-marker-and-attempt-bound-atomic-publication)) supplies atomic publication, `attempt_id` and the running marker; [`CTXRF`](TODO-CTXRF.md) adds context refs to the read output
- Contract: accepted [ADR-0025](../architecture-decision-records/README.md#adr-0025-cli-observation-profile-and-enveloped-read-only-json) and planned [RQOBS requirements](../specs/README.md#rqobs-cli-observation-profile), recorded by `OBSRV-001`.

This dossier owns cross-task delivery guidance. `ADR-0025` and `RQOBS` define the intended behavior. The CLI cutover has reached source completion. OBSRV-007 owns final traceability and MCP parity closeout.

## Scope source

The scope comes from Master's decisions on the Gul single-cockpit direction. The shared specification is `irootkernel/gul`, `docs/aquarium-interfaces/README.md`, *Aquarium interface set v1*, Rev 1.5.0, commit `2f75708eacd933c62acf1fbc62af95309bfbb529`. The D numbers below refer to Appendix A of that revision. I4 defines the CLI observation profile. Master accepted the Gaori design on 2026-12-06.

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
| D17 | `OBSRV-001` records the ADR and requirements. The behavior tasks synchronize current-behavior documentation as their changes land. |
| D18 | Master approved Gaori's own answers: `read_schemas` lists exactly the commands that emit the envelope in that binary; `runs list` gets a bounded default and maximum in human and JSON modes and rejects `--limit 0`, amending `GAORI-REQ-RQCLI-013`; the envelope covers the D2 command list plus `runs show`; `runs list --output-dir` is dropped. |
| D29 | A read declares its cache and lock effects in the handshake entry's `local_effects`; the list is closed. |
| D31 | The owning task settles the contract gaps from the registration review. The review table below tracks the accepted decisions and their downstream application. |
| D51 | Rev 1.5.0 adds per-command `target`, closed policy-key validation and the declared/registered schema intersection. Required area reads must be present. Target-less reads use a fixed neutral non-repository working directory. |

## Goal and purpose

Give a same-user local observer one versioned, bounded and fail-closed way to read Gaori evidence through the CLI, addressed by run rather than by artifact path, and replace the flat read-only JSON shapes instead of maintaining two formats.

## Scope and approach

### Command matrix

The [ADR-0025 command matrix](../architecture-decision-records/README.md#i4-command-matrix-envelopes-and-handshake) defines the exact nine schemas, first envelope, target, remote eligibility, local flags, and lock declarations. `runs show` and run-addressed `excerpt` are born enveloped in `OBSRV-004`. Existing read commands and the legacy path-addressed excerpt move in `OBSRV-006`.

### Envelope and handshake

Use the [ADR-0025 envelope and handshake rules](../architecture-decision-records/README.md#i4-command-matrix-envelopes-and-handshake). `OBSRV-003` adds `read_schemas: []` and the static `errors` table to `version --json`. `OBSRV-004` and `OBSRV-005` advertise only `excerpt` and `runs show`. `OBSRV-006` advertises all nine. The exact admitted schema value selects the envelope decoder. The released flat stats and estimate schema identifiers retain their flat decoder.

### Errors

Use the [ADR-0025 error table and pre-dispatch rules](../architecture-decision-records/README.md#typed-errors-and-pre-dispatch-behavior). Only `publish_in_progress` is retryable. `config_not_found` covers the missing default path, and `config_path_not_found` covers the missing explicit path. A valid config with an unknown stats or estimate command ID yields `invalid_arguments`. Preserve existing exit codes and the non-I4 stdout boundary, including MCP's JSON-RPC stream.

### Artifact extensions

`OBSRV-002` adds `schema: "gaori-status.v1"`, the optional atomic `git_revision`/`git_dirty` pair, nullable `duration_ms`, and `redaction_configured` outside the ten watcher hash inputs. `summarize` writes explicit `null` in status and retains `0` in the summary. Legacy status omission and `null` are equivalent. `redaction_configured` reports whether the config contains any redaction patterns. The summary adds per-failure `excerpt_sha256`, authenticated by `summary_sha256` in status. The [ADR-0025 artifact rules](../architecture-decision-records/README.md#artifact-extensions-and-verified-run-reads) define the exact fields and legacy handling.

### Run-addressed reads

`runs show` and run-addressed `excerpt` take the native identifier and support `--attempt-id <uuid>`. `runs show` emits `native_id` and verified `failures[]` with excerpt hashes where available, and omits `command_argv`. Use the [ADR-0025 read and wire mappings](../architecture-decision-records/README.md#artifact-extensions-and-verified-run-reads) for status/summary verification, liveness, flag exclusions, and legacy evidence. A missing legacy excerpt digest yields `excerpt_unverified_legacy`. A digest mismatch, including the [scoped excerpt collision](../deferred-feedback/README.md#scoped-run-excerpt-filename-collision-across-commands), yields `artifact_integrity_error`. The legacy local `--summary` form can read `--output-dir` evidence.

### Listing

The [ADR-0025 listing contract](../architecture-decision-records/README.md#listing-and-paging) fixes selectors, order, revision and cursor semantics. `--run-id` requires explicit `--scope scoped` or `--scope all`. In `OBSRV-005`, `scope`, `run_id`, `liveness`, and `native_id` are opt-in fields so default flat JSON is byte-identical to v0.1.20. `OBSRV-006` exposes all four fields in the envelope, adds cursor paging, defaults to 20 and caps at 50 in both output modes, and rejects `--limit 0` with exit `2`. `status` stays terminal or `null`. The opt-in liveness vocabulary is `running`, `abandoned`, and `unknown`.

### Release safety before the cutover

Stage 1 (`OBSRV-001`–`005`) keeps the existing read defaults byte-compatible and ships the dual-read skills with the two-entry handshake. Stage 2 (`OBSRV-006`–`007`) exposes the nine-entry handshake, bounded cursor paging, and the list revision.

On 2026-12-07, Master authorized linear `main` source development for `OBSRV-006` and `OBSRV-007` based on completion of Gaori `OBSRV-005` at `bc7370b` and confirmation of `irootkernel/aquarium` `EPIC-055` at `368bf071b0e92a323700f53edd1604530a1c0d99`. Stage 1 `v0.1.21` must be cut from `bc7370b` or its pre-cutover branch. Publish Stage 2 `v0.2.0` only after Stage 1 and the four-host Aquarium plugin update have both shipped. Each release requires separate authorization.

### MCP parity

The [ADR-0025 MCP decisions](../architecture-decision-records/README.md#field-sensitivity-and-unchanged-surfaces) keep MCP outputs outside I4. `list_runs` retains its standalone-only schema and `--output-dir` rejection. `get_command_stats` and `estimate_run` preserve calculation parity and their flat shapes. `get_excerpt` stays session-only.

### Consumers

Updating another repository or an installed plugin needs separate authorization in its owning repository.

- Gaori's D3 consumers are `skills/use-gaori/` and `skills/use-gaori-status/` on AGY, Claude Code, Codex, and ZCode. Installed copies deploy separately from the binary. The `OBSRV-005` dual-read update must ship in a Gaori release before cutover.
- The other D3 consumer is the four-host `irootkernel/aquarium` plugin. The 2026-11-28 read-only audit identified `references/tool-catalog.md` (`gaori version --json`, `gaori --json config check`, `gaori --json runs list`) and `skills/test-setup/references/profiles.md` (`gaori --json parsers list`), plus `parsers catalog` consumers tied to the [Aquarium parser handoff](../handoffs/aquarium-test-framework-parser.md). Aquarium's four-host dual-read update also widens its `supported_gaori_version` check (currently `0.1.x`) for planned `v0.2.0` and coordinates sequencing with legacy `aquarium-for-{claude,glm,grok}` retirement.
- Gul consumes I4 when its required read set is admitted. Gul is outside the named D3 cutover gate.

### Security and sensitivity

- Raw logs are never exposed through a remote-eligible command.
- Summaries and excerpts are size-bounded and pass only the project's configured `redaction.patterns`. Gaori has no built-in secret scanner: empty patterns and config-free ad-hoc runs perform no redaction, unmatched secrets are not guaranteed absent (`ADR-0015`), and literal path locators stay unredacted (`ADR-0003`).
- Consumers treat derived text as untrusted, best-effort-redacted text, render it escaped, and prefer `status.json` and `runs list` metadata before loading failure details.
- Apply the [ADR-0025 field sensitivity table](../architecture-decision-records/README.md#field-sensitivity-and-unchanged-surfaces), including server-side allowlist projection for nested fields and denial when a remote DTO is absent.

## Task objectives

### `OBSRV-001`

Record the design accepted by Master on 2026-12-06 in `ADR-0025`, the nine planned `RQOBS` requirements, and the seven planned amendments. The ADR locks the I4 matrix, envelopes, exit mapping, artifact and legacy semantics, liveness, paging, projection, MCP boundaries, and cutover. This task delivers the contract documentation.

### `OBSRV-002`

Implement `RQOBS-001` and `RQOBS-002` through the `LIVEM-002` writer. Preserve publication order, watcher hash inputs, legacy readability, and the summary evidence budget. Verify execution versus summarize status duration, the optional Git pair, and the excerpt digest. Update the artifact schema documentation when the fields land.

### `OBSRV-003`

Implement the infrastructure for `RQOBS-003` and `RQOBS-004` and the planned `RQDEV-003` amendment. Expose the complete static error table with `read_schemas: []` while retaining `name`, `version`, plain-text version, and toolchain behavior. Verify the closed handshake and non-reflective errors before any commands are advertised.

### `OBSRV-004`

After `LIVEM-003`, implement `RQOBS-005` and `RQOBS-006` with the two read schema entries, lock declarations, and sensitivity rules in `RQOBS-003/004/008`. Verify the classification rows, publish window, legacy reads, containment, and excerpt integrity, including the scoped collision. Test two valid attempts sharing `F001` to verify stale selection rejection, and use an absolute failure path with no configured redaction to verify sensitivity handling.

### `OBSRV-005`

Build the `RQOBS-007` listing engine with scopes, explicit scoped/all validation for `--run-id`, total order, keyset cursors, liveness probes, and the revision digest. Expose only opt-in additions to flat `runs list` and keep its default bytes and the two-entry handshake. Public paging and list revision land in `OBSRV-006`.

For `RQOBS-009`, update `skills/use-gaori/` and `skills/use-gaori-status/` for all four hosts to read both flat and enveloped forms by exact schema value. Use fixtures for both released flat stats and estimate documents, enveloped reads, and an unknown major. Stage 1 ships these updated skills before Stage 2 publication.

### `OBSRV-006`

The D2 commands use the I4 envelope in source with the nine-entry handshake, typed stdout errors, and bounded list paging. The synchronized `skills/use-gaori/` and `skills/use-gaori-status/` retain both decoders. See the [user interface](../user-interface.md), [integration guide](../integration-guide.md), [architecture](../architecture/README.md), and [root README](../../README.md) for current usage. The roadmap records source completion on the bounded four-stage gate. The release sequence above governs publication.

### `OBSRV-007`

Complete requirement traceability, MCP parity regression coverage, promotion of durable decisions to `ADR-0025`, and full development-gate verification. Epic Closeout follows whole-epic Internal Integration Validation and Master's overall acceptance.

## Review items for first Tasks

`ADR-0025` settles the D31 contract decisions. The implementation work and evidence below belong to the named tasks.

| Review ID | Accepted decision | Downstream application |
| --- | --- | --- |
| R1-16 | Run-addressed excerpt verifies the digest chain, rejects missing legacy digests with `excerpt_unverified_legacy`, and uses `artifact_integrity_error` for a mismatch. | `OBSRV-002` writes the digest. `OBSRV-004` verifies the read and tests the legacy and mismatch paths. |
| R4-22, R2-24 | Both reads return the verified attempt and accept an expected attempt. A mismatch or absent expected legacy attempt yields `attempt_mismatch`. | `OBSRV-004` verifies two valid attempts sharing `F001`. |
| R4-19, R1-32 | Mac-only path fields and the per-read server-side allowlist define remote projection. | `OBSRV-004` verifies the read with an absolute filename and no configured redaction. |
| R1-39 | The captured Git pair first appears in `gaori.runs-show/v1` and then `gaori.runs-list/v1`. An absent pair stays unresolved. | `OBSRV-002` writes the pair, `OBSRV-004` and `OBSRV-006` surface it. |
| R1-27 | Local reads preserve longer native IDs. The I5 ref format caps the native part at 187 bytes and the full ref at 256 bytes. | [CTXRF](TODO-CTXRF.md) enforces these limits at ref emission. |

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
- Do not expose raw logs or accept artifact paths through a remote invocation.
- Do not echo untrusted input in a stdout error envelope.
- Do not start, cancel or control runs for an observer. If remote execution is ever revisited, only configured commands with step-up re-authentication through the execution owner or an attached per-repository `gaori mcp` session are viable; never remote ad-hoc execution or cross-process cancellation.
- Do not modify the Aquarium plugin or any other repository, and do not infer release, installation, push or runtime activation authority from this dossier.

## Acceptance

Each task completes after its roadmap verification passes. The consumer-first release sequence applies at publication. Epic completion requires implemented `RQOBS` requirements and amendments mapped to named tests in the [requirements-to-test matrix](../requirements-test-matrix.md), synchronized documentation and skills, and passing `make test` and `git diff --check`. Each Gaori release needs its own authorization. At closeout, promote durable content to the specifications, ADRs, architecture, integration guide, and user interface, delete this dossier, and replace the roadmap `Detailed SOT` link with `Canonical Outcomes` links.
