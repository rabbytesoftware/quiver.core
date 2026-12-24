# Quiver Makefile
# This Makefile provides commands for building, testing, and running the Quiver application

SHELL := /bin/bash

# Variables
APP_NAME := quiver
BINARY_DIR := bin
BINARY_PATH := $(BINARY_DIR)/$(APP_NAME)
MAIN_PATH := ./cmd/quiver
DOCKER_IMAGE := quiver:latest
GO_VERSION := 1.24.2
COVERAGE_DIR := coverage
COVERAGE_FILE := $(COVERAGE_DIR)/coverage.out
COVERAGE_HTML := $(COVERAGE_DIR)/coverage.html
ICON_DIR := cmd/quiver/assets/icons
ICON_SOURCE := cmd/quiver/assets/icons/app.ico
COVERAGE_BELOW ?= 40
GOBIN          := $(shell go env GOPATH)/bin
GOFUMPT        := $(GOBIN)/gofumpt
GOLANGCI_LINT  := $(GOBIN)/golangci-lint
SWAG           := $(GOBIN)/swag
GOSEC_EXCLUSIONS := \
	internal/cli/selfupdate/launch\.go:G204,G702 \
	internal/cli/selfupdate/selfupdate\.go:G302,G304 \
	internal/engine/wizard/internal/runtime/internal/process/base_process\.go:G204,G702 \
	internal/engine/wizard/internal/unpack/internal/appimage/launcher\.go:G302,G306 \
	internal/engine/wizard/internal/unpack/internal/guard/guard\.go:G301
GOSEC_ARGS     ?=
EMPTY          :=
SPACE          := $(EMPTY) $(EMPTY)
GOSEC_EXCLUDE_RULES = $(subst $(SPACE),;,$(strip $(GOSEC_EXCLUSIONS)))

# Go build flags
# QUIVER_EPOCH is the Unix timestamp of the moment Quiver first managed a package (2026-04-11 15:33:00 ART / 18:33:00 UTC).
# BUILD_ID counts seconds elapsed since that moment.
QUIVER_EPOCH := 1775932380
BUILD_ID     := $(shell expr \( $$(date +%s) - $(QUIVER_EPOCH) \) / 86400)
BUILT_AT     := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
# QUIVER_CHANNEL is the release channel a build is published under; empty for
# a local build, which then registers itself pinned to its own version.
QUIVER_CHANNEL ?=
LDFLAGS      := -ldflags "-X main.version=$(shell git describe --tags --always --dirty --exclude='nightly*' 2>/dev/null || echo 'dev') -X main.commit=$(shell git rev-parse HEAD 2>/dev/null) -X main.channel=$(QUIVER_CHANNEL) -X main.builtAt=$(BUILT_AT) -X main.buildID=$(BUILD_ID)"
BUILD_FLAGS := -a -installsuffix cgo

# Colors for terminal output
RED    := $(shell printf '\033[0;31m')
GREEN  := $(shell printf '\033[0;32m')
YELLOW := $(shell printf '\033[0;33m')
BLUE   := $(shell printf '\033[0;34m')
NC     := $(shell printf '\033[0m')

.PHONY: help build install run test test-coverage test-integration bench bench-update test-all test-docker test-e2e-docker lint clean docker-build docker-run pr-checks setup deps fmt vet security icons generate-icons build-release build-cross-platform build-macos-app

# Default target
all: clean deps fmt vet test build

