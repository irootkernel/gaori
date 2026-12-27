# Gaori Documentation

Status: Current source-tree documentation authority

- Profile: `single-scope`
- Delivery scope: `Gaori`
- Documentation language: English
- Canonical roadmap: [`docs/roadmap/README.md`](roadmap/README.md)

The repository root [README](../README.md) is the public product entrypoint for installation, quick start, common workflows, and direct-user troubleshooting. The `docs/` tree serves maintainers, contributors, integrators, and operators who need durable contracts, design decisions, implementation guidance, delivery state, and operational ownership.

## Canonical role ownership

Each semantic role has one canonical owner in the Gaori delivery scope.

| Role | Canonical owner | Authority |
|---|---|---|
| Specifications | [Specs](specs/README.md) | Required and implemented behavior, durable product contracts, and explicit non-goals |
| Architecture | [Architecture](architecture/README.md) | Current components, boundaries, data flow, schemas, and responsibilities |
| Architecture decision records | [ADRs](architecture-decision-records/README.md) | Accepted, superseded, deprecated, and rejected design decisions with rationale |
| Implementation tips | [Implementation tips](implementation-tips/README.md) | Non-normative contributor, testing, and release-engineering guidance |
| Operations | [Operations](ops/README.md) | Independently operated environment ownership and runbooks; currently records the bounded absence of such a Gaori surface |
| Roadmap | [Roadmap](roadmap/README.md) | Adopted work-unit identity, ordering, dependencies, lifecycle vocabulary, and current status |
| Deferred feedback | [Deferred feedback](deferred-feedback/README.md) | Small actionable findings intentionally postponed from current work |
| Todo | [Todo](todo/README.md) | Future epic-sized candidates and temporary dossiers for active adopted epics |

## Supplementary documents

These documents remain outside the role directories but have one explicit owner and relationship to the canonical roles.

| Document | Owner and relationship |
|---|---|
| [CLI reference](user-interface.md) | Specifications-owned operator interface reference |
| [Parser support matrix](parser-support.md) | Specifications-owned support-tier, evidence, limitation, and promotion contract |
| [Integration guide](integration-guide.md) | Specifications-owned parent-project capability and adoption contract |
| [Requirements-to-test matrix](requirements-test-matrix.md) | Specifications-owned traceability from completed requirements to executable evidence |
| [Development toolchains](development-toolchains.md) | Root Make-owned exact development and release-helper runtimes, provisioning and upgrade commands |
| [Testing contract](../TESTING.md) | Root Make-owned stage mapping, environment safety, diagnostics, Gaori parser mapping, and approved legacy waiver authority |
| [Aquarium parser handoff](handoffs/aquarium-test-framework-parser.md) | Specifications-owned durable cross-project parser and adoption contract |
| [Long-running await guidance](long-running-await-guidance.md) | Implementation-tips-owned source-skill guidance and downstream adoption boundary |
| [Release notes](releases/) | Public release-history supplements owned by the root [changelog](../CHANGELOG.md) |
| [Documentation assets](assets/) | Public and maintainer documentation assets; they own no product or delivery authority |

## Recommended reading paths

For a person running Gaori directly:

1. Read the repository [README](../README.md) and complete its five-minute example.
2. Use the [parser support matrix](parser-support.md) to select a label and review its support tier.
3. Use the [CLI reference](user-interface.md) for options, rule management, exit codes, and tested examples.

For a parent project integrating Gaori:

1. Read the [integration guide](integration-guide.md) for supported capabilities, ownership boundaries, project files, invocation, and rollout.
2. Read the [architecture](architecture/README.md) for schemas, artifact layout, watcher hash, and degraded-evidence behavior.
3. Consult the [ADRs](architecture-decision-records/README.md) before changing Gaori's authority or evidence semantics.

For Gaori maintainers:

