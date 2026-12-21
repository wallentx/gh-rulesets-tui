SHELL := /bin/sh
.DEFAULT_GOAL := help

BIN := gh-rulesets-tui
CMD_PATH := ./cmd/$(BIN)
GO ?= go
TIMEOUT ?= 300s
TOOLS_BIN ?= $(CURDIR)/.tools/bin
MODULE_PATH := github.com/wallentx/gh-rulesets-tui
LATEST_TAG ?= $(shell git describe --tags --abbrev=0 2>/dev/null || printf '%s' v0.0.0)
GIT_SHORT_SHA ?= $(shell git rev-parse --short HEAD 2>/dev/null || printf '%s' unknown)
DEV_VERSION ?= $(LATEST_TAG)-$(GIT_SHORT_SHA)
VERSION ?= $(or $(RELEASE_TAG),$(DEV_VERSION))
GO_LDFLAGS ?= -s -w -X $(MODULE_PATH)/internal/app.version=$(VERSION)
DIST_DIR ?= dist
RELEASE_GOOS ?= $(shell $(GO) env GOOS)
RELEASE_GOARCH ?= $(shell $(GO) env GOARCH)
RELEASE_BIN = $(DIST_DIR)/$(BIN)-$(RELEASE_GOOS)-$(RELEASE_GOARCH)$(if $(filter windows,$(RELEASE_GOOS)),.exe)

# Use tools on PATH when available and install missing tools in this checkout.
tool = $(or $(shell command -v $(1) 2>/dev/null),$(TOOLS_BIN)/$(1))
GOIMPORTS := $(call tool,goimports)
STATICCHECK := $(call tool,staticcheck)
GOLANGCI_LINT := $(call tool,golangci-lint)
ERRCHECK := $(call tool,errcheck)
GOSEC := $(call tool,gosec)
GOVULNCHECK := $(call tool,govulncheck)

pkg.goimports := golang.org/x/tools/cmd/goimports@v0.54.0
pkg.staticcheck := honnef.co/go/tools/cmd/staticcheck@v0.8.2
pkg.golangci-lint := github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
pkg.errcheck := github.com/kisielk/errcheck@v1.30.0
pkg.gosec := github.com/securego/gosec/v2/cmd/gosec@v2.30.0
pkg.govulncheck := golang.org/x/vuln/cmd/govulncheck@v1.11.0

.PHONY: help all check full-check security fix qa lint format format-check verify-modules
.PHONY: fmt-check fmt-fix imports-check imports-fix tidy-check tidy-fix vet staticcheck
.PHONY: golangci-lint errcheck gosec govulncheck test race build install release tools clean

help: ## List development commands
	@printf '%s\n' 'gh-rulesets-tui development commands'
	@awk 'BEGIN {FS = ":.*## "} /^[a-z-]+:.*## / {printf "  %-18s %s\n", $$1, $$2}' Makefile

all: fix ## Apply mechanical fixes and run the standard checks
	@$(MAKE) --no-print-directory check

check: verify-modules qa test race build ## Run the standard local release checks
full-check: check security ## Run all checks including security scans
security: gosec govulncheck ## Scan for security issues and known vulnerabilities
fix: format tidy-fix ## Format source and tidy Go dependencies
qa: format-check tidy-check lint ## Check formatting, dependencies and lint
lint: vet staticcheck golangci-lint errcheck ## Run static analysis
format: fmt-fix imports-fix ## Apply gofmt and goimports
format-check: fmt-check imports-check ## Check gofmt and goimports

verify-modules: ## Download and verify dependencies
	$(GO) mod download
	$(GO) mod verify

fmt-check: ## Check Go formatting
	@issues="$$(gofmt -l -s cmd internal)" || exit 1; \
		if [ -n "$$issues" ]; then printf 'Run make fmt-fix\n%s\n' "$$issues" >&2; exit 1; fi

fmt-fix:
	gofmt -w -s cmd internal

imports-check: $(GOIMPORTS) ## Check import formatting
	@issues="$$("$(GOIMPORTS)" -l cmd internal)" || exit 1; \
		if [ -n "$$issues" ]; then printf 'Run make imports-fix\n%s\n' "$$issues" >&2; exit 1; fi

imports-fix: $(GOIMPORTS)
	"$(GOIMPORTS)" -w cmd internal

tidy-check: ## Check go.mod and go.sum without rewriting them
	$(GO) mod tidy -diff

tidy-fix:
	$(GO) mod tidy

vet:
	$(GO) vet ./...

staticcheck: $(STATICCHECK)
	"$(STATICCHECK)" ./...

golangci-lint: $(GOLANGCI_LINT)
	"$(GOLANGCI_LINT)" run

errcheck: $(ERRCHECK)
	"$(ERRCHECK)" ./...

gosec: $(GOSEC)
	"$(GOSEC)" -exclude-dir=.tools ./...

govulncheck: $(GOVULNCHECK)
	"$(GOVULNCHECK)" -test ./...

test: ## Run tests
	$(GO) test -timeout $(TIMEOUT) ./...

race: ## Run the Go race detector where supported
	@if [ "$$($(GO) env GOOS)" = android ]; then \
		printf '%s\n' 'Skipping race detector on Android (unsupported)'; \
	else \
		$(GO) test -race -timeout $(TIMEOUT) ./...; \
	fi

build: ## Build the local extension executable
	$(GO) build -trimpath -ldflags "$(GO_LDFLAGS)" -o "$(BIN)$(shell $(GO) env GOEXE)" "$(CMD_PATH)"

install: ## Build and register this checkout with the GitHub CLI
	@bash ./install.sh

release: ## Build the raw extension asset for RELEASE_GOOS and RELEASE_GOARCH
	@mkdir -p "$(DIST_DIR)"
	GOOS="$(RELEASE_GOOS)" GOARCH="$(RELEASE_GOARCH)" CGO_ENABLED=0 \
		$(GO) build -trimpath -ldflags "$(GO_LDFLAGS)" -o "$(RELEASE_BIN)" "$(CMD_PATH)"

tools: $(GOIMPORTS) $(STATICCHECK) $(GOLANGCI_LINT) $(ERRCHECK) $(GOSEC) $(GOVULNCHECK) ## Install missing tools locally

$(TOOLS_BIN)/%: Makefile
	@mkdir -p "$(TOOLS_BIN)"
	GOBIN="$(TOOLS_BIN)" $(GO) install $(pkg.$*)

clean: ## Remove generated executables and coverage output
	@rm -f "$(BIN)" "$(BIN).exe" coverage.out "$(DIST_DIR)"/$(BIN)-*-*
