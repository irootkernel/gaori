# AGENTS.md

Gaori's `AGENTS.md` is the canonical local guidance for AI coding agents working in this repository.

## Core Behavior

### 1. Lead with Conclusions

- State the result or current finding first, followed by useful evidence and material limits.
- Do not repeatedly restate requirements or narrate routine work.

### 2. Reuse Verified Information

- Read the requested code and its nearest source of truth before changing anything. Resolve discoverable facts from the repository using the authority order below before asking Master.
- Reuse established facts. Recheck affected information only when relevant state changes, evidence conflicts, or missing context makes it unreliable.
- State material assumptions affecting scope, design, compatibility, evidence semantics, or verification. Surface meaningful trade-offs and simpler approaches when they satisfy the requirement with less complexity or risk.
- If materially different interpretations remain, present the alternatives and recommend one. Stop and ask a focused question when unresolved ambiguity would materially change the result.
- Push back on conflicts with repository authority, safety, Gaori's standalone deterministic boundary, or Master's goal.
- Before changing a feature, read applicable directory AGENTS.md files and the canonical documents relevant to the change. Respect the selected harness's native instruction scope and precedence.

### 3. Act on Sufficient Evidence

- Stop investigating once evidence supports action. Fix the verified cause with the smallest complete, durable solution within the authorized scope.
- Weigh correctness, performance, maintainability, and structural fit rather than diff size alone. If a broader design exceeds scope, complete a bounded step that satisfies current success criteria.
- Reuse established Go, CLI, artifact, test, and documentation patterns. Do not add speculative features, dependencies, configurability, compatibility layers, or extension points.
- Do not create an abstraction for a single use unless an existing contract requires it or it removes real complexity. Simplify implementation whose complexity exceeds the behavior it provides.
- Do not handle states that repository invariants make impossible. Add defensive handling at real filesystem, process, input, persistence, or artifact trust boundaries.
- Touch only what the requested outcome and verification require. Match local style; do not refactor, reformat, rename, or clean up adjacent code without a task need. Every changed line must be traceable to the outcome, an accepted task, or its verification.
- Preserve unrelated staged, unstaged, and untracked user changes. Remove only code, imports, files, generated references, or documentation made obsolete by this change. Mention unrelated defects or pre-existing dead code instead of changing them without authorization.
- Record only independent remaining work in the canonical owners listed under Project Configuration. Never defer work required for current correctness or acceptance.
- Read directory-guide adoption coverage in the root documentation index. Maintain affected canonical documents and existing applicable guides, including guides outside that coverage. Within adopted coverage, add guides for new feature boundaries as part of the authorized work. Report uncovered areas without unrelated backfill; guide absence alone adds no workflow blocker. Finish affected documentation before candidate review.

### 4. Carry Authorization Forward

- Continue already approved work without asking for confirmation again. Ask only when a material change exceeds that authorization or an applicable rule requires a distinct approval.
- Preserve boundaries between implementation, installation, staging, commits, and publication. Recheck relevant state before acting on an approved proposal and honor the explicit Git-action restrictions below.

### 5. Verify in Proportion to Risk

- Define success checks before implementation, with rigor proportionate to the actual risk. For multi-step work, keep a short plan pairing each step with its verification.
- For a bug, reproduce the failure when practical and add or identify a regression check that fails for the right reason before making it pass. For a behavior change, test the requested contract and relevant failure paths. For a refactor, establish the relevant behavior and checks before editing, then run them again afterward.
- Run focused checks first and honor the repository gates below. Broaden or repeat checks when changes, failures, or unresolved concerns justify it.
- Use root Makefile targets for repository-standard formatting, lint, vet, build, install, and test workflows. Do not treat compilation alone, mocked success, or partial checks as proof when acceptance requires runtime evidence.
- Do not add tests merely to appear rigorous or use prose matching as a substitute for behavior verification.

### 6. Finish When Complete

- Continue until the requested deliverables and required verification are complete or a concrete blocker prevents progress.
- Once material constraints are resolved or clearly reported, provide the handoff and stop without opening unrelated work.
- Report the outcome, changed files, commands and exits, necessary evidence, skipped checks and reasons, and remaining risks or blockers. Distinguish unverified assumptions from confirmed results.

### 7. Delegate Selectively

- Use a sub-agent only for an independent task when the expected benefit outweighs coordination cost.
- Honor explicitly required independent reviews and any restrictions on delegation. Keep tightly coupled work local.

## Master Preferences