1. Follow [AGENTS.md](../AGENTS.md) for repository workflow and verification expectations.
2. Follow the root [testing contract](../TESTING.md), then read the [specifications](specs/README.md) and use the [requirements-to-test matrix](requirements-test-matrix.md) to locate executable evidence.
3. Read the [implementation tips](implementation-tips/README.md) before changing runner, parser, artifact, redaction, rule, or release behavior.
4. Use the [roadmap](roadmap/README.md) for lifecycle state, the [todo index](todo/README.md) for active dossiers and future epic candidates, and [deferred feedback](deferred-feedback/README.md) for small postponed findings.
5. For `GEPIC` and `AQADP`, read the durable [Aquarium parser handoff](handoffs/aquarium-test-framework-parser.md); for active `AQADP`, also read its [dossier](todo/TODO-AQADP.md).
6. For implemented `RSTAT`, read the RQINS [specifications](specs/README.md#rqins-run-status-and-timing-insights), [ADR-0020](architecture-decision-records/README.md#adr-0020-artifact-derived-executable-calculations-power-run-status-insights), and the source-distributed [status skill](../skills/use-gaori-status/SKILL.md).
7. For implemented `AWAIT-006` or deferred `AWAIT-007`, read the [long-running await guidance](long-running-await-guidance.md).
8. Track current unreleased changes in the root [changelog](../CHANGELOG.md) and use the matching document under [release notes](releases/) when publishing a release.
9. For the completed `LOMEM` epic, read the [RQMEM requirements](specs/README.md#rqmem-bounded-memory-log-processing), [ADR-0021](architecture-decision-records/README.md#adr-0021-bound-log-memory-without-changing-evidence-semantics), [bounded pipeline architecture](architecture/README.md#bounded-memory-log-pipeline), and [resource measurements](implementation-tips/README.md#bounded-memory-resource-campaign).

10. For the completed `FLOG` epic, read the [RQLOG requirements](specs/README.md#rqlog-complete-raw-log-analysis), [ADR-0023](architecture-decision-records/README.md#adr-0023-complete-log-analysis-with-input-proportional-memory), [log pipeline architecture](architecture/README.md#bounded-memory-log-pipeline), the [resource smoke contract](../TESTING.md#separate-memory-campaign), and its [resource smoke record](implementation-tips/README.md#complete-log-resource-smoke).
11. For the completed `LIVEM` epic, read accepted [ADR-0024](architecture-decision-records/README.md#adr-0024-live-running-marker-and-attempt-bound-atomic-publication), the [RQLIV requirements](specs/README.md#rqliv-live-running-marker-and-attempt-bound-publication) (`RQLIV-001`–`007`), the [architecture](architecture/README.md), and the [integration guide](integration-guide.md).
12. For the completed `OBSRV` epic, read accepted [ADR-0025](architecture-decision-records/README.md#adr-0025-cli-observation-profile-and-enveloped-read-only-json), the [RQOBS requirements](specs/README.md#rqobs-cli-observation-profile), the [CLI JSON read contract](../skills/use-gaori/references/read-json.md), and the [OBSRV roadmap](roadmap/README.md#obsrv-cli-observation-profile) for the pinned interface revision and delivery sequence.
13. For the completed `CTXRF` epic, read accepted [ADR-0026](architecture-decision-records/README.md#adr-0026-correlation-context-refs-as-opaque-attribution-hints), the [RQCTX requirements](specs/README.md#rqctx-correlation-context-refs), the [architecture](architecture/README.md), the [integration guide](integration-guide.md), the [CLI reference](user-interface.md), and the [CTXRF roadmap](roadmap/README.md#ctxrf-correlation-context-refs).
14. For the completed `TPYRM` epic, read the root [testing contract](../TESTING.md), the promoted [testing guidance and benchmarks](implementation-tips/README.md#testing-guidance), and the [TPYRM roadmap](roadmap/README.md#tpyrm-test-pyramid-testability-seams-and-execution-speed-optimization).
15. For the completed `WFFIX` epic (`v0.2.1` Sync Window 1 P0 defect fixes and repository hygiene), read accepted [ADR-0027](architecture-decision-records/README.md#adr-0027-scoped-excerpt-namespacing-resilient-insights-sampling-and-extended-operator-cleanup), the [requirements](specs/README.md), the [requirements-to-test matrix](requirements-test-matrix.md), and the [WFFIX roadmap](roadmap/README.md#wffix-self-inflicted-workflow-defect-fixes-and-repository-hygiene).

## Current delivery state

The standalone v0.1 baseline and session-local STDIO MCP interface are implemented. The current published release is [v0.1.20](releases/v0.1.20.md); the source tree can be ahead of that release, and release notes record what each published version contains.

`GEPIC` delivered the code-owned JSON parser catalog and Experimental `dart-test` and `patrol` parsers. `RSTAT` delivers artifact-derived CLI and MCP insights plus the calculation-free `use-gaori-status` skill. `SKMOD` keeps both source skills concise, moves conditional guidance into complete reference trees linked from their entrypoints, and retains terminal `await_run` under host waiting requirements without changing Gaori's runtime surface. `AQADP`, `AWAIT-005`, and `AWAIT-007` remain deferred under their roadmap-owned activation conditions.

The completed [LOMEM](roadmap/README.md#lomem-bounded-memory-log-processing) epic delivers bounded-memory capture, import, inference, and materialization without changing the existing extraction window or public contracts. The bounded pipeline and separate macOS arm64 [resource campaign](implementation-tips/README.md#bounded-memory-resource-campaign) are verified; Linux scaling remains unmeasured.

The completed [FLOG](roadmap/README.md#flog-complete-raw-log-analysis) epic removes raw-log analysis limits in the source tree under accepted ADR-0023, using existing parsers and Go regexp with input-proportional analysis memory and replacing the unimplemented bounded-memory proposal on the `idiot` branch. FLOG-009 delivered complete analysis for configured/ad-hoc CLI runs, both MCP start paths and summarize, FLOG-010 for `parsers detect`, and FLOG-011 for rule fixture testing, legacy `rules propose --raw-log` sources and `config check --sample`, where only the legacy proposal's selected span stays limited to 256 KiB. FLOG-012 added integrated cross-surface verification and the finite complete-log resource smoke (now run via `make test-deploy` / `make test-deploy-e2e`, originally `make test-memory`). This records source delivery only, not a release, installation, runtime activation or Master's overall acceptance.

The completed [LIVEM](roadmap/README.md#livem-live-running-marker-and-attempt-bound-publication) epic delivers Gaori's live running marker and attempt-bound publication in source. `LIVEM-001` recorded accepted `ADR-0024` and `RQLIV` requirements, `LIVEM-002` delivered atomic ordered publication and per-execution `attempt_id` outside `status_hash` (`RQLIV-001`, `RQLIV-002`), and `LIVEM-003` delivered the `<command-id>.running.json` marker writer, Unix fixed-slot serialization, R4-07 error-path retention, and synchronized docs/skills (`RQLIV-003`–`007`).

The completed [OBSRV](roadmap/README.md#obsrv-cli-observation-profile) epic carries all nine CLI observation schemas, typed error envelopes, and paged listing in source under [ADR-0025](architecture-decision-records/README.md#adr-0025-cli-observation-profile-and-enveloped-read-only-json). `OBSRV-007` completed requirement traceability, MCP parity regression coverage, and verification on the four-stage development gate, and whole-epic internal integration validation and audit-scoped remediation completed in source (source delivery only, not a release, installation, or runtime activation). On 2026-12-07, Master authorized linear `main` source work based on Gaori `OBSRV-005` at `bc7370b` and Aquarium `EPIC-055` at `368bf071b0e92a323700f53edd1604530a1c0d99`. Stage 1 `v0.1.21` stays pinned to pre-cutover source (`bc7370b`). Stage 2 `v0.2.0` publication follows the Stage 1 Gaori and four-host Aquarium plugin releases, each requiring separate release authorization. (Those untagged intermediate `v0.1.21` and `v0.2.0` release targets were superseded on 2026-12-27 by the consolidated Sync Window 1 `v0.2.1` release trajectory recorded in [CHANGELOG.md](../CHANGELOG.md) and [ADR-0027](architecture-decision-records/README.md#adr-0027-scoped-excerpt-namespacing-resilient-insights-sampling-and-extended-operator-cleanup).) The completed [CTXRF](roadmap/README.md#ctxrf-correlation-context-refs) epic delivers correlation context refs in source under accepted [ADR-0026](architecture-decision-records/README.md#adr-0026-correlation-context-refs-as-opaque-attribution-hints) (`CTXRF-001` and `CTXRF-002`, plus whole-epic internal validation and audit-scoped remediation): `--context-ref`, MCP per-start `context_refs`, CLI-only ambient `AQUARIUM_CONTEXT`, storage in `status.json` and `.running.json` outside `status_hash` and `summary.json`, MCP ambient isolation, `runs list --context-ref` filtering, bounded `run_ref`/`context_refs` surfacing, and `version --json` `"capabilities": ["context_refs"]` (source delivery only, not a release, installation, or runtime activation).

The completed [TPYRM](roadmap/README.md#tpyrm-test-pyramid-testability-seams-and-execution-speed-optimization) epic delivers test-first pyramid rebalancing across unit, integration, and E2E stages, lazy once-per-run E2E binary sharing with bounded parallelization, failure-only diagnostic artifact retention, and measured minimal `nil`-default internal `internal/cli` testability seams (`lookupEnv`, `mcpDrainWait`; `now` omitted after re-measurement). All five member tasks (`TPYRM-001` through `TPYRM-005`), whole-epic validation, and Master-accepted closeout are complete in source—including cold (`74.61s`) and warm (`46.42s`) `make test` benchmarks, self-hosted `./bin/gaori` dogfooding, and durable guidance promoted to [implementation tips](implementation-tips/README.md#testing-guidance) and [`TESTING.md`](../TESTING.md)—without changing any public CLI/MCP contract, Git provenance behavior, exit code, artifact schema, containment boundary, or external binary behavior (source delivery only, not a release, installation, or runtime activation).

The completed [WFFIX](roadmap/README.md#wffix-self-inflicted-workflow-defect-fixes-and-repository-hygiene) epic (`WFFIX-001` through `WFFIX-005`, whole-epic validation, and Master-accepted closeout under accepted [ADR-0027](architecture-decision-records/README.md#adr-0027-scoped-excerpt-namespacing-resilient-insights-sampling-and-extended-operator-cleanup)) delivers Sync Window 1 Phase 1 P0 workflow defect remedies and repository hygiene in source ahead of consolidated release `v0.2.1`: worktree `.omc`/`.gitignore` cleanup (`WFFIX-001`), scoped `--run-id` excerpt namespacing `excerpts/<command-id>-<failure-id>.log` with zero-shim legacy readback (`WFFIX-002`, `GAORI-REQ-RQART-008`), resilient `insights` sampling across foreign commands, `summarize`, clock skew, and single-run JSON corruption (`WFFIX-003`, `GAORI-REQ-RQINS-008`), extended `gaori clean` with `--scope`/`--run-id`/`--include-incomplete`/live-flock protection/nested-symlink removal (`WFFIX-004`, `GAORI-REQ-RQCLE-006`), and integrated cross-workflow E2E verification (`WFFIX-005`), while preserving all 10 MCP tools, nine I4 CLI observation schemas, and leaving `AWAIT-007` deferred under Aquarium ownership (source delivery only, not a release, installation, or runtime activation).

## Roadmap identity and dossier lifecycle

The canonical roadmap path is the namespace. This migration preserves every established semantic workstream, epic, and task identifier and the existing lifecycle vocabulary: `Planned`, `In Progress`, `Blocked`, `Done`, and `Deferred`. It performs no identifier or lifecycle normalization.

Existing IDs such as `PARSE-010`, `QUALI-002`, and `RSTAT-004` remain authoritative. A new suffix within an established semantic prefix uses the greatest suffix ever recorded for that prefix plus one; a number is never reused. A new semantic prefix requires explicit roadmap adoption. Ordering and dependencies come from the roadmap rather than identifier sorting.

The [todo index](todo/README.md) contains no lifecycle status. An adopted active epic links exactly one temporary dossier through `Detailed SOT`; the dossier owns current cross-task delivery guidance while the roadmap alone owns identity and status. Closeout promotes durable content to its canonical owners, removes and deletes the dossier, and replaces `Detailed SOT` with repository-relative `Canonical Outcomes` links. Historical completed work without these lifecycle fields remains grandfathered.

## Source-of-truth order

When authorities disagree, use this order:

1. [Specifications](specs/README.md) and accepted [ADRs](architecture-decision-records/README.md) for intended behavior.
2. Executable behavior and tests for what the current binary actually does; a mismatch with the first level is a defect.
3. [Architecture](architecture/README.md) and the [integration guide](integration-guide.md) for stable consumer contracts.
4. The [CLI reference](user-interface.md) and root [README](../README.md) for operator instructions.
5. The [roadmap](roadmap/README.md), [todo](todo/README.md), [implementation tips](implementation-tips/README.md), and linked dossiers for delivery history, planned detailed contracts, and development context.

Update user-facing and integration documents in the same change whenever executable CLI or artifact behavior changes. Generated documentation, runtime evidence, provider reports, and temporary workflow state are not canonical documentation authorities.

## Documentation checks

Repository-native documentation checks are repository guardrails rather than black-box E2E scenarios:

```bash
make guardrails
make test-e2e
git --no-pager diff --check
```

The Aquarium docs inspector is an additional structural discovery check. It does not replace repository-native tests or prove that documentation matches the implementation.
