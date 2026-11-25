GO      ?= go
BIN     ?= bin/openstack
PREFIX  ?= /usr/local
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS ?= -s -w

# Python environment used to regenerate the embedded specs and run comparisons
PYTHON      ?= python3
PY_OPENSTACK ?= openstack
CASES       ?= $(wildcard tools/fakeapi/cases/*.txt)

.PHONY: all build install uninstall test vet fmt fmt-check lint coverage spec compare fake clean help

all: build ## Build the binary (default)

build: ## Build bin/openstack
	$(GO) build -trimpath -ldflags '$(LDFLAGS)' -o $(BIN) ./cmd/openstack

install: build ## Install to $(PREFIX)/bin
	install -D -m 0755 $(BIN) $(DESTDIR)$(PREFIX)/bin/openstack

uninstall: ## Remove the installed binary
	rm -f $(DESTDIR)$(PREFIX)/bin/openstack

test: ## Run Go tests
	$(GO) test ./...

vet: ## Run go vet
	$(GO) vet ./...

fmt: ## Format sources
	gofmt -w .

fmt-check: ## Fail if sources are not gofmt'd
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "not formatted:"; echo "$$out"; exit 1; fi

lint: fmt-check vet ## fmt-check + vet

coverage: ## List commands not implemented yet
	$(GO) run ./tools/coverage

spec: ## Regenerate internal/spec/*.json (PYTHON must have python-openstackclient + openstacksdk)
	$(PYTHON) -I tools/dump.py > /tmp/osc-dump.json
	$(PYTHON) -I tools/dumpg.py > internal/spec/globals.json
	$(PYTHON) -I tools/compact.py /tmp/osc-dump.json > internal/spec/commands.json
	$(PYTHON) -I tools/dump_sdk.py > internal/spec/sdk.json

fake: ## (Re)start the fake OpenStack API
	tools/fakeapi/restart.sh

compare: build ## Compare against python OSC: make compare PY_OPENSTACK=/path/to/venv/bin/openstack [CASES=...]
	@for c in $(CASES); do echo "== $$c"; tools/fakeapi/compare.sh $(PY_OPENSTACK) $(BIN) $$c | tail -1; done

clean: ## Remove build output
	rm -rf bin

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-12s %s\n", $$1, $$2}'
