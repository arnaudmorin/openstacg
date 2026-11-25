GO      ?= go
BIN     ?= bin/openstacg
PREFIX  ?= /usr/local
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS ?= -s -w -X main.version=$(VERSION)

.PHONY: all build install uninstall test lint clean help

all: build ## Build the binary (default)

build: ## Build bin/openstacg
	$(GO) build -trimpath -ldflags '$(LDFLAGS)' -o $(BIN) ./cmd/openstacg

install: build ## Install to $(PREFIX)/bin
	install -D -m 0755 $(BIN) $(DESTDIR)$(PREFIX)/bin/openstacg

uninstall: ## Remove the installed binary
	rm -f $(DESTDIR)$(PREFIX)/bin/openstacg

test: ## Run Go tests
	$(GO) test ./...

lint: ## gofmt check + go vet
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "not formatted:"; echo "$$out"; exit 1; fi
	$(GO) vet ./...

clean: ## Remove build output
	rm -f $(BIN)

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-10s %s\n", $$1, $$2}'
