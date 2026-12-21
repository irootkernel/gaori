# CTXRF Correlation Context Refs Dossier

- Roadmap epic: `CTXRF`
- Owner: Gaori team
- Sequence: `CTXRF-001 -> CTXRF-002`
- Related epics: completed [`LIVEM`](../roadmap/README.md#livem-live-running-marker-and-attempt-bound-publication) ([`ADR-0024`](../architecture-decision-records/README.md#adr-0024-live-running-marker-and-attempt-bound-atomic-publication)) supplies the running marker and `attempt_id`; [`OBSRV`](../roadmap/README.md#obsrv-cli-observation-profile) supplies the artifact fields, run-addressed reads and listing that carry refs
- Reserved identifiers: `ADR-0026` and the `GAORI-REQ-RQCTX-*` requirement family, both written by `CTXRF-001`

This dossier is planning guidance. It does not change current binary behavior, and nothing in it is a current contract until `CTXRF-001` records the ADR and requirements.

## Scope source

The scope comes from Master's decisions of 2026-11-28 and 2026-11-29 on the Gul single-cockpit direction. They are recorded in Appendix A (decision record) of the shared interface specification: Gul repository (`irootkernel/gul`), `docs/aquarium-interfaces/README.md`, "Aquarium interface set v1", commit `a53dd0f35e14e687559f7a7f0cc8e32e719ea712`. The D numbers below refer to that record. I5 in that set is the correlation context and reference contract. This registration is a plan only; it authorizes no implementation, release, push or installation.

Where this dossier and that specification disagree on a cross-tool rule, the specification wins and this dossier is corrected.

Decisions that shape this epic:

| Decision | Effect on `CTXRF` |
| --- | --- |
| D4 | `--output-dir` runs get no `aq:gaori:run` ref. |
| D5 | Refs are non-redacted identifiers with a fixed cap, and one tool-agnostic variable, `AQUARIUM_CONTEXT`, carries ambient refs. |
| D10, D25 | Merge rule: explicit refs first, then ambient refs, de-duplicated. Ambient overflow and invalid ambient refs are dropped individually with one diagnostic; an unparseable variable is ignored as a whole. Bounds: 16 refs per record, 256 bytes per ref, 4,096 bytes for the serialized variable. |
| D11 | Refs never enter an idempotency key, deduplication digest, content or source identity digest, or a model prompt. |
| D12 | The project ref is `aq:git:repo:<sha256>` over the canonical absolute path of the Git common directory; an optional `aq:git:worktree:<sha256>` covers the worktree root. Raw paths are never refs. |
| D13 | Only short-lived CLI invocations read `AQUARIUM_CONTEXT`. MCP servers never do, and a server that spawns CLI children strips it. MCP-started work carries refs only through explicit `context_refs`. |
| D17 | ADR bodies, requirement text and current-behavior documents belong to this epic's first task. |

## Goal and purpose

Let a Gaori run record which session, task or other work unit it belongs to, as opaque attribution hints that an observer can join across tools, without making Gaori depend on any other tool or interpret the refs.

## Scope and approach

### Reference form

- A ref has the form `aq:<tool>:<kind>:<native-id>`. Gaori validates grammar, charset and bounds, and never interprets or validates a foreign ref beyond that.
- Gaori's own run ref is `aq:gaori:run:<UTC-stamp>[-NNN]` for a standalone run, for example `aq:gaori:run:20261129T014755-001`, and `aq:gaori:run:scoped.<run-id>.<command-id>` for a scoped run. Gaori identifiers match `^[A-Za-z0-9][A-Za-z0-9_-]*$`, so `.` is an unambiguous separator inside the interface set's `[A-Za-z0-9._-]` native-id charset.
- A Gaori ref is unique within one worktree only. Gaori allocates standalone stamps and scoped slots under the invoking checkout's `.gaori/runs`, while the D12 project ref is shared by every linked worktree of a repository. An observer keys a run by the worktree it read the run from (the registered `--repo` target, or the optional `aq:git:worktree:<sha256>` ref) plus the run ref, and uses the project ref for grouping only. A bare run ref that could name runs in several linked worktrees stays unresolved.
- A scoped ref names a rerunnable slot, not an attempt. `attempt_id` in the read output tells attempts apart.
- The native identifier is also the operand of `runs show` and run-addressed `excerpt` ([ADR-0025](../architecture-decision-records/README.md#artifact-extensions-and-verified-run-reads)).
- Ephemeral MCP invocation IDs are never refs.

### Inputs

- Repeatable explicit `--context-ref <ref>` on CLI `run` and `summarize`.
- Optional per-start `context_refs` on the MCP start tools.
- `AQUARIUM_CONTEXT`, read by CLI invocations only, serialized as the interface set defines. Gaori reads no tool-specific variable such as `DOLGORAE_*`, which keeps it standalone under [ADR-0001](../architecture-decision-records/README.md#adr-0001-gaori-remains-standalone-for-v01).
- `gaori mcp` never reads `AQUARIUM_CONTEXT` and removes it from the environment of the commands it starts, because a long-lived server's inherited value is stale (D13).

### Validation and merge

- A malformed explicit `--context-ref`, one over a bound, or more than 16 explicit refs fails closed with exit `2` before execution or artifact creation.
- Refs are identifiers and are never rewritten by redaction, like run IDs under [ADR-0003](../architecture-decision-records/README.md#adr-0003-preserve-raw-logs-and-write-compact-summaries). An explicit ref that a configured redaction pattern would alter is rejected with exit `2`, so filtering by ref stays exact.
- The recorded set is the explicit refs in the order given, then the ambient refs in the order given, with duplicates removed and the first occurrence kept, up to 16 refs.
- An ambient problem never fails or alters the run. An unparseable `AQUARIUM_CONTEXT`, or one whose `v` is not `1`, is ignored as a whole. Each ambient ref that fails the grammar or a bound, or that a configured redaction pattern would alter, is dropped individually, as are ambient refs beyond the sixteenth slot. In every such case Gaori proceeds and reports exactly one stderr diagnostic.
- Refs never contain secrets. Gaori does not scan for them; the grammar and bounds are the guard.

### Storage and surfacing

- Refs are stored as opaque hints in `status.json` and the `LIVEM` running marker, outside the `status_hash` inputs; accepted [`ADR-0026`](../architecture-decision-records/README.md#adr-0026-correlation-context-refs-as-opaque-attribution-hints) (citing D56 `R4-21`) keeps `summary.json` and `summary_sha256` byte-invariant without storing refs in `summary.json`.
- Refs sit in a fixed byte allowance outside the 64 KiB `BoundSummaryEvidence` budget, so they never displace failures.
- Refs never enter failure or warning signatures, rule selection, insights sample identity, or any other identity or deduplication digest (D11).
- `runs list --context-ref <ref>` filters by exact match, and `runs show` and `runs list` return the recorded refs.

## Task objectives

### `CTXRF-001`

Write `ADR-0026` as `Proposed` and obtain Master's acceptance, and add planned `GAORI-REQ-RQCTX-*` requirements. Then implement the three inputs, validation, the merge rule and storage. Depends on `LIVEM-003` for the marker and on `OBSRV-002` for the artifact field set. It may land before `OBSRV-006`.

The ADR must settle these points against the interface set:

- The exact serialization of `AQUARIUM_CONTEXT` and the canonical encoding of `aq:gaori:run`.
- Whether Gaori computes and returns the project ref `aq:git:repo:<sha256>` and the worktree ref `aq:git:worktree:<sha256>` that scopes its run refs. If it does, the canonical path must equal `realpath(3)` output; Go's `filepath.EvalSymlinks` keeps the caller's spelling on a case-insensitive volume and is not sufficient alone. The implementing task then verifies the interface set's test vectors on a case-insensitive volume and through a symlinked parent.
- Whether `summary.json` carries refs given that `summary_sha256` covers the whole file, or whether `status.json` and the marker are the only stores.
- The environment that CLI `gaori run` passes to its child command. The default is to leave the variable in place, which the interface set allows for a short-lived CLI and which keeps the child's execution inputs unchanged; the MCP server case is fixed by D13.
- Invalid flag combinations rejected with exit `2`.

Verify with focused validation tests (grammar, bounds, redaction collision, merge order, de-duplication, ambient drop with one diagnostic), an unchanged `status_hash` and unchanged failure signatures with and without refs, evidence-budget isolation, an MCP server that ignores the ambient variable and strips it from children, and built-binary coverage for `run`, `summarize` and both MCP start tools.

### `CTXRF-002`

Add `runs list --context-ref` and return refs from `runs show` and `runs list`. Verify that two linked worktrees holding the same scoped run ID and command ID return only their own run under `--repo`. Synchronize the [user interface](../user-interface.md), [integration guide](../integration-guide.md), `skills/use-gaori/` and `skills/use-gaori-status/`, complete requirement traceability and run the full development gate. Depends on `OBSRV-005`.

## Review items for first Tasks

An independent review of this registration left the items below for the named tasks. They are recorded under decision D31 and cited by review ID. Each is a gap the owning task must close; none is a current contract.

| Review ID | Item | Owning task | Open Master question |
| --- | --- | --- | --- |
| R1-27, R4-18 | Gaori validates run and command identifiers by charset only, so `scoped.<run-id>.<command-id>` can exceed the interface set's 187-character native-id limit. Define how such an existing slot is treated (no ref, still observable natively, and how it lists), test the 187 and 188 character boundary, and keep existing execution unchanged. A different encoding needs agreement with Gul, so the CLI operand and the ref still round-trip. | `CTXRF-001` | None |
| R4-21 | Whether `summary.json` carries refs is open, and the planned `status_hash` and signature tests cannot decide it, because `status_hash` does not cover `summary_sha256`. Choose one D11-compatible storage outcome and name every integrity and identity digest that must stay equal across records that differ only in refs. | `CTXRF-001` | Only if `ADR-0026` proposes keeping refs in `summary.json`: Master decides whether attribution may change the bytes that `summary_sha256` covers. |

## Required actions

- Treat refs as attribution hints only. They never select rules, gate a result, change a command result or become workflow state.
- Keep the executed command's exit code authoritative; an ambient ref problem never fails or alters a run.
- Keep refs outside `status_hash`, signatures and every identity digest.
- Keep ad-hoc and config-free runs working with no refs and no variable set.
- Bound every stored and returned ref list.

## Prohibited actions

- Do not read tool-specific environment variables, and do not read `AQUARIUM_CONTEXT` in `gaori mcp`.
- Do not add a server-level default ref option to `gaori mcp`; MCP-started work carries refs only through per-start `context_refs`.
- Do not validate, resolve or dereference a foreign ref, and do not call another tool.
- Do not redact, truncate or rewrite a ref silently.
- Do not issue an `aq:gaori:run` ref for an `--output-dir` run.
- Do not use an MCP invocation ID or a raw filesystem path as a ref.
- Do not modify Dolgorae, the Aquarium plugin or any other repository, and do not infer release, installation, push or runtime activation authority from this dossier.

## Acceptance

Each task completes after its roadmap verification passes. The epic completes when `ADR-0026` is accepted, the `RQCTX` requirements are implemented and mapped to named tests in the [requirements-to-test matrix](../requirements-test-matrix.md), the documents and skills are synchronized, and `make test` and `git diff --check` pass. Gaori needs no Dolgorae binary or API; Dolgorae setting the variable and Aquarium skills passing `--context-ref` are owned by their repositories and gate nothing here. Before closeout, promote durable content to the specifications, ADRs, architecture, integration guide and user interface, then delete this dossier and replace the roadmap `Detailed SOT` link with `Canonical Outcomes` links.