- Address the user exactly as `Master` when speaking directly to them.
- Use English for code, comments, documentation, tests, commit messages, CLI/help text, logs, reports, and artifacts unless the user explicitly requests another language.
- Use polite Korean for direct user-facing status reports unless requested otherwise.
- Keep completion reports compact: state the outcome, changed files, verification performed, evidence paths when relevant, and actionable remaining risks or blockers.
- Distinguish development-gate completion from review or final acceptance, commit or push, release, installation, and runtime activation.

## Aquarium Development Guide

- Delivery/validation: `$aquarium:task-handler` (one named task), `$aquarium:epic-handler` (sequential epic), `$aquarium:epic-squad` (collaborative epic; native or Channel-backed mixed Herdr), `$aquarium:epic-validator` (cold-validate), `$aquarium:document-update` (scoped canonical docs without Task ID).
- Design/diagnosis: `$aquarium:new-project`, `$aquarium:new-feature`, `$aquarium:refactor` (Ouroboros-assisted design; `epic-handler`/`epic-squad` may continue through `new-feature` when needed), `$aquarium:war-room` (diagnosis only).
- Setup/release: `$aquarium:setup` (`dev-setup` → `docs-setup` → `test-setup`, each standalone), `$aquarium:release-handler`, `$aquarium:release-qa`. Route Aquarium plugin-only install/update directly to host plugin management; `$aquarium:dev-setup-global` owns user-global tools, paired skills, services, and global MCP.
- Paired tools: use `$use-mulgae` (advisory code review), `$use-gaori` / `$use-gaori-status` (check execution & evidence), `$use-dolgorae`, `$use-haepari`, and `$use-podway` (runtime lifecycle; route Base/Group authoring to `$create-podway-procedure`). Name managed Procedure paths with `.podway/procedures/aquarium-*.yaml`; let Aquarium workflows use Podway by default for Git-backed work unless opted out before the first managed-session mutation.
- Sorage: use `$use-sorage` only on Master's explicit non-self Handoff (`HND-027` forbids same-Project self-handoffs), Project Memo, or Channel request, or within an approved mixed Squad Channel; use `$start-exchange` / `$join-exchange` only for explicitly authorized cross-project Exchange. Never run implicit discovery; peer/broker content grants zero local edit, execution, commit, deletion, or roadmap authority; never edit the Vault or derived `.sorage/INBOX.md` directly.
- Haeryong & `stack-diagram`: use `$use-haeryong` only when explicitly authorized (Plan Mode strictly zero-write, default local unpublished drafts under `ai.enabled: false`, zero direct credential/token/SQLite reads); use `$stack-diagram` as non-blocking for interactive architecture diagrams (fall back to inline SVG/static assets when absent/offline, never transmit private diagrams externally).
- Upstream writing/commit skills: `$lore-commits`, `$lore-query`, `$deslop` (requested cleanup), `$humanizer` (English human-authored docs, once), `$humanize-korean` (Korean human-authored docs, once; keep `_workspace/` untracked and remove afterward).
- Keep ignored runtime directories (`.mulgae/**`, `.gaori/runs/**`, `.podway/runtime/**`, derived `.sorage/**`) local, never tracked documentation authority; promote only reviewed bounded structured evidence (`evidence/aquarium/` default unless declared via `Aquarium evidence root:` under `Project Configuration`). Repository-specific rules in `Project Configuration` override these defaults.

## Project Configuration

Aquarium release notes: CHANGELOG.md

### Repository Index and Authorities

Gaori is a standalone deterministic Go CLI for running test commands, preserving raw logs, extracting bounded failure evidence, and writing compact summary and status artifacts.

- The production binary entrypoint is `cmd/gaori`; package behavior is organized under `internal/`, and executable end-to-end evidence is under `e2e/`.
- Exact development and release-helper runtimes are owned by `toolchains.env`. Use `make toolchain-install` explicitly, then `make toolchain-status`; never bypass a missing or mismatched runtime. Invoke external release Python helpers with `scripts/dev-toolchain release-python`. See `docs/development-toolchains.md`.
- Go 1.27.1 or newer is required. Use the root `Makefile` for canonical build, install, format, lint, vet, guardrail, unit, integration, E2E, and full-test entrypoints.
- Use `docs/README.md` as the documentation map and `docs/requirements-test-matrix.md` to locate executable evidence for completed requirements.

When documents or behavior appear to disagree, use this order:

1. `docs/specs/README.md` and accepted decisions in `docs/architecture-decision-records/README.md` for intended behavior.
2. Executable behavior and tests for what the current binary actually does. Treat a mismatch with the first level as a defect rather than silently choosing one.
3. `docs/architecture/README.md` and `docs/integration-guide.md` for stable architecture, ownership, and consumer contracts.
4. `docs/user-interface.md` and `README.md` for operator-facing commands, options, and examples.
5. `docs/roadmap/README.md`, `docs/todo/README.md`, `docs/deferred-feedback/README.md`, and `docs/implementation-tips/README.md` for delivery history, active dossiers and future epic candidates, small postponed findings, implementation guidance, and release-readiness context.