# Help target - shows available commands
help:
	@echo "$(BLUE)Quiver Makefile Commands:$(NC)"
	@echo ""
	@echo "$(GREEN)Development:$(NC)"
	@echo "  build             - Build the application binary"
	@echo "  run               - Run the application locally"
	@echo "  clean             - Clean build artifacts"
	@echo "  setup             - Setup development environment"
	@echo "  deps              - Download and verify dependencies"
	@echo ""
	@echo "$(GREEN)Testing:$(NC)"
	@echo "  test              - Run all tests"
	@echo "  test-coverage     - Run tests with coverage report"
	@echo "  test-docker       - Run tests in Docker container"
	@echo "  test-e2e-docker   - Real end-to-end run on Linux in Docker (network; E2E_PLATFORM=linux/amd64 for amd64)"
	@echo "  bench             - Run integration benchmarks, check 1.25× regression"
	@echo "  bench-update      - Re-generate benchmark baseline for this machine"
	@echo "  missing-tests     - List files without tests"
	@echo "  coverage-files    - List test files below a certain coverage percentage"
	@echo "  coverage-funcs    - List functions below a certain coverage percentage"
	@echo ""
	@echo "$(GREEN)Code Quality:$(NC)"
	@echo "  fmt               - Format Go code"
	@echo "  vet               - Run go vet"
	@echo "  lint              - Run golangci-lint"
	@echo ""
	@echo "$(GREEN)Docker:$(NC)"
	@echo "  docker-build      - Build Docker image"
	@echo "  docker-run        - Run application in Docker"
	@echo ""
	@echo "$(GREEN)CI/CD:$(NC)"
	@echo "  pr-checks         - Run all PR validation checks"
	@echo "  validate-branch   - Validate current branch for PR"

.DEFAULT_GOAL := help # Default command

# Setup development environment
setup:
	@echo "$(BLUE)Setting up development environment...$(NC)"
	@go version
	@go mod download
	@go mod verify
	@mkdir -p $(BINARY_DIR)
	@echo "$(GREEN)Development environment ready!$(NC)"

# Download and verify dependencies
deps:
	@echo "$(BLUE)Downloading dependencies...$(NC)"
	@go mod download
	@go mod verify
	@go mod tidy
	@echo "$(GREEN)Dependencies updated!$(NC)"

# Format Go code
fmt:
	@echo "$(BLUE)Formatting Go code...$(NC)"
	@$(GOFUMPT) -l -w .
	@$(GOBIN)/goimports -l -w -local github.com/rabbytesoftware/quiver .
	@echo "$(GREEN)Code formatted!$(NC)"

# Run go vet
vet:
	@echo "$(BLUE)Running go vet...$(NC)"
	@go vet ./...
	@echo "$(GREEN)go vet passed!$(NC)"

# Build the application
build: clean deps fmt vet
	@echo "$(BLUE)Building $(APP_NAME)...$(NC)"
	@mkdir -p $(BINARY_DIR)
	@CGO_ENABLED=0 go build $(BUILD_FLAGS) $(LDFLAGS) -o $(BINARY_PATH) $(MAIN_PATH)
	@echo "$(GREEN)Build completed: $(BINARY_PATH)$(NC)"

# Install the built binary onto PATH.
#
# The daemon holds an open handle to its own binary, so a plain copy fails with
# "text file busy" and, worse, a copy that lands still leaves the OLD daemon
# serving the socket. Stopping it first is not a convenience: a stale daemon
# and a fresh client is a version skew that shows up as decode panics.
INSTALL_DIR ?= $(HOME)/.local/bin

install: build
	@echo "$(BLUE)Stopping any running daemon...$(NC)"
	@if [ -f "$(HOME)/.quiver/quiver.pid" ]; then \
		kill -TERM "$$(cat $(HOME)/.quiver/quiver.pid)" 2>/dev/null || true; \
		for i in 1 2 3 4 5 6 7 8 9 10; do \
			kill -0 "$$(cat $(HOME)/.quiver/quiver.pid)" 2>/dev/null || break; \
			sleep 0.3; \
		done; \
	fi
	@pkill -TERM -f '[$(shell printf %.1s $(APP_NAME))]$(shell echo $(APP_NAME) | cut -c2-) daemon' 2>/dev/null || true
	@mkdir -p $(INSTALL_DIR)
	@cp $(BINARY_PATH) $(INSTALL_DIR)/$(APP_NAME)
	@echo "$(GREEN)Installed: $(INSTALL_DIR)/$(APP_NAME)$(NC)"
	@echo "$(YELLOW)The daemon will boot fresh on the next command.$(NC)"

# Clean build artifacts and coverage files
clean:
	@echo "$(BLUE)Cleaning build artifacts...$(NC)"
	@rm -rf $(BINARY_DIR)
	@rm -rf $(COVERAGE_DIR)
	@echo "$(GREEN)Clean completed!$(NC)"

# Run the application locally
run:
	@echo "$(BLUE)Starting $(APP_NAME)...$(NC)"
	@go run ./cmd/quiver daemon

