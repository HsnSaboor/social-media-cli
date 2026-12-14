GO ?= go
BIN := bin
PKGS := ./cmd/... ./internal/...

.PHONY: all build test vet fmt check clean

all: check

build:
	$(GO) build -o $(BIN)/smc ./cmd/smc
	$(GO) build -o $(BIN)/smc-serve ./cmd/smc-serve

test:
	$(GO) test $(PKGS)

vet:
	$(GO) vet $(PKGS)

fmt:
	gofmt -l -w .

check: vet test

clean:
	rm -rf $(BIN)
