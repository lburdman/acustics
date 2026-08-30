GO      ?= go
PKGS    := ./...
BIN     := bin

.DEFAULT_GOAL := help

.PHONY: help
help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) \
		| awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}'

.PHONY: build
build: ## Compile every package and command
	$(GO) build $(PKGS)

.PHONY: test
test: ## Run the full test suite
	$(GO) test $(PKGS)

.PHONY: cover
cover: ## Run tests with a coverage summary
	$(GO) test -coverprofile=coverage.out $(PKGS)
	$(GO) tool cover -func=coverage.out | tail -1

.PHONY: lint
lint: ## gofmt check + go vet
	@unformatted=$$(gofmt -l . | grep -v '^$$' || true); \
	if [ -n "$$unformatted" ]; then \
		echo "gofmt needed on:"; echo "$$unformatted"; exit 1; \
	fi
	$(GO) vet $(PKGS)

.PHONY: py-test
py-test: ## Run the Python validation worker's tests (numpy required; pyroomacoustics enables the statistical cross-check)
	python3 py-worker/test_worker.py

.PHONY: validate
validate: ## Run every PRD golden check and regenerate VALIDATION_REPORT.md
	$(GO) run ./cmd/validate -out VALIDATION_REPORT.md

.PHONY: rt
rt: ## Print the reference room's RT60 per octave band
	$(GO) run ./cmd/acli

.PHONY: serve
serve: ## Run the HTTP API on :8080
	$(GO) run ./cmd/server

.PHONY: figure
figure: ## Redraw docs/modal-distribution.svg from the engine's own census
	$(GO) run ./cmd/figure -out docs/modal-distribution.svg

.PHONY: install
install: ## Build the binaries into ./bin
	$(GO) build -o $(BIN)/acli ./cmd/acli
	$(GO) build -o $(BIN)/server ./cmd/server
	$(GO) build -o $(BIN)/validate ./cmd/validate
	$(GO) build -o $(BIN)/figure ./cmd/figure

.PHONY: ci
ci: lint build test validate ## Everything CI runs

.PHONY: clean
clean: ## Remove build and coverage artifacts
	rm -rf $(BIN) coverage.out