# Run all tests
test:
	@echo "$(BLUE)Running tests...$(NC)"
	@set -o pipefail; go test -race -ldflags="-s -w" -v ./... 2>&1 | grep -v "malformed LC_DYSYMTAB"
	@echo "$(GREEN)All tests passed!$(NC)"

# Run tests with coverage
test-coverage:
	@echo "$(BLUE)Running tests with coverage...$(NC)"
	@mkdir -p $(COVERAGE_DIR)
	@set -o pipefail; go test -race -ldflags="-s -w" -coverprofile=$(COVERAGE_FILE).tmp -covermode=atomic ./... 2>&1 | grep -v "malformed LC_DYSYMTAB"
	@grep -v '/mocks/' $(COVERAGE_FILE).tmp \
	    > $(COVERAGE_FILE) || true
	@rm -f $(COVERAGE_FILE).tmp
	@go tool cover -html=$(COVERAGE_FILE) -o $(COVERAGE_HTML)
	@go tool cover -func=$(COVERAGE_FILE)
	@echo "$(GREEN)Coverage report generated: $(COVERAGE_HTML)$(NC)"

# Run integration tests
test-integration:
	@echo "$(BLUE)Running integration tests...$(NC)"
	@set -o pipefail; go test -tags integration -race -v -timeout 600s -p 1 \
		./tests/integration/... 2>&1 | grep -v "malformed LC_DYSYMTAB"
	@echo "$(GREEN)Integration tests passed!$(NC)"

# Run integration benchmarks and check for regressions against baseline.json.
# Each benchmark measures request → WebSocket event latency (no polling).
# Run 'make bench-update' first to establish a baseline on your machine.
bench:
	@echo "$(BLUE)Running benchmarks...$(NC)"
	@set -o pipefail; go test -tags 'integration bench' -v -timeout 600s -p 1 \
		./tests/integration/bench/... 2>&1 | grep -v "malformed LC_DYSYMTAB"
	@echo "$(GREEN)Benchmarks complete!$(NC)"

# Re-generate baseline.json from the current run. Use this after intentional
# performance changes or when running on a new machine for the first time.
bench-update:
	@echo "$(BLUE)Updating benchmark baseline...$(NC)"
	@set -o pipefail; UPDATE_BASELINE=1 go test -tags 'integration bench' -v -timeout 600s -p 1 \
		./tests/integration/bench/... 2>&1 | grep -v "malformed LC_DYSYMTAB"
	@echo "$(GREEN)Baseline updated: tests/integration/bench/baseline.json$(NC)"

# Run unit + integration tests
test-all: test test-integration
	@echo "$(GREEN)All tests passed!$(NC)"

# Run tests in Docker container
test-docker:
	@echo "$(BLUE)Running tests in Docker...$(NC)"
	@mkdir -p $(COVERAGE_DIR)
	@docker run --rm -v $(PWD):/app -w /app golang:$(GO_VERSION)-alpine sh -c "\
		apk add --no-cache git make gcc musl-dev && \
		go mod download && \
		mkdir -p $(COVERAGE_DIR) && \
		CGO_ENABLED=1 go test -race -ldflags=\"-s -w\" -coverprofile=$(COVERAGE_FILE).tmp -covermode=atomic \$$(go list ./... | grep -v '/mocks\$$') && \
		grep -v '/mocks/' $(COVERAGE_FILE).tmp \
		    > $(COVERAGE_FILE) || true && \
		rm -f $(COVERAGE_FILE).tmp && \
		go tool cover -func=$(COVERAGE_FILE)"
	@echo "$(GREEN)Docker tests completed!$(NC)"

