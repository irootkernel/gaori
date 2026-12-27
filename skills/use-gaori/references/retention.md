# Gaori evidence retention

Load once per root task before its first new standalone run or summarize, or when inspecting retained evidence or planning cleanup. This advice never blocks execution or authorizes deletion.

## Before the first run

Once per root task, after confirming Gaori is available and before the first new standalone `run` or `summarize`, inventory completed standalone evidence first. Prefer `list_runs` on a verified attached MCP server with `limit: 50`, or use the CLI:

```bash
gaori --json --repo <target-root> runs list --limit 50
```

When the CLI is available, inspect safely deletable completed history without deleting it:

```bash
gaori --json --repo <target-root> clean --all --dry-run
```

If the CLI is unavailable, report the cleanup dry-run as unavailable, do not show deletion commands, and continue the MCP run. If neither listing interface is available, report that advisory limitation and continue as well.

Use the `runs list` result to show its bounded candidate inventory before showing deletion commands, and use the dry-run's `selected_runs` rather than counting `.gaori/runs/` entries yourself. When both observations succeed and `selected_runs` is at least `10`, report `selected_runs` and `selected_bytes` once, show both supported deletion choices, remind the user to add `--dry-run` first, and continue the requested work without asking a blocking cleanup question:

```text
Delete all eligible completed standalone evidence: gaori --repo <target-root> clean --all
Delete older evidence only (example: 30 days): gaori --repo <target-root> clean --older-than 30d
```

Do not report anything when fewer than 10 runs are eligible. If the inventory or dry-run observation fails, report that briefly, do not show deletion commands from the incomplete observation, and continue; never turn this advisory into a test or review gate. Do not run cleanup without explicit user intent. Read [lifecycle](lifecycle.md#cleanup-reset-and-repair) before an authorized deletion.

## Completed run inventory

`runs list` reports the same completed standalone runs that cleanup would consider, but reads instead of deletes. It never opens a raw log and never writes an artifact, so it is safe without user intent:

```bash
gaori --json --repo <target-root> runs list --limit 10
gaori --json --repo <target-root> runs list --tag go --status failed
```

The read-only MCP `list_runs` tool shares the CLI's tag, terminal-status, and limit selectors through `tags`, `status`, and `limit`. It returns completed standalone evidence in flat `runs` and `skipped_runs` fields, plus `runs_truncated` when its 50-run cap or byte budget dropped a matching run. Each row retains the legacy `run_dir`, `command_id`, `tags`, `status`, `exit_code`, `extractor_status`, `failure_count`, `updated_at`, `summary_markdown`, `summary_json`, and `status_json` fields. Use the CLI for scoped inventory, liveness, native IDs, and cursor paging. A listed run carries no invocation ID, so agents cannot wait on it, cancel it, or read it with `get_excerpt`. Use the CLI `excerpt` for its failure evidence. A server started with `--output-dir` rejects `list_runs`, because standalone runs then live outside the directory the listing reads.

Decode the CLI inventory with [read JSON](read-json.md) and use `data.runs` on a paged response. Continue only when more inventory is needed. Pass `page.next_cursor` unchanged with the same selectors and start from the first page on `cursor_invalid`. For the advisory threshold, use the clean dry-run count even when the CLI inventory has more pages. Keep cleanup advice on completed standalone evidence by leaving `--scope`, `--run-id`, `--include-incomplete`, and `--include-running` absent. `--status` takes one of `passed`, `failed`, `timed_out`, `killed`, or `internal_error`; `--tag` may repeat and requires every named tag on the run. Directories that are not Gaori timestamps, and runs with no status artifact yet, appear only in `skipped_runs`. For unsafe or malformed evidence, preserve the typed error and exit `3` in the report. Use this before proposing cleanup so the user can see exactly what a selector would remove.
