# Backend guide

[Documentation index](README.md) · [Repository entry](../README.md)

## Memory

The memory backend is a concurrency-safe LRU bounded by both entry count and
retained bytes. Size includes backend key bytes and payload bytes. It evicts the
least recently used records until both bounds are satisfied and reports
eviction/expiration events when configured with an observer.

Expiration is lazy: reads and conditional mutations remove expired entries.
Stats does not sweep. Set accepts a structurally valid past StaleAt and the
record then expires on access; network Set instead rejects non-positive
remaining TTL. There is no janitor goroutine or timer. `MaxBytes` excludes Go
runtime, map, and list overhead, so production limits need headroom.

```go
backend, err := cachememory.New(cachememory.Config{
	MaxEntries: 50_000,
	MaxBytes:   128 << 20,
	Clock:      cache.SystemClock{},
})
```

Import this adapter as `github.com/faustbrian/go-cache/v4/adapters/memory`.

It is process-local and makes no durability or cross-process consistency claim.

## Redis with go-redis/v9

Construct and own the native client in the application, including TLS,
authentication, pooling, retries, and timeouts.

```go
client := redis.NewClient(&redis.Options{Addr: "redis:6379"})
backend, err := cacheredis.New(cacheredis.Config{
	Client: client, Clock: cache.SystemClock{}, MaxRecordSize: 1 << 20,
})
```

Import this adapter as `github.com/faustbrian/go-cache/v4/adapters/redis`.

The adapter bounds reads server-side before retrieving bytes, stores one
versioned record envelope, applies `NX`/`XX` atomically, and sets server expiry
to a relative duration ending at the record's stale deadline. Server expiry has
millisecond precision and positive sub-millisecond durations use 1 ms.
Portable records omit Go's process-local monotonic clock reading, matching the
Redis wire representation. MaxRecordSize includes the 21-byte header; it is
not the same bound as Cache.MaxValue. Local/server clock skew, command latency
and native retries can shift actual server retention from the local deadline.

## Valkey with valkey-go

Construct the native client with the desired authentication, TLS, routing, and
pool options.

```go
client, err := valkey.NewClient(valkey.ClientOption{InitAddress: []string{"valkey:6379"}})
backend, err := cachevalkey.New(cachevalkey.Config{
	Client: client, Clock: cache.SystemClock{}, MaxRecordSize: 1 << 20,
})
```

Import this adapter as `github.com/faustbrian/go-cache/v4/adapters/valkey`.

The Valkey adapter uses valkey-go's command builder and binary-safe values. Its
wire and conditional semantics match the Redis adapter, including the relative
hard deadline and 1 ms minimum.

It also implements `OwnershipBackend`. `SetIfOwned` and
`SetNegativeIfOwned` atomically check a compatible lease hash's exact owner and
fencing token before setting a positive or explicit negative cache record.
Obtain the opaque guard from `lease/valkey.Store.Guard`; do not derive lease
storage keys in application code. Both adapters must use the same standalone
Valkey deployment and an ACL that permits the cache key and guarded lease hash.
The protected script intentionally fails closed when the lease is missing or
expired.

## Ownership and shutdown

The application owns native Redis and Valkey clients and closes them after the
semantic cache. `Cache.Close` cancels cache loaders and waits for up to five
seconds; `Cache.Shutdown(ctx)` uses the caller's deadline. Neither closes a
supplied backend or network client. The memory backend has its own `Close`
method.

## Supported integration matrix

CI runs the shared contract and adapter failure tests against Redis 7.2, 7.4,
and 8.0, plus Valkey 9.0. Each matrix job covers standalone behavior,
authentication, certificate-verified TLS, bounded reads, expiry, atomic
conditions, protected publish ownership, outage errors, and client recovery.
The tests live in the non-releasable `integration` module and need Docker.
Run them from the repository root through `go.work`, so they test the
checked-out code rather than the published release:

```sh
GOWORK="$PWD/go.work" go test -tags integration -count=1 ./integration/...
CACHE_REDIS_IMAGE=redis:7.4 GOWORK="$PWD/go.work" go test -tags integration -count=1 ./integration/redis/...
CACHE_VALKEY_IMAGE=valkey/valkey:9.0 GOWORK="$PWD/go.work" go test -tags integration -count=1 ./integration/valkey/...
```

Standalone is the only release-supported network topology. Supplying a native
cluster, Sentinel, failover, or replica client is possible at the type level but
is not a support claim. Redirects, replica staleness, script routing, cross-slot
protected writes, and cross-node TLS remain unverified. Bulk cache methods are
sequential one-key operations and do not use pipelines or transactions.

Choose the next guide in the [documentation index](README.md)
or return to the [repository entry](../README.md) for installation and ownership.