# Real end-to-end run of a built quiver binary on Linux: installs, updates and
# uninstalls github.com/char2cs/crowbar@nightly from GitHub, then force-moves a
# rolling tag on a container-local git host under an installed row. Needs
# network access; not part of pr-checks.
#   E2E_PLATFORM    image/container platform (default: the Docker host's own
#                   architecture, so the default run is native; the other one
#                   runs under emulation)
#   E2E_ARGS        extra `docker run` arguments, e.g. -e E2E_PHASES=B
E2E_HOST_ARCH = $(shell docker version -f '{{.Server.Arch}}' 2>/dev/null | sed -e 's/x86_64/amd64/' -e 's/aarch64/arm64/')
E2E_PLATFORM ?= linux/$(or $(E2E_HOST_ARCH),amd64)
E2E_ARGS     ?=
test-e2e-docker:
	@echo "$(BLUE)Running the docker end-to-end suite on $(E2E_PLATFORM)...$(NC)"
	docker build --platform $(E2E_PLATFORM) -f tests/e2e/docker/Dockerfile \
		--build-arg QUIVER_COMMIT=$(shell git rev-parse HEAD 2>/dev/null) -t quiver-e2e .
	docker run --rm --platform $(E2E_PLATFORM) -e E2E_HOST_ARCH=$(E2E_HOST_ARCH) $(E2E_ARGS) quiver-e2e
	@echo "$(GREEN)End-to-end suite passed on $(E2E_PLATFORM)!$(NC)"

# Run linting checks
lint:
	@echo "$(BLUE)Running linting checks...$(NC)"
	@$(GOLANGCI_LINT) run ./...
	@echo "$(GREEN)Linting completed!$(NC)"

# Run security checks
security:
	@echo "$(BLUE)Running security checks...$(NC)"
	@echo "$(BLUE)Installing gosec if not present...$(NC)"
	@go install github.com/securego/gosec/v2/cmd/gosec@latest
	@echo "$(BLUE)Running gosec security scan...$(NC)"
	@out=$$(gosec -exclude-rules='$(GOSEC_EXCLUDE_RULES)' $(GOSEC_ARGS) ./... 2>&1); status=$$?; echo "$$out" | grep -v "Checking "; \
	if [ $$status -ne 0 ]; then \
		echo "$(RED)Security issues found. Review the output above.$(NC)"; \
		exit 1; \
	fi
	@echo "$(GREEN)Security checks completed!$(NC)"

# Build Docker image
docker-build:
	@echo "$(BLUE)Building Docker image...$(NC)"
	@docker build -t $(DOCKER_IMAGE) .
	@echo "$(GREEN)Docker image built: $(DOCKER_IMAGE)$(NC)"

# Run application in Docker
docker-run: docker-build
	@echo "$(BLUE)Running $(APP_NAME) in Docker...$(NC)"
	@docker run --rm -p 8080:8080 $(DOCKER_IMAGE)

