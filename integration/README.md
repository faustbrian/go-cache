# Cache adapter integration tests

This non-releasable module runs the Redis and Valkey adapters of
`github.com/faustbrian/go-cache/v4` against live servers started with
testcontainers, including TLS. It is a separate module so cache consumers do
not inherit testcontainers and the Docker client in their module graph.

The tests carry the `integration` build tag and need Docker. From the
repository root, `go.work` builds this module against the local source:

```sh
go test -tags integration ./integration/...
```
