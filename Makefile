GO ?= go
BIN ?= peabody
GOLANGCI_VERSION ?= v2.15.0
GOLANGCI ?= $(GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_VERSION)

.PHONY: build fmt fmt-check vet lint test race agent-check check vuln hooks clean

build:
	$(GO) build -trimpath -o $(BIN) .

fmt:
	gofmt -w .

fmt-check:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

vet:
	$(GO) vet ./...

lint:
	$(GOLANGCI) run ./...

test:
	$(GO) test ./...

race:
	$(GO) test -race ./...

agent-check:
	$(GO) run github.com/kidandcat/gox/cmd/gox@v0.6.0 check --skip=errcheck ./...

check: fmt-check vet lint race
	@echo "check: ok"

vuln:
	$(GO) run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...

hooks:
	git config core.hooksPath .githooks
	@echo "git hooks enabled from .githooks"

clean:
	rm -f $(BIN)
