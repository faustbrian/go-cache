# Compatibility and SemVer policy

[Documentation index](README.md) · [Repository entry](../README.md)

The module requires Go 1.27.0 or newer. CI selects the toolchain
from `.go-version`.

Before `v1.0.0`, minor releases may change public APIs with changelog and
migration notes. Starting with `v1`, SemVer applies to:

- exported interfaces, types, functions, methods, constants, and errors;
- `errors.Is` identities and hit/miss/stale semantics;
- key prefix, hashing, encoding, and version behavior;
- TTL, stale, sliding, negative, jitter, loading, and shutdown behavior;
- built-in codec and wire-envelope compatibility;
- backend conditional, expiration, size, and conformance behavior;
- ownership guard shape, protected-write errors, and atomic Valkey comparison;
- portable deadlines and their wall-clock interpretation;
- metric names, units, and label sets.

Each major version has its own import path. The current module no longer
ships API text snapshots. To compare it with a released v4 commit, run
`API_BASE=<commit> scripts/check.sh api` from the repository root in a
checkout that contains both revisions. The check reports incompatible
public API changes. Pull requests use the base commit for that comparison.

Version 3 retains the Redis configuration's SDK `UniversalClient` type while
adopting its expanded v9.22 method set. This changes the accepted custom-client
contract and therefore requires a major version, not merely because the SDK
version changed. See the v2-to-v3 migration guide.

Adding a method to an exported interface is breaking. Changing a miss into an
error (or an error into a miss), changing key output, accepting previously
rejected ambiguous policy, or changing stored bytes incompatibly requires a
major release unless gated behind a new explicit API/version.

Supported backend integration versions for the initial release are Redis 7.2,
7.4, and 8.0, and Valkey 9.0. Older server versions may work but are not covered
by the release matrix.

The supported topology is standalone with optional password authentication and
verified TLS. Cluster, Sentinel, automatic failover, redirects, and replica
reads are outside the initial compatibility promise even when the supplied
native client exposes them. Adding a tested topology expands the compatibility
matrix and requires explicit changelog and operations guidance.

Choose the next guide in the [documentation index](README.md)
or return to the [repository entry](../README.md) for installation and ownership.
