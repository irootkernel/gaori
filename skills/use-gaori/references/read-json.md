# Decode Gaori CLI observation JSON

Use this contract on AGY, Claude Code, Codex, and ZCode. Use the selected CLI binary's `version --json` handshake. The cutover binary declares all nine observation reads and, with correlation context refs enabled, advertises `"capabilities": ["context_refs"]`. Retain the supported flat decoder for earlier binaries. The admitted `(command, schema)` pairs are the intersection of its `read_schemas` and this command table. A binary without `read_schemas` admits no envelopes.

| Command | Envelope schema | Flat input |
| --- | --- | --- |
| `config check` | `gaori.config-check/v1` | Unversioned top level |
| `runs list` | `gaori.runs-list/v1` | Unversioned top level |
| `runs show` | `gaori.runs-show/v1` | Envelope only |
| `excerpt` (run-addressed) | `gaori.excerpt/v1` | Envelope only |
| `excerpt --summary` | `gaori.excerpt/v1` | Unversioned top level before cutover |
| `parsers list` | `gaori.parsers-list/v1` | Unversioned top level |
| `parsers detect` | `gaori.parsers-detect/v1` | Unversioned top level |
| `parsers catalog` | `gaori.parsers-catalog/v1` | Unversioned top level |

- On exit `0`, select the envelope decoder only for the exact admitted top-level `schema` value for the invoked command. Read its `data` object and, for `runs list`, the `page` object with `next_cursor`. A `schema` key alone does not select the decoder.
- On nonzero exit for an admitted read, recognize structured stdout errors only at the exact `gaori.error/v1` value. Preserve `error.code`, `error.retryable`, and the actual exit code. Flat failures can have only a stderr diagnostic.
- If `schema` is absent, use the flat decoder only for a form with a flat contract. Keep the integer `schema_version` in config check and the `gaori-parser-catalog.v1` `schema_version` in parser catalog, at top level on legacy output and inside `data` after cutover. Fail closed on undeclared, wrong-command, unknown-major, or malformed envelopes, and on flat responses to envelope-only reads. Require the envelope `tool_version` to match the handshake version.

On a paged inventory read `data.runs` and `data.skipped_runs`. Filter by exact correlation ref with a single `--context-ref <ref>` when `capabilities` includes `context_refs`. Rows on `gaori.runs-list/v1` and `gaori.runs-show/v1` may also carry `context_refs` and a bounded `run_ref` (`aq:gaori:run:<native-id>` when `len(native_id) <= 187`, omitted when longer). If more rows are needed, pass `--cursor <token>` with the same repository and selectors (including `--context-ref`). Stop at `page.next_cursor: null`. On `cursor_invalid`, refresh from the first page. Scoped reruns may change position between pages.

Use `runs show` and run-addressed `excerpt` for exact native IDs. Bind the excerpt to the verified `attempt_id` when available. Use `excerpt --summary <path> <failure-id>` for an evidence path. For command completion use MCP `await_run` or the CLI process handle. Never poll `<command-id>.running.json`, `runs list`, or `runs show` for liveness.

`run --json`, `summarize --json`, `rules`, `clean`, and all MCP tool outputs are outside I4 and retain their native shapes. `version --json` is the handshake. The separate status skill owns CLI stats and estimate decoding.
