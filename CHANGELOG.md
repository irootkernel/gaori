# Changelog

This file records concise shipped outcomes and the planned next stable release. Release notes before v0.1.15 remain under [`docs/releases/`](docs/releases/).

## v0.2.2 - Unreleased

## v0.2.1 - 2026-12-28

### Added

- Add `runs show` and run-addressed `excerpt` with optional `--attempt-id` binding for digest-verified evidence without opening raw logs, alongside opt-in `--scope standalone|scoped|all`, `--run-id <id>`, and `--include-running` selectors on `runs list`.
- Advertise `"capabilities": ["context_refs"]`, all nine CLI observation `read_schemas`, and the 14 typed observation `errors` in `version --json` and `--version --json`, and synchronize the `use-gaori` and `use-gaori-status` skills across AGY, Claude Code, Codex, and ZCode to decode both legacy flat reads and exact admitted envelopes.
- Accept repeatable `--context-ref <ref>` on CLI `run` and `summarize`, CLI-only ambient `AQUARIUM_CONTEXT` (`{"v":1,"refs":[...]}` up to 4,096 bytes), and per-start MCP `context_refs` while `gaori mcp` ignores and strips `AQUARIUM_CONTEXT` from child processes, storing up to 16 validated opaque refs only in `status.json` (outside `status_hash`) and `<command-id>.running.json` within a 72 KiB cap without altering `summary.json` or its 64 KiB budget.
- Add single-flag, config-free `runs list --context-ref <ref>` exact-match filtering bound into `--cursor` continuation across scopes and `--include-running`, and surface recorded `context_refs` alongside a bounded self `run_ref` (`aq:gaori:run:<native-id>` when `<native-id>` is at most 187 bytes, omitted when longer) in `runs list` and `runs show`.
- Version terminal status artifacts as `gaori-status.v1`, publish per-failure `excerpt_sha256` digests and a per-execution `attempt_id` outside the ten `status_hash` inputs, and publish `run` and `summarize` artifacts atomically in order (`excerpts/*.log` -> `summary.md` -> `summary.json` -> `status.json`) via same-directory temporary files while keeping legacy artifacts readable without backfill.
- Write a separate, bounded, redacted `<command-id>.running.json` marker before opening `raw.log` for CLI and MCP runs (unlinked only after `status.json` publication succeeds and retained unlocked as `abandoned` on post-publish error paths) and enforce Unix fixed-path `--run-id` single-writer locking (`exit 3` on live contention for `run` and `summarize`, with `summarize` removing stale unlocked markers only after publishing `status.json`).
- Extend `gaori clean` with `--scope standalone|scoped|all` (requiring `--all` outside `standalone` and treating absent scoped targets as zero counts), `--run-id <id>` (scoped portion only under explicit `scoped` or `all`), and `--include-incomplete` for unlocked incomplete or `abandoned` run directories while protecting live advisory-locked runs and non-terminal markers when advisory locks are unsupported.

### Changed

- Cut over all nine CLI observation JSON reads from flat top-level payloads to advertised `gaori.*/v1` envelopes placing payloads under `data` and returning typed `gaori.error/v1` errors on stdout with diagnostics on stderr (breaking for flat-JSON CLI readers; `run`, `summarize`, `rules`, `clean`, and MCP tool payloads keep their existing formats).
- Page `runs list` in both human and JSON output (default 20, maximum 50, rejecting `--limit 0`) with selector-bound `--cursor` continuation, a unified scope and native ID human row format, and JSON rows adding nullable `liveness`, nullable `run_id`, and recorded `git_revision`/`git_dirty` provenance.
- Require a regular summary file of at most 64 KiB for local `excerpt --summary` reads.
- Allow `gaori clean` to unlink non-state nested symlinks, FIFOs, and sockets inside verified owned run directories without following targets while keeping fail-closed exit `3` on `.gaori` escapes, symlinked or non-directory run roots, symlinked scoped `artifacts`/`test` paths, and non-regular top-level state files, preserving the 6-field JSON result with scope-accurate human wording.
- Pin development and release-helper runtimes in `toolchains.env` with explicit setup and upgrade commands that fail closed on missing or mismatched tools, and align routine `make test` (`test-e2e-system` lazy shared binary build with bounded parallelism) and release `make test-deploy` (`test-deploy-e2e`) stages with failure-only `.gaori/runs/` diagnostic preservation.

