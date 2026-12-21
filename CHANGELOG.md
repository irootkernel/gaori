# Changelog

This file records concise shipped outcomes and the planned next stable release. Release notes before v0.1.15 remain under [`docs/releases/`](docs/releases/).

## v0.2.0 - Unreleased

### Added

- Accept repeatable `--context-ref <ref>` on CLI `run` and `summarize`, read CLI-only ambient `AQUARIUM_CONTEXT` (`{"v":1,"refs":[...]}` up to 4,096 bytes), and accept optional per-start `context_refs` on MCP `start_configured_run` and `start_ad_hoc_run` while `gaori mcp` ignores `AQUARIUM_CONTEXT` and strips it from spawned child commands (`ADR-0026`).
- Store up to 16 validated opaque `context_refs` only in `status.json` (outside `status_hash` inputs) and `<command-id>.running.json` using a 72 KiB status/marker cap (`64 KiB` + `8 KiB` additive allowance), keeping `summary.json`, `summary_sha256`, and the 64 KiB summary evidence budget strictly invariant.
- Add single-flag, config-free `runs list --context-ref <ref>` exact-match filtering (bound into keyset `--cursor` continuation across scopes and `--include-running`), surface recorded `context_refs` and bounded self `run_ref` (`aq:gaori:run:<native-id>` when `<= 187` bytes, omitted when `> 187` bytes) in `runs list` and `runs show`, advertise `"capabilities": ["context_refs"]` in `version --json` and `--version --json`, and synchronize the `use-gaori` and `use-gaori-status` skills.

### Changed

- Move the CLI observation reads to their nine advertised JSON schemas in one cutover. Success places the existing read payload under `data`; failures return a typed error on stdout with diagnostics on stderr. Run and summarize results and MCP tool payloads keep their existing formats.
- Page `runs list` in both output modes with a default of 20, a maximum of 50, and selector-bound `--cursor` continuation. Reject `--limit 0` and use the same scope and native ID row format for all human listings. JSON rows also carry nullable liveness and run ID, and the Git provenance pair when recorded.
- Require a regular summary file of at most 64 KiB for local `excerpt --summary` reads.
- Keep both decoders in the four-host `use-gaori` and `use-gaori-status` skills so they can consume earlier flat reads and the newly advertised envelopes.

## v0.1.21 - Unreleased

### Added

- Add opt-in CLI run scopes and marker liveness to `runs list`, preserving default flat JSON and `--limit 0` behavior.
- Teach the source-distributed `use-gaori` and `use-gaori-status` skills to decode legacy flat CLI reads and admitted I4 envelopes by exact schema on AGY, Claude Code, Codex, and ZCode.
- Add `runs show` for terminal evidence and marker liveness, and run-addressed `excerpt` for digest-verified failure excerpts. Both reads support attempt binding and leave raw logs unopened. `excerpt --summary` retains its flat output.
- Advertise `excerpt` and `runs show` in `read_schemas` alongside the 14 observation error codes in both CLI JSON version forms.
- Version terminal status artifacts and publish SHA-256 digests for retained excerpts while preserving watcher hash inputs.
- Publish derived run and `summarize` artifacts atomically in strict order (`excerpts/*.log` -> `summary.md` -> `summary.json` -> `status.json`) through same-directory hidden temporary files and atomic renames inside `os.Root`, and emit a per-execution `attempt_id` in `summary.json` and `status.json` outside the ten `status_hash` inputs while keeping legacy artifacts readable without backfill.
- Write a separate, non-authoritative, bounded redacted `<command-id>.running.json` marker before opening `raw.log` for CLI and MCP runs (unlinked conditionally via `os.SameFile` only after `status.json` publication succeeds, and retained unlocked as `abandoned` on post-publish error paths to preserve `GAORI-REQ-RQMEM-007`), and enforce Unix fixed-path `--run-id` single-writer serialization (`exit 3` on live contention for `run` and `summarize`, with `summarize` cleaning up stale unlocked markers only after `status.json` publication succeeds).

### Changed

- Pin development and release-helper runtimes through one version manifest and explicit local setup and upgrade commands;
  fail when required runtimes are missing or mismatched instead of using system versions.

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
