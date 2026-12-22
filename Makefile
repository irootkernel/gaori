DEV_TOOLCHAIN := $(CURDIR)/scripts/dev-toolchain
export GO PYTHON RELEASE_PYTHON GOLANGCI_LINT
unexport AQUARIUM_CONTEXT
BINARY := gaori
.DEFAULT_GOAL := build
BIN_DIR := bin
VERSION ?= 0.1.20
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
TOOLCHAIN_ROOT ?= $(HOME)/.local/gaori/toolchains
TOOLCHAIN_VERSION ?= $(shell git describe --tags --exact-match 2>/dev/null | sed 's/^v//' || true)
LDFLAGS := -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.buildDate=$(BUILD_DATE)
NO_NETWORK_ENV := GOPROXY=off GOSUMDB=off GIT_TERMINAL_PROMPT=0 GIT_ALLOW_PROTOCOL=file

UNIT_PACKAGES := ./internal/artifacts ./internal/cli ./internal/config ./internal/extract ./internal/insights ./internal/rawevidence ./internal/rules ./internal/runner ./internal/safety ./internal/tagset ./internal/testkit
INTEGRATION_PACKAGES := ./internal/cli
E2E_PACKAGES := ./e2e
DEPLOY_E2E_PACKAGES := ./e2e/memory
GUARDRAIL_TEST_PATTERN := ^(TestAwaitRunDocumentationContract|TestMCPDocumentationAndSkillContract|TestParserSupportDocumentationContract|TestRepositoryTestFunctions|TestRepositoryTestStageClassification|TestRepositoryUsesGaoriIdentity|TestRequirementTraceabilityAuditRejectsInvalidEvidence|TestRequirementTraceabilityMatrixCoversCompletedRequirements|TestUseGaoriCleanupAdvisoryContract|TestUseGaoriStatusSkillContract)$$

.NOTPARALLEL:
.PHONY: build install install-toolchain test test-prepare test-unit test-int test-e2e test-e2e-system test-deploy test-deploy-e2e format format-check lint vet guardrails clean

build:
	mkdir -p $(BIN_DIR)
	"$(DEV_TOOLCHAIN)" go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(BINARY) ./cmd/$(BINARY)

install:
	env -u GOPATH "$(DEV_TOOLCHAIN)" go install -ldflags "$(LDFLAGS)" ./cmd/$(BINARY)

install-toolchain:
	@GAORI_INSTALL_VERSION="$(VERSION)" GAORI_INSTALL_TOOLCHAIN_VERSION="$(TOOLCHAIN_VERSION)" GAORI_INSTALL_ROOT="$(TOOLCHAIN_ROOT)" GAORI_INSTALL_BIN_DIR="$(BIN_DIR)" GAORI_INSTALL_BINARY="$(BINARY)" ./scripts/install-toolchain

test:
	$(MAKE) test-prepare
	$(MAKE) test-unit
	$(MAKE) test-int
	$(MAKE) test-e2e

test-prepare:
	$(MAKE) format-check
	$(MAKE) lint
	$(MAKE) vet
	$(MAKE) guardrails
	$(MAKE) build
	@echo "[test] test-prepare complete"

format:
	"$(DEV_TOOLCHAIN)" go fmt ./...

format-check:
	@set -eu; \
	unformatted="$$(find . \( -path './.*' -o -path './vendor' -o -path './bin' \) -prune -o -type f -name '*.go' -exec "$(DEV_TOOLCHAIN)" exec -- gofmt -l {} +)"; \
	if [ -n "$$unformatted" ]; then \
		printf 'unformatted Go files (run make format):\n%s\n' "$$unformatted" >&2; \
		exit 1; \
	fi

lint:
	"$(DEV_TOOLCHAIN)" lint run --allow-parallel-runners ./...
	"$(DEV_TOOLCHAIN)" lint run --allow-parallel-runners --build-tags integration ./internal/cli

vet:
	"$(DEV_TOOLCHAIN)" go vet ./...
	"$(DEV_TOOLCHAIN)" go vet -tags=integration ./internal/cli

guardrails:
	"$(DEV_TOOLCHAIN)" go test -count=1 $(E2E_PACKAGES) -run '$(GUARDRAIL_TEST_PATTERN)'

test-unit:
	env $(NO_NETWORK_ENV) "$(DEV_TOOLCHAIN)" go test -race -count=1 $(UNIT_PACKAGES)
	@echo "[test] test-unit complete"

test-int:
	env $(NO_NETWORK_ENV) "$(DEV_TOOLCHAIN)" go test -race -count=1 -tags=integration $(INTEGRATION_PACKAGES)
	@echo "[test] test-int complete"

test-e2e:
	$(MAKE) test-e2e-system
	@echo "[test] test-e2e complete"

test-e2e-system:
	"$(DEV_TOOLCHAIN)" go test -count=1 -parallel=4 $(E2E_PACKAGES) -skip '$(GUARDRAIL_TEST_PATTERN)'
	@echo "[test] test-e2e-system complete"

test-deploy:
	$(MAKE) test-deploy-e2e
	@echo "[test] test-deploy complete"

test-deploy-e2e:
	"$(DEV_TOOLCHAIN)" go test -count=1 -timeout 30m -v $(DEPLOY_E2E_PACKAGES)
	@echo "[test] test-deploy-e2e complete"

clean:
	rm -rf $(BIN_DIR)

.PHONY: help toolchain-install toolchain-status toolchain-check toolchain-pin
help:
	@echo "Development: build format format-check lint vet guardrails test test-prepare test-unit test-int test-e2e test-e2e-system test-deploy test-deploy-e2e"
	@echo "Product installation: install install-toolchain"
	@echo "Toolchains: toolchain-install toolchain-status toolchain-check"
	@echo "Upgrade: make toolchain-pin TOOL=go TOOL_VERSION=X.Y.Z; make toolchain-install; make test"
	@echo "External helpers: scripts/dev-toolchain release-python <helper.py> [args...]"

toolchain-install:
	@"$(DEV_TOOLCHAIN)" install

toolchain-status:
	@"$(DEV_TOOLCHAIN)" status

toolchain-check:
	@"$(DEV_TOOLCHAIN)" check

toolchain-pin:
	@"$(DEV_TOOLCHAIN)" pin "$(TOOL)" "$(TOOL_VERSION)"
