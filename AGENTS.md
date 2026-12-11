# AGENTS.md

This file provides guidance to coding agents when working with code in this repository.

## What this is

An OpenTelemetry Collector **extension** (`dns_observer`) that implements the contrib `observer` interface. It discovers endpoints by polling DNS SRV records and emits them as `dns.srv` endpoints, for consumption by e.g. `receiver_creator` (`watch_observers: [dns_observer]`). It is a single Go package (`dnsobserver`) at the repo root, with a Go module path of `github.com/pmarques/otel-dnsobserver`. Stability is `development`.

## Commands

```sh
make test                                  # go test -race ./...
make lint                                  # golangci-lint run ./...
make build                                 # build a collector with the extension into ./dist (via ocb, pinned by OCB_VERSION)
make run                                   # build, then run ./dist/otelcol-dnsobserver --config otelcol-config.yaml (override with CONFIG=...)
make clean                                 # remove ./dist and ./bin
make build TARGET_OS=linux TARGET_ARCH=arm64   # cross-compile (the builder itself is always built for the host)

go test -run TestName ./...                # single test (e.g. -run TestConfigValidate)
```

`builder-config.yaml` sets `name: dnsobserver` on the extension because `ocb` otherwise derives an invalid Go import alias from the hyphenated module path. `otelcol-config.yaml` is the example config used by `make run`; `testdata/config.yaml` is only for unit tests.

## CI and releases

`.github/workflows/ci.yml` runs test, lint and build on pushes to main/master and on PRs. `.github/workflows/release.yml` runs on `v*` tags: tests, cross-builds collector binaries (linux/darwin amd64+arm64, windows amd64) with `make build`, and publishes a GitHub release with archives and `checksums.txt`. Tags containing `-` (e.g. `v0.1.0-rc1`) are marked as pre-releases.

## Architecture

- `factory.go` — `NewFactory()` wires `metadata.Type`, default config (`refresh_interval: 5s`), and `createExtension`.
- `config.go` — `Config{Hostnames, RefreshInterval}` and `Validate()` (hostnames required, non-empty, unique; interval > 0). `RefreshInterval` doubles as the per-lookup timeout.
- `extension.go` — `dnsObserver` embeds `endpointswatcher.EndpointsWatcher` from contrib, which does the polling/diffing/notification. The only custom logic is `dnsEndpointsLister.ListEndpoints()`, which resolves each hostname's SRV records.
- `endpoints.go` — `DNSSrv` endpoint details and the `dns.srv` endpoint type; `Env()` defines the variables available to receiver_creator rules.

Behaviors that span files and are easy to break:

- **Failure semantics** (also documented in README): an `NXDOMAIN` (`net.DNSError.IsNotFound`) is treated as "no records" and removes that hostname's endpoints. Any other lookup error keeps the **cached** last-good endpoints for that hostname only (`dnsEndpointsLister.cached`).
- `ListEndpoints` is guarded by `mu` because `EndpointsWatcher` can call it concurrently (refresh ticker and new `Notify` subscribers).
- Targets are kept exactly as DNS returns them, including the trailing dot. The endpoint ID is `(<observerName>)<hostname>-<target>-<port>`.
- DNS lookups go through the injectable `lookupSRVFunc`; tests use `newObserverWithLookup` with a mock instead of the real resolver. `newObserver` uses `net.DefaultResolver.LookupSRV`.

## Generated code

`internal/metadata/generated_status.go`, `generated_component_test.go` and `generated_package_test.go` are produced by `mdatagen` from `metadata.yaml` (marked `DO NOT EDIT`). Change `metadata.yaml` and regenerate instead of editing them. Note there is no `make generate`: recent `mdatagen` versions derive the Go package name from the last element of the module path and emit an invalid `package otel-dnsobserver` for this module, so regenerating needs a manual fix-up of the package clause. If you add or change a config option, update `README.md` too, since it is the user-facing reference.

Source files carry an `// Copyright The OpenTelemetry Authors` / `SPDX-License-Identifier: Apache-2.0` header and an import-path comment on the `package` line (`package dnsobserver // import "github.com/pmarques/otel-dnsobserver"`); keep both on new files.

## Commit formatting

We appreciate it if users disclose the use of AI tools when the significant part of a commit is
taken from a tool without changes. When making a commit this should be disclosed through an
`Assisted-by:` commit message trailer.

Examples:

```
Assisted-by: ChatGPT 5.2
Assisted-by: Claude Opus 4.5
```

Do NOT use a `Co-authored-by:` trailer to disclose AI assistance. Some AI coding tools add this
trailer by default; please disable or strip it before committing. The EasyCLA check fails when a
`Co-authored-by:` trailer references an account that has not signed the CLA, which blocks the PR
from being merged.
