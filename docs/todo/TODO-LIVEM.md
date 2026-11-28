# LIVEM Live Running Marker Dossier

- Roadmap epic: `LIVEM`
- Owner: Gaori team
- Sequence: `LIVEM-001 -> LIVEM-002 -> LIVEM-003`
- Related epics: [`OBSRV`](TODO-OBSRV.md) reads the marker; [`CTXRF`](TODO-CTXRF.md) adds context refs to it
- Reserved identifiers: `ADR-0024` and the `GAORI-REQ-RQLIV-*` requirement family, both written by `LIVEM-001`

This dossier is planning guidance. It does not change current binary behavior, and nothing in it is a current contract until `LIVEM-001` records the ADR and requirements.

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

`ADR-0024` must record this table. The writer in `LIVEM-003` makes its states reachable and the reader in `OBSRV` implements it.

| Marker present | Marker lock held | `status.json` present with matching `attempt_id` | Classified state |
| --- | --- | --- | --- |
| No | N/A | Yes, or a legacy status without `attempt_id` | Terminal; `status.json` is authoritative |
| Yes | Any | Yes (`status.attempt_id == marker.attempt_id`) | Terminal; crash after publish and before unlink, so the stale marker is ignored |
| Yes | Yes | No | `running` |
| Yes | No (`LOCK_SH\|LOCK_NB` succeeded) | No, even if an older `status.json` with a different or missing `attempt_id` exists | `abandoned` |
| Yes | Lock unsupported (`ENOTSUP`, `ENOLCK`, non-Unix) | No | `unknown` |

This preserves `GAORI-REQ-RQMEM-007` ("Older fixed-path artifacts are never evidence that the current attempt completed") across scoped reruns, a crash between `status.json` publication and marker unlink, and concurrent invocations on one fixed path.

### Marker contents

The marker holds bounded, redacted start metadata only: `attempt_id`, `command_id`, `tags`, `mode`, `started_at`, `timeout_sec`, and optional `git_revision` and `git_dirty`. `CTXRF-001` later adds optional `context_refs`. The marker never carries an ephemeral MCP `invocation_id` or a static ETA. An observer that wants an estimate calls `runs estimate --elapsed-ms`.

### Writer protocol

