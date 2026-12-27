# Gaori recovery and reconciliation

Load when evidence is stale, a mutation outcome is unknown, a parent job is uncertain, or an operation failed. Reuse facts and authority that remain current; recheck the state affected by the failure before another action.

## Re-establish authority

1. Capture the Gaori process exit or determine whether the parent process is still alive.
2. Locate the exact artifact paths returned by the same invocation. Do not select “latest” evidence when a specific path or run identity is available. When those paths are genuinely gone, `gaori --json --repo <target-root> runs list` is the supported index of completed standalone evidence; it reports each run's command, tags, status, exit code, extractor status, and artifact paths without opening a raw log or writing anything. In the paged JSON form, read `data.runs` and continue with `page.next_cursor` and the same selectors until you locate the candidate or the cursor is `null`. On `cursor_invalid`, restart the inventory at the first page. Verify the matched invocation in step 3.
3. Read `<command-id>.status.json`, then `<command-id>.summary.json`; verify their command identity, status, exit code, hashes, and timestamps against the invocation being reconciled.
4. Treat fixed `--run-id` artifacts as potentially stale when the process failed before new summary/status materialization. Artifact presence alone is not proof of completion.
5. Prefer the smallest supported next action. Report uncertainty when current evidence cannot resolve it.

## Idempotency and unknown mutation outcomes

Gaori `run` is not idempotent: rerunning repeats the external command and may repeat its side effects. Standalone mode creates another evidence directory, while the same fixed `--run-id` and command ID can replace earlier artifacts. Never retry blindly after a timeout, disconnect, signal, artifact-write failure, or unknown process outcome. First reconcile the external command or parent job; retry only when the user or authoritative workflow permits it.

Read-only inspection is the safe default. `version --json`, `runs list`, `rules list`, `rules show`, `rules proposals`, and reading existing status or summary files do not repair state. `summarize` does not rerun the source command, but it does create a copied raw log and derived artifacts, so use it only when that local mutation is authorized.

## Durable jobs and service failures

Gaori writes terminal `status.json` evidence plus a separate non-authoritative `<command-id>.running.json` marker while a run executes (retained unlocked as `abandoned` on post-publish error paths), but has no job ledger, running heartbeat, daemon, watcher service, or restart recovery. Coding agents must not poll `<command-id>.running.json` or `runs list` for liveness. The parent process manager owns durable-job state, polling, notification, retry policy, and cancellation. Reconcile that system before writing any completion claim into its state.

For MCP, an unchanged `wait_run` response or a cancelled or host-timed-out `wait_run` or `await_run` request leaves the command active. Await the same session-local invocation again; do not convert waiter cancellation into command cancellation. If a verified deadline or observed premature host timeout prevents sustained awaiting, follow [fallbacks](fallbacks.md): prefer revision-based `wait_run`, with paced `get_run` polling only when neither wait interface can be used. A user-requested snapshot or timing query is a one-off observation, not a reason to replace the pending await with a polling loop. An unknown invocation ID or disconnected server cannot be repaired or recovered: client input closure and server signals cancel active runs, but only after every in-flight process-start gate resolves and cancellation is delivered does the shared three-second drain begin. That drain may end before every artifact can be materialized, so reconcile the external command and exact final artifact paths before considering a retry. `cancel_run.accepted: true` means only that the call recorded the first cancellation request for an unfinished invocation, not that a `killed` result or completed cancellation is already available. After `cancel_run`, continue waiting for `finished` when the session remains available, then verify the returned authoritative status and artifacts.

If a request reports a Gaori service failure, verify whether it actually refers to a parent service or wrapper. Gaori itself has no service to restart. Do not weaken path containment, YAML validation, regex bounds, parser matching, redaction boundaries, or cleanup preflight to make recovery appear successful.

## Smallest supported recovery action

- Missing or mismatched CLI binary: report the affected CLI operation; do not install automatically or declare a connected MCP server unavailable. Re-establish MCP availability and version separately through [the entrypoint](../SKILL.md#prepare-the-selected-command).
- Invalid config or rule: inspect the exact validation error and current file; make the smallest correction within existing repair authority, or request that authority when absent.
- Missing final status with a terminated process: preserve raw evidence and report the invocation as uncertain; do not trust older fixed-path status.
- Degraded or truncated evidence: inspect bounded summary and excerpts, then a bounded raw-log section only if necessary; do not change the command result.
- Unsafe cleanup candidate: stop on exit `3`; do not bypass preflight or delete manually.
- Rule mutation with uncertain outcome: re-read `gaori --json rules show <rule-id>` or `rules list` before deciding whether another mutation is needed.
- Rule proposal with uncertain outcome: re-read `gaori --json rules proposals`, and `gaori rules show --proposal <name>` for one candidate, before proposing again. Repeating a proposal writes another file rather than replacing the earlier one, so confirm what already exists first.
- Lost run evidence paths: use `gaori --json --repo <target-root> runs list`, or `list_runs` on a verified attached MCP server, and match on command ID, tags, status, and exit code. `list_runs` reads finished artifacts, so it can re-locate evidence after a disconnect but cannot recover the old invocation ID or its session state. Preserve the typed error and the actual exit. Surface `artifact_integrity_error` for operator repair and retry the read only for a retryable `publish_in_progress`. Use [read JSON](read-json.md) for CLI inventory, exact-ID observation and excerpt decoding.
- Corrupt, incomplete, scoped, or external-output evidence: Gaori has no repair command and cannot clean caller-selected `--output-dir` or unsafe symlinked evidence. For authorized deletion of eligible scoped runs or unlocked incomplete/`abandoned` runs, preview with `gaori --json --repo <target-root> clean --scope <standalone|scoped|all> [--run-id <id>] --all [--include-incomplete] --dry-run` (live advisory-locked runs and `unknown`-lock non-terminal markers stay protected); otherwise preserve the evidence and request explicit direction instead of deleting or rewriting it.
