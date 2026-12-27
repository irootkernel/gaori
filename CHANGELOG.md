# Changelog

This file records concise shipped outcomes and the planned next stable release. Release notes before v0.1.15 remain under [`docs/releases/`](docs/releases/).

## v0.2.1 - Unreleased

Consolidates the untagged post-`v0.1.20` source deliveries (`LIVEM`, `OBSRV` Stages 1 and 2, `CTXRF`, and `TPYRM`, plus planned Sync Window 1 `WFFIX` P0 workflow remedies) into one Sync Window 1 release trajectory without intermediate `v0.1.21` or `v0.2.0` tags.

### Added

- Extend `gaori clean` with `--scope standalone|scoped|all` (default `standalone`, 1 unit = 1 run directory, requiring `--all` for `scoped` or `all` while absent scoped targets contribute zero scoped counts without suppressing standalone under `--scope all`), `--run-id <id>` (explicit `scoped` or `all` scope only; restricts only the scoped portion under `--scope all`), and `--include-incomplete` for unlocked incomplete or `abandoned` run directories (`ADR-0024` `observationIsTerminal` completion) while protecting live advisory-locked runs (`LOCK_EX` on `*.running.json` or scoped `.*.running.lock`) and `advisoryLockUnsupported` non-terminal markers during command-start inspection (`ADR-0027`, `WFFIX-004`).
- Accept repeatable `--context-ref <ref>` on CLI `run` and `summarize`, read CLI-only ambient `AQUARIUM_CONTEXT` (`{"v":1,"refs":[...]}` up to 4,096 bytes), and accept optional per-start `context_refs` on MCP `start_configured_run` and `start_ad_hoc_run` while `gaori mcp` ignores `AQUARIUM_CONTEXT` and strips it from spawned child commands (`ADR-0026`).
- Store up to 16 validated opaque `context_refs` only in `status.json` (outside `status_hash` inputs) and `<command-id>.running.json` using a 72 KiB status/marker cap (`64 KiB` + `8 KiB` additive allowance), keeping `summary.json`, `summary_sha256`, and the 64 KiB summary evidence budget strictly invariant.
- Add single-flag, config-free `runs list --context-ref <ref>` exact-match filtering (bound into keyset `--cursor` continuation across scopes and `--include-running`), surface recorded `context_refs` and bounded self `run_ref` (`aq:gaori:run:<native-id>` when `<= 187` bytes, omitted when `> 187` bytes) in `runs list` and `runs show`, advertise `"capabilities": ["context_refs"]` in `version --json` and `--version --json`, and synchronize the `use-gaori` and `use-gaori-status` skills.
- Add opt-in CLI run scopes (`--scope standalone|scoped|all`, `--run-id <id>`) and marker liveness (`--include-running`) to `runs list`, `runs show` for terminal evidence and marker liveness, and run-addressed `excerpt` for digest-verified failure excerpts (both supporting `--attempt-id` binding and leaving raw logs unopened while `excerpt --summary` remains available locally).
- Advertise all nine CLI read schemas in `read_schemas` alongside the 14 observation error codes in `version --json` and `--version --json`, and teach the four-host `use-gaori` and `use-gaori-status` skills to decode legacy flat CLI reads and admitted I4 envelopes by exact schema on AGY, Claude Code, Codex, and ZCode.
- Version terminal status artifacts (`gaori-status.v1`), publish SHA-256 digests (`excerpt_sha256`) for retained excerpts, publish derived run and `summarize` artifacts atomically in strict order (`excerpts/*.log` -> `summary.md` -> `summary.json` -> `status.json`) through same-directory hidden temporary files inside `os.Root`, and emit a per-execution `attempt_id` in `summary.json` and `status.json` outside the ten `status_hash` inputs while keeping legacy artifacts readable without backfill (`ADR-0024`, `ADR-0025`).
- Write a separate, non-authoritative, bounded redacted `<command-id>.running.json` marker before opening `raw.log` for CLI and MCP runs (unlinked conditionally via `os.SameFile` only after `status.json` publication succeeds, and retained unlocked as `abandoned` on post-publish error paths to preserve `GAORI-REQ-RQMEM-007`), and enforce Unix fixed-path `--run-id` single-writer serialization (`exit 3` on live contention for `run` and `summarize`, with `summarize` cleaning up stale unlocked markers only after `status.json` publication succeeds).

### Changed

- Allow `gaori clean` to unlink non-state nested symlinks, FIFOs, and sockets inside verified owned run directories via `os.Root.RemoveAll` without following symlinks or touching external targets, while keeping fail-closed exit `3` on `.gaori` escapes, top-level symlinks/non-directories, symlinked scoped `artifacts`/`test` directories, and symlinked or non-regular top-level state files (`*.status.json`, `*.running.json`, `.*.running.lock`) opened with `O_NONBLOCK`; preserve the exact 6-field `CleanupResult` JSON and add scope-accurate human wording for `standalone`, `scoped`, and `all` (`ADR-0027`, `WFFIX-004`).
- Move the CLI observation reads to their nine advertised JSON schemas in one cutover. Success places the existing read payload under `data`; failures return a typed error on stdout with diagnostics on stderr. Run and summarize results and MCP tool payloads keep their existing formats.
- Page `runs list` in both output modes with a default of 20, a maximum of 50, and selector-bound `--cursor` continuation. Reject `--limit 0` and use the same scope and native ID row format for all human listings. JSON rows also carry nullable liveness and run ID, and the Git provenance pair when recorded.
- Require a regular summary file of at most 64 KiB for local `excerpt --summary` reads.
- Pin development and release-helper runtimes through one version manifest (`toolchains.env`) and explicit local setup and upgrade commands; fail when required runtimes are missing or mismatched instead of using system versions, and align routine `make test` (`test-e2e-system` lazy shared binary build, `-parallel=4`) and epic/release `make test-deploy` (`test-deploy-e2e`) stages with failure-only `.gaori/runs/` test diagnostic preservation.

### Fixed

- Namespace scoped `--run-id` failure excerpts as `excerpts/<command-id>-<failure-id>.log` using the unredacted literal validated `metadata.CommandID` (keeping `excerpts/<failure-id>.log` for standalone and `--output-dir` runs), tighten CLI `isSafeExcerptReference` to flat single-segment filenames under `excerpts/`, bind `writeExcerpts` directly to `failure.Excerpt`, and preserve zero-shim readback of legacy `excerpts/<failure-id>.log` summaries across run-addressed and local `--summary` reads (`ADR-0027`, `WFFIX-002`).
- Scan `.gaori/runs/standalone/` directly newest-first in `insights.LoadCommandStats` (leaving `artifacts.ListStandalone` and MCP `list_runs` unchanged), ignore foreign commands' run directories without incrementing `skipped_runs`, skip non-execution `summarize` artifacts and individual corrupt/missing/oversized/inconsistent regular-file JSON runs via `skipped_runs` with zero `stderr` on exit-`0` reads, tolerate wall-clock vs. monotonic duration skew (`duration_ms >= 0 && !ended_at.Before(started_at)`), and keep failing closed with exit `3` (`artifact_integrity_error`) on symlink, non-regular-file, and path-containment violations (`ADR-0027`, `WFFIX-003`).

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