# Validate current branch for PR
validate-branch:
	@echo "$(BLUE)Validating current branch for PR...$(NC)"
	@CURRENT_BRANCH=$$(git branch --show-current); \
	case "$$CURRENT_BRANCH" in \
		enhancement/*|feature/*|fix/*|refactor/*|dependabot/*) \
			echo "$(GREEN)✓ Branch '$$CURRENT_BRANCH' can create PR to develop$(NC)"; \
			;; \
		hotfix/*) \
			echo "$(GREEN)✓ Branch '$$CURRENT_BRANCH' can create PR to master$(NC)"; \
			;; \
		release/*) \
			echo "$(GREEN)✓ Branch '$$CURRENT_BRANCH' can create PR from develop to master$(NC)"; \
			;; \
		develop|master|main) \
			echo "$(RED)✗ Cannot create PR from protected branch '$$CURRENT_BRANCH'$(NC)"; \
			exit 1; \
			;; \
		*) \
			echo "$(RED)✗ Invalid branch name '$$CURRENT_BRANCH'. Must follow pattern:$(NC)"; \
			echo "  - enhancement/name"; \
			echo "  - feature/name"; \
			echo "  - fix/name"; \
			echo "  - refactor/name"; \
			echo "  - hotfix/name"; \
			echo "  - release/yyyy-mm-dd"; \
			exit 1; \
			;; \
	esac

# Run all PR validation checks
pr-checks: validate-branch clean deps fmt vet lint security build build-docs test-coverage test-integration bench
	@echo "$(GREEN)All PR checks passed! ✓$(NC)"

# Install development tools
install-tools:
	@echo "$(BLUE)Installing development tools...$(NC)"
	@go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.12.1
	@go install mvdan.cc/gofumpt@latest
	@go install golang.org/x/tools/cmd/goimports@latest
	@go install github.com/swaggo/swag/cmd/swag@latest
	@npm install -g @asyncapi/cli
	@echo "$(GREEN)Development tools installed!$(NC)"

# Update docs content
build-docs:
	@echo "$(BLUE)Generating swagger docs...$(NC)"
	@$(SWAG) init -g cmd/quiver/swagger.go --parseDependency --parseInternal -o docs/swagger 2>/dev/null
	@if [ -n "$$(git diff --name-only docs/swagger/)" ]; then \
		echo "$(YELLOW)⚠ Swagger docs were stale — regenerated docs/swagger/$(NC)"; \
	else \
		echo "$(GREEN)Swagger docs are up to date$(NC)"; \
	fi
	@echo "$(BLUE)Validating AsyncAPI spec...$(NC)"
	@asyncapi validate docs/asyncapi/asyncapi.yaml
	@echo "$(GREEN)AsyncAPI spec is valid$(NC)"

# List files without tests
missing-tests:
	@printf "$(BLUE)Searching for files without *_test.go...$(NC)\n\n"
	@count=0; \
	for f in $$(find internal -name "*.go" ! -name "*_test.go"); do \
		testfile=$${f%.go}_test.go; \
		if [ ! -f $$testfile ]; then \
			printf "$(BLUE)*$(NC) %-60s\n" "$$f"; \
			count=$$((count+1)); \
		fi; \
	done; \
	if [ $$count -eq 0 ]; then \
		printf "\n $(GREEN)All files have corresponding test files$(NC)\n"; \
	else \
		printf "\n $(YELLOW)Files without test files:$(NC) $(RED)%d$(NC)\n" $$count; \
	fi

# List test files below a certain coverage percentage
coverage-files:
	@printf " $(BLUE)Files with coverage < %d%%$(NC)\n\n" $(COVERAGE_BELOW)
	@go test ./... -coverprofile=coverage.out >/dev/null 2>&1 || true
	@go tool cover -func=coverage.out 2>/dev/null | grep -v total | \
	awk -v min=$(COVERAGE_BELOW) '\
	{ \
		file=$$1; \
		gsub(":.*","",file); \
		gsub("%","",$$NF); \
		if ($$NF+0 < min && !seen[file]++) { \
			printf "  $(BLUE)*$(NC) %-60s $(RED)%.1f%%$(NC)\n", file, $$NF; \
			count++; \
		} \
	} \
	END { \
		if (count == 0) { \
			printf "   $(GREEN)No files below %d%% coverage$(NC)\n", min; \
		} else { \
			printf "\n $(YELLOW)Total files below %d%% coverage:$(NC) $(RED)%d$(NC)\n", min, count; \
		} \
	}'
	@true


# List functions below a certain coverage percentage
coverage-funcs:
	@printf " $(BLUE)Functions with coverage < %d%%$(NC)\n\n" $(COVERAGE_BELOW)
	@go test ./... -coverprofile=coverage.out >/dev/null 2>&1 || true
	@go tool cover -func=coverage.out | grep -v total | \
	while IFS= read -r line; do \
		cov=$${line##*	}; \
		cov=$${cov%%%}; \
		name=$${line%% *}; \
		if [ $$(printf "%.0f" "$$cov") -lt $(COVERAGE_BELOW) ]; then \
			case "$$name" in \
				*:* ) \
					file=$${name%%:*}; \
					func=$${name##*:}; \
					;; \
				* ) \
					file=$$name; \
					func="(package-level)"; \
					;; \
			esac; \
			printf "$(BLUE)*$(NC) $(BLUE)%s$(NC) (%s) $(RED)%.1f%%$(NC)\n" "$$func" "$$file" "$$cov"; \
		fi; \
	done | tee /tmp/coverage_funcs.txt
	@count=$$(wc -l < /tmp/coverage_funcs.txt); \
	echo ""; \
	if [ $$count -gt 0 ]; then \
		printf "   $(RED)%d functions below %d%% coverage$(NC)\n" $$count $(COVERAGE_BELOW); \
	else \
		printf "   $(GREEN)No functions below %d%% coverage$(NC)\n" $(COVERAGE_BELOW); \
	fi
	@rm -f /tmp/coverage_funcs.txt