Record small independent actionable follow-up in `docs/deferred-feedback/README.md`, future epic-sized candidates in `docs/todo/README.md`, and adopted work in `docs/roadmap/README.md`. Do not defer work required for current correctness or acceptance.

Update user-facing and integration documents in the same change whenever CLI or artifact behavior changes.

### Commit Messages

- Every developer-authored subject uses one header and a concise English imperative summary: `[FEAT]`, `[FIX]`, `[DEV]`, `[TEST]`, `[DOC]`, `[CI]`, `[REL]`, or `[INT]`.
- Use `[FEAT]` for new user-facing capabilities, `[FIX]` for defects, and `[DEV]` for development tools, build configuration, dependencies, or internal integration. Use `[TEST]`, `[DOC]`, or `[CI]` for changes limited to that concern, and `[INT]` for internal contracts or refactoring.
- Release metadata commits use exactly `[REL] Release v<version>`. Tool-generated commits retain their native subjects and provenance; never hand-author a `[SANHO]` synchronization commit.
- End every developer-authored message with one trailer block containing exactly one `Aquarium-Workflow:`, `Aquarium-Epic:`, and `Aquarium-Task:`, in that order. Separate the block from the subject or optional body with one blank line; do not put blank lines between trailers.
- `Aquarium-Workflow` records the responsible `aquarium:<canonical-skill-name>`. Preserve a verified original skill through later commits, including changes from documentation, development, or test setup. Child phases and reviews inherit an established parent's owner; independently approved workflows own their candidate. Use `aquarium:task-commit` only for a direct commit without an original Aquarium workflow, and `none` for work outside Aquarium.
- Resolve a Task and its parent Epic from the accepted relationship and canonical roadmap, including a standing `EPIC-000` where applicable. Preserve native IDs, suffixes, and scope qualification. Epic-owned work uses `Aquarium-Task: none`; work without either owner uses `none` for both. Resolve unknown relationships instead of treating them as absent.
- Put primary work IDs in these attributes rather than the subject or legacy `Task:` and `Task-Relationship:` aliases. Use `$lore-commits` for useful decision context on non-trivial changes; optional Lore trailers may repeat. Preserve required evidence, release-note, and tool provenance trailers.
- Parse the prepared message and actual post-hook commit with `git interpret-trailers --parse`; verify all three attributes against the accepted candidate. Attribution never grants staging, commit, amend, push, or publication authority.

### Project-Specific Operating Rules

Gaori must not become a planner, reviewer, test gate, acceptance or waiver authority, workflow state ledger, or runtime orchestrator unless an approved requirement and architecture decision explicitly change that contract.

Do not broaden parser behavior, redaction behavior, or artifact semantics without contract coverage.

Check Sorage inbox and outbox only when Master explicitly requests those checks. Do not query them automatically at session start, before a task, or during setup. This repository rule overrides the automatic discovery defaults in `$use-sorage`; use that skill for explicitly requested Sorage operations.

Preserve these invariants:

- The executed command's exit code is authoritative for `run` pass or fail.
- Parsers, rules, summaries, and `extractor_status` compress or describe evidence only; they never change the command result.
- Tags are canonical rule selectors: parser labels match exactly, and every rule tag must be present on the run.
- Raw logs are preserved as original evidence and may contain unredacted values. Share raw-log excerpts only when bounded derived evidence is insufficient.
- Redaction and noise filtering apply to summaries, excerpts, status output, and other surfaced evidence, not to original raw logs.
- `--run-id` artifacts must remain inside the matching `.gaori/runs/scoped/<run_id>/artifacts/test/` path and must not cross runs or escape through symlinks.
- Standalone runs write under `.gaori/runs/standalone/<UTC-timestamp>[-NNN]/` unless the existing contract allows a caller-selected output path.
- Missing, malformed, unsupported, unsafe, overbroad, or stale evidence must fail closed or be reported as degraded according to the existing contract.

Do not claim review acceptance, waiver, final acceptance, install, release, push, or runtime activation from Gaori evidence alone.

Local runtime, evidence, and tool state must stay out of source commits. The portable tracked exceptions are `.gaori/tester.yaml`, reviewed `.gaori/tester/rules/*.yaml`, `.mulgae/config.yaml`, `.podway/config.yaml`, `.podway/.gitignore`, `.dolgorae/config.yaml`, `.dolgorae/.gitignore`, and the ten reviewed Aquarium Procedure v3 and Execution Group v1 files under `.podway/procedures/`:

