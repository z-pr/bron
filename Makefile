SHELL := /bin/bash

GO              ?= go
GO_TEST_FLAGS   ?=
BIN_DIR         := build
APP_BIN         := $(BIN_DIR)/bron
GOPATH          := $(shell $(GO) env GOPATH)
GOLANGCI_LINT   := golangci-lint
INTEGRATION_TAG := integration
PPROF_ADDR      ?= 127.0.0.1:6060
PPROF_UI        ?= 127.0.0.1:8081
PPROF_SECONDS   ?= 30

# Sources the linter and the formatter look at.
GO_DIRS := ./cmd/... ./internal/... ./pkg/...

.DEFAULT_GOAL := help
.PHONY: help build clean tools fmt fmt-check vet lint \
        test-unit test-repo test-migrate test-api test \
        check-handler check-service check-repo check-migration check-domain check-infra check-all \
        pprof-cpu pprof-heap pprof-allocs pprof-goroutine pprof-trace

help: ## Show this list
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) \
		| awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

# --- static checks -----------------------------------------------------------

fmt-check: ## Fail if any Go file is not gofmt-clean
	@unformatted=$$(gofmt -l cmd internal pkg); \
	if [ -n "$$unformatted" ]; then \
		echo "not gofmt-clean:"; echo "$$unformatted"; exit 1; \
	fi

fmt: ## Rewrite Go files with gofmt
	gofmt -w cmd internal pkg

vet: ## go vet over every package
	$(GO) vet $(GO_DIRS)

lint: ## golangci-lint with the strict config in .golangci.yml
	@if [ ! -x "$(GOLANGCI_LINT)" ] && ! command -v golangci-lint >/dev/null 2>&1; then \
		echo "golangci-lint not found. Run: make tools"; exit 1; \
	fi
	$(GOLANGCI_LINT) run $(GO_TEST_FLAGS)

tools: ## Install golangci-lint and verify hurl/docker are present
	$(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest
	@command -v hurl >/dev/null 2>&1 \
		&& echo "hurl $$(hurl --version 2>&1 | head -1)" \
		|| { echo "MISSING: hurl (https://hurl.dev) — needed by test-api"; exit 1; }
	@docker info >/dev/null 2>&1 \
		&& echo "docker daemon reachable" \
		|| echo "WARNING: docker daemon unreachable — test-repo, test-migrate and test-api need it"

# --- build -------------------------------------------------------------------

build: ## Build the application binary
	@mkdir -p $(BIN_DIR)
	$(GO) build -o $(APP_BIN) ./cmd/app

clean: ## Remove build artefacts
	rm -rf $(BIN_DIR)

# --- test categories ---------------------------------------------------------

test-unit: ## Unit tests: no database, no docker (handler, service)
	$(GO) test $(GO_TEST_FLAGS) ./...

test-repo: ## Repository tests against a real PostgreSQL (testcontainers)
	$(GO) test -tags $(INTEGRATION_TAG) $(GO_TEST_FLAGS) ./internal/repository/

test-migrate: ## Migration up -> reset -> up round trip in a throwaway container
	$(GO) test -tags $(INTEGRATION_TAG) $(GO_TEST_FLAGS) ./internal/storage/

test-api: ## HTTP contract tests with hurl against a running server
	bash test/api/run.sh

test: ## Every category
	$(MAKE) --no-print-directory test-unit
	$(MAKE) --no-print-directory test-migrate
	$(MAKE) --no-print-directory test-repo
	$(MAKE) --no-print-directory test-api

# --- composite targets, one per layer ---------------------------------------
# See AGENTS.md for which one a given change requires.

check-handler: ## handler changes
	$(MAKE) --no-print-directory fmt-check vet lint test-unit test-api

check-service: ## service changes
	$(MAKE) --no-print-directory fmt-check vet lint test-unit test-api

check-repo: ## repository changes
	$(MAKE) --no-print-directory fmt-check vet lint test-repo test-api

check-migration: ## migration changes
	$(MAKE) --no-print-directory fmt-check vet lint test-migrate test-repo test-api

check-domain: ## domain changes: every layer depends on these types
	$(MAKE) --no-print-directory check-all

check-infra: ## cred, config, logger, router, server, cmd/app changes
	$(MAKE) --no-print-directory fmt-check vet lint test-unit test-api

check-all: ## Everything
	$(MAKE) --no-print-directory fmt-check vet lint
	$(MAKE) --no-print-directory test

pprof-cpu: ## Open CPU pprof UI
	$(GO) tool pprof -http=$(PPROF_UI) "http://$(PPROF_ADDR)/debug/pprof/profile?seconds=$(PPROF_SECONDS)"

pprof-heap: ## Open heap pprof UI
	$(GO) tool pprof -http=$(PPROF_UI) "http://$(PPROF_ADDR)/debug/pprof/heap"

pprof-allocs: ## Open allocs pprof UI
	$(GO) tool pprof -http=$(PPROF_UI) "http://$(PPROF_ADDR)/debug/pprof/allocs"

pprof-goroutine: ## Open goroutine pprof UI
	$(GO) tool pprof -http=$(PPROF_UI) "http://$(PPROF_ADDR)/debug/pprof/goroutine"

pprof-trace: ## Capture 5s execution trace and open trace UI
	curl -fsSL -o /tmp/bron-trace.out "http://$(PPROF_ADDR)/debug/pprof/trace?seconds=5" && $(GO) tool trace /tmp/bron-trace.out
