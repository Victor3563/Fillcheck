VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION)
BIN     := bin/fillcheck

.PHONY: all build test test-short cover fmt fmt-check vet lint commentguard tidy-check check hooks clean demo

all: check build

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/fillcheck

test:
	go test -race -count=1 ./...

test-short:
	go test -short -count=1 ./...

cover:
	go test -count=1 -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -1
	go tool cover -html=coverage.out -o coverage.html

fmt:
	golangci-lint fmt ./...

fmt-check:
	@diff=$$(golangci-lint fmt --diff ./...); \
	if [ -n "$$diff" ]; then echo "$$diff"; echo "run: make fmt"; exit 1; fi

vet:
	go vet ./...

lint:
	golangci-lint run ./...

commentguard:
	go run ./tools/commentguard .

tidy-check:
	@cp go.mod go.mod.bak; cp go.sum go.sum.bak; \
	go mod tidy; \
	status=0; \
	cmp -s go.mod go.mod.bak && cmp -s go.sum go.sum.bak || { echo "go.mod/go.sum not tidy: run go mod tidy"; status=1; }; \
	mv go.mod.bak go.mod; mv go.sum.bak go.sum; exit $$status

check: fmt-check vet lint commentguard tidy-check test

demo: build
	$(BIN) synth -out data
	$(BIN) run examples/configs/maker.yaml
	$(BIN) run examples/configs/taker.yaml

hooks:
	git config core.hooksPath .githooks
	@echo "git hooks enabled from .githooks"

clean:
	rm -rf bin coverage.out coverage.html
