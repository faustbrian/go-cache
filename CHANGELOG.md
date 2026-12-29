# Changelog

All notable changes are documented here. The project follows Semantic
Versioning and keeps an Unreleased section at the top.

## [Unreleased]

## [4.6.0] - 2026-12-29

### Added

- `refresh.NewPool` admits a new key even when every retained key is
  busy. Evicted loads still return to their callers. Callers can choose
  whether waiters share failures and short-lived results.
  [Commit](https://github.com/faustbrian/go-cache/commit/08c2a20b2f9f3b365f53729d09ef0c084fd7014c)

## [4.5.0] - 2026-12-29

### Added

- `refresh.NewLookup` shares a read without admitting its result. Each
  caller can finish its own work before storing a value with an absolute
  deadline. Pending reads and stored records have independent budgets.
  [Commit](https://github.com/faustbrian/go-cache/commit/3971598b5a6c89f43c50c758cd45d9c9edafdcc2)

## [4.4.0] - 2026-12-29

### Added

- The `refresh` package shares one synchronous load per key using the
  initiating caller's context. Callers can stop waiting independently.
  Results are local to the instance and only retained before their deadline.
  [3cad59598d](https://github.com/faustbrian/go-cache/commit/3cad59598d82548bb483567af25fa8ad1b822b8d)

### Changed

- `cachetest.RunBackendConformance` derives each backend call's context from
  its subtest's `t.Context()` instead of `context.Background()`, so the
  backend receives a context that is canceled when the subtest ends.
  [176f6a75b2](https://github.com/faustbrian/go-cache/commit/176f6a75b283d72b3a3bb8377a687e5579bda859)
- Run CI with this repository's own `scripts/check.sh` and standard tools
  pinned in `tools/go.mod`: `go vet`, tests (race-enabled for the root
  module), glippy, govulncheck, gosec, gitleaks and apidiff, plus the Redis
  and Valkey integration tests against the checked-out code. The repository
  no longer depends on go-library-tools; `.golib.yaml`, `modules.json`,
  `packages.json`, the Makefiles, the cspell setup, the API text baselines
  and the `.verification` evidence are removed.
  [1511de1fda](https://github.com/faustbrian/go-cache/commit/1511de1fda0a3b09d411b68645408adadca69d29)

### Maintenance

- Correct the documented commands for integration tests, coverage and
  benchmarks. [4a045a716e](https://github.com/faustbrian/go-cache/commit/4a045a716ebf0323ada584a4e10df3ae78efed04)
- Update the former CI tools through v2.13.0 before switching to the
  repository scripts. These updates do not change the public module.
  [3f8485d054](https://github.com/faustbrian/go-cache/commit/3f8485d05494788494b83d75e0e24d085d42ec5e),
  [febe00c312](https://github.com/faustbrian/go-cache/commit/febe00c3128cf0fc2810e52ba308c2ef54c2ce41),
  [cfe8ab2130](https://github.com/faustbrian/go-cache/commit/cfe8ab21300aecc02e8676a9335de206484fcc9e)

## [4.3.1] - 2026-12-15

### Changed

- Move the live Redis and Valkey adapter integration tests into the
  non-releasable `integration` module. The cache module no longer requires
  testcontainers or the Docker client, so consumers no longer get them in
  their module graph. No import path or API changes.

## [4.3.0] - 2026-12-15

### Added

- `Cache.Remember(ctx, key, load)`, a shorthand over `GetOrLoad` for loaders
  that return a plain value; every loaded value is cached as found.
- `cachetest.NewMemory[K, V](t)`, which returns a ready in-memory cache that
  closes on test cleanup.

### Changed

- `New` now needs only `Backend`, `Keys` and `TTL`. An unset `Codec` selects
  `JSONCodec` version 1, an unset `Clock` selects `SystemClock` and a zero
  `MaxValue` selects 1 MiB. Configurations accepted before behave the same;
  typed-nil dependencies and a negative `MaxValue` are still rejected.
- Configuration errors from `New` name the failing field, for example
  `invalid cache configuration: Backend must not be nil`. They still match
  `ErrInvalidConfig`.

- Check the looked-up element directly in the memory backend and document
  the cache-owned load context for the Golib lint floor. Behavior is
  unchanged.

## [4.2.0] - 2026-10-29

### Added

- Add opt-in `LoadPolicy.InheritValues` and `LoadPolicy.Timeout`.
  `InheritValues` exposes the context values of the caller that admitted a
  flight, or the stale reader that started a background refresh, to the
  loader. Joiners' values are not visible, and caller cancellation and
  deadlines still never reach shared loads. `Timeout` bounds each loader
  call; a loader error after the bound matches `ErrLoader` and the new
  `ErrLoadTimeout`. Zero values keep existing behavior.

## [4.1.0] - 2026-10-29

### Added

- Add per-entry expiry. `LoadResult.Expiry` and `SetWithExpiry` accept
  `ExpireAt(deadline)` or `NeverExpire()`. A non-zero expiry replaces the
  fresh TTL, jitter and `NegativeTTL` for that entry. `StaleFor` still follows
  an absolute deadline. A passed deadline deletes the key, and Sliding TTL
  rejects explicit expiries. The zero `Expiry` keeps existing fixed-TTL
  behavior unchanged.

## [4.0.0] - 2026-10-22

### Changed

- Move the module to `github.com/faustbrian/go-cache/v4` and bind
  `adapters/service` to `github.com/faustbrian/go-service/v3`, so
  `Adapter.Component()` and `Readiness()` return Service v3 types.

### Removed

- Remove the deprecated `backend/memory`, `backend/redis`, `backend/valkey`,
  `cacheservice`, `observability/otel` and `observability/slog` compatibility
  paths. Import the matching `adapters/*` package; configuration and runtime
  semantics are unchanged. This removal precedes the 180-day window announced
  in the deprecation notices; v4 supersedes v3 under the security policy, so
  migrate instead of waiting for v3 fixes.

### Maintenance

- Raise the OpenTelemetry API and metric API minimums from 1.45.0 to 1.46.0
  and go-correlation from 1.1.1 to 1.1.2, selected by Service v3.

## [3.0.0] - 2026-10-22

### Security

- Build with Go 1.27.3 to address GO-2026-6809 in `crypto/x509`.
  Consumers should use Go 1.27.3 or newer.

### Changed

- Document callback lifetimes, generic value sharing, provider expiry differences
  and actual codec/resource limits without changing runtime behavior. Clarify
  construction, observer and backend-conformance guidance for callers.

- Adopt go-redis v9.22.0 at the `github.com/faustbrian/go-cache/v3`
  module path. Both Redis adapters continue to expose the full SDK
  `UniversalClient` in `Config.Client`; that interface now requires
  `AutoPipeline`, `AutoPipelineWithOptions`, `AsyncAutoPipeline`, and
  `AsyncAutoPipelineWithOptions`, together with the expanded SDK command
  interface. Custom client implementations must implement the new SDK
  contract before migrating all cache imports from `/v2` to `/v3`.
  Published v2 tags and their API baseline remain unchanged.
  Coexisting cache majors still share one Redis SDK through Go's minimal
  version selection: adding v3 can require updating custom Redis providers
  used by retained v2 imports as well.
- go-redis defaults now use five-second read/write timeouts instead of three,
  a derived six-second pool timeout instead of four, and retry backoffs of
  10 milliseconds to one second instead of 8 to 512 milliseconds. Review
  client timeout, retry, and TCP keepalive settings during migration; cache
  adapters still borrow the application-owned client and do not override
  its options or expand the supported standalone topology.

### Maintenance

- Update Testcontainers from 0.43.0 to 0.44.0 for Redis and Valkey
  integration fixtures, including its reaper-startup and exec-output
  handling fixes. Preserve the current Moby selection and standalone
  backend lifecycle, authentication, TLS and recovery contracts.
- Update the Moby client and compatible Docker API/connection dependencies
  used by the Redis and Valkey integration fixtures, retaining the cache
  API, Testcontainers version and standalone backend contract.
- Adopt Service 1.1.2 and its Correlation/Identifier dependencies while
  preserving canonical and legacy cache lifecycle ownership and readiness.
- Use Go 1.27.2 and compatible pinned CI tooling for standard-library
  security fixes, retaining the public Go 1.27.0 module minimum. Consumers
  must rebuild with patched Go to update their binaries' standard library.
- Update OpenTelemetry API and SDK dependencies from 1.44.0 to 1.45.0.
  Histogram exemplars now use time-unbiased sampling without retaining
  entire measurement contexts; collection also fixes stale aggregation
  state.

## [2.0.0] - 2026-09-30

### Added

- Add canonical memory, Redis, Valkey, service-lifecycle, OpenTelemetry, and
  slog integrations under `adapters/*` without changing their runtime
  contracts.
- Add `Shutdown(ctx)` for caller-bounded loader cleanup and publish a versioned
  repository threat model and risk register.

### Fixed

- Reject excess distinct-key foreground and stale-refresh flights before
  allocation or goroutine creation. `LoadPolicy.MaxFlights` defaults to 1024,
  includes queued and mutation-retained work, and is bounded to 65536;
  excess new keys return `ErrFlightLimit` without disclosing the key.
- Redact recovered loader panic values while retaining `ErrLoaderPanic`
  classification.
- Redact backend, loader, key-encoder, and codec diagnostics from public error
  text and `errors.As` while retaining stable `errors.Is` identities. Code that
  inspected concrete dependency errors must move diagnostics to the trusted
  dependency boundary.
- Bound `Close` so a cancellation-ignoring loader cannot block shutdown
  indefinitely.
- Keep completed load flights attached while an explicit mutation holds their
  publication lock, so a replacement loader cannot overwrite that mutation.

### Deprecated

- Deprecate the `backend/*`, `cacheservice`, and `observability/*` integration
  paths in favor of their `adapters/*` successors. Compatibility facades keep
  existing source, named type, error, ownership, lifecycle, redaction, and
  backend behavior during the documented migration interval.

### Changed

- Bound `MaxConcurrent` to 65536 and require it not to exceed `MaxFlights`.
  Existing-key coalescing and per-key waiter limits remain independent.
- Move these intentional stable-contract changes to the
  `github.com/faustbrian/go-cache/v2` module path. After v2 is published,
  consumers must update all root and subpackage imports; v1 remains on its
  existing behavior.
- Reject typed-nil backend, codec, clock, jitter, observer, key-encoder, meter,
  Redis and Valkey dependencies during construction instead of allowing later
  panics. `Shutdown(nil)` now returns `ErrInvalidConfig`.
- Remove public `Error.Cause`; use `errors.Is` for protected source identity and
  capture full dependency diagnostics only at a trusted dependency boundary.
- Recheck shutdown cancellation before load-publication admission. Successful
  shutdown joins all active loads; an incomplete shutdown can be followed by
  late publication from an already-admitted, cancellation-ignoring backend.

- Adopt the checksum-verified `go-library-tools` v1.4.0 CLI, schema-v2
  cohesion contract, and local `make cohesion` gate without changing cache
  runtime behavior.
- Pin reusable CI to the immutable v1.4.0 W14-enforcement workflow and enforce
  cohesion metadata in the repository's required CI contract.
- Resolve owned dependencies through their canonical public v1.0.0 module
  identities instead of bootstrap-shadowed archives.

- Replace copied repository tooling with the pinned `go-library-tools` v1.0.13
  contract while retaining package-owned policy and verification evidence.

### Documentation

- Publish the cache family's ownership, package-selection, lifecycle, backend,
  and supported-environment metadata, and link the README to the immutable
  v1.4.0 ecosystem index and family guidance.
- Align the documented minimum Go toolchain with the module manifest.

- Remove the dated release audit and replace the archived monorepo link with
  package-owned documentation.

## [1.0.0] - 2026-08-25

### Changed

- Upgrade `moby/go-archive` and `golang.org/x/crypto` to their current
  security-fixed releases and reconcile the resulting indirect dependency
  graph.

- Exclude intentional nested modules from root local-proxy archives so local,
  bootstrap, CI, and public module checksums describe the same source
  boundary.

- Track the pinned documentation-tool lockfile so clean CI checkouts install
  the exact validated cspell dependency.

- Reconcile standalone dependency checksums against deterministic current
  module archives so CI, local verification, and release consumers resolve
  identical content.

- Harden standalone documentation validation with deterministic spelling and
  link checks, package-specific documentation gates, and repository-local
  contributor guidance.

### Documentation

- Replace obsolete standalone-repository links and workflow claims with
  monorepo-canonical targets and current release guidance.

- Link the package README to package-owned documentation.

### Changed

- Publish the module from its standalone `github.com/faustbrian/go-cache` identity while preserving its documented API and behavior.
- Replace obsolete owned-module pseudo-version pins with the monorepo's local
  `v0.0.0` source-proxy coordinates; release tooling continues to emit exact
  `v1.0.0` dependency versions.
- Guard schema-prefix allocation arithmetic against the platform integer limit
  after enforcing the configured payload boundary.
- Remove unused CLI-related indirect dependencies from canonical module
  metadata.
- Pin owned sibling modules to exact resolvable main pseudo-versions so
  standalone and clean external consumers use immutable dependency content.

- OpenTelemetry API and metric SDK dependencies now use 1.44.x consistently
  after adding the service lifecycle adapter.
- Wait for Redis and Valkey readiness logs as well as listening sockets before
  running backend conformance tests.

### Compatibility

- Added a pinned module export baseline so incompatible public API changes
  fail the canonical repository gate.

### Added

- A `cacheservice` lifecycle adapter for explicit cache and Valkey resources,
  opt-in startup validation and readiness, and shared or transferred shutdown
  ownership.
- Atomic Valkey `SetIfOwned` publication guarded by an active lease owner and
  fencing token, with fail-closed ownership errors and typed cache support.
- Atomic `SetNegativeIfOwned` publication for authoritative absence under the
  same active lease and fencing-token guarantee.
- Typed cache API with explicit hit, miss, stale, and negative results.
- Bounded cache-aside loading, cancellation, panic cleanup, negative caching,
  stale policies, and refresh jitter.
- Versioned hashed key spaces and strict versioned JSON codec.
- Bounded memory, native go-redis/v9, and native valkey-go backends.
- Shared backend conformance suite and Testcontainers integration matrix.
- Redacted semantic events with OpenTelemetry and slog adapters.
- Exact production coverage, race, fuzz, leak, safety, benchmark, docs, and
  release automation.
- Authenticated and certificate-verified TLS integration coverage for every
  supported Redis and Valkey version.
- Operation-model backend fuzzer, minimized corpus, recovery tests, duplicate
  OTel construction test, and observer allocation benchmark.
- Semantic truth table, backend matrix, ownership/threat model, findings
  report, operations guide, and release verdict.

### Fixed

- Reject versioned JSON payloads whose schema-prefix allocation would overflow
  the platform integer size.
- Require Redis protocol readiness and an actual `NOAUTH` response before
  authenticated backend assertions begin.
- Run fuzz smoke campaigns for a deterministic execution count so the Go fuzz
  harness cannot report its own duration deadline as an application failure.
- Preserve successful same-instance `Set`, conditional mutation, and `Delete`
  precedence over foreground loads and stale background refreshes.
- Reject recursive same-cache loading with `ErrRecursiveLoad` instead of
  waiting on the active flight.
- Use relative server expiry so an injected clock is not confused with the
  Redis or Valkey server wall clock.
- Apply a portable 1 ms minimum server TTL instead of allowing Valkey `PX 0`.
- Strip process-local monotonic readings from portable deadlines so memory and
  serialized backends use the same wall-clock interpretation.
- Reject negative-cache deadline overflow before accessing the backend.
- Treat expired memory records as absent during deletion, matching Redis and
  Valkey.
- Require backend conformance to prove that read, write, and delete outages
  remain errors rather than misses or rejected mutations.
- Keep backend conformance failure messages compatible with standard Go error
  style so strict static analysis remains clean for downstream test suites.

[Unreleased]: https://github.com/faustbrian/go-cache/compare/v4.5.0...HEAD
[4.5.0]: https://github.com/faustbrian/go-cache/compare/v4.4.0...v4.5.0
[4.4.0]: https://github.com/faustbrian/go-cache/compare/v4.3.1...v4.4.0
[4.3.1]: https://github.com/faustbrian/go-cache/compare/v4.3.0...v4.3.1
[4.3.0]: https://github.com/faustbrian/go-cache/compare/v4.2.0...v4.3.0
[4.2.0]: https://github.com/faustbrian/go-cache/compare/v4.1.0...v4.2.0
[4.1.0]: https://github.com/faustbrian/go-cache/compare/v4.0.0...v4.1.0
[4.0.0]: https://github.com/faustbrian/go-cache/compare/v3.0.0...v4.0.0
[3.0.0]: https://github.com/faustbrian/go-cache/compare/v2.0.0...v3.0.0
[2.0.0]: https://github.com/faustbrian/go-cache/releases/tag/v2.0.0
[1.0.0]: https://github.com/faustbrian/go-cache/releases/tag/v1.0.0