### Fixed

- Namespace scoped `--run-id` failure excerpts as `excerpts/<command-id>-<failure-id>.log` using the literal command ID (keeping `excerpts/<failure-id>.log` for standalone and `--output-dir` runs) to prevent cross-command overwrites, restrict excerpt references to flat single-segment filenames under `excerpts/`, and preserve readback of legacy `excerpts/<failure-id>.log` summaries across run-addressed and local `--summary` reads.
- Make CLI and MCP run-insight sampling scan `.gaori/runs/standalone/` directly newest-first (leaving `runs list` and MCP `list_runs` unchanged), ignoring foreign commands without incrementing `skipped_runs`, tolerating wall-clock duration skew, skipping `summarize` and individual corrupt or oversized regular-file JSON runs via `skipped_runs` with no stderr on exit-`0` reads, and still failing closed with exit `3` on symlink, non-regular-file, or containment violations.
- Preserve UTF-8 rune boundaries when byte-bounding valid UTF-8 failure excerpts and surfaced text so truncation does not split multibyte characters before JSON serialization.

## v0.1.20 - 2026-11-09

### Changed

- Analyze complete raw logs in CLI/MCP runs, `summarize`, `parsers detect`, `rules test` and `config check --sample`, finding failures before the final 256 KiB without size-only degradation while memory grows with log size;
  legacy `rules propose --raw-log` accepts sources of any size and limits only its selected span to 256 KiB.

### Fixed

- Status signature hashes now match the published summary when a failure or warning signature contains invalid UTF-8, so summary-based proposals and run insights no longer reject those runs for a hash mismatch.

## v0.1.19 - 2026-11-08

### Removed

- The aquarium-dev producer Make targets, build helper, and dedicated tests. Normal source builds, installation, CLI/MCP behavior, version output, and both native Gaori skills remain supported. Shared host-manager retirement remains separately owned by Aquarium.

## v0.1.18 - 2026-09-29

### Changed

- Building Gaori from source now requires Go 1.27.1 or newer.

### Fixed

- Large logs now use bounded memory during capture, summarize inference, extraction and excerpt materialization while preserving original raw bytes and existing evidence semantics.
- Gaori skills now verify MCP launch bindings before a run, fall back to the explicitly selected CLI target when uncertain, and carry config overrides through status queries.

## v0.1.17 - 2026-09-14

### Changed

- Gaori skills load conditional references and follow host waiting rules; installation copies complete skill trees and refuses existing targets.
- CLI version JSON now contains only `name` and the `v`-prefixed `version`; the `commit` field has been removed.

## v0.1.16 - 2026-09-06

### Added

- An Aquarium development producer builds clean local `main` commits in isolation and reports executable version, commit, and checksum metadata.

### Changed

- CLI version JSON uses a `v`-prefixed version and includes the selected binary's commit identity.
- The `use-gaori` skill and README agent template prefer asynchronous MCP start and terminal awaiting, check CLI availability independently, and preserve pending awaits during timing queries.

## v0.1.15 - 2026-08-29

### Added

- A code-owned JSON parser catalog through `gaori --json parsers catalog`, using schema `gaori-parser-catalog.v1` and deterministic metadata for every registered parser label.
- Experimental `dart-test` and `patrol` parsers. Dart keeps consecutive failures in separate bounded spans. Patrol prefers per-test assertion failures and, when none exist, retains only the last terminal infrastructure diagnostic.
- Read-only historical run statistics and caller-elapsed estimates through CLI and MCP, with exact Git revision selectors, bounded recurring-failure evidence, and the independently installable calculation-free `use-gaori-status` skill.

### Changed

- The source-distributed `use-gaori` guidance now prefers one terminal `await_run` or one host-native pending or deferred handle for a long-running MCP invocation, preserving the same invocation identity instead of spending model turns on liveness-only polling.
- Maintainer documentation now uses the canonical single-scope role structure with explicit specifications, architecture, ADR, implementation, operations, roadmap, deferred-feedback, and todo ownership. This documentation migration does not change Gaori runtime behavior or public data contracts.
