SHELL := /bin/bash
GO ?= go
PKG := ./...
BIN := jitterbench
DIST := dist

.PHONY: help fmt vet test smoke bench build run release clean

help:
	@echo "Targets: fmt vet test smoke bench build run release clean"

fmt:
	@find . -name '*.go' -type f | xargs gofmt -w

vet:
	$(GO) vet $(PKG)

test:
	$(GO) test $(PKG)

smoke:
	$(GO) test -run 'TestSmoke' -v ./...

bench:
	BENCH_PERIOD_NS=$${BENCH_PERIOD_NS:-1000000} \
	BENCH_TICKS=$${BENCH_TICKS:-20000} \
	$(GO) test -bench . -run '^$$' -count=$${COUNT:-3} ./...

build:
	mkdir -p $(DIST)
	$(GO) build -o $(DIST)/$(BIN) ./cmd/jitterbench

run:
	$(GO) run ./cmd/jitterbench -mode all -period 1ms -ticks 5000 -json-indent

release:
	mkdir -p $(DIST)
	GOOS=linux GOARCH=amd64 $(GO) build -o $(DIST)/$(BIN)-linux-amd64 ./cmd/jitterbench
	GOOS=linux GOARCH=arm64 $(GO) build -o $(DIST)/$(BIN)-linux-arm64 ./cmd/jitterbench

clean:
	rm -rf $(DIST) coverage.out coverage.html
