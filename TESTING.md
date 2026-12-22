# Testing

## Contract

Gaori is enrolled in `aquarium-test-contract/v1` with the `make` profile. The root `Makefile` is the executable testing authority. This document records its stage mapping, environment boundaries, diagnostics, and approved legacy waiver. For contributor test-pyramid placement rules, minimal isolation seams, and observed stage benchmarks, see [`docs/implementation-tips/README.md#testing-guidance`](docs/implementation-tips/README.md#testing-guidance).

## Canonical Commands

| Scope | Command |
|---|---|
| Complete gate | `make test` |
| Prepare | `make test-prepare` |
| Unit | `make test-unit` |
| Integration | `make test-int` |
| End to end | `make test-e2e` |
| Separate finite resource campaign (outside `make test`) | `make test-memory` |

`make test` invokes the four stage handlers once, serially, in the order shown above and stops on the first failure. Each stage handler emits one `[test] <stage> complete` line after its checks succeed; a failed stage emits no completion line and prevents all later stages from starting.

## Stage Mapping

| Stage | Checks and suites |
|---|---|
| Prepare | `go fmt ./...`; default and `integration`-tagged `golangci-lint`; default and `integration`-tagged `go vet`; repository documentation, identity, traceability, and test-classification guardrails; `make build` |
| Unit | Race-enabled, uncached tests for the isolated internal packages, including the `internal/cli` files selected by `!integration` |
| Integration | Race-enabled, uncached `internal/cli` component-cooperation tests selected by the `integration` build tag |
| End to end | Uncached, bounded-parallel (`-parallel=4`) tests that build or install Gaori and exercise the public CLI, STDIO MCP interface, Make install targets, or source-distributed toolchain script as black boxes |

`make guardrails` is part of prepare and owns repository-level documentation, identity, traceability, and test-stage classification. Behavioral safety checks remain in the unit, integration, or E2E stage that owns their actual boundary; the complete gate does not execute a behavioral test in more than one stage.

Prepare may rewrite tracked Go source through `go fmt`, a deterministic meaning-preserving formatter. It may create the ignored `bin/gaori` build artifact. It does not start a database, container, network service, or live provider.

## Test Frameworks

| Language and layer | Framework | Manifest and lock evidence | Runner | Waiver |
|---|---|---|---|---|
| Go unit | Standard library `testing` | `go.mod`, `go.sum`, and existing `*_test.go` imports; no Ginkgo v2 or Gomega dependency | `go test -race -count=1` with default build tags | `GAORI-AQTEST-009-001` |
| Go integration | Standard library `testing` | `go.mod`, `go.sum`, and the pre-existing `internal/cli/*_integration_test.go` layer | `go test -race -count=1 -tags=integration ./internal/cli` | `GAORI-AQTEST-009-001` |
| Go E2E harness | Standard library `testing` driving production-equivalent artifacts through public interfaces | Existing `e2e/*_test.go` suite | `go test -count=1 -parallel=4 ./e2e` with repository guardrails excluded by the canonical Make handler | None |

Subsequent tests in the waived unit or integration layer use the standard library framework rather than introducing a competing framework. A newly introduced test layer is not covered by the waiver.

## Gaori Mapping

Gaori compresses evidence only; each wrapped command's exit status remains authoritative.

| Gaori command | Output family | Parser |
|---|---|---|
| `test` | Mixed aggregate | `generic` |
| `test-prepare` | Mixed formatter, linter, vet, guardrail, and build output | `generic` |
| `test-unit` | Go test plus a stage completion marker | `generic` |
| `test-int` | Go test plus a stage completion marker | `generic` |
| `test-e2e` | Go test plus a stage completion marker | `generic` |
| `diff-check` | Git diagnostic | `generic` |

The tracked mapping is `.gaori/tester.yaml`. Parser availability is checked independently with `gaori parsers list`; configuration alone does not prove parser correctness or review acceptance.

## E2E Environment

- **Artifact:** Scenarios lazily compile Gaori once per `test-e2e` process into a package-owned temporary directory removed by `TestMain` after the suite exits (performing zero `gaori` builds during `make guardrails`), while install scenarios build and install Gaori into test-owned temporary `GOBIN` or toolchain roots.
- **Public interfaces:** CLI arguments and exit status, STDIO MCP requests and responses, documented Make install targets, and the source-distributed `scripts/gaori-toolchain` entrypoint.
- **Identity and production refusal:** Every mutable repository, output directory, install root, and toolchain root comes from `testing.T.TempDir`. No external account, tenant, database, namespace, service endpoint, shared volume, or production target is accepted.
- **Setup and readiness:** Tests build or install the artifact, create deterministic local fixtures, and establish subprocess pipes or MCP initialization before assertions.
- **Seed and evidence:** Fixtures contain test-owned non-secret data. Assertions inspect bounded process output and artifacts written below the scenario's temporary root.
- **Teardown:** Passing tests remove all temporary roots with zero residue, and process tests terminate only the child process or process group they created. When a test using an `internal/testkit`-registered fixture (`NewRepoDir` / `PreserveRunsOnFailure`) fails, it preserves regular files under `.gaori/runs/` (skipping symlinks and non-regular files) into `t.ArtifactDir()` when `go test -artifacts` is enabled (detected via `flag.Lookup("test.artifacts")`; pass `-outputdir <temp-dir>` alongside `-artifacts` to keep raw logs outside the repository checkout instead of Go's default `_artifacts/` directory under the `go test` working directory), or into an absolute dedicated `$GAORI_TEST_ARTIFACT_DIR` (defaulting to `<os.TempDir()>/gaori-failed-tests/`) as a per-failure `<UTC-stamp>-<sanitized-test>-<unique>/` subdirectory otherwise. Its compact `t.Logf` summary reports only the preserved destination path, discovered `*.status.json` summary fields (`command_id`, `status`, `exit_code`, `extractor_status`), and `.running.json` presence—never `raw.log` contents. Clean up preserved directories manually after post-mortem inspection: remove only the specific logged subdirectory when `$GAORI_TEST_ARTIFACT_DIR` or `-outputdir` is set, or `rm -rf "${TMPDIR:-/tmp}/gaori-failed-tests"` for the default fallback directory.
- **Credentials and cost:** No credential variables, paid requests, containers, databases, or external sandbox resources are used.

Run `make toolchain-install` explicitly first. Exact execution versions come from
`toolchains.env`; [development toolchains](docs/development-toolchains.md) defines
installation, status, upgrades and invocation. E2E requires the pinned Python;
absence or mismatch fails rather than skips. The resolver requires Python 3.10+
when separately consumed; the memory harness minimum below is a distinct contract.

## Separate memory campaign

`make test-memory` runs `TestBinaryMemoryCampaign` in `e2e/memory`, using the
same standard-library E2E framework and a production binary built by `make build`.
It is deliberately outside the four ordinary stages and does not change their
waiver or completion markers. A Git worktree with a committed `HEAD`, Python 3.9
or newer, and macOS process instrumentation are required; an unsupported host or
unavailable metric fails rather than skips.
Linux resource measurements are not established by this harness.

Since FLOG-012 the target runs a finite complete-log resource smoke for
[ADR-0023](docs/architecture-decision-records/README.md#adr-0023-complete-log-analysis-with-input-proportional-memory):
analysis memory grows with input size, so the smoke gates correctness and
completion within its watchdogs and only observes memory. It applies no memory
threshold and makes no capacity or allocation-efficiency claim. It runs nine fresh
Gaori invocations, one per row and size, at exactly 1, 8 and 32 MiB, with no
medians, pooling or automatic retries:

| Row | Workload | Required result |
|---|---|---|
| Run generic | A real child writes `Error: memory-probe`, then neutral complete lines, and exits `1` | Process `1`, failed/1, one `partial` failure at the start |
| Summarize generic | The same bytes through `summarize --parser generic` | Process `0`, inferred failed/1, one `partial` failure at the start |
| Summarize Vitest | Neutral complete lines followed by the complete `internal/extract/testdata/vitest.raw.log`, through `summarize --parser vitest` | Process `0`, inferred failed/1, one `precise` failure at EOF |

One fresh attached MCP session then runs two overlapping 8 MiB generic runs (one
configured, one ad-hoc) released by a shared barrier, and checks distinct
invocations and raw paths, terminal `await_run` results, bounded raw-free frames
and server shutdown. The exact byte generators, remainder lines, spans, failure
metadata, signature hashes and excerpt digests are pinned in `scripts/test-memory`.
Every row and both MCP runs must retain exactly one failure and zero warnings
without truncation, with the exact raw size and SHA-256, summary checksum, status
hash, signature hash, span and excerpt bytes; summarize rows carry no execution
provenance. The obsolete LOMEM thresholds and trial series are not run.

The metric is Darwin `proc_pid_rusage` v4
`ri_lifetime_max_phys_footprint`, in bytes, from Gaori's PID at `NOTE_EXIT` before
reaping. It covers the entire invocation, including inference/materialization,
and excludes the producer and harness. It is a process-local physical-footprint
high-water metric, not a process-tree RSS sum or total allocation count.

The initial `make build` step has a two-minute timeout. Each row has a 120-second
watchdog that covers the Gaori invocation, artifact verification and temporary
root removal; the MCP session has one 240-second watchdog covering initialize,
both starts and awaits, artifact reconciliation, stdin close, reaping and
temporary root removal. Waits emit a `progress` milestone at least every 10
seconds between `start`, `wait` and `finish` milestones. The complete Go test has
a 30-minute outer timeout; one minute before it, the Go test interrupts the
harness so it stops the measured process, then kills it after a 10-second delay.
A timeout, I/O failure, invalid artifact or missing measurement fails the gate,
including cleanup after an expired watchdog. Peak memory, elapsed seconds and
logical disk bytes are observations. Output records include source commit, dirty
paths, source-manifest/diff/harness/binary/fixture digests, versions and platform.
Keep raw logs and temporary paths local; promote bounded results to
[`docs/implementation-tips/README.md`](docs/implementation-tips/README.md).

Historical applicability: the earlier campaign behind this target (rows E1 and
S1-S7 at 8, 64 and 512 MiB with three trials each and a flat-memory threshold)
qualified the LOMEM bounded-memory candidate only. Its recorded measurements stay
in the implementation notes as history and do not qualify current analysis.

## Language Diagnostics

- Unit and integration tests use Go's race detector on supported platforms and disable result caching with `-count=1`.
- Default and `integration` build-tag configurations both pass lint and vet during prepare.
- The E2E harness runs isolated scenarios with bounded parallelism (`-parallel=4`), while designated install, detached-session lock, and signal-group scenarios remain serial to avoid compilation spikes and scheduler-induced timing jitter.
- Process-level E2E does not use `-race` because that would instrument the Go harness rather than the production-equivalent child artifact.
- Failure-only diagnostic preservation (`internal/testkit`) leaves passing runs completely residue-free and preserves `.gaori/runs/` for `internal/testkit`-registered fixtures only on test failure: into `t.ArtifactDir()` when `go test -artifacts` is set (pair with `-outputdir <temp-dir>` to avoid checkout-local `_artifacts/`), or into a per-failure subdirectory under an absolute dedicated `$GAORI_TEST_ARTIFACT_DIR` (defaulting to `<os.TempDir()>/gaori-failed-tests/`) otherwise, emitting only the preserved path, `status.json` summary fields, and `.running.json` presence in `t.Logf` without dumping `raw.log`.
- The POSIX executable-bit assertion is unsupported on Windows and is the only platform-specific E2E `not applicable` case. Other missing E2E prerequisites fail the stage.

## Legacy Waivers

### GAORI-AQTEST-009-001

- **Rule:** `AQTEST-009`
- **Scope:** The pre-existing Go standard-library `testing` unit and integration layers, including subsequent tests added within those same layers.
- **Pre-existing implementation:** The unit and integration suites were introduced by commit `398bedf` on 2026-06-25, before the first Aquarium test-setup proposal.
- **Equivalence evidence:** The suites provide isolated unit coverage, hermetic component integration with temporary files and local subprocesses, deterministic uncached execution, race detection, failure-path assertions, and the same canonical Make entrypoints required by the contract.
- **Migration risk:** Rewriting the established suite to Ginkgo v2 and Gomega would create a large non-functional diff, obscure test history, and risk changing hundreds of existing assertions without adding a missing behavioral boundary.
- **Residual risk:** Standard-library output lacks Ginkgo's structured suite reporting and Gomega matcher diagnostics. The common stage commands use the `generic` parser because their completion marker makes the output mixed; direct raw Go test output remains compatible with the `go-test` parser.
- **Approval:** Approved by Master.
- **Revalidation triggers:** Changes to the stage mapping or runner commands; the Go framework or major version; waiver scope or layer identity; the integration boundary; isolation or failure semantics; execution-affecting CI, environment, dependency, or lock authority; the Aquarium contract version; or evidence recorded in this waiver.
- **Revalidation review:** Reviewed during `TPYRM-002` and `TPYRM-003`; the waived Go unit and integration layers, their runner commands, framework, scope, and boundaries remain unchanged (`./internal/testkit` was added inside the existing waived unit layer), while the unwaived Go E2E harness adopted lazy once-per-run shared binary compilation and changed its runner flag from `-parallel=1` to `-parallel=4`.

Adding or changing test cases inside the same waived layer does not by itself stale this waiver while its supporting facts remain unchanged.
