OCB_VERSION      ?= v0.167.0
DIST_DIR         := ./dist
BINARY           := $(DIST_DIR)/otelcol-dnsobserver
OCB              := ./bin/builder-$(OCB_VERSION)
# Optional cross-compilation, e.g. `make build TARGET_OS=linux TARGET_ARCH=arm64`.
TARGET_OS        ?=
TARGET_ARCH      ?=
CONFIG           ?= otelcol-config.yaml

.PHONY: all build test lint run clean

all: test build

## test: run unit tests with the race detector
test:
	go test -race ./...

## lint: run golangci-lint
lint:
	golangci-lint run ./...

# The builder is always compiled for the host, so cross-compiling only affects the collector it builds.
$(OCB):
	GOBIN=$(CURDIR)/bin go install go.opentelemetry.io/collector/cmd/builder@$(OCB_VERSION)
	mv bin/builder $(OCB)

## build: build a collector distribution containing the extension into ./dist (TARGET_OS/TARGET_ARCH to cross-compile)
build: $(OCB)
	$(if $(TARGET_OS),GOOS=$(TARGET_OS)) $(if $(TARGET_ARCH),GOARCH=$(TARGET_ARCH)) $(OCB) --config builder-config.yaml

## run: build and run the collector with CONFIG (default: otelcol-config.yaml)
run: build
	$(BINARY) --config $(CONFIG)

## clean: remove build output
clean:
	rm -rf $(DIST_DIR) ./bin
