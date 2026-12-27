# WFFIX Workflow Defect Fixes and Repository Hygiene Dossier

- Roadmap epic: [`WFFIX`](../roadmap/README.md#wffix-self-inflicted-workflow-defect-fixes-and-repository-hygiene)
- Owner: Gaori team
- Target release milestone: Sync Window 1 (`M-04A` source delivery ahead of `M-04B` `gaori v0.2.1`)
- Architectural decision: [ADR-0027](../architecture-decision-records/README.md#adr-0027-scoped-excerpt-namespacing-resilient-insights-sampling-and-extended-operator-cleanup)
- Planned requirements: [`GAORI-REQ-RQART-008`](../specs/README.md#rqart-artifact-outputs), [`GAORI-REQ-RQINS-008`](../specs/README.md#rqins-run-status-and-timing-insights), [`GAORI-REQ-RQCLE-006`](../specs/README.md#rqcle-operator-directed-evidence-cleanup)

## Goal and purpose

Eliminate four self-inflicted P0 workflow defects and repository hygiene drifts before cutting `gaori v0.2.1` for Sync Window 1 (`Aquarium v0.1.25`):

1. Multiple failing commands under one `--run-id` overwrite `excerpts/F001.log` and trigger `artifact_integrity_error` (exit `3`) when reading the earlier command's excerpt.
2. `gaori summarize`, a `1 ms` difference between monotonic duration and serialized RFC3339 timestamps, or a single corrupted historical run JSON file bricks `gaori runs stats`, `gaori runs estimate`, and MCP `get_command_stats` / `estimate_run` across all healthy runs.
3. `gaori clean` cannot remove unlocked incomplete or `abandoned` standalone runs, offers no `--scope` or `--run-id` mechanism to clean `.gaori/runs/scoped/`, and aborts the entire cleanup before removing any directory whenever one candidate directory contains a nested symlink or special file.
4. Untracked agent state directories (`internal/.omc/`, `internal/cli/.omc/`) pollute Go package directories while `.gitignore`, `AGENTS.md`, and `CHANGELOG.md` require Sync Window 1 hygiene alignment.

## Scope and approach

Execute five sequential, independently buildable tasks (`WFFIX-001 -> WFFIX-002 -> WFFIX-003 -> WFFIX-004 -> WFFIX-005`):

- Keep all 10 existing MCP tools, all 9 I4 CLI observation `read_schemas`, the 14-row observation error table, `"capabilities": ["context_refs"]`, authoritative child exit-code semantics, `status.json` terminal-only invariants, and the 10 ordered `status_hash` inputs strictly intact.
- Update current-behavior documentation (`README.md`, `docs/user-interface.md`, `docs/architecture/README.md`, `docs/integration-guide.md`, `skills/use-gaori/`, `skills/use-gaori-status/`) and `docs/requirements-test-matrix.md` in the same task that changes executable CLI or artifact behavior so repository guardrails and `TestDocumentedCLIWorkflowAgainstFreshFixture` stay green at every task boundary.
- Keep binary default version declarations (`0.1.20` in `Makefile`, `main.go`, `cmd/gaori/main.go`, `internal/cli/cli.go`, and current-release references in `README.md` / `docs/`) unchanged during `WFFIX`; version bumping belongs to the separate `M-04B` `$aquarium:release-handler` workflow for `gaori v0.2.1`.

## Task objectives

### `WFFIX-001` — Worktree residue cleanup and `.gitignore` hygiene

- Remove leftover local ignored `internal/.omc/` and `internal/cli/.omc/` directories from the local Go source tree.
- Harden root `.gitignore` by making recursive `.omc/` ignoring explicit (`**/.omc/`, replacing `.omc/` which already matches nested paths) and adding `/config.yaml` (Root Kernel repo-local gitignored isolation config paired with tracked `config.template.yaml`) and `/release/` (`aquarium-test-contract/v2` `RELEASE_DIR ?= release` staging directory), while keeping portable tracked paths (`.gaori/tester.yaml`, `.gaori/tester/rules/*.yaml`, `.mulgae/config.yaml`, `.podway/config.yaml`, `.podway/.gitignore`, and the ten tracked `.podway/procedures/aquarium-*-v3.yaml` files) unignored.
- Verify disposable-Git ignore behavior alongside the synchronized `AGENTS.md` `.podway/procedures/` description and `CHANGELOG.md` `## v0.2.1 - Unreleased` section.

### `WFFIX-002` — Scoped `--run-id` excerpt namespacing and legacy read compatibility

- In `internal/cli/cli.go`, pass the unredacted literal `metadata.CommandID` (captured before `redactSummary`, validated against `[A-Za-z0-9][A-Za-z0-9_-]*`) into `prepareExcerpts` whenever `req.RunID != ""` so scoped runs write `excerpts/<command-id>-<failure-id>.log`, while standalone and `--output-dir` runs continue writing `excerpts/<failure-id>.log`.
- Tighten the CLI validator `isSafeExcerptReference` (`internal/cli/cli.go`, used by `writeExcerpts`, `excerpt --summary`, and MCP `get_excerpt`) to enforce flat single-segment filenames under `excerpts/` (`strings.CutPrefix(reference, "excerpts/")`, `fs.ValidPath(name)`, `name != "."`, `!strings.ContainsAny(name, "/\\:")`), leaving `ObservedRun.readExcerptFile` (`internal/artifacts/observation.go`) on its existing `os.Root`-contained relative path check, and bind `writeExcerpts` directly to `filepath.Join(paths.BaseDir, filepath.FromSlash(failure.Excerpt))` after validating `failure.ID` and `isSafeExcerptReference(failure.Excerpt)` so on-disk paths and `summary.json` references cannot drift.
- Preserve zero-shim backward read compatibility in both `ObservedRun.ReadExcerpt` (`internal/artifacts/observation.go`) and `excerptFromSummary` (`internal/cli/cli.go`) for legacy summaries recording `"excerpt": "excerpts/F001.log"`. Per `ADR-0025`, retain `excerpt_sha256` authentication and `artifact_integrity_error` (exit `3`) on actual digest tampering or legacy cross-command `excerpts/F001.log` collisions specifically on verified run-addressed reads (`ObservedRun.ReadExcerpt`), while keeping local `excerpt --summary` path-containment behavior unchanged.
- Update `TestObservationAttemptBinding` (`internal/cli/observation_integration_test.go`) to verify non-colliding `scoped.slot.unit` + `scoped.slot.other` under the new namespaced layout while preserving dedicated `artifact_integrity_error` cases for tampered excerpt bytes and legacy `excerpts/F001.log` collision; update `TestDocumentedCLIWorkflowAgainstFreshFixture` (`e2e/documented_workflow_e2e_test.go`), `docs/user-interface.md` (including `--run-id` examples and `## Markdown summary shape`), `docs/architecture/README.md`, `docs/integration-guide.md`, `skills/use-gaori/SKILL.md`, `CHANGELOG.md`, `docs/specs/README.md` (`GAORI-REQ-RQART-008`, `RQART-006`, `RQOBS-002`, `RQOBS-006`), and `docs/requirements-test-matrix.md`.

### `WFFIX-003` — Resilient `insights` sampling across `summarize`, clock skew, and single-run JSON corruption

- In `internal/insights/insights.go`, scan `.gaori/runs/standalone/` directly newest-first in `LoadCommandStats` (leaving `artifacts.ListStandalone` and MCP `list_runs` untouched): fail closed (exit `3`) on top-level symlink/non-directory entries; increment `SkippedRuns` for unrecognized directory names; inside a valid UTC directory, if `<commandID>.status.json` is absent but another command's valid `*.status.json` exists, ignore the directory without parsing it and without incrementing `SkippedRuns` (increment `SkippedRuns` only when zero valid `*.status.json` exist).
- Detect and skip non-execution `summarize` runs (`(status.Schema == model.StatusSchemaV1 && status.DurationMS == nil)` or empty `CommandArgv` with zero `StartedAt`/`EndedAt` and `DurationMS == 0`) by incrementing `SkippedRuns`.
- Remove the exact millisecond equality check (`summary.EndedAt.Sub(summary.StartedAt).Milliseconds() != summary.DurationMS`) in `validateSummary`, enforcing `summary.DurationMS >= 0 && !summary.EndedAt.Before(summary.StartedAt)` (and `*status.DurationMS == summary.DurationMS` when `status.DurationMS != nil`).
- When an individual historical run directory for `<commandID>` has malformed, truncated, missing, or digest/metadata-inconsistent regular-file JSON, increment `SkippedRuns` and continue scanning healthy samples with zero `stderr` output on exit-`0` reads, while strictly failing closed with `ExitCodeArtifactError` (exit `3` / `artifact_integrity_error`) on symlink, non-regular-file, or path-containment violations.
- Migrate the 17 regular-file JSON inconsistency subtests in `TestLoadCommandStatsFailsClosedOnInconsistentEvidenceWithoutRawLog` (`internal/insights/insights_test.go`) to assert `SkippedRuns++` with remaining healthy samples intact while retaining/expanding exit-`3` symlink/non-regular/containment tests; update `internal/cli/runs_test.go`, `e2e/cli_e2e_test.go`, `e2e/mcp_e2e_test.go`, `docs/specs/README.md` (`GAORI-REQ-RQINS-008`, and align `RQINS-001` / `RQINS-004` wording), `docs/architecture/README.md`, `docs/user-interface.md`, `docs/integration-guide.md`, `CHANGELOG.md`, and `docs/requirements-test-matrix.md`.

### `WFFIX-004` — Extended `gaori clean` with `--scope`, `--run-id`, `--include-incomplete`, live lock protection, and nested symlink removal

- In `internal/artifacts/cleanup.go` and `internal/cli/clean.go`, add `--scope standalone|scoped|all` (default `standalone`), global/command `--run-id <id>` (validated with `safety.ValidateArtifactIdentifier("run id", runID)` and valid only with explicit `--scope scoped` or `--scope all`; exit `2` otherwise), and `--include-incomplete` (valid with `--all` or standalone `--older-than <Nd>`). Require `--all` when `--scope` is `scoped` or `all` (rejecting `--older-than <Nd>` outside `--scope standalone` with exit `2` so cleanup never depends on filesystem `mtime`). Count and delete 1 unit = 1 run directory (`.gaori/runs/standalone/<UTC-stamp>/` or full `.gaori/runs/scoped/<run-id>/`). A missing `.gaori/runs/scoped/` tree or missing targeted `<run-id>` contributes zero scoped counts (exit `0`) without suppressing standalone cleanup under `--scope all`; mirroring `runs list`, `--run-id <id>` restricts only the scoped portion under `--scope all` (cover both dry-run scenarios in tests). Increment `SkippedRuns` on unrecognized scoped directory names.
- Register `"scope"` under `case "clean":` in `commandOptionNeedsValue` (`internal/cli/cli.go`) and update `internal/cli/help.go`.
- Classify completion using `ADR-0024` (`observationIsTerminal`) semantics: a directory is completed iff it has at least one valid `<cmd>.status.json` and every present `<cmd>.running.json` matches its `<cmd>.status.json`'s non-empty `attempt_id`; directories with zero `*.status.json`, missing `artifacts/test/`, mixed completed + unlocked `abandoned` slots, or unparseable `.running.json` are incomplete/`abandoned` (skipped unless `--include-incomplete`).
- Enforce inspection-time live-run protection (operating on a command-start snapshot without adding a cross-process directory-wide writer lock across `run`/`summarize`, consistent with `ADR-0010` and `ADR-0024`) before selecting any standalone or scoped directory: open structural scoped `artifacts` -> `test` via `openObservationDir` and top-level state files (`*.status.json`, `*.running.json`, `.*.running.lock`) via `openObservationFile` (`os.Root` + `Lstat` + `O_RDONLY|syscall.O_NONBLOCK` + `fstat` regular check + `os.SameFile`, failing closed with exit `3` if a structural dir or state file itself is a symlink or non-regular file). Probe every `<cmd>.running.json` with `LOCK_SH|LOCK_NB` and protect/skip (`SkippedRuns++`) on `advisoryLockContended` or on `advisoryLockUnsupported` for any non-terminal (or unprovable) marker. In scoped slot directories, also probe existing `.<cmd>.running.lock` files strictly for `advisoryLockContended` (do not block cleanup on `advisoryLockUnsupported` for `.*.running.lock` alone, since `ADR-0024` leaves lock files behind permanently).
- Keep failing closed with exit `3` when a top-level run directory entry under `.gaori/runs/standalone/` or `.gaori/runs/scoped/` is itself a symlink or non-directory, or when `.gaori` escapes `repoRoot`. Inside a verified owned run directory, do not open non-state nested symlinks, FIFOs, or sockets; sum `info.Size()` for regular files only and remove via `safety.RemoveAllWithin` (`os.Root.RemoveAll`), which unlinks nested entries without following symlinks.
- Preserve the exact 6-field `CleanupResult` JSON contract (`dry_run`, `selected_runs`, `selected_bytes`, `removed_runs`, `removed_bytes`, `skipped_runs`) and default `--scope standalone` human output (`... standalone run(s) ...`), emitting `... scoped run(s) ...` for `--scope scoped` and `... run(s) ...` for `--scope all`; synchronize `README.md`, `docs/specs/README.md` (`GAORI-REQ-RQCLE-006`, `RQCLE-001`..`005`, `RQLIV-006`), `docs/architecture/README.md`, `docs/user-interface.md`, `docs/integration-guide.md`, `skills/use-gaori/references/retention.md`, `skills/use-gaori/references/lifecycle.md`, `e2e/clean_e2e_test.go` (`TestUseGaoriCleanupAdvisoryContract`, `TestBinaryCleanContract`), `CHANGELOG.md`, and `docs/requirements-test-matrix.md`.

### `WFFIX-005` — Integrated verification and dossier closeout

- Run cross-feature built-binary regressions verifying multi-command failing `--run-id` runs + `excerpt` + `clean --scope scoped --run-id <id> --all`, `summarize` + `run` + `runs stats`/`runs estimate`, `--include-incomplete` with a live `flock`-holding child process protected, and full 10-tool MCP + 9-schema `version --json` parity.
- Pass `make test`, `make test-deploy`, and `git --no-pager diff --check`.
- Promote durable outcomes to canonical owners, delete `docs/todo/TODO-WFFIX.md`, remove `WFFIX` from `docs/todo/README.md`, and replace `Detailed SOT` with `Canonical Outcomes` in `docs/roadmap/README.md`.

## Required actions

- Preserve authoritative child exit codes, unmodified `raw.log` retention, redaction-before-noise ordering, atomic publication order (`excerpts` -> `summary.md` -> `summary.json` -> `status.json`), and `os.Root` containment boundaries.
- Protect every live run observed holding an advisory `flock` (`LOCK_EX`) and every `unknown`-lock non-terminal marker during cleanup inspection across all `gaori clean` flags and scopes (within `ADR-0010`'s command-start snapshot model without introducing a cross-process directory-wide writer lock).
- Keep `CleanupResult` JSON keys, I4 observation envelopes, `status_hash` inputs, and all 10 MCP tool names/schemas wire-compatible.
- Check off planned `GAORI-REQ-*` items in `docs/specs/README.md` and add their named Go `Test*` citations to `docs/requirements-test-matrix.md` in the exact task that lands their executable tests.

## Prohibited actions

- Do **not** delete or rename any of the 10 MCP tools (`start_ad_hoc_run`, `wait_run`, `list_runs`, `get_command_stats`, `estimate_run` must remain intact for `Aquarium v0.1.25`; the `10 -> 5` `TIDE-MCP` diet belongs strictly to Wave 4A `gaori v0.3.0`).
- Do **not** pull Wave 4A (`gaori v0.3.0`) core deslopping into `WFFIX`: leave `internal/rawevidence` (256 KiB ring buffer), `artifacts.ListStandalone`, `os.OpenRoot` wrappers, `~/.root-kernel/gaori` home/3-tier config separation, `TIDE-CLI`/`1`/`2` (`gaori doctor`, `--receipt-*`), `GAORI_ACTIVE=1`, and `AQTEST-014` guardrail deletions untouched.
- Do **not** modify or close `AWAIT-007` (downstream `Aquarium` ownership after `gaori v0.2.1` tags).
- Do **not** overwrite host-installed binaries (`~/go/bin/gaori`, `~/.local/bin/gaori`), bump `VERSION` to `0.2.1` outside `$aquarium:release-handler`, or run `git add`, `git commit`, `git tag`, or `git push` without Master's explicit post-verification authorization.

## Acceptance

Each task moves to `Done` only after its focused unit, integration, and E2E checks, synchronized canonical/skill documentation, and `make test-prepare` pass. Epic closeout (`WFFIX-005`) requires all five tasks complete, `GAORI-REQ-RQART-008`, `GAORI-REQ-RQINS-008`, and `GAORI-REQ-RQCLE-006` checked `[x]` with valid `docs/requirements-test-matrix.md` test mappings, full `make test` and `make test-deploy` green, `git --no-pager diff --check` clean, canonical promotion complete, and last-consumer deletion of this dossier upon Master's epic acceptance.
