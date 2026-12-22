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

UNIT_PACKAGES := ./internal/artifacts ./internal/cli ./internal/config ./internal/extract ./internal/insights ./internal/rawevidence ./internal/rules ./internal/runner ./internal/safety ./internal/tagset ./internal/testkit
INTEGRATION_PACKAGES := ./internal/cli
E2E_PACKAGES := ./e2e
GUARDRAIL_TEST_PATTERN := ^(TestAwaitRunDocumentationContract|TestMCPDocumentationAndSkillContract|TestParserSupportDocumentationContract|TestRepositoryTestFunctions|TestRepositoryTestStageClassification|TestRepositoryUsesGaoriIdentity|TestRequirementTraceabilityAuditRejectsInvalidEvidence|TestRequirementTraceabilityMatrixCoversCompletedRequirements|TestUseGaoriCleanupAdvisoryContract|TestUseGaoriStatusSkillContract)$$

.PHONY: build install install-toolchain test test-prepare test-unit test-int test-e2e test-memory format lint vet guardrails clean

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
	$(MAKE) format
	$(MAKE) lint
	$(MAKE) vet
	$(MAKE) guardrails
	$(MAKE) build
	@echo "[test] test-prepare complete"

format:
	"$(DEV_TOOLCHAIN)" go fmt ./...

lint:
	"$(DEV_TOOLCHAIN)" lint run ./...
	"$(DEV_TOOLCHAIN)" lint run --build-tags integration ./internal/cli

vet:
	"$(DEV_TOOLCHAIN)" go vet ./...
	"$(DEV_TOOLCHAIN)" go vet -tags=integration ./internal/cli

guardrails:
	"$(DEV_TOOLCHAIN)" go test -count=1 $(E2E_PACKAGES) -run '$(GUARDRAIL_TEST_PATTERN)'

test-unit:
	"$(DEV_TOOLCHAIN)" go test -race -count=1 $(UNIT_PACKAGES)
	@echo "[test] test-unit complete"

test-int:
	"$(DEV_TOOLCHAIN)" go test -race -count=1 -tags=integration $(INTEGRATION_PACKAGES)
	@echo "[test] test-int complete"

test-e2e:
	"$(DEV_TOOLCHAIN)" go test -count=1 -parallel=4 $(E2E_PACKAGES) -skip '$(GUARDRAIL_TEST_PATTERN)'
	@echo "[test] test-e2e complete"

clean:
	rm -rf $(BIN_DIR)

test-memory:
	"$(DEV_TOOLCHAIN)" go test -count=1 -timeout 30m -v ./e2e/memory

.PHONY: help toolchain-install toolchain-status toolchain-check toolchain-pin
help:
	@echo "Development: build format lint vet guardrails test test-unit test-int test-e2e test-memory"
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
