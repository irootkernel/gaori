# Gaori Roadmap

Status: Completed through `RSTAT`, `AQDEV-001`, `SKMOD`, `LOMEM`, `FLOG`, `LIVEM`, `OBSRV`, `CTXRF`, `TPYRM`, and `WFFIX`; `AQADP`, `AWAIT-005`, and `AWAIT-007` deferred
Scope: Implementation tracking for the Gaori v0.1 standalone baseline, hardening, tag and parser selection, release readiness, identity migration, operator-directed standalone evidence cleanup, portable project config, CLI usability improvements, session-local MCP execution, token-efficient terminal waiting and host-wait guidance, the parser catalog plus Dart/Patrol extraction epic, run-status and timing insights, Aquarium development-channel integration, deferred Aquarium qualification and downstream adoption tracking, adopted bounded-memory log processing, complete raw-log analysis, source-delivered live running marker and attempt-bound publication (`LIVEM`), the CLI observation profile, correlation context refs for Gul cockpit integration, the test pyramid, internal testability seams, and execution speed optimization epic (`TPYRM`), and the Sync Window 1 self-inflicted workflow defect fixes and repository hygiene epic (`WFFIX`)

This roadmap is a delivery record, not an operator guide or a promise that out-of-scope capabilities will be added. See the [integration guide](../integration-guide.md) for the current supported/unsupported capability boundary and the [todo index](../todo/README.md) for future candidates and active epic dossiers.

Task status values: `Planned`, `In Progress`, `Blocked`, `Done`, `Deferred`.

Existing `Done` entries record completion of the original v0.1 implementation slices. They do not supersede or satisfy the later `HARDE` tasks, which close correctness, safety, verification, and documentation gaps found during repository review.

Current implementation snapshot:
- `In Progress`: None
- `Planned`: None
- `Done`: `WFFIX-005`, `WFFIX-004`, `WFFIX-003`, `WFFIX-002`, `WFFIX-001`, `TPYRM-005`, `TPYRM-004`, `TPYRM-003`, `TPYRM-002`, `TPYRM-001`, `CTXRF-001`, `CTXRF-002`, `OBSRV-001`, `OBSRV-002`, `OBSRV-003`, `OBSRV-004`, `OBSRV-005`, `OBSRV-006`, `OBSRV-007`, `LIVEM-001`, `LIVEM-002`, `LIVEM-003`, `FLOG-009`, `FLOG-010`, `FLOG-011`, `FLOG-012`, `LOMEM-001` to `LOMEM-006`, `SETUP-001` to `SETUP-003`, `RUNNR-001` to `RUNNR-003`, `ARTIF-001` to `ARTIF-003`, `PARSE-001` to `PARSE-011`, `SAFEY-001` to `SAFEY-004`, `CLIUX-001` to `CLIUX-008`, `RULES-001` to `RULES-005`, `DOCUM-001` to `DOCUM-003`, `HARDE-001` to `HARDE-007`, `TAGS-001`, `ADHOC-001`, `ADHOC-002`, `RELRV-001` to `RELRV-009`, `BRAND-001`, `CLEAN-001`, `PORTA-001`, `MCP-001` to `MCP-006`, `AWAIT-001` to `AWAIT-004`, `AWAIT-006`, `RSTAT-001` to `RSTAT-004`, `AQDEV-001`, `SKMOD-001`, `SKMOD-002`
- `Deferred`: `AQADP` (`QUALI-001`, `QUALI-002`, `CONSUMER-SUDAL-001`), `AWAIT-005`, `AWAIT-007`

## WFFIX: Self-inflicted workflow defect fixes and repository hygiene

Status: Done

