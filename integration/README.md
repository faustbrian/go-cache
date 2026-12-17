# Cache adapter integration tests

This non-releasable module runs the Redis and Valkey adapters of
`github.com/faustbrian/go-cache/v4` against live servers started with
testcontainers, including TLS. It is a separate module so cache consumers do
not inherit testcontainers and the Docker client in their module graph.

The tests carry the `integration` build tag and need Docker.

With `GOWORK=off` this module builds against the cache release named in its
`go.mod`, not against the code in the checkout. The CI integration step runs
it through the repository's `go.work` against the checked-out code instead.
Run the same locally from the repository root:

```sh
GOWORK="$PWD/go.work" go test -tags integration -count=1 ./integration/...
```