- Before opening or truncating the raw log, create a hidden temporary marker `.<command-id>.running.tmp-<rand>`, take an exclusive advisory lock (`LOCK_EX`) on it, and rename it to `<command-id>.running.json` inside `os.Root`. The lock stays on the open inode across the rename, so there is no create-then-lock race.
- For a fixed-path `--run-id` run, if an existing `<command-id>.running.json` is already exclusively locked, fail closed with artifact exit `3` before opening or truncating any artifact. This is a new concurrency protection; today the parent owns uniqueness.
- Keep the lock descriptor close-on-exec (Go's default), so the child command and any surviving descendant never inherit the lock and fabricate a phantom `running` state.
- Unlink the marker after `status.json` is published, and best-effort on an error path.

### Reader protocol (recorded here, implemented in `OBSRV`)

- Open `<command-id>.running.json` rooted within the artifact boundary and attempt a non-blocking shared lock (`LOCK_SH|LOCK_NB`).
- If the lock is acquired, release it and re-read `status.json` before classifying the run as `abandoned`. A run can finish during the probe.
- Map `ENOTSUP` and `ENOLCK` to `unknown`.
- Classify from this probe at read time only. `started_at` is start metadata, not a heartbeat (D1), so its age never makes a run stale or abandoned.

### Publication order

- Name temporary files `.<name>.tmp-<rand>`. The leading dot guarantees they never match `*.status.json` or the artifact identifier pattern used by cleanup and listing.
- Publish in this order, each by a same-directory temporary file and an atomic rename inside `os.Root`: `excerpts/*.log`, `summary.md`, `summary.json`, `status.json`.
- During a scoped rerun, a new `summary.json` exists briefly before the new `status.json`. A reader that sees a status and summary hash mismatch while the marker lock is held must report `running` (retryable), not a permanent artifact error. `OBSRV-004` implements that reader rule.

## Task objectives

### `LIVEM-001`

Write `ADR-0024` as `Proposed` and obtain Master's acceptance, and add planned `GAORI-REQ-RQLIV-*` requirements to the [specifications](../specs/README.md). `ADR-0024` narrowly amends the "does not persist running state" clause of [ADR-0012](../architecture-decision-records/README.md#adr-0012-mcp-live-state-is-session-local-and-asynchronous) and the matching context statement of [ADR-0020](../architecture-decision-records/README.md#adr-0020-artifact-derived-executable-calculations-power-run-status-insights). [ADR-0016](../architecture-decision-records/README.md#adr-0016-finished-on-disk-evidence-is-readable-through-mcp-live-state-stays-session-local), [ADR-0018](../architecture-decision-records/README.md#adr-0018-terminal-await-reduces-model-driven-polling-without-adding-durable-execution) and `GAORI-REQ-RQMCP-006` stay in force and gain cross-references only.

The ADR must settle these points, which need no cross-tool input:

- The classification table, writer protocol, reader protocol and publication order above, including the crash window between publish and unlink.
- How the writer detects a live holder of an existing fixed-path marker without a reader's concurrent shared probe lock causing a false exit `3`.
- Whether `summarize` writes a marker. The default is no: it imports an existing log and has no long-running child.
- Platform and filesystem limits. Network filesystems (NFS, SMB, some FUSE mounts) do not give reliable `flock` semantics. State whether non-Unix builds, which already exist through `internal/cli/mcp_signal_other.go`, still write the marker and always report `unknown` without attempting a lock.
- Crash durability: whether `fsync` of each file and its directory is required or a documented non-goal, and the behavior of rename over a file that a reader holds open on Windows.
- Disposition of abandoned standalone directories. `clean` skips incomplete runs under [ADR-0010](../architecture-decision-records/README.md#adr-0010-cleanup-applies-only-explicit-operator-retention-policy), so the ADR records either operator manual removal or a future explicit cleanup selector under its own ADR. Abandoned evidence is never deleted silently.
- The cockpit-only observation boundary below.

### `LIVEM-002`

Implement atomic, ordered multi-file publication with hidden temporary names, and add `attempt_id` to `status.json` and `summary.json`. Keep the ten `status_hash` inputs of [ADR-0005](../architecture-decision-records/README.md#adr-0005-status-json-is-the-watcher-boundary) and `GAORI-REQ-RQWAT-002` unchanged, and keep legacy artifacts without `attempt_id` readable without backfill.

Verify with focused artifact tests for order, temporary-name exclusion from cleanup and listing, containment and symlink safety, an unchanged `status_hash` for unchanged evidence, legacy readability, and concurrent-reader checks that never observe a partial document. Then run integration and E2E coverage for configured, ad-hoc and MCP-started runs and for `summarize`.

### `LIVEM-003`

Implement the marker writer for CLI `run` and both MCP start paths: temporary create, `LOCK_EX`, rename before the raw log is opened, close-on-exec, unlink after publish, exit `3` on a locked fixed path, and the non-Unix behavior chosen by `ADR-0024`. Synchronize [docs/integration-guide.md](../integration-guide.md), [docs/architecture/README.md](../architecture/README.md), [docs/user-interface.md](../user-interface.md) and `skills/use-gaori/` in the same change, because the "writes only final `status.json`" statements stop being exact.

Verify with focused tests for every row of the classification table that the writer can produce, lock inheritance (a surviving descendant does not hold the lock), a second fixed-path attempt failing with exit `3` before any artifact is opened or truncated, marker removal on success and on error paths, a crash between publish and unlink, bounded and redacted marker contents with no `invocation_id`, and built-binary E2E on Unix. Record what was and was not exercised on non-Unix builds.

## Review items for first Tasks

An independent review of this registration left the items below for the named tasks. They are recorded under decision D31 and cited by review ID. Each is a gap the owning task must close; none is a current contract.

| Review ID | Item | Owning task | Open Master question |
| --- | --- | --- | --- |
| R4-06 | The writer protocol does not serialize two simultaneous first writers. Each can pass the existence check, lock its own temporary inode and rename onto the marker path; both then truncate the raw log, and either cleanup can unlink the other's marker. Define one atomic owner election per fixed slot, including replacement of a stale marker, make the unlink conditional on ownership, and test two synchronized writers: one exit `3`, one intact raw log, one attempt's publications. | `LIVEM-001`, implemented in `LIVEM-003` | None |
| R4-07 | Unlinking a new attempt's marker on an error path leaves the first classification row reporting an earlier attempt's `status.json` as the slot's terminal result, against `GAORI-REQ-RQMEM-007`. Define what stays on disk and how the slot classifies after a failure before and after `summary.json` publication with an earlier completed attempt present, and do not let the `LIVEM-003` error-path removal test fix the unlink in place. | `LIVEM-001`, implemented in `LIVEM-003` | None |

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

Each task completes after its roadmap verification passes. The epic completes when `ADR-0024` is accepted, the `RQLIV` requirements are implemented and mapped to named tests in the [requirements-to-test matrix](../requirements-test-matrix.md), the affected documents and skills are synchronized, and `make test` and `git diff --check` pass. Before closeout, promote durable content to the specifications, ADRs, architecture and integration guide, then delete this dossier and replace the roadmap `Detailed SOT` link with `Canonical Outcomes` links.