Canonical Outcomes: [`ADR-0027`](../architecture-decision-records/README.md#adr-0027-scoped-excerpt-namespacing-resilient-insights-sampling-and-extended-operator-cleanup); [requirements](../specs/README.md); [architecture](../architecture/README.md); [user interface](../user-interface.md); [integration guide](../integration-guide.md); [requirements-to-test matrix](../requirements-test-matrix.md)

Owner: Gaori team. Adopted on 2026-12-27 after Master approved the Sync Window 1 (`M-04A`, targeting consolidated release `v0.2.1`) Phase 1 P0 defect-remediation and repository-hygiene design under accepted [`ADR-0027`](../architecture-decision-records/README.md#adr-0027-scoped-excerpt-namespacing-resilient-insights-sampling-and-extended-operator-cleanup) and requirements [`GAORI-REQ-RQART-008`](../specs/README.md#rqart-artifact-outputs), [`GAORI-REQ-RQINS-008`](../specs/README.md#rqins-run-status-and-timing-insights), and [`GAORI-REQ-RQCLE-006`](../specs/README.md#rqcle-operator-directed-evidence-cleanup) (narrowly amending `ADR-0010`, `ADR-0020`, `ADR-0024`, and `ADR-0025`, and absorbing the former scoped-excerpt collision entry from `docs/deferred-feedback/README.md`).

The sequence is `WFFIX-001 -> WFFIX-002 -> WFFIX-003 -> WFFIX-004 -> WFFIX-005`; each task depends on the previous task, and `WFFIX-001` has no incomplete predecessor. All 10 session-local MCP tools, all nine I4 CLI observation `read_schemas`, authoritative child exit-code semantics, terminal-only `status.json`, and the ten watcher `status_hash` inputs remain strictly preserved. Wave 4A (`v0.3.0`) core deslopping (`LOMEM`/`FLOG` ring-buffer removal, `ListStandalone`/`ListRuns` merge, `os.OpenRoot` simplification, `~/.root-kernel/gaori` 3-tier config cascade, `TIDE-CLI`/`1`/`2` `gaori doctor`, `GAORI_ACTIVE=1`, `10 -> 5` MCP diet, and `AQTEST-014` guardrail pruning) and downstream Aquarium-owned `AWAIT-007` are explicitly outside this epic; binary version bumping and Git tagging belong to the separate `M-04B` `$aquarium:release-handler` step.

| Task ID | Status | Goal | Verification | Reference |
|---|---|---|---|---|
| WFFIX-001 | Done | Purge leftover local ignored `internal/.omc/` and `internal/cli/.omc/` directories from Go package trees, harden `.gitignore` (explicit `**/.omc/`, Root Kernel isolation `/config.yaml`, and `aquarium-test-contract/v2` `/release/`) while preserving portable tracked `.gaori/`, `.mulgae/`, and `.podway/` exceptions, and verify baseline guardrail and `CHANGELOG.md` `v0.2.1` trajectory parity. | Disposable-Git ignore verification, `make guardrails`, `TestDocumentedCLIWorkflowAgainstFreshFixture`, `git status --short --ignored`, and `git --no-pager diff --check`. | `ADR-0011`, `ADR-0027` |
| WFFIX-002 | Done | Namespace scoped `--run-id` failure excerpts as `excerpts/<command-id>-<failure-id>.log` using the unredacted literal `metadata.CommandID` while keeping `excerpts/<failure-id>.log` for standalone and `--output-dir` runs, tighten the CLI validator `isSafeExcerptReference` to flat single-segment filenames under `excerpts/` (leaving `ObservedRun.readExcerptFile` on its existing `os.Root`-contained relative path check), bind `writeExcerpts` directly to `failure.Excerpt`, preserve zero-shim readback of legacy `excerpts/F001.log` summaries across run-addressed and local `--summary` reads (keeping `excerpt_sha256` authentication and `artifact_integrity_error` exit `3` on tampered digests and legacy collisions on verified run-addressed reads per `ADR-0025`), and synchronize operator, architecture, skill, changelog, and traceability docs. | Focused unit, integration (`TestObservationAttemptBinding` non-collision + tampered-digest/legacy-collision `artifact_integrity_error`), and built-binary E2E (`TestDocumentedCLIWorkflowAgainstFreshFixture`, multi-command failing `--run-id` excerpt verification, legacy `excerpts/F001.log` readback), `make test-prepare`, `make test-unit`, and `make test-int`. | `GAORI-REQ-RQART-008`, `GAORI-REQ-RQART-006`, `GAORI-REQ-RQOBS-002`, `GAORI-REQ-RQOBS-006`; `ADR-0027` |
| WFFIX-003 | Done | Unbrick `insights` (`runs stats`, `runs estimate`, MCP `get_command_stats`, `estimate_run`) by scanning `.gaori/runs/standalone/` directly newest-first in `LoadCommandStats` (leaving `artifacts.ListStandalone` and MCP `list_runs` untouched), ignoring foreign commands' run directories without incrementing `SkippedRuns`, cleanly skipping `summarize` non-execution runs and per-run malformed/inconsistent regular-file JSON via `SkippedRuns` (zero `stderr` noise on exit-`0` reads), removing the strict wall-clock vs. monotonic millisecond equality check (`DurationMS >= 0 && !EndedAt.Before(StartedAt)`), preserving fail-closed exit `3` on symlink, non-regular-file, and path-containment violations, and migrating the 17 regular-JSON inconsistency cases in `TestLoadCommandStatsFailsClosedOnInconsistentEvidenceWithoutRawLog` alongside doc/spec/traceability alignment. | Focused `internal/insights`, `internal/cli`, MCP, and built-binary E2E regressions covering foreign-command non-pollution, `summarize` coexistence, `1 ms`..`5 s` clock skew, single corrupted historical run recovery (`SkippedRuns`), and symlink/containment exit-`3` rejection; `make test-prepare`, `make test-unit`, and `make test-int`. | `GAORI-REQ-RQINS-008`, `GAORI-REQ-RQINS-001`, `GAORI-REQ-RQINS-004`; `ADR-0020`, `ADR-0027` |
| WFFIX-004 | Done | Resolve `gaori clean` blind spots by adding `--scope standalone\|scoped\|all` (default `standalone`, 1 unit = 1 run directory, requiring `--all` for `scoped\|all`, absent scoped targets contributing zero scoped counts without suppressing standalone cleanup under `--scope all`), validated `--run-id <id>` (requiring `scoped\|all`, restricting only the scoped portion under `--scope all`), and `--include-incomplete` (using `ADR-0024` `observationIsTerminal` mixed-state completion and protecting during command-start snapshot inspection—without a cross-process directory-wide writer lock per `ADR-0010`/`ADR-0024`—any contended `LOCK_EX` on `*.running.json` / scoped `.*.running.lock` plus `advisoryLockUnsupported` on non-terminal `*.running.json` without blocking on `.*.running.lock` alone), opening scoped `artifacts/test` and top-level state files via `os.Root` non-blocking regular-file checks (exit `3` on symlink/FIFO structural or state paths), registering `"scope"` in `commandOptionNeedsValue`, unlinking non-state nested symlinks/special files via `os.Root.RemoveAll` (keeping top-level symlinked run paths exit `3`, 6-field `CleanupResult` JSON, and scope-accurate human wording), and synchronizing `README.md`, docs, `use-gaori` references, and guardrails. | Focused `internal/artifacts`, `internal/cli`, and built-binary E2E regressions (`TestUseGaoriCleanupAdvisoryContract`, `TestBinaryCleanContract`, Unix live-flock child subprocess and scoped `summarize` lock protection, non-Unix/unsupported-lock completed scoped cleanup, mixed-state `--include-incomplete`, `--scope`/`--run-id` matrix including `--scope all` dry-runs with absent scoped dir / missing `--run-id`, non-blocking FIFO state-file rejection, nested symlink removal with intact external target, and top-level symlink exit `3`); `make test-prepare`, `make test-unit`, and `make test-int`. | `GAORI-REQ-RQCLE-006`, `GAORI-REQ-RQCLE-001` to `GAORI-REQ-RQCLE-005`, `GAORI-REQ-RQLIV-006`; `ADR-0010`, `ADR-0024`, `ADR-0027` |
| WFFIX-005 | Done | Run integrated cross-workflow verification across all four `WFFIX` axes, confirm 10-tool MCP and 9-schema I4 CLI handshake parity, pass full `make test` and closeout `make test-deploy`, promote durable outcomes to canonical owners, delete `docs/todo/TODO-WFFIX.md` and its `docs/todo/README.md` entry, and replace `Detailed SOT` with `Canonical Outcomes` in the roadmap ahead of `M-04B` `$aquarium:release-handler` (`gaori v0.2.1`). | `make test`, `make test-deploy`, Markdown link/anchor and traceability verification, `git --no-pager diff --check`, and clean post-closeout worktree inspection. | [`TESTING.md`](../../TESTING.md); [`docs/requirements-test-matrix.md`](../requirements-test-matrix.md); `ADR-0027` |

## TPYRM: Test pyramid, testability seams, and execution speed optimization

Status: Done

Canonical Outcomes: [testing contract](../../TESTING.md); [implementation tips](../implementation-tips/README.md#testing-guidance); [architecture](../architecture/README.md); [requirements-to-test matrix](../requirements-test-matrix.md)

Owner: Gaori team. Adopted on 2026-12-22 after Master approved the empirical test-suite diagnosis and reviewed optimization plan (test-first pyramid rebalancing and lazy once-per-run E2E binary sharing ahead of measured minimal `nil`-default internal seams). External CLI/MCP contracts, Git provenance capture (`inspectGitProvenance`), exit codes, wire/JSON/artifact schemas, `status_hash` and `summary_sha256` digest inputs, and `os.Root`/symlink containment boundaries remain strictly invariant; no new product `GAORI-REQ-*` family or public-contract ADR is introduced. Existing requirement traceability ([`docs/requirements-test-matrix.md`](../requirements-test-matrix.md)), `RQLOG`/`RQINS` invariants ([`docs/specs/README.md`](../specs/README.md)), stage-classification guardrails (`e2e/audit_regression_e2e_test.go`), and the root testing contract ([`TESTING.md`](../../TESTING.md), including legacy waiver `GAORI-AQTEST-009-001`) govern verification throughout.

The sequence is `TPYRM-001 -> TPYRM-002 -> TPYRM-003 -> TPYRM-004 -> TPYRM-005`; each task depends on the previous task, and `TPYRM-001` has no incomplete predecessor. High-yield test-only optimizations execute first without touching production code: `TPYRM-001` migrates CLI-unique inference inputs into `internal/extract` before slimming and parallelizing unit and integration `-race` loops while preserving complete long-signature JSON/human CLI checks (`GAORI-REQ-RQLOG-011`); `TPYRM-002` replaces `55` per-test E2E `gaori` builds with one lazy `sync.OnceValues` build per `test-e2e` run (`0` builds during `make guardrails`), pins the `Setsid` auxiliary helper build to `scripts/dev-toolchain go`, converts `19` isolated non-parallel E2E tests to `t.Parallel()` while keeping `4` install/session/signal-group E2E tests serial, and enables bounded parallel `test-e2e` alongside synchronized `Makefile` and `TESTING.md` updates; `TPYRM-003` adds failure-only `.gaori/runs/` diagnostic artifact preservation (`flag.Lookup("test.artifacts")`), registers any new internal test package in `UNIT_PACKAGES`, and updates `TESTING.md` teardown/preservation guidance in the same task; `TPYRM-004` re-measures and opens only the minimal verified internal seams (`lookupEnv`, `mcpDrainWait`; `now` / `PreparePathsAt` omitted after re-measurement) still justified by remaining waits or `t.Setenv` serialization; and `TPYRM-005` records observed cold and warm before/after benchmarks, verifies self-hosted `gaori runs stats` accumulation through existing `.gaori/tester.yaml` entries, and prepares dossier closeout.

| Task ID | Status | Goal | Verification | Reference |
|---|---|---|---|---|
| TPYRM-001 | Done | Eliminate unit and integration test bottlenecks without production code edits: port CLI-unique `64 KiB` whitespace/ANSI, neutral, split UTF-8+ANSI, and `32,765`-byte chunk-width inputs into `internal/extract.TestBoundedInferenceDifferential` across all 17 parsers before slimming and parallelizing `cli.TestSummarizeIntegratedInferenceMatchesLegacy`; right-size `>256 KiB` parser-detection fillers; verify `>1 MiB` single-physical-line rule matching in `internal/extract` (`GAORI-REQ-RQLOG-009`, `RQLOG-011`) and retain 1x JSON + 1x human untruncated `>1 MiB` signature output assertions in `cli.TestRulesTestReportsCompleteFixtureResults` (`GAORI-REQ-RQLOG-011`) while slimming redundant giant-buffer repetitions; parallelize inference and Cargo regressions while keeping both `4,096` and `16,384` candidate counts intact (`GAORI-REQ-RQLOG-014`); and remove host `python3` reliance (no `chmod 0000` test exists in the repository). | `make test-prepare`, `make test-unit`, and `make test-int` (`-race -count=1`) with all `139` requirement mappings green and observed before/after timings recorded. | [implementation tips](../implementation-tips/README.md#testing-guidance); [`docs/specs/README.md`](../specs/README.md); [`docs/requirements-test-matrix.md`](../requirements-test-matrix.md) |
| TPYRM-002 | Done | Share one lazily compiled `gaori` binary across all `55` `buildBinary` call sites via `sync.OnceValues` (`0` builds during `make guardrails`, `1` fresh build per `test-e2e` run with build errors reported cleanly to every caller, cleaned up in `TestMain` while preserving `os.Unsetenv("AQUARIUM_CONTEXT")` and `TestMakeInstallTargetsAndResolver` real install builds), pin `running_marker_unix_e2e_test.go` auxiliary `Setsid` helper compilation to `scripts/dev-toolchain go`, convert the `19` isolated non-parallel `./e2e` tests (including `TestBinaryCompleteLogAnalysisEntrypoints` and `TestBinaryBoundedPipelineLayoutsAndConsumers`) to `t.Parallel()` while keeping the `4` designated install/session/signal-group tests serial, audit shell `sleep` polling (retaining the `3` short `10–20 ms` cross-process sync loops and the required `<= 1s` `clean --all` UTC-second boundary sleep), and update `Makefile` `test-e2e` parallelism and `TESTING.md` (including `GAORI-AQTEST-009-001` waiver review note) in the same change. | `make test-prepare`, `scripts/dev-toolchain go test -count=3 -parallel=4 ./e2e -skip "$GUARDRAIL_TEST_PATTERN"` with zero flakes, and `make test-e2e` with observed timing recorded. | [implementation tips](../implementation-tips/README.md#testing-guidance); [`TESTING.md`](../../TESTING.md); [`docs/requirements-test-matrix.md`](../requirements-test-matrix.md) |
| TPYRM-003 | Done | Add failure-only post-mortem `.gaori/runs/` artifact preservation (`if t.Failed()`, checking `flag.Lookup("test.artifacts")` to route to `t.ArtifactDir()` when `-artifacts` is active and a failure-only fallback directory otherwise, leaving passing runs 100% residue-free) with concise `t.Logf` output limited to preserved path, `status.json` summary fields, and `.running.json` presence (no `raw.log` auto-dump), register any new internal helper package in `Makefile` `UNIT_PACKAGES`, and update `TESTING.md` teardown, `GAORI_TEST_ARTIFACT_DIR`, and manual cleanup guidance in the same task. | Unit tests verifying pass-time zero residue and simulated-failure preservation/logging (`-artifacts` off and on), `TESTING.md` readback, plus `make test-prepare`, `make test-unit`, `make test-int`, and `make test-e2e`. | [implementation tips](../implementation-tips/README.md#testing-guidance); [`TESTING.md`](../../TESTING.md) |
| TPYRM-004 | Done | Re-measure after `TPYRM-001` through `TPYRM-003` and open only the minimal verified `nil`/zero-default internal seams in `internal/cli` against exact existing signatures (`cli.Run(args, stdout, stderr, info BuildInfo)`): opened `lookupEnv` and `mcpDrainWait` (`3s` default), explicitly omitting `now` and `artifacts.PreparePathsAt` as unneeded after re-measurement, and leaving `internal/runner` Git provenance untouched. | Focused `nil`/default parity unit tests, parallelized `AQUARIUM_CONTEXT` and MCP drain tests (retaining non-parallel real subprocess env-preservation and MCP env-stripping tests), and a complete `make test` pass. | [implementation tips](../implementation-tips/README.md#testing-guidance); `ADR-0002`, `ADR-0020`, `ADR-0026` |
| TPYRM-005 | Done | Measure observed cold and warm stage timings, verify self-hosted `./bin/gaori run` and `./bin/gaori runs stats` accumulation through existing `.gaori/tester.yaml` commands, promote durable testing/seam guidance and benchmark records to `docs/implementation-tips/README.md` (and `TESTING.md`), and prepare dossier closeout. | `make test`, self-hosted `./bin/gaori run test-unit` / `test-int` / `test-e2e` plus `./bin/gaori runs stats`, Markdown link/anchor validation, `git --no-pager diff --check`, and canonical promotion (dossier closed out after whole-epic validation and Master acceptance). | [`TESTING.md`](../../TESTING.md); [`docs/implementation-tips/README.md`](../implementation-tips/README.md) |

## LIVEM: Live running marker and attempt-bound publication

Status: Done

Canonical Outcomes: [ADR-0024](../architecture-decision-records/README.md#adr-0024-live-running-marker-and-attempt-bound-atomic-publication); [RQLIV specifications](../specs/README.md#rqliv-live-running-marker-and-attempt-bound-publication); [architecture](../architecture/README.md); [integration guide](../integration-guide.md); [user interface](../user-interface.md); [requirements-to-test matrix](../requirements-test-matrix.md)

Owner: Gaori team. Adopted on 2026-11-29 after Master approved live running-state visibility outside MCP for the Gul single-cockpit direction (decision D1). Requirements: [`GAORI-REQ-RQLIV-001` through `GAORI-REQ-RQLIV-007`](../specs/README.md#rqliv-live-running-marker-and-attempt-bound-publication) (`RQLIV-001` and `RQLIV-002` implemented by `LIVEM-002`; `RQLIV-003` through `RQLIV-007` implemented by `LIVEM-003`). Decision: accepted [`ADR-0024`](../architecture-decision-records/README.md#adr-0024-live-running-marker-and-attempt-bound-atomic-publication) (Master accepted the design decisions on 2026-12-05), recorded by `LIVEM-001`; it narrowly amends ADR-0012 and ADR-0020 only. Shared interface specification: Gul repository (`irootkernel/gul`), `docs/aquarium-interfaces/README.md`, "Aquarium interface set v1", commit `a53dd0f35e14e687559f7a7f0cc8e32e719ea712`; D numbers refer to its decision record (Appendix A).

The sequence is `LIVEM-001 -> LIVEM-002 -> LIVEM-003`; each task depends on the previous task, and all three tasks plus whole-epic validation are complete in source (source delivery only, not a release, installation, or runtime activation). `LIVEM-001` recorded accepted `ADR-0024` and planned `RQLIV` requirements; `LIVEM-002` implemented atomic ordered artifact publication and per-execution `attempt_id` outside `status_hash` (`RQLIV-001`, `RQLIV-002`); `LIVEM-003` delivered the separate non-authoritative `<command-id>.running.json` marker, fixed-slot owner election, R4-07 error-path retention, and synchronized docs/skills (`RQLIV-003`–`007`). `status.json` stays terminal-only, and the epic adds no daemon, heartbeat, ledger, recovery, reattach, or marker-based cancel.

| Task ID | Status | Goal | Verification | Reference |
|---|---|---|---|---|
| LIVEM-001 | Done | Record accepted `ADR-0024` and planned `RQLIV` requirements for the running marker, attempt binding, lock and probe protocol, R4-06/R4-07 owner election and error-path retention, publication order, platform limits, crash durability, and abandoned-run disposition. | Documentation links and IDs, consistency with ADR-0005, ADR-0010, ADR-0012, ADR-0016, ADR-0018, ADR-0020, `GAORI-REQ-RQMEM-007` and `GAORI-REQ-RQMCP-006`, `make guardrails`, and `git diff --check`. | `ADR-0024`; `RQLIV` |
| LIVEM-002 | Done | Publish excerpts, `summary.md`, `summary.json`, and `status.json` atomically in that order through hidden temporary files, add a per-execution `attempt_id` to `status.json` and `summary.json` outside the `status_hash` inputs, and synchronize the JSON/publication contract in `docs/architecture/README.md`. | Focused artifact tests for order, temporary-name exclusion, containment and symlink safety, unchanged `status_hash`, legacy readability, and partial-read absence; integration and E2E coverage for configured, ad-hoc, MCP-started, and summarize paths. | `RQLIV`; `ADR-0024` |
| LIVEM-003 | Done | Write and lock the running marker before the raw log is opened for CLI and MCP-started runs, unlink it conditionally only after successful `status.json` publication, retain unlocked marker as `abandoned` on post-publish error paths, serialize fixed-path `--run-id` runs and `summarize` (exit `3` on live contention, stale-marker cleanup after `summarize` publish), and synchronize integration, architecture, user-interface, and `use-gaori` documentation. | Focused tests for each writer-reachable classification row, two synchronized fixed-path writers (R4-06), fixed-path `summarize` contention and stale-marker cleanup, reader probe non-interference, lock non-inheritance, exit-`3` before any artifact is opened, conditional unlink on success, post-publish error-path marker retention as `abandoned` (R4-07), crash between publish and unlink, and bounded redacted contents; built-binary Unix E2E; recorded non-Unix coverage. | `RQLIV`; `ADR-0024` |

## OBSRV: CLI observation profile

Status: Done

Canonical Outcomes: [ADR-0025](../architecture-decision-records/README.md#adr-0025-cli-observation-profile-and-enveloped-read-only-json); [RQOBS specifications](../specs/README.md#rqobs-cli-observation-profile); [architecture](../architecture/README.md); [integration guide](../integration-guide.md); [user interface](../user-interface.md); [CLI JSON read contract](../../skills/use-gaori/references/read-json.md); [requirements-to-test matrix](../requirements-test-matrix.md)

Owner: Gaori team. The four-host `irootkernel/aquarium` plugin maintainers own the consumer update required for Stage 2 publication. Master adopted OBSRV on 2026-11-29 and accepted the design on 2026-12-06. `OBSRV-001` records [ADR-0025](../architecture-decision-records/README.md#adr-0025-cli-observation-profile-and-enveloped-read-only-json), the [RQOBS requirements](../specs/README.md#rqobs-cli-observation-profile), and seven amendments. The shared interface is `irootkernel/gul`, `docs/aquarium-interfaces/README.md`, *Aquarium interface set v1*, Rev 1.5.0, commit `2f75708eacd933c62acf1fbc62af95309bfbb529`. Decisions D2–D5, D7, D8, D16–D18, D29, D31, and D51 refer to Appendix A of that revision.

The sequence is `OBSRV-001 -> OBSRV-002 -> OBSRV-003 -> OBSRV-004 -> OBSRV-005 -> OBSRV-006 -> OBSRV-007`. `OBSRV-002` also depends on `LIVEM-002`, and `OBSRV-004` on `LIVEM-003`. On 2026-12-07, Master authorized linear `main` source development for `OBSRV-006` and `OBSRV-007` based on completion of Gaori `OBSRV-005` at `bc7370b` and confirmation of `irootkernel/aquarium` `EPIC-055` at `368bf071b0e92a323700f53edd1604530a1c0d99`. All seven tasks plus whole-epic internal integration validation and audit-scoped remediation are complete in source (source delivery only, not a release, installation, or runtime activation). Command exit authority and `gaori run --json` stay intact throughout implementation.

Stage 1 (`001`–`005`) targets `v0.1.21` from the pre-cutover base `bc7370b`, preserving existing observation defaults while extending the version handshake and shipping both dual-read skills. Publish Stage 2 (`006`–`007`) as `v0.2.0` only after Stage 1 and the four-host Aquarium plugin update with dual-read and `supported_gaori_version` support have both shipped. Each release requires separate authorization. Gul is outside the D3 gate.

| Task ID | Status | Goal | Verification | Reference |
|---|---|---|---|---|
| OBSRV-001 | Done | Record Master's pre-accepted `ADR-0025`, nine planned `RQOBS` requirements, and planned amendments to `GAORI-REQ-RQDEV-003`, `RQCLI-005`, `RQCLI-010`, `RQCLI-013`, `RQCLI-014`, `RQCLI-015`, and `RQINS-004`. | `make guardrails`, `git diff --check`, and local Markdown link and anchor validation. | `ADR-0025`; `RQOBS` |
| OBSRV-002 | Done | Add terminal `status.json` fields (`schema`, `git_revision`, `git_dirty`, nullable `duration_ms`, `redaction_configured`) and per-failure `excerpt_sha256` in `summary.json` outside the `status_hash` inputs. | Focused artifact and insights tests for unchanged `status_hash`, legacy readability, the Git pair, summarize null durations, digest correctness, and summary-budget behavior. Run and summarize integration coverage. | `RQOBS-001`, `RQOBS-002`; `ADR-0025` |
| OBSRV-003 | Done | Build the success and error envelope infrastructure and extend `version --json` with `read_schemas: []` and the complete static error table while retaining `name` and `version`. | Focused CLI tests for the closed handshake and error table, non-echoing errors, and unchanged plain-text version, toolchain script, and existing read outputs. Built-binary E2E. | `RQOBS-003`, `RQOBS-004`; `GAORI-REQ-RQDEV-003` |
| OBSRV-004 | Done | Add born-enveloped `runs show` and run-addressed `excerpt`, including attempt binding, artifact verification, marker liveness, and the two handshake entries. | Focused and integration tests for every classification row, the retryable publish window, legacy summaries, two attempts sharing `F001`, the scoped excerpt collision, path containment and symlink safety, `--output-dir` exclusion, raw-log exclusion, sensitivity without configured redaction, and `lock` declarations. Built-binary E2E. | `RQOBS-003`, `RQOBS-004`, `RQOBS-005`, `RQOBS-006`, `RQOBS-008`; `GAORI-REQ-RQCLI-005` |
| OBSRV-005 | Done | Build scoped listing, selector validation, sort order, keyset cursors, opt-in liveness, and the revision digest. Expose only opt-in additions to flat `runs list` and deliver four-host dual-read Gaori skills. | Focused tests for ordering, cursors, scoped-rerun paging limits, selector rejection with exit `2`, default byte-compatibility, and `clean` parity. Skill fixtures cover flat stats and estimate, their envelopes, and an unknown major. Integration and E2E coverage. | `RQOBS-007`, `RQOBS-009`; `GAORI-REQ-RQCLI-013` |
| OBSRV-006 | Done | Deliver the single CLI cutover with nine schema declarations, typed errors, bounded listing and keyset continuation, and synchronized four-host dual-read skills and documentation. | `make test-prepare`, `make test-unit`, `make test-int`, `make test-e2e`, documentation and skill readback, and `git diff --check`. | `RQOBS-003`, `RQOBS-004`, `RQOBS-007`, partial `RQOBS-008` and `RQOBS-009`; `ADR-0025` |
| OBSRV-007 | Done | Complete requirement traceability, MCP parity regression coverage, promotion of durable decisions to `ADR-0025`, and full development-gate verification. | Focused MCP tests, named requirement-to-test mappings, documentation and skill readback, local Markdown link and anchor validation, one complete `make test`, and `git --no-pager diff --check`. | `RQOBS`; `GAORI-REQ-RQDOC-001` |

## CTXRF: Correlation context refs

Status: Done

Canonical Outcomes: [ADR-0026](../architecture-decision-records/README.md#adr-0026-correlation-context-refs-as-opaque-attribution-hints); [RQCTX specifications](../specs/README.md#rqctx-correlation-context-refs); [architecture](../architecture/README.md); [integration guide](../integration-guide.md); [user interface](../user-interface.md); [use-gaori skill](../../skills/use-gaori/SKILL.md); [requirements-to-test matrix](../requirements-test-matrix.md)

Owner: Gaori team. Adopted on 2026-11-29 after Master approved recording cross-tool correlation refs as opaque attribution hints (decisions D5, D10 to D13, D25, D31, and D56). Requirements: [`GAORI-REQ-RQCTX-001` through `GAORI-REQ-RQCTX-006`](../specs/README.md#rqctx-correlation-context-refs) (`RQCTX-001` through `RQCTX-004` implemented in source by `CTXRF-001`; `RQCTX-005` and `RQCTX-006` implemented in source by `CTXRF-002`). Decision: accepted [`ADR-0026`](../architecture-decision-records/README.md#adr-0026-correlation-context-refs-as-opaque-attribution-hints), recorded by `CTXRF-001` under Master decision D56 and the approved `CTXRF` Execution Envelope. Shared interface specification: Gul repository (`irootkernel/gul`), `docs/aquarium-interfaces/README.md`, "Aquarium interface set v1", Rev 1.7.0 (D56), commit `148b86b0a2049e9e1ed99249b019032962f3218a`; D numbers refer to its decision record (Appendix A).

The sequence is `CTXRF-001 -> CTXRF-002`. `CTXRF-001` depends on `LIVEM-003` and `OBSRV-002`, and `CTXRF-002` depends on `OBSRV-005` and `CTXRF-001`. Both tasks plus whole-epic internal validation and audit-scoped remediation are complete in source (source delivery only, not a release, installation, or runtime activation). Refs never select rules, gate a result, or change the authoritative command exit code.

| Task ID | Status | Goal | Verification | Reference |
|---|---|---|---|---|
| CTXRF-001 | Done | Record accepted `ADR-0026` and `RQCTX` requirements; accept repeatable `--context-ref` on `run` and `summarize`, per-start MCP `context_refs`, and CLI-only `AQUARIUM_CONTEXT`, with strict validation, the explicit-then-ambient merge, and storage in `status.json` (outside `status_hash` inputs) and `.running.json` outside the 64 KiB summary evidence budget (`R4-21`). | Focused tests for grammar, bounds, redaction collision, merge order, de-duplication, ambient drop with one diagnostic, unchanged `status_hash`/`summary_sha256`/signatures, 72 KiB status/marker caps, on-disk integrity, budget isolation, 187B/188B self-ref boundary, and an MCP server that ignores and strips the ambient variable; built-binary coverage for run, summarize, and both MCP start tools. | `RQCTX`; `ADR-0026` |
| CTXRF-002 | Done | Add exact-match `runs list --context-ref` filtering, return recorded refs and bounded `run_ref` from `runs show` and `runs list`, advertise `capabilities: ["context_refs"]` in `version --json`, synchronize skills and documentation, and complete requirement traceability. | Focused and integration tests for filtering, bounded output, 187B/188B observation, and linked worktrees with identical scoped identifiers staying separate, named requirement-to-test mappings, documentation and skill readback, `make test`, and `git diff --check`. | `RQCTX`; `GAORI-REQ-RQDOC-001` |

## FLOG: Complete raw-log analysis

Status: Done

Canonical Outcomes: [RQLOG specifications](../specs/README.md#rqlog-complete-raw-log-analysis), [ADR-0023](../architecture-decision-records/README.md#adr-0023-complete-log-analysis-with-input-proportional-memory), [log pipeline architecture](../architecture/README.md#bounded-memory-log-pipeline), [resource smoke contract](../../TESTING.md#separate-memory-campaign), [resource smoke record](../implementation-tips/README.md#complete-log-resource-smoke), [executable traceability](../requirements-test-matrix.md)

Owner: Gaori team. Adopted on 2026-11-09 after Master approved complete-input
analysis with input-proportional analysis memory. Requirements:
[RQLOG](../specs/README.md#rqlog-complete-raw-log-analysis).
Decision: [accepted ADR-0023](../architecture-decision-records/README.md#adr-0023-complete-log-analysis-with-input-proportional-memory).

This replaces the unimplemented bounded-memory FLOG design on branch
`idiot` at `fed6217ae3edf22d6c92b197e0bab6ef48a2d93b`. Reserve its
`FLOG-001` through `FLOG-008` identifiers without scheduling them or claiming
completion. The new sequence is
`FLOG-009 -> FLOG-010 -> FLOG-011 -> FLOG-012`; each task depends on the previous
task, and FLOG-009 had no incomplete predecessor. LOMEM remains a historical
completed delivery. FLOG-009 delivered the run/summarize runtime adapter,
FLOG-010 complete parser detection, FLOG-011 complete authoring-tool inputs and
FLOG-012 integrated verification with the replacement resource smoke, all in the
source tree and verified as one integrated epic. Completion records the source-tree
implementation and integrated verification only; it does not record a release,
installation, runtime activation or Master's overall acceptance.

| Task ID | Status | Goal | Verification | Reference |
|---|---|---|---|---|
| FLOG-009 | Done | Analyze complete raw logs in CLI/MCP execution and summarize using existing parsers and Go regexp; preserve streaming capture/import and bounded surfaced evidence; replace only the quadratic Go/Cargo post-processing helpers with semantics-preserving indexes. | Early/middle/late failures above 1 MiB, every execution entrypoint, complete raw/hash/span/excerpt integrity, small-input parity, I/O faults and lifecycle regressions. | RQLOG-009, RQLOG-014; ADR-0023 |
| FLOG-010 | Done | Evaluate parser detection over the complete input without selecting a parser or applying rules. | Exact all-label counts and heuristic verdicts, complete scan metadata, deterministic ordering, regular-file validation and no side effects. | RQLOG-010, RQLOG-014; ADR-0023 |
| FLOG-011 | Done | Remove total raw-log size rejection from rule fixtures, legacy proposal sources and redaction samples while preserving policy-file and selected-span limits. | Late matches/overmatches, full rule-test signatures, proposal checksum/span validation without a new legacy line cap, FIFO/device rejection, ordered private sample counts, unchanged YAML bounds and error classes. | RQLOG-011 to RQLOG-014; ADR-0023 |
| FLOG-012 | Done | Complete integrated verification, replace the obsolete constant-memory campaign, reconcile contracts and close documentation. | Focused regressions, the finite resource smoke in TESTING.md, one applicable full make test, executable traceability, documentation/skill readback and git diff --check. | RQLOG-009 through RQLOG-014; ADR-0023; [resource smoke record](../implementation-tips/README.md#complete-log-resource-smoke) |

## LOMEM: Bounded-memory log processing

Status: Done

Canonical Outcomes: [RQMEM specifications](../specs/README.md#rqmem-bounded-memory-log-processing), [bounded pipeline architecture](../architecture/README.md#bounded-memory-log-pipeline), [ADR-0021](../architecture-decision-records/README.md#adr-0021-bound-log-memory-without-changing-evidence-semantics), [resource campaign](../implementation-tips/README.md#bounded-memory-resource-campaign), [test contract](../../TESTING.md#separate-memory-campaign), [executable traceability](../requirements-test-matrix.md)

Owner: Gaori team. Adopted on 2026-09-26 after Master's approval to prioritize
large-log memory safety. Completed with the existing 256 KiB complete-line tail
and command/evidence contracts preserved; earlier
failure-span discovery and a full-log extraction mode are separate future work,
not prerequisites or implicit commitments. Requirements are [RQMEM](../specs/README.md#rqmem-bounded-memory-log-processing),
with accepted [ADR-0021](../architecture-decision-records/README.md#adr-0021-bound-log-memory-without-changing-evidence-semantics).

The dependency order was `LOMEM-001 -> LOMEM-002 -> LOMEM-003 -> LOMEM-004 -> LOMEM-005 -> LOMEM-006`.
Each task was a separately reviewed, buildable unit depending on the preceding
task; `LOMEM-001` had no incomplete predecessor. Completion did not reopen prior
epics or activate deferred follow-ups, release, installation, or consumer changes.

`LOMEM-001` established the bounded ANSI/predicate inference strategy through
executable feasibility checks before `LOMEM-004` integrated production summarize.
`LOMEM-006` verified each generic and specialized workload independently,
including no signal, first signal near EOF, long whitespace, and
complete/incomplete/malformed ANSI. The [resource record](../implementation-tips/README.md#bounded-memory-resource-campaign)
retains the measured macOS arm64 scope; Linux scaling remains unmeasured.

| Task ID | Status | Goal | Verification | Reference |
|---|---|---|---|---|
| LOMEM-001 | Done | Characterize current outputs, prove a bounded ANSI/predicate inference strategy with a small executable gate, and introduce the shared capture/digest/window value with explicit byte and line origins. | Small differential predicate oracles, no-signal/late-signal specialized cases, long complete/incomplete/malformed ANSI and EOF/line/read boundaries, fixed retained-state checks, capture chunk invariance, accepted-prefix hashing, and short-write errors. Record the selected inference strategy before completion. | `GAORI-REQ-RQMEM-001` to `GAORI-REQ-RQMEM-003`, `GAORI-REQ-RQMEM-005`; [capture and inference architecture](../architecture/README.md#bounded-memory-log-pipeline) |
| LOMEM-002 | Done | Refactor extraction and excerpt materialization to consume bounded evidence and preserve absolute raw spans and artifact semantics. | Every registered parser, exact-parser rules, CRLF/ANSI/multibyte boundaries, empty/unterminated tails, retained-prefix/redaction ordering, excerpts, and checksum/hash parity. | `GAORI-REQ-RQMEM-003`, `GAORI-REQ-RQMEM-004`, `GAORI-REQ-RQMEM-008`; [bounded extraction architecture](../architecture/README.md#bounded-memory-log-pipeline) |
| LOMEM-003 | Done | Replace full-log retention in the runner and both CLI/MCP execution paths with the shared streaming evidence path. | Configured/ad-hoc pass, fail, timeout and kill, raw-write/close errors, concurrent invocations, terminal-await behavior, and no post-exit whole-log scan. | `GAORI-REQ-RQMEM-001`, `GAORI-REQ-RQMEM-002`, `GAORI-REQ-RQMEM-007`, `GAORI-REQ-RQMEM-008`; [execution architecture](../architecture/README.md#bounded-memory-log-pipeline) |
| LOMEM-004 | Done | Stream existing-log imports using the LOMEM-001-verified bounded inference strategy, preserving full-input verdicts and safe same-file imports without whole-log buffers. | Reuse the feasibility checks through the integrated importer for all predicates, no/early/late signals, long whitespace and complete/incomplete/malformed ANSI; verify full copy/hash after early inference, aliases, staging, read/copy/close errors, and unchanged successful summarize exit. Revalidate any replacement strategy before integration. | `GAORI-REQ-RQMEM-001`, `GAORI-REQ-RQMEM-002`, `GAORI-REQ-RQMEM-005`, `GAORI-REQ-RQMEM-006`, `GAORI-REQ-RQMEM-008`; [import and inference architecture](../architecture/README.md#bounded-memory-log-pipeline) |
| LOMEM-005 | Done | Close cross-surface compatibility, containment, I/O-fault, and lifecycle regressions and remove transitional full-buffer adapters. | Built-binary CLI/MCP coverage, existing evidence consumers, fixed/scoped/custom layouts, cancellation/shutdown, failure precedence, no raw leakage, and production whole-buffer call-site audit. | `GAORI-REQ-RQMEM-001` to `GAORI-REQ-RQMEM-008`; [compatibility audit](../implementation-tips/README.md#bounded-pipeline-compatibility-audit) |
| LOMEM-006 | Done | Prove resource scaling for every required parser/scenario, finish executable traceability, run the complete repository gate, and close the documentation lifecycle. | Finite execution/import measurements with explicit generic and regex-based specialized no-signal, near-EOF, long-whitespace, and complete/incomplete/malformed ANSI inputs; apply per-workload budgets without pooled results, then pass the ordinary full gate, named test mappings, current-behavior readback, dossier promotion/removal, and `git diff --check`. | `GAORI-REQ-RQMEM-009`, `GAORI-REQ-RQMEM-010`; [resource campaign and traceability](../implementation-tips/README.md#bounded-memory-resource-campaign) |

## SKMOD: Gaori skill modernization for GPT-6 Astra

Status: Done

Canonical Outcomes: [RQDOC specifications](../specs/README.md#rqdoc-documentation-and-operator-guidance), [RQINS specifications](../specs/README.md#rqins-run-status-and-timing-insights), [source guidance](../long-running-await-guidance.md#current-execution-guidance), [`use-gaori`](../../skills/use-gaori/SKILL.md), [`use-gaori-status`](../../skills/use-gaori-status/SKILL.md)

Owner: Gaori team. Adopted on 2026-09-09 from Aquarium's accepted `SKILL-04` requirements handoff, revision 1. `SKILL-04` is the external proposal label; `SKMOD-001` is the canonical Gaori task for that modernization. It had no predecessor dependency. Master approved its manual verification and epic validation completed on 2026-09-09. `SKMOD-002` followed Aquarium's 2026-09-25 target-binding review and completed after isolated host-agent verification on 2026-09-26. Later Aquarium acceptance remains separately owned.

| Task ID | Status | Goal | Verification | Reference |
|---|---|---|---|---|
| SKMOD-001 | Done | Shorten both source skills, move conditional guidance to reachable references, preserve native execution and status contracts, and synchronize affected authorities and distribution inventories. | Inspect current source gaps; verify structure, links and complete distribution resources; run applicable repository checks; apply a final English Humanizer pass; prepare and obtain Master's manual verification of routing, async waiting, fallback, authorization and timing scenarios. Report unperformed checks separately. | [Source handoff](../long-running-await-guidance.md#skmod-source-handoff); `GAORI-REQ-RQDOC-005`, `GAORI-REQ-RQMCP-008`, `GAORI-REQ-RQINS-006` |
| SKMOD-002 | Done | Require attached MCP repository, environment, config, and output-directory proof before executing a selected command; use a target-explicit CLI fallback, preserve one run identity, and align ad-hoc, raw-log, and caller-elapsed estimate guidance with native behavior. | Verify two repositories sharing a command ID, required environment and output-directory mismatches, correctly bound MCP, config-free ad-hoc execution, selected config overrides, CLI fallback, timeout and recovery identity; run focused skill/documentation checks and record Master's remaining manual scenarios separately. | `GAORI-REQ-RQDOC-006`, `GAORI-REQ-RQINS-006`; Aquarium 2026-09-25 review H-5 and R8-11/12 |

## AQDEV: Aquarium development channel

Status: Done

Master approved completion on 2026-09-09 after canonical development-channel enrollment and CLI smoke verification. The committed producer and local development integration were delivered at that time. Aquarium TASK-013 retains downstream acceptance ownership; this status does not grant a stable release or production installation.

| Task ID | Status | Goal | Verification | Reference |
|---|---|---|---|---|
| AQDEV-001 | Done | Produce exact committed local-main development executables through Aquarium's v1 Make contract; unify CLI version prefixes and retain commit/checksum provenance in the artifact manifest; enroll the canonical checkout and hand off integration to Aquarium TASK-013. | Producer admission, provenance, containment, checksum and version E2E tests; full development gate; approved exact-commit enrollment and initial publication; isolated native-hook update; launcher CLI and STDIO MCP checks; production and environment isolation. Development verification and host integration are separate milestones; downstream acceptance remains with Aquarium TASK-013. | Aquarium development producer v1 contract; `GAORI-REQ-RQDEV-001` to `GAORI-REQ-RQDEV-003` |

On 2026-11-04, Master authorized removal of the aquarium-dev-only source integration following Aquarium's retirement request. The producer targets, script and dedicated tests are removed; normal Make builds, installation, CLI/MCP behavior, runtime version identity and both native skills remain supported. `AQDEV-001` retains its original completion history. See the [current requirements](../specs/README.md#rqdev-runtime-version-identity-and-retired-development-producer), [test contract](../../TESTING.md), and [integration boundary](../integration-guide.md#development-builds). This source retirement does not claim host detachment, request acceptance, installation, publication, or Aquarium's final shared-manager retirement.

## SETUP: Project foundation

| Task ID | Status | Goal | Reference |
|---|---|---|---|
| SETUP-001 | Done | Initialize Go module structure, CLI entrypoint placeholder, single-binary packaging baseline, formatter/lint/test command scaffolding, and repository README. | `GAORI-REQ-RQCLI-001`, `ADR-0006`, `GAORI-REQ-RQDOC-004` |
| SETUP-002 | Done | Implement config discovery, config override flag, schema validation, and fail-closed config diagnostics. | `GAORI-REQ-RQCFG-001` to `GAORI-REQ-RQCFG-006` |
| SETUP-003 | Done | Define shared domain models for command config, run metadata, artifact references, summary, status, spans, failures, warnings, and watcher hash inputs. | `GAORI-REQ-RQART-003`, `GAORI-REQ-RQWAT-001`, `GAORI-REQ-RQWAT-002` |

## RUNNR: Command runner

| Task ID | Status | Goal | Reference |
|---|---|---|---|
| RUNNR-001 | Done | Implement configured command execution with working-directory control, stdout/stderr capture, ordered log buffering, and raw-log persistence. | `GAORI-REQ-RQCLI-002`, `GAORI-REQ-RQRUN-001` to `GAORI-REQ-RQRUN-004` |
| RUNNR-002 | Done | Implement ad-hoc command execution with repeatable `--tag` selectors and `adhoc-<UTC timestamp>` command IDs for standalone artifacts. | `GAORI-REQ-RQCLI-003`, `GAORI-REQ-RQRUN-001` |
| RUNNR-003 | Done | Implement timeout, killed/interrupted status, partial log preservation, and process-compatible exit-code handling. | `GAORI-REQ-RQRUN-005`, `GAORI-REQ-RQRUN-006`, `GAORI-REQ-RQCLI-006` |

## ARTIF: Artifact writer

| Task ID | Status | Goal | Reference |
|---|---|---|---|
| ARTIF-001 | Done | Implement artifact path planning for `.gaori/` standalone output, caller-specified output directories, and optional `.gaori/runs/scoped/<run_id>/...` layout. | `GAORI-REQ-RQART-001`, `GAORI-REQ-RQART-002`, `GAORI-REQ-RQART-007` |
| ARTIF-002 | Done | Write summary JSON, summary Markdown, raw-log SHA-256, duration metadata, failure/warning counts, and artifact references. | `GAORI-REQ-RQART-003`, `GAORI-REQ-RQART-004` |
| ARTIF-003 | Done | Write status JSON, stable watcher hash inputs, and bounded failure excerpts suitable for no-agent watcher and compact human review. | `GAORI-REQ-RQART-005`, `GAORI-REQ-RQART-006`, `GAORI-REQ-RQWAT-001` to `GAORI-REQ-RQWAT-003` |

## PARSE: Extraction engine

| Task ID | Status | Goal | Reference |
|---|---|---|---|
| PARSE-001 | Done | Implement generic parser for common failure, warning, file-line, stack-top, and test-name patterns with bounded spans. | `GAORI-REQ-RQEXT-001`, `GAORI-REQ-RQEXT-003`, `GAORI-REQ-RQEXT-004` |
| PARSE-002 | Done | Implement parser registry and parser labels while requiring only `generic` in the first runnable slice and failing closed on unsupported specialized labels. | `GAORI-REQ-RQEXT-002`, `ADR-0008`, `GAORI-REQ-RQSEC-003` |
| PARSE-003 | Done | Implement extractor status computation and degraded extraction signals for non-zero exits with missing or overly broad spans. | `GAORI-REQ-RQEXT-005`, `GAORI-REQ-RQEXT-006`, `GAORI-REQ-RQEXT-007` |
| PARSE-004 | Done | Add fixture-backed Ginkgo, Godog, Cargo test, Flutter test, Bun test, and Node.js test parsers and harden Go test, Vitest, and Playwright matching without generic fallback. | `GAORI-REQ-RQEXT-002`, `GAORI-REQ-RQEXT-004`, `GAORI-REQ-RQSEC-005` |
| PARSE-005 | Done | Replace the duplicated parser-label declarations with one registry in `internal/extract` that config and rule validation resolve through, without changing available labels or matching behavior. | `GAORI-REQ-RQEXT-002`, `GAORI-REQ-RQCFG-006`, `GAORI-REQ-RQRUL-008`, `ADR-0013` |
| PARSE-006 | Done | Add fixture-backed Jest, RSpec, `dotnet test`, and Gradle test parsers for ecosystems that previously fell back to `generic`, preserving the no-generic-fallback contract. | `GAORI-REQ-RQEXT-002`, `GAORI-REQ-RQEXT-004`, `GAORI-REQ-RQSEC-005` |
| PARSE-007 | Done | Add read-only `parsers list` and `parsers detect <raw-log>` so label selection is informed by registry enumeration and per-label candidate counts, without adding fallback, parser selection, config loading, artifacts, or surfaced log text. | `GAORI-REQ-RQCLI-014`, `GAORI-REQ-RQEXT-008`, `ADR-0002`, `ADR-0013`, `ADR-0014` |

## GEPIC: Parser catalog and Dart/Patrol extraction

Status: Done

This epic implements the Gaori-owned portion of the [Aquarium test-framework parser handoff](../handoffs/aquarium-test-framework-parser.md). It is complete only when all four tasks below are `Done`. External real-runner qualification and Sudal App adoption are separately owned, non-blocking follow-ups tracked under `AQADP` below.

| Task ID | Status | Goal | Verification | Reference |
|---|---|---|---|---|
| PARSE-008 | Done | Add a JSON-only, read-only parser catalog backed by code-owned tier and output-family metadata while preserving existing parser-list contracts and side-effect boundaries. | Focused registry and CLI contract tests, catalog-to-support-matrix parity validation, and built-binary JSON/error-path coverage. | `GAORI-REQ-RQCLI-015`, `GAORI-REQ-RQEXT-010`, `ADR-0019` |
| PARSE-009 | Done | Add a bounded Experimental `dart-test` parser for normal failing `dart test` output without aliasing or generic fallback. | Authored fixture and focused extraction tests plus configured-run, summarize, discovery, and built-binary coverage. | `GAORI-REQ-RQEXT-011`, `ADR-0019` |
| PARSE-010 | Done | Add a bounded Experimental `patrol` parser for standard Patrol-owned failure output while leaving project-wrapper signatures to project rules. | Authored fixture and focused extraction tests plus configured-run, summarize, discovery, and built-binary coverage. | `GAORI-REQ-RQEXT-012`, `ADR-0019` |
| PARSE-011 | Done | Synchronize implemented requirements, accepted decisions, support and operator documentation, then close the implementation with the full repository gate. | `make test`, documented built-binary smokes, and `git diff --check`; requirements-to-test coverage must include every newly completed requirement. | `GAORI-REQ-RQCLI-015`, `GAORI-REQ-RQEXT-010` to `GAORI-REQ-RQEXT-012`, `ADR-0019` |

### Validation remediation

- 2026-08-23, PARSE-009 owner: corrected Dart failure-span isolation so a failing entry stops before the next package:test progress entry instead of absorbing a later failure or summary. The focused extraction regression and `git diff --check` passed against the audited `3b9c6cf6` baseline, and Mulgae run `r_01a02f0b-4b24-7485-b461-24117ba9c0f2` completed all six required roles with committed publication and zero findings. The correction is committed separately under PARSE-009; no hardening deferral applies.
- 2026-08-23, PARSE-010 owner: corrected Patrol infrastructure fallback so assertion-free output retains only the last terminal task diagnostic instead of surfacing every earlier build or execution diagnostic. The focused extraction regression and `git diff --check` passed after PARSE-009 remediation commit `e8f20ce`, and Mulgae run `r_01a02f10-f64c-7111-a0ce-4ce0305a7b94` completed all six required roles with committed publication and zero findings. The correction is committed separately under PARSE-010; no hardening deferral applies.

### Validation record

- 2026-08-23: cold validation of GEPIC converged at audited snapshot `2c08445882bc8c24be9bd033a5b62a4f477fd697`. The PARSE-009 correction is commit `e8f20ce`; the PARSE-010 correction is commit `2c08445`. Complete `internal/extract` tests, focused parser-support and requirements traceability tests, built-binary catalog/list and Dart/Patrol detect/summarize smokes, `git diff --check`, and the Gaori-wrapped full `make test` gate all passed; the full-gate status is `.gaori/runs/standalone/20260823T144648/adhoc-20260823t144648.status.json`. Whole-epic Mulgae run `r_01a02f18-e131-7a96-b243-c59a2195e0f3` completed all six required roles with complete coverage, passing CI, committed publication, and zero findings. `QUALI-001`, `QUALI-002`, `AWAIT-005`, and Sudal consumer adoption remain separately owned, deferred, and non-blocking. This validation is local only; it does not claim push, release, installation, or runtime activation.

## AQADP: Aquarium qualification and downstream adoption

Status: Deferred

Detailed SOT: [AQADP dossier](../todo/TODO-AQADP.md)

This tracking epic keeps the non-blocking follow-ups from the Aquarium parser handoff visible after `GEPIC` completion. It does not reopen `GEPIC`, authorize Aquarium or Sudal repository changes, or make qualification or consumer adoption a Gaori implementation gate. Activate each task only when its owner and activation conditions are satisfied; the dossier owns current cross-task guidance and the durable [handoff](../handoffs/aquarium-test-framework-parser.md) owns the integration contract.

| Task ID | Status | Goal | Activation and verification | Owner |
|---|---|---|---|---|
| QUALI-001 | Deferred | Refresh observations for existing canonical runner output families without turning runner versions into parser gates. | Activate when representative real failing runs are available; record exact commands and non-sensitive provenance, keep raw logs local and untracked, and verify bounded derived expectations. | Gaori team |
| QUALI-002 | Deferred | Qualify real failing `dart test` and Patrol output before any separate parser-maturity decision. | Activate when representative real failing runs are available; verify expected file, line, test, message, and extractor status, keep raw logs local and untracked, and require a separate explicit decision for promotion. | Gaori team |
| CONSUMER-SUDAL-001 | Deferred | Adopt an independently verified exact Gaori build in Sudal App under the Aquarium parser mapping contract. | Activate only with Sudal App authorization after exact commit and binary verification; migrate only Patrol-owned E2E output to `patrol`, keep other Flutter output on `flutter-test`, migrate affected exact-parser rules together, and revalidate real commands. | Sudal App team |

## SAFEY: Safety and filtering

| Task ID | Status | Goal | Reference |
|---|---|---|---|
| SAFEY-001 | Done | Implement redaction pipeline for summaries, excerpts, status files, and console-safe output, with raw-log handling warnings clearly marked. | `GAORI-REQ-RQSEC-001`, `GAORI-REQ-RQSEC-002`, `ADR-0003` |
| SAFEY-002 | Done | Implement noise filtering for summaries without altering raw logs. | `GAORI-REQ-RQCFG-004`, `GAORI-REQ-RQSEC-005` |
| SAFEY-003 | Done | Add RE2-based regex validation plus bounds for regex input size, extracted block size, excerpt size, summary size, and overmatch diagnostics. | `GAORI-REQ-RQSEC-003`, `GAORI-REQ-RQSEC-004`, `GAORI-REQ-RQRUL-006`, `ADR-0007` |
| SAFEY-004 | Done | Add opt-in `config check --sample <raw-log>` redaction effectiveness measurement that reports per-pattern match and replaced-byte counts from one ordered pass, never emits matched text, lines, or pattern definitions, and fails closed above the 256 KiB input bound. | `GAORI-REQ-RQSEC-006`, `GAORI-REQ-RQCFG-007`, `GAORI-REQ-RQCLI-010`, `ADR-0003`, `ADR-0015` |

## CLIUX: Direct artifact commands

| Task ID | Status | Goal | Reference |
|---|---|---|---|
| CLIUX-001 | Done | Implement `summarize <raw-log>` so existing logs can be converted into Gaori summary and status artifacts without rerunning the command. | `GAORI-REQ-RQCLI-004`, `GAORI-REQ-RQART-003` to `GAORI-REQ-RQART-006` |
| CLIUX-002 | Done | Implement deterministic excerpt retrieval with `excerpt --summary <summary-path> <failure-id>`. | `GAORI-REQ-RQCLI-005`, `ADR-0002` |
| CLIUX-003 | Done | Allow existing-log summarization to select one implemented parser explicitly while preserving generic default behavior and fail-closed validation. | `GAORI-REQ-RQCLI-004`, `GAORI-REQ-RQEXT-002`, `GAORI-REQ-RQSEC-003` |
| CLIUX-004 | Done | Provide successful built-in help across the complete command hierarchy while preserving fail-closed invalid input and ad-hoc child argv. | `GAORI-REQ-RQCLI-008` |
| CLIUX-005 | Done | Make console JSON artifact paths and extractor status self-describing while retaining the existing compatibility fields. | `GAORI-REQ-RQCLI-009`, `GAORI-REQ-RQWAT-002` |
| CLIUX-006 | Done | Add a read-only config and stored-rule preflight with deterministic safe metadata and no runtime artifacts. | `GAORI-REQ-RQCLI-010`, `GAORI-REQ-RQCFG-007` |
| CLIUX-007 | Done | Accept global options throughout the Gaori portion of argv without changing command-option values or child argv after `--`. | `GAORI-REQ-RQCLI-011` |
| CLIUX-008 | Done | Add read-only `runs list` so completed standalone evidence is discoverable through the CLI instead of a shell listing, reusing the cleanup completeness selector and surfacing only redacted status fields. | `GAORI-REQ-RQCLI-013`, `GAORI-REQ-RQCLE-003`, `GAORI-REQ-RQHAR-001`, `ADR-0010` |

## RULES: Rule management

| Task ID | Status | Goal | Reference |
|---|---|---|---|
| RULES-001 | Done | Implement rule storage, list/search/show, disabled-rule handling, deletion reason, and project-local rule loading. | `GAORI-REQ-RQRUL-001`, `GAORI-REQ-RQRUL-002`, `GAORI-REQ-RQRUL-004` |
| RULES-002 | Done | Implement create/update validation with provenance requirements, RE2-safe matching config, and capture group diagnostics. | `GAORI-REQ-RQRUL-003`, `GAORI-REQ-RQRUL-006`, `ADR-0007` |
| RULES-003 | Done | Implement rule test and rule propose from raw-log span, including run-local proposed rule separation. | `GAORI-REQ-RQRUL-005`, `GAORI-REQ-RQRUL-007`, `GAORI-REQ-RQDOC-003` |
| RULES-004 | Done | Propose a local rule candidate from one status-bound summary failure with matching-artifact validation, checksum-stream-bound span capture, and preserved provenance. | `GAORI-REQ-RQRUL-003`, `GAORI-REQ-RQRUL-009`, `GAORI-REQ-RQSEC-004` |
| RULES-005 | Done | Make local rule proposals discoverable through `rules proposals` and `rules show --proposal <name>` without adding automatic promotion or letting a proposal participate in extraction. | `GAORI-REQ-RQRUL-001`, `GAORI-REQ-RQRUL-007`, `GAORI-REQ-RQRUL-010` |

## DOCUM: Documentation and release readiness

| Task ID | Status | Goal | Reference |
|---|---|---|---|
| DOCUM-001 | Done | Create initial docs for requirements, architecture, user interface, ADRs, roadmap, todo, and implementation notes. | `GAORI-REQ-RQDOC-001` |
| DOCUM-002 | Done | Add real CLI examples, config examples, and artifact examples after first runnable implementation. | `GAORI-REQ-RQDOC-002` |
| DOCUM-003 | Done | Add release-readiness checklist, fixture evidence expectations, and v0.1 packaging notes before tagging. | `GAORI-REQ-RQDOC-004` |
| DOCUM-004 | Done | Separate parser-label availability from support maturity, publish one support-tier matrix, and record the two Experimental parsers' promotion criteria. | `GAORI-REQ-RQEXT-009`, `ADR-0017` |

## HARDE: Post-baseline hardening and contract closure

These tasks were implemented as separate, reviewable units in numerical order. A task moved to `Done` only after its focused verification and the existing affected test suites passed. `HARDE-007` was the final end-to-end hardening gate.

| Task ID | Status | Goal | Verification | Reference |
|---|---|---|---|---|
| HARDE-001 | Done | Enforce fail-closed artifact containment for run IDs, configured command IDs, rule IDs, and excerpt references; reject absolute paths, traversal, cross-run access, and symlink escape. | Add traversal and symlink tests, then pass focused artifact/config/rules/CLI tests. | `GAORI-REQ-RQHAR-001`, `GAORI-REQ-RQCFG-006`, `GAORI-REQ-RQART-001`, `GAORI-REQ-RQSEC-003` |
| HARDE-002 | Done | Make command execution interruption-safe by preparing raw evidence before execution, handling and forwarding termination signals, and preserving partial raw/status artifacts with an explicit non-pass result. | Exercise a built binary with SIGINT and SIGTERM, verify partial evidence and status, then pass runner/CLI/E2E tests. | `GAORI-REQ-RQHAR-002`, `GAORI-REQ-RQRUN-003`, `GAORI-REQ-RQRUN-005`, `GAORI-REQ-RQRUN-006` |
| HARDE-003 | Done | Prevent standalone artifact overwrite by allocating collision-free run directories for repeated configured, ad-hoc, and summarize operations. | Run equivalent commands repeatedly within one timestamp interval, verify distinct paths and checksums, then pass artifact/CLI/E2E tests. | `GAORI-REQ-RQHAR-003`, `GAORI-REQ-RQART-002`, `GAORI-REQ-RQART-007`, `ADR-0003` |
| HARDE-004 | Done | Complete the redaction boundary for surfaced summary, status, excerpt, and console-safe metadata while leaving original raw logs and literal artifact references unchanged. | Test secrets in argv, identifiers, tags, evidence-origin paths, failures, and warnings; verify redacted surface fields, unchanged raw evidence, usable artifact references, and final status hashes, then pass safety/CLI/E2E tests. | `GAORI-REQ-RQHAR-004`, `GAORI-REQ-RQCFG-005`, `GAORI-REQ-RQSEC-001`, `GAORI-REQ-RQSEC-002`, `ADR-0003` |
| HARDE-005 | Done | Resolve and implement the specialized-parser miss and internal-error artifact contracts without allowing extraction behavior to override command truth. | Add contract tests for all extractor states and retained run states, then pass extract/CLI/guardrail tests. | `GAORI-REQ-RQHAR-005`, `GAORI-REQ-RQEXT-005` to `GAORI-REQ-RQEXT-007`, `GAORI-REQ-RQSEC-005`, `ADR-0002` |
| HARDE-006 | Done | Synchronize executable CLI behavior and durable documentation, including `--verbose`, `--no-color`, self-contained rule examples, Markdown output, version/toolchain resolver guidance, and roadmap/todo status wording. | Execute every documented command against a fresh fixture, compare generated output with examples, and pass CLI/toolchain E2E tests plus `git diff --check`. | `GAORI-REQ-RQHAR-006`, `GAORI-REQ-RQCLI-001` to `GAORI-REQ-RQCLI-006`, `GAORI-REQ-RQDOC-001` to `GAORI-REQ-RQDOC-004` |
| HARDE-007 | Done | Run the complete hardening regression and release-readiness gate across standalone and fixed run-scoped layouts, then update hardening statuses only from observed evidence. | Pass `make test`, configured/ad-hoc/summarize/excerpt/rules smokes, path and signal probes, both artifact layouts, install/toolchain checks, and `git diff --check`. | `GAORI-REQ-RQHAR-007`, `GAORI-REQ-RQDOC-004` |

## TAGS: Rule selection metadata

| Task ID | Status | Goal | Reference |
|---|---|---|---|
| TAGS-001 | Done | Replace the single execution grouping label with canonical multi-value tags across schema v2, CLI, rule selection, artifacts, watcher hashes, tests, and documentation. | `GAORI-REQ-RQCLI-003`, `GAORI-REQ-RQCFG-003`, `GAORI-REQ-RQRUL-008`, `GAORI-REQ-RQWAT-002` |

## ADHOC: Dynamic command evidence

| Task ID | Status | Goal | Verification | Reference |
|---|---|---|---|---|
| ADHOC-001 | Done | Allow tagged ad-hoc runs to select an existing parser explicitly without changing configured commands, parser fallback, or command-result authority. | Cover all implemented parsers, misses, exact parser-and-tag rule selection, CLI boundary handling, child argv passthrough, and pre-execution sentinel failures; pass focused CLI/E2E tests and the full test suite. | `GAORI-REQ-RQCLI-007`, `GAORI-REQ-RQEXT-002`, `GAORI-REQ-RQEXT-007`, `GAORI-REQ-RQRUL-008`, `GAORI-REQ-RQSEC-003`, `GAORI-REQ-RQSEC-005` |
| ADHOC-002 | Done | Add an explicit bounded ad-hoc timeout while preserving configured timeout ownership, child argv, and authoritative timeout evidence. | Cover default/explicit values, invalid and configured-run rejection before side effects, child passthrough, and built-binary timeout artifacts; pass the full test suite. | `GAORI-REQ-RQCLI-012`, `GAORI-REQ-RQRUN-007` |

## RELRV: v0.1.4 release-readiness follow-up

Completed release-readiness findings are retained here; remaining small actionable findings stay in the [deferred-feedback index](../deferred-feedback/README.md). A completed item records its development gate only and does not claim release, tag, or final review acceptance.

| Task ID | Status | Goal | Verification | Reference |
|---|---|---|---|---|
| RELRV-001 | Done | Process oversized runtime and summarize logs through a bounded complete-line tail without converting passing commands into internal errors, while preserving full raw evidence and absolute spans. | Cover boundary handling, runtime rules, specialized parsers, passing/failing/summarize artifacts, command exits, hashes, and excerpts; pass the full release-style test suite. | `GAORI-REQ-RQEXT-003`, `GAORI-REQ-RQEXT-005`, `GAORI-REQ-RQEXT-007`, `GAORI-REQ-RQSEC-004`, `ADR-0002`, `ADR-0007` |
| RELRV-002 | Done | Bound surfaced failure and warning records so noisy logs still produce compact terminal summary/status artifacts without changing authoritative command results. | Cover 50-record boundaries, actual JSON/Markdown byte budgets, redaction/noise ordering, truncation fields, noisy passing/failing exits, hashes, and retained excerpts; pass the full release-style test suite. | `GAORI-REQ-RQART-003` to `GAORI-REQ-RQART-006`, `GAORI-REQ-RQEXT-005`, `GAORI-REQ-RQEXT-007`, `GAORI-REQ-RQSEC-004`, `GAORI-REQ-RQWAT-001`, `ADR-0002`, `ADR-0003` |
| RELRV-003 | Done | Accept Playwright failure headers with or without trailing padding while preserving file, line, and test-name capture. | Cover padded and unpadded fixture headers with distinct capture values; pass focused parser tests, the unit gate, and the full Go test suite. | `GAORI-REQ-RQEXT-002`, `GAORI-REQ-RQEXT-004`, `GAORI-REQ-RQSEC-005` |
| RELRV-004 | Done | Parse Pytest failure detail blocks to capture file, line, and test name without duplicating the short-summary entry, while preserving summary-only extraction. | Cover realistic, multiple, summary-only, and bounded detail-block output; pass focused parser, configured-run integration, binary E2E, Gaori gate, and full Go tests. | `GAORI-REQ-RQEXT-002`, `GAORI-REQ-RQEXT-004`, `GAORI-REQ-RQSEC-004`, `GAORI-REQ-RQSEC-005` |
| RELRV-005 | Done | Bound config, stored/imported rule, and `rules propose` raw-log inputs before decoding or whole-file processing. | Cover the exact 256 KiB boundary and oversized failure for every entry point, config exit `2`, absence of command/output side effects, and the unchanged rule-test fixture contract; pass the full release-style test suite. | `GAORI-REQ-RQSEC-003`, `GAORI-REQ-RQSEC-004`, `GAORI-REQ-RQRUL-001`, `GAORI-REQ-RQRUL-007`, `ADR-0007` |
| RELRV-006 | Done | Fail closed on raw-log writer errors across normal, timeout, and interrupted command completion, and reject invalid regex in unvalidated in-memory rules without panicking. | Inject partial raw-log writes for normal, timeout, and SIGTERM paths; verify CLI artifact exit `3` leaves no summary/status hash; cover every rule regex field; pass focused runner/extractor/CLI tests and the full release-style test suite. | `GAORI-REQ-RQRUN-005`, `GAORI-REQ-RQRUN-006`, `GAORI-REQ-RQRUL-006`, `GAORI-REQ-RQSEC-003`, `GAORI-REQ-RQWAT-001`, `GAORI-REQ-RQHAR-002`, `ADR-0007` |
| RELRV-007 | Done | Make the fixture-backed Vitest rule example tolerate the leading whitespace in its cited failure header. | Execute the exact documented YAML against `vitest.raw.log` with expected span `6:15` in a built-binary E2E test, then pass the unit, integration, and E2E gates. | `GAORI-REQ-RQRUL-005`, `GAORI-REQ-RQDOC-003` |
| RELRV-008 | Done | Synchronize the architecture Summary and Status JSON contract examples with every field emitted by a fresh run. | Pass `TestArchitectureJSONContractExamplesMatchFreshRunArtifacts` to compare both top-level field sets, then pass documentation sanity checks. | `GAORI-REQ-RQART-003`, `GAORI-REQ-RQART-005`, `GAORI-REQ-RQWAT-001`, `GAORI-REQ-RQDOC-001`, `ADR-0005` |
| RELRV-009 | Done | Correct the recorded project root and require every traceability-matrix `Test*` citation to resolve to a repository Go test, with explicit non-test evidence exceptions. | Cover runnable-test discovery, excluded files, malformed test sources, unresolved citations, unapproved non-test rows, and stale or orphaned exceptions; then pass the E2E and full release-style test suites. | `GAORI-REQ-RQDOC-001`, `GAORI-REQ-RQDOC-004`, `GAORI-REQ-RQHAR-007` |

## BRAND: v0.1.6 identity migration

| Task ID | Status | Goal | Verification | Reference |
|---|---|---|---|---|
| BRAND-001 | Done | Rename the module, binary, local state, toolchain resolver, environment contract, source identifiers, tests, and documentation to Gaori without compatibility aliases. | Verify the built binary and module identity, execute focused install/toolchain/path/documentation tests, reject pre-v0.1.6 default discovery, find no previous identity in tracked source, and pass the full release-style suite. | `GAORI-REQ-RQCLI-001`, `GAORI-REQ-RQCFG-001`, `GAORI-REQ-RQART-001`, `GAORI-REQ-RQRUL-002`, `GAORI-REQ-RQDOC-001` |

## CLEAN: Standalone evidence retention

| Task ID | Status | Goal | Verification | Reference |
|---|---|---|---|---|
| CLEAN-001 | Done | Add explicit, fail-closed cleanup of completed `.gaori/runs/standalone/` evidence selected by positive whole-day age or `--all`, with dry-run and deterministic result counts. | Cover selector validation, timestamp selection, incomplete-entry preservation, containment, symlink rejection, human/JSON output, documentation examples, and the full repository gate. | `GAORI-REQ-RQCLE-001` to `GAORI-REQ-RQCLE-005`, `ADR-0010` |

## PORTA: Portable project configuration

| Task ID | Status | Goal | Verification | Reference |
|---|---|---|---|---|
| PORTA-001 | Done | Define a shared Git policy for portable `.gaori/tester.yaml` and reviewed active rules while keeping toolchain metadata, proposals, and run evidence local. | Verify the documented ignore pattern in a disposable Git repository, review synchronized user and agent guidance, and pass `git diff --check`. | `GAORI-REQ-RQCFG-001`, `GAORI-REQ-RQRUL-002`, `ADR-0011` |

## MCP: Session-local asynchronous execution

| Task ID | Status | Goal | Verification | Reference |
|---|---|---|---|---|
| MCP-001 | Done | Define the approved session-local MCP boundary without changing final artifact or watcher contracts. | Review authoritative requirements and ADR consistency; pass `git diff --check`. | `GAORI-REQ-RQMCP-001` to `GAORI-REQ-RQMCP-006`, `ADR-0012` |
| MCP-002 | Done | Make execution context-aware and report lifecycle transitions while preserving CLI behavior. | Focused runner and CLI timeout, interruption, and artifact tests. | `GAORI-REQ-RQMCP-002`, `GAORI-REQ-RQMCP-004` |
| MCP-003 | Done | Add the asynchronous STDIO MCP server and its six bounded tools. | Lifecycle concurrency, MCP protocol, schema, and CLI integration tests. | `GAORI-REQ-RQMCP-001` to `GAORI-REQ-RQMCP-006` |
| MCP-004 | Done | Synchronize user documentation and the source-distributed `use-gaori` skill. | Documentation readback, stale-contract search, link checks, and `git diff --check`. | `GAORI-REQ-RQMCP-001` to `GAORI-REQ-RQMCP-006`, `ADR-0012` |
| MCP-005 | Done | Harden the built-binary MCP lifecycle and complete requirement traceability. | Full unit, integration, E2E, repository, and diff gates. | `GAORI-REQ-RQMCP-001` to `GAORI-REQ-RQMCP-006` |
| MCP-006 | Done | Add a read-only `list_runs` tool so an attached client can discover completed standalone evidence and reconcile after a disconnect without a durable ledger. | MCP schema and selector-parity integration tests, bounded fail-closed listing tests, built-binary protocol coverage, and the documentation/skill contract test. | `GAORI-REQ-RQMCP-007`, `GAORI-REQ-RQCLI-013`, `ADR-0005`, `ADR-0012`, `ADR-0016` |

## AWAIT: Token-efficient terminal waiting

`AWAIT-001` through `AWAIT-004` deliver the approved terminal-await runtime contract, and `AWAIT-006` delivers the source-distributed [long-running await guidance](../long-running-await-guidance.md). The separately owned `AWAIT-007` downstream follow-up and the independent `AWAIT-005` standards migration remain deferred.

| Task ID | Status | Goal | Verification | Reference |
|---|---|---|---|---|
| AWAIT-001 | Done | Add an event-driven terminal waiter over each session-local invocation's immutable completion event without changing execution, cancellation, persistence, or artifact ownership. | Cover normal completion, the already-finished fast path, handler-context cancellation, a later successful await of the same invocation, and multiple concurrent waiters with focused manager tests. | `GAORI-REQ-RQMCP-002`, `GAORI-REQ-RQMCP-006`, `GAORI-REQ-RQMCP-008`, `ADR-0012`, `ADR-0018` |
| AWAIT-002 | Done | Expose read-only, idempotent `await_run` with an `invocation_id`-only schema and synchronize every current user, integration, architecture, and agent-skill description in the same interface change. | Pass MCP tool/schema tests, manager and CLI integration tests, documentation/skill contract tests, current-surface stale-text searches, and `git diff --check`. | `GAORI-REQ-RQMCP-003`, `GAORI-REQ-RQMCP-005`, `GAORI-REQ-RQMCP-008`, `ADR-0018` |
| AWAIT-003 | Done | Harden terminal awaiting across authoritative command results and the existing cancellation and shutdown boundaries. | Use built-binary MCP coverage for passed, failed, timed-out, and killed results; explicit `cancel_run`; server shutdown; cancelled or host-timed-out await followed by reconciliation; concurrent waiters; and bounded redacted errors. | `GAORI-REQ-RQMCP-004`, `GAORI-REQ-RQMCP-005`, `GAORI-REQ-RQMCP-008`, `ADR-0012`, `ADR-0018` |
| AWAIT-004 | Done | Complete traceability and run the full development gate before promoting AWAIT documentation and roadmap status. | Map `GAORI-REQ-RQMCP-008` only to existing named tests, pass `make test` and `git diff --check`, then update current-status headers and roadmap state from observed evidence. | `GAORI-REQ-RQMCP-008`, `GAORI-REQ-RQDOC-001`, `ADR-0018` |
| AWAIT-005 | Deferred | Adopt stable standard MCP Tasks as the preferred lifecycle while retaining the Gaori-specific start/get/wait/await/cancel tools for one release; leave their removal to a separate decision. | Activate only after Tasks leaves experimental status, a stable Go SDK supports its complete server lifecycle, and documented Codex E2E proves deferred result delivery without repeated model-driven polling; then pass lifecycle parity, compatibility, cancellation, evidence-safety, documentation, and full repository gates. | `GAORI-REQ-RQMCP-006`, `ADR-0012`, `ADR-0018` |
| AWAIT-006 | Done | Strengthen `use-gaori` to prefer one terminal await and one host-native pending or deferred handle for long-running MCP commands, without liveness-only polling or repeated starts. | Add focused skill-contract assertions for start-once identity, same-handle waits of up to five minutes, terminal-await preference, observer retry, and the unchanged 50-second `wait_run` boundary; pass the focused documentation test and `git diff --check`. | `GAORI-REQ-RQDOC-005`, `GAORI-REQ-RQMCP-008`, `ADR-0018` |
| AWAIT-007 | Deferred | Align Aquarium's Gaori orchestration guidance with the verified `AWAIT-006` policy under Aquarium ownership. | Activate only after the exact `AWAIT-006` commit appears in a verified stable `v0.1.x` tag and Aquarium separately authorizes the change; synchronize its minimum version if required and pass its focused inspector and validation gates. | [Long-running await guidance](../long-running-await-guidance.md#await-007-deferred-aquarium-adoption) |

## RSTAT: Run status and timing insights

Status: Done

Canonical Outcomes: [RQINS specifications](../specs/README.md#rqins-run-status-and-timing-insights), [ADR-0020](../architecture-decision-records/README.md#adr-0020-artifact-derived-executable-calculations-power-run-status-insights), [architecture](../architecture/README.md#data-flow-derive-historical-command-insights), [user interface](../user-interface.md#historical-statistics-and-estimates), [integration contract](../integration-guide.md#supported-capability-matrix), [`use-gaori-status`](../../skills/use-gaori-status/SKILL.md)

The completed epic derives deterministic read-only statistics and estimates
from validated retained evidence, exposes them through CLI and session-local
MCP surfaces, and provides a calculation-free status skill. Specifications,
accepted ADR-0020, executable tests, architecture, interface documentation, and
the source skill own the durable contract.

| Task ID | Status | Goal | Verification | Reference |
|---|---|---|---|---|
| RSTAT-001 | Done | Capture best-effort execution-time Git revision and dirty state in command summaries, then build one safe artifact-backed statistics engine for configured commands, including exact revision and dirty-policy selection, status-separated distributions, recent change, elapsed-position and conditional-remaining calculations, and bounded recurring-failure diagnostics without opening raw logs or creating a durable ledger. | Focused provenance availability, summarize omission, formula, ordering, post-filter sample-bound, checksum, metadata, containment, symlink, malformed-evidence, cleanup, legacy-artifact, and no-raw-log tests. | `GAORI-REQ-RQINS-001` to `GAORI-REQ-RQINS-003`, `GAORI-REQ-RQINS-007`, `ADR-0020` |
| RSTAT-002 | Done | Expose `gaori runs stats` and caller-elapsed `gaori runs estimate`, including optional exact Git revision and dirty-state selectors, through deterministic human and versioned JSON contracts backed only by the shared calculation engine. | Focused CLI and integration tests plus built-binary success, clean-only default, include-dirty, missing-provenance, no-match, invalid-selector, insufficient-sample, unsafe-evidence, and no-side-effect coverage. | `GAORI-REQ-RQINS-002` to `GAORI-REQ-RQINS-004`, `GAORI-REQ-RQINS-007`, `ADR-0020` |
| RSTAT-003 | Done | Expose read-only MCP `get_command_stats` and session-local `estimate_run` with the same Git selectors while preserving invocation revision, waiter, cancellation, output-bound, and non-recovery contracts. | MCP manager, selector parity, schema, lifecycle, concurrency, bounded-error, output-directory rejection, disconnected-ID, and built-binary protocol coverage. | `GAORI-REQ-RQINS-001` to `GAORI-REQ-RQINS-005`, `GAORI-REQ-RQINS-007`, `GAORI-REQ-RQMCP-003` to `GAORI-REQ-RQMCP-006`, `ADR-0020` |
| RSTAT-004 | Done | Add the independently installable automatic `use-gaori-status` read-only skill, synchronize implemented user and integration documentation, complete requirement traceability, and close the epic with the full repository gate. | Skill validation and realistic read-only forward checks, documentation/tool parity tests, named requirement-to-test mappings, `make test`, and `git diff --check`. | `GAORI-REQ-RQINS-006`, `GAORI-REQ-RQDOC-001`, `ADR-0020` |