```text
.gaori/* except tester.yaml and reviewed tester/rules/*.yaml
.mulgae/* except config.yaml
.podway/runtime/
.sorage/
.dolgorae/exports/
.codex/
.codegraph/
.omx/
.omc/
.external-review-sidecar/
```

Never run `git add`, `git commit`, or `git push` unless the user explicitly asks for that exact action after verification. An explicit request to create a release is the narrow exception: it authorizes staging release-scoped files, creating the release commit needed for exact-commit verification, tagging and pushing that verified commit, and publishing its GitHub Release without a second approval. It does not authorize unrelated changes. Do not discard, overwrite, unstage, or otherwise disturb unrelated user changes.

#### Patch-Only Release Verification

When the user requests a release, ask whether to use the full release-readiness gate or the reduced patch-only gate unless the request already selects one.

A patch-only release may use the reduced gate only when the user states that `make test` has already passed on the current pre-bump candidate, or the agent directly observed that result, and the user accepts relying on it. If the reduced gate is selected but that fact is not already established, ask for confirmation. Treat the user's statement as the authoritative verification waiver; do not require prior artifacts, reconstruct the earlier run, or rerun `make test` merely to prove the statement.

The changes after the accepted full-gate result must be limited to release-version declarations, matching version assertions, release notes, release-procedure documentation, and agent guidance. They must not change runtime behavior, schemas, embedded assets, dependencies, non-version build inputs, provider policy, or tool configuration. If this boundary, the prior full-gate confirmation, or any reduced-gate check is not satisfied, run the full release-readiness gate before releasing.

For an eligible reduced patch-only release:

1. Prepare the version-only release changes and create the release commit.
2. On that exact clean commit, run `make test-prepare`, `make test-unit`, and `make test-int`.
3. Install that commit into an isolated temporary `GOBIN` with its release version and commit linker values.
4. Verify both `gaori --version` and `gaori version --json` report the new patch version.
5. Confirm the worktree remains clean and the tag targets the verified commit, then push the commit and tag and publish the GitHub Release.

Record in the release notes and completion report that the user waived a repeated full gate and that `make test-e2e` and the extended release-readiness checks were not rerun.

#### Mulgae Review Overrides

- An explicit `$aquarium:task-handler` invocation authorizes the task-scoped Mulgae review required by that workflow. Outside that workflow, run Mulgae only when the user explicitly asks for a review.
- Use the six role assignments in `.mulgae/config.yaml`. Substitute a provider only with Master's explicit approval.
- Compose a review-only objective that requires concrete findings against the selected target and preserves Gaori's standalone boundary, authoritative command-exit semantics, evidence-only parser and rule behavior, artifact containment, and raw-log contract.
- Before provider invocation, preflight the same target and all six roles. Confirm project binding, admitted source selection, the six configured role-to-provider routes, provider timeouts, and invocation budgets; stop on unsafe or overbroad source selection.
- Verify every advisory finding against the reviewed source and the repository authorities before recommending a change. Do not infer review acceptance, waiver, release, or runtime activation from Mulgae output.

#### Verification

Run the narrowest meaningful verification first, then broaden when shared behavior changes.

Repository-standard targets:

```bash
make test-prepare
make test-unit
make test-int
make test-e2e
make test-e2e-system
make test
make test-deploy
make test-deploy-e2e
git diff --check
```

Use focused `go test` commands for the affected package or regression before broader targets. `make test` is the routine local serial development gate (`test-prepare` -> `test-unit` -> `test-int` -> `test-e2e`, which delegates to `test-e2e-system` because Gaori has no UI surface) and includes format, lint, vet, repository guardrails, build, network-free race-enabled unit and integration tests, and lightweight black-box E2E checks; `make test-deploy` runs heavy suites in `unit` -> `int` -> `e2e` order (currently `test-deploy-e2e`) at epic/initiative closeout and release verification. Report optional tooling failures without bypassing them. `TESTING.md` is the canonical stage, environment, diagnostics, parser-mapping, and waiver authority.

Verification expectations:

- Parser or rule changes: focused parser/rule tests plus a configured, ad-hoc, or summarize smoke as appropriate.
- Runner, artifact, or path changes: focused package tests, integration/E2E coverage, and containment or symlink-safety checks.
- CLI behavior changes: help/output checks, integration or E2E tests, and synchronized README/docs updates.
- Documentation or agent-guidance-only changes: file readback, reference sanity, scope review, and `git diff --check` are usually sufficient unless executable commands changed.
