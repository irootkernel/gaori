# Development toolchains

The root `toolchains.env` owns exact execution versions. `go.mod` separately owns
minimum Go support and module requirements; `go.sum` verifies module integrity.
Neither is an execution-version pin. Python scripts currently use only the
standard library, so no Python dependency lock is needed. Rust, TypeScript and
Ruby are not development runtime dependencies of this repository.

## Prepare and inspect

```sh
make toolchain-install
make toolchain-status
make toolchain-check
make help
```

The installer requires bootstrap `go` and `uv` on PATH and reports their versions
and paths. They are used only for explicit provisioning. Go's exact toolchain
selection provisions the requested SDK; Python uses uv-managed CPython with
`--no-bin --no-registry` and the pinned upstream download metadata. The linter is
built with the pinned Go SDK. Setup may access the network. It never changes
user-global defaults, installs the Gaori product, or runs tests.

Installations live in ignored `.toolchains/`, separately by tool and version.
`GAORI_DEV_TOOLCHAINS_DIR` can select another absolute store. Old versions remain
available after a pin change. Missing, invalid, or mismatched installations fail
closed: ordinary commands never install or fall back to system executables.
Status reports the declaration source, required and actual versions, and selected
and resolved executable paths. This is an execution-version contract, not a
claim of identical distribution builds or hermetic OS/C-compiler dependencies.

Management commands target macOS and Linux; native Windows management is not
provided. Linux execution requires its own verification. Memory instrumentation
remains macOS-only. The standalone compiled product remains independent of these
repository development tools.

## Work and invoke helpers

```sh
make build
make test
make test-deploy
scripts/dev-toolchain exec -- go version
scripts/dev-toolchain python scripts/gaori-toolchain --toolchain-status
scripts/dev-toolchain release-python /absolute/path/to/inspect_release_notes.py --help
```

Use `release-python` for Aquarium release-handler and release-QA Python helpers,
including publication-state inspection and confirmation management. Do not edit
installed plugins. These commands do not authorize publication. Development and
release Python have independent pins; identical versions share one installation.

All Make recipes and E2E builds use the common launcher. Go subprocesses inherit
`GOTOOLCHAIN=local` and the selected Go directory on PATH. Python fixture producers
reuse `sys.executable`. The memory harness and resolver use pinned Python.
Source-checkout Python scripts reject a mismatched ambient interpreter; invoke
through the launcher to select the installation. A separately copied resolver
retains its standalone Python 3.10+ consumer contract and does not adopt this
repository's development environment.

Optional `GO`, `PYTHON`, `RELEASE_PYTHON` and `GOLANGCI_LINT` overrides must be
absolute executable paths reporting the corresponding exact pinned version.
They cannot bypass verification. Installation ignores execution overrides and
always provisions the project store. Bootstrap tools do not participate in normal
builds, tests or helper execution.

## Upgrade explicitly

```sh
make toolchain-pin TOOL=go TOOL_VERSION=1.27.4
make toolchain-install
make toolchain-check
make test
```

`TOOL` is `go`, `python`, `release-python`, `lint`, or `python-metadata`.
Only exact X.Y.Z values are accepted. Pinning edits one manifest item, without
installing, testing, changing `go.mod`, or removing previous installations.
`TOOL_VERSION` is distinct from the Gaori product's `VERSION` variable.
If a requested Python release is absent from the pinned uv metadata, explicitly
update `python-metadata` to a compatible upstream uv release; no alternate Python
version is selected. Upgrading minimum support or dependencies is a separate
change. Fix actual compatibility failures after selecting the desired runtime.

## Verification ownership

Behavioral launcher regressions belong to the E2E stage, including missing
installations, mismatched overrides, poisoned PATH, and pin changes. The existing
standard-library unit/integration waiver retains its framework and layer scope;
execution-environment changes require the full gate again. No passing toolchain
check grants review acceptance, release, or installation authority.
