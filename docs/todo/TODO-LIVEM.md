# LIVEM Live Running Marker Dossier

- Roadmap epic: `LIVEM`
- Owner: Gaori team
- Sequence: `LIVEM-001 -> LIVEM-002 -> LIVEM-003`
- Related epics: [`OBSRV`](TODO-OBSRV.md) reads the marker; [`CTXRF`](TODO-CTXRF.md) adds context refs to it
- Recorded identifiers: [`ADR-0024`](../architecture-decision-records/README.md#adr-0024-live-running-marker-and-attempt-bound-atomic-publication) (Accepted on 2026-12-05) and planned `GAORI-REQ-RQLIV-001` through `GAORI-REQ-RQLIV-007` in [docs/specs/README.md](../specs/README.md#rqliv-live-running-marker-and-attempt-bound-publication), both recorded by `LIVEM-001`

`LIVEM-001` is complete (accepted `ADR-0024` and planned `RQLIV` requirements are recorded). This dossier remains planning and delivery guidance for `LIVEM-002` and `LIVEM-003`; it does not change current binary behavior until those implementation tasks land.

## Scope source

The scope comes from Master's decisions of 2026-11-28 and 2026-11-29 on the Gul single-cockpit direction. They are recorded in Appendix A (decision record) of the shared interface specification: Gul repository (`irootkernel/gul`), `docs/aquarium-interfaces/README.md`, "Aquarium interface set v1", commit `a53dd0f35e14e687559f7a7f0cc8e32e719ea712`. The D numbers below refer to that record. This registration is a plan only; it authorizes no implementation, release, push or installation.

Where this dossier and that specification disagree on a cross-tool rule, the specification wins and this dossier is corrected.

Decisions that shape this epic:

| Decision | Effect on `LIVEM` |
| --- | --- |
| D1 | Master approved a new Gaori ADR for live running state: terminal-only `status.json`, a separate `<command-id>.running.json` marker with `flock` liveness, no ETA, and no daemon, heartbeat, ledger, recovery, reattach or marker-based cancel. |
| D5 | `attempt_id` binds a marker to the artifacts of the same attempt. |
| D16 | Gul is read-only toward Gaori. The marker exists for observation, never for control. |
| D17 | ADR bodies, requirement text and current-behavior documents belong to this epic's first task. |

Gul (`aquarium-tools/gul`) is the phone-first single frontend for Aquarium tools. It invokes Gaori's CLI locally as a same-user peer with bounded argv and timeouts. It never asks Gaori for a daemon and never reads private runtime files or `*.raw.log`.

## Goal and purpose

Let an out-of-process observer tell a running Gaori command from a finished, abandoned or never-started one, and make fixed-path `--run-id` reruns safe to read, without adding a daemon or changing what `status.json` means.

## Scope and approach

- Publish each run's artifacts atomically and in a fixed order, so a concurrent reader never sees a partial file.
- Give every execution a random `attempt_id` and echo it in `status.json` and `summary.json`, outside the `status_hash` inputs.
- Write a separate, non-authoritative `<command-id>.running.json` marker in the run directory while the command runs. The running process holds an exclusive advisory lock on it.
- Keep `status.json` strictly terminal. It stays the completion marker for watchers, `clean`, `runs list`, insights and `rules propose --summary`.

The reader side (the probe that turns marker, lock and `status.json` into `running`, `abandoned` or `unknown`, and its CLI surfacing) is delivered by `OBSRV-004` and `OBSRV-005`. `LIVEM` fixes the on-disk protocol those tasks read.

### Classification table

`ADR-0024` records this table. The writer in `LIVEM-003` makes its states reachable and the reader in `OBSRV` implements it.

| Marker present | Marker lock held | `status.json` present with matching `attempt_id` | Classified state |
| --- | --- | --- | --- |
| No | N/A | Yes (any valid terminal `status.json`, with or without `attempt_id`) | Terminal; `status.json` is authoritative |
| Yes | Any | Yes (`status.attempt_id == marker.attempt_id`) | Terminal; normal publish-to-unlink window or crash after publish and before unlink, so the stale marker is ignored |
| Yes | Yes | No | `running` |
| Yes | No (`LOCK_SH\|LOCK_NB` succeeded) | No, even if an older `status.json` with a different or missing `attempt_id` exists | `abandoned` |
| Yes | Lock unsupported (`ENOTSUP`, `ENOLCK`, non-Unix) | No | `unknown` |

When neither `<command-id>.running.json` nor `status.json` is present, the slot has no published run state and is skipped by `clean` and completed-only `runs list`.

This preserves `GAORI-REQ-RQMEM-007` ("Older fixed-path artifacts are never evidence that the current attempt completed") across scoped reruns, a crash between `status.json` publication and marker unlink, and concurrent invocations on one fixed path.

### Marker contents

The marker holds bounded, redacted start metadata only: `attempt_id`, `command_id`, `tags`, `mode`, `started_at`, `timeout_sec`, and optional `git_revision` and `git_dirty`. `CTXRF-001` later adds optional `context_refs`. The marker never carries an ephemeral MCP `invocation_id` or a static ETA. An observer that wants an estimate calls `runs estimate --elapsed-ms`.

### Writer protocol (settled in `ADR-0024`, implemented in `LIVEM-003`)

- For a fixed-path `--run-id` run, acquire a non-blocking exclusive advisory lock (`LOCK_EX|LOCK_NB`) on hidden per-slot `.<command-id>.running.lock` (`O_CREATE|O_RDWR`, `O_CLOEXEC`, never unlinked during normal operation) inside `os.Root` before creating any marker or opening/truncating `raw.log`. Readers (`OBSRV`) probe only `<command-id>.running.json` (`LOCK_SH|LOCK_NB`) and never lock `.<command-id>.running.lock`, so concurrent readers never cause false exit `3`, and two simultaneous writers serialize atomically (the loser exits `3` before opening or truncating any artifact).
- After acquiring `.<command-id>.running.lock`, if `<command-id>.running.json` already exists, probe it once with `LOCK_SH|LOCK_NB` (no retry or timeout, preserving `GAORI-REQ-RQMEM-007`) and immediately close that probe descriptor; if `LOCK_EX` is held by a live writer, fail closed with exit `3` before touching any artifact.
- Create hidden temporary marker `.<command-id>.running.tmp-<rand>` (`O_CLOEXEC`), take an exclusive advisory lock (`LOCK_EX`) on it, and atomically rename it to `<command-id>.running.json` inside `os.Root` **before** opening or truncating `raw.log`. The lock stays on the open inode across the rename, eliminating any create-then-lock race. Standalone and `--output-dir` runs allocate unique `MkdirWithin` directories and use this same pre-raw-log temp + `LOCK_EX` + rename + conditional-unlink flow without `.<command-id>.running.lock`.
- Fixed-path `--run-id` `summarize` writes no marker, participates in the same `.<command-id>.running.lock` + `LOCK_SH|LOCK_NB` single-writer check (exit `3` on live contention), and unlinks any stale unlocked `<command-id>.running.json` after `status.json` publication succeeds.
- Keep lock descriptors close-on-exec (`O_CLOEXEC`, Go's default), so the child command and any surviving descendant never inherit the lock and fabricate a phantom `running` state.
- Unlink `<command-id>.running.json` **only** after `status.json` publication succeeds and **only** after `os.SameFile` confirms ownership of the marker inode, then close the marker descriptor and `.<command-id>.running.lock` descriptor.
- On failure before marker publication, remove only the unpublished temp file and leave slot files untouched. On **any** error path after `<command-id>.running.json` is published (before `summary.json` publication or after `summary.json` publication when `status.json` fails), release locks and **retain** the unlocked `<command-id>.running.json` on disk without modifying or deleting any earlier `status.json`; Classification Table Row 4 classifies the slot as `abandoned` (preserving `GAORI-REQ-RQMEM-007`), and a subsequent rerun atomically replaces the stale marker.

### Reader protocol (recorded here, implemented in `OBSRV`)

- Open `<command-id>.running.json` rooted within the artifact boundary and attempt a non-blocking shared lock (`LOCK_SH|LOCK_NB`).
- If the lock is acquired, release it, re-check via `os.SameFile` that `<command-id>.running.json` still resolves to the probed inode (re-probing if replaced or unlinked), and re-read `status.json` before classifying the run as `abandoned`. A run can finish or restart during the probe.
- Map `ENOTSUP` and `ENOLCK` to `unknown`.
- Classify from this probe at read time only. `started_at` is start metadata, not a heartbeat (D1), so its age never makes a run stale or abandoned.

### Publication order

- Name temporary files `.<name>.tmp-<rand>`. The leading dot guarantees they never match `*.status.json` or the artifact identifier pattern used by cleanup and listing.
- Publish in this order, each by a same-directory temporary file and an atomic rename inside `os.Root`: `excerpts/*.log`, `summary.md`, `summary.json`, `status.json`.
- During a scoped rerun, a new `summary.json` exists briefly before the new `status.json`. A reader that sees a status and summary hash mismatch while the marker lock is held must report `running` (retryable), not a permanent artifact error. `OBSRV-004` implements that reader rule.

## Task objectives

### `LIVEM-001` (Done)

Completed on 2026-12-05: recorded accepted [`ADR-0024`](../architecture-decision-records/README.md#adr-0024-live-running-marker-and-attempt-bound-atomic-publication) (with Master's acceptance of the design decisions) and planned `GAORI-REQ-RQLIV-001` through `GAORI-REQ-RQLIV-007` in the [specifications](../specs/README.md#rqliv-live-running-marker-and-attempt-bound-publication), settled R4-06 and R4-07 in `ADR-0024`, narrowly amended the "does not persist running state" clause of [ADR-0012](../architecture-decision-records/README.md#adr-0012-mcp-live-state-is-session-local-and-asynchronous) and the matching live-progress context statement and summary-only Git-provenance clause of [ADR-0020](../architecture-decision-records/README.md#adr-0020-artifact-derived-executable-calculations-power-run-status-insights), and added non-amending cross-references in [ADR-0016](../architecture-decision-records/README.md#adr-0016-finished-on-disk-evidence-is-readable-through-mcp-live-state-stays-session-local), [ADR-0018](../architecture-decision-records/README.md#adr-0018-terminal-await-reduces-model-driven-polling-without-adding-durable-execution), and `GAORI-REQ-RQMCP-006`. Binary behavior and current-behavior documents remain unchanged until `LIVEM-002` and `LIVEM-003`.

### `LIVEM-002`

Implement atomic, ordered multi-file publication with hidden temporary names, and add `attempt_id` to `status.json` and `summary.json`. Keep the ten `status_hash` inputs of [ADR-0005](../architecture-decision-records/README.md#adr-0005-status-json-is-the-watcher-boundary) and `GAORI-REQ-RQWAT-002` unchanged, keep legacy artifacts without `attempt_id` readable without backfill, and synchronize the `status.json` / `summary.json` JSON contract and publication order in [docs/architecture/README.md](../architecture/README.md) in the same change (required by `AGENTS.md` and `e2e/documented_workflow_e2e_test.go`).

Verify with focused artifact tests for order, temporary-name exclusion from cleanup and listing, containment and symlink safety, an unchanged `status_hash` for unchanged evidence, legacy readability, and concurrent-reader checks that never observe a partial document. Then run integration and E2E coverage for configured, ad-hoc and MCP-started runs and for `summarize`.

### `LIVEM-003`

Implement the marker writer for CLI `run` and both MCP start paths—plus fixed-path `--run-id` `summarize` slot serialization and post-publish stale-marker cleanup—per `ADR-0024`: fixed-slot `.<command-id>.running.lock` `LOCK_EX|LOCK_NB` owner election before creating any marker or opening/truncating `raw.log`, single non-blocking `LOCK_SH|LOCK_NB` live-writer probe on any existing `<command-id>.running.json` (immediately closed, no retry or timeout, exit `3` if held), temporary marker create (`O_CLOEXEC`), `LOCK_EX`, atomic rename inside `os.Root` before opening or truncating `raw.log`, conditional `os.SameFile`-verified unlink **only** after successful `status.json` publication, post-publish error-path lock release and unlocked marker retention classifying as `abandoned` (without unlinking the marker or touching any earlier `status.json`), pre-publish temp cleanup only, fixed-path `--run-id` `summarize` slot locking (exit `3` on live contention, post-publish stale-marker unlink while holding `.<command-id>.running.lock`, skipped when locking is unsupported), and the unlocked non-Unix / `ENOTSUP` behavior recorded in `ADR-0024`. Synchronize [docs/integration-guide.md](../integration-guide.md), [docs/architecture/README.md](../architecture/README.md), [docs/user-interface.md](../user-interface.md) and `skills/use-gaori/` in the same change, because the "writes only final `status.json`" statements stop being exact.

Verify with focused tests for every row of the classification table that the writer can produce, two synchronized fixed-path writers (R4-06: one exit `3`, one intact raw log, one attempt's publications), fixed-path `--run-id` `summarize` live contention (exit `3`) and post-publish stale-marker cleanup (plus leaving the marker untouched on error or unsupported lock), concurrent reader `LOCK_SH` probe non-interference with a starting writer, lock non-inheritance (a surviving descendant does not hold either lock), a second fixed-path attempt failing with exit `3` before any artifact is opened or truncated, conditional `os.SameFile` marker unlink on successful `status.json` publication, pre-publish error cleanup leaving slot files untouched, post-publish error-path marker retention and `abandoned` classification both before and after `summary.json` publication with an earlier `status.json` present (R4-07, preserving `GAORI-REQ-RQMEM-007`) plus atomic stale-marker replacement on rerun, a crash between publish and unlink, bounded and redacted marker contents with no `invocation_id`/ETA/argv (and consistent `started_at` / `git_revision` / `git_dirty` between marker and summary), and built-binary E2E on Unix. Record what was and was not exercised on non-Unix builds.

## Review items for first Tasks

An independent review of this registration left the items below for the named tasks. They are recorded under decision D31 and cited by review ID. Both design items were settled in accepted [`ADR-0024`](../architecture-decision-records/README.md#adr-0024-live-running-marker-and-attempt-bound-atomic-publication) during `LIVEM-001` and await implementation and test verification in `LIVEM-003`.

| Review ID | Item | Status | Open Master question |
| --- | --- | --- | --- |
| R4-06 | The writer protocol does not serialize two simultaneous first writers. Each can pass the existence check, lock its own temporary inode and rename onto the marker path; both then truncate the raw log, and either cleanup can unlink the other's marker. Define one atomic owner election per fixed slot, including replacement of a stale marker, make the unlink conditional on ownership, and test two synchronized writers: one exit `3`, one intact raw log, one attempt's publications. | Settled in `ADR-0024` (`LIVEM-001`); pending implementation in `LIVEM-003` | None |
| R4-07 | Unlinking a new attempt's marker on an error path leaves the first classification row reporting an earlier attempt's `status.json` as the slot's terminal result, against `GAORI-REQ-RQMEM-007`. Define what stays on disk and how the slot classifies after a failure before and after `summary.json` publication with an earlier completed attempt present, and do not let the `LIVEM-003` error-path removal test fix the unlink in place. | Settled in `ADR-0024` (`LIVEM-001`); pending implementation in `LIVEM-003` | None |

## Required actions

- Keep the executed command's exit code authoritative. The marker, the lock and `attempt_id` describe evidence only.
- Keep `status.json` terminal-only and never write `running` into it.
- Take the marker lock before the raw log is opened or truncated.
- Keep `attempt_id` and every other new field outside the `status_hash` inputs.
- Keep raw logs preserved as original evidence; the marker carries redacted start metadata only.
- Keep `--run-id` artifacts, including the marker and its temporary file, inside `.gaori/runs/scoped/<run_id>/artifacts/test/` and safe against symlink escape.
- Preserve the cockpit-only observation boundary: the marker is an out-of-process observer's view. `skills/use-gaori/` and `GAORI-REQ-RQDOC-005` keep directing coding agents to MCP `await_run`, never to polling the marker or `runs list` for liveness.

## Prohibited actions

- Do not add a daemon, heartbeat, durable job ledger, restart recovery, reattach, or marker-based or PID-based cancellation.
- Do not put an MCP `invocation_id`, an ETA, argv or unredacted values in the marker.
- Do not let `clean` or insights treat a marker as evidence; both stay completed-standalone-only.
- Do not start, cancel or control runs on behalf of Gul. Remote execution is out of scope (D16).
- Do not edit current-behavior documents before the task that changes the behavior.
- Do not infer release, installation, push or runtime activation authority from this dossier.

## Acceptance

Each task completes after its roadmap verification passes. With `ADR-0024` accepted in `LIVEM-001`, the epic completes when the `RQLIV` requirements are implemented and mapped to named tests in the [requirements-to-test matrix](../requirements-test-matrix.md), the affected documents and skills are synchronized, and `make test` and `git diff --check` pass. Before closeout, promote durable content to the specifications, ADRs, architecture and integration guide, then delete this dossier and replace the roadmap `Detailed SOT` link with `Canonical Outcomes` links.
