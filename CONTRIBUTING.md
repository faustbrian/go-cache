# Contributing

## Before Editing

1. Read the README, [`AGENTS.md`](AGENTS.md) and the affected API contract.
2. Start with `go test ./...` or a focused package/test selector.
3. Inspect direct consumers when changing a public or composition contract.
4. Preserve unrelated work and generated/corpus provenance.

An ordinary fix stays in this repository. It does not require sibling checkouts
or agent-goal ledgers.

## Changes

Keep commits focused and conventional. Update changelogs for material public
behavior, compatibility or adoption changes, not CI-only administration.
Public API changes require compatibility
evidence and documentation. Specification behavior requires a decision record,
fixture coverage, and interoperability evidence.

New direct dependencies and dependency updates must follow the
[dependency governance policy](AGENTS.md#dependencies-and-supply-chain). Package-local
update bots are forbidden; the root policy owns every module and action update.

Specification-backed changes must follow the
[specification governance contract](AGENTS.md#design), update
the affected stable decision entries, and complete the Specification Decisions
section of the pull request template. An unresolved interpretation or stale
source pin is release-blocking; peer behavior cannot silently select policy.

Mutation testing is optional and local, not a PR prerequisite. Investigate viable survivors and add focused regressions for real
defects; moving a campaign off PRs does not waive a confirmed correctness or
security defect. Equivalent/invalid mutants retain reviewed narrow dispositions.

Do not add package-local workflows, permanent replacements, machine-specific
paths, bypass flags, broad mutation exclusions, or aggregate quality metrics
that hide a failing package.

## Verification

For ordinary source work, untagged `go test ./...` runs deterministic tests,
fuzz seeds and saved corpus regressions without enabling the service integration
tests.

`scripts/check.sh` runs the same checks as CI: `go vet`, `go test` (with
`-race` for the root module), the glippy lint configured in `.glippy.toml`,
govulncheck and gosec, for every module. Tool versions are pinned in
`tools/go.mod`, so the Go toolchain is the only prerequisite. Run one step with
`scripts/check.sh test` (or `build`, `vet`, `lint`, `vuln`, `gosec`).
`API_BASE=<commit> scripts/check.sh api` fails on incompatible API changes to
the root module since that commit; CI runs it against the pull request's base.
CI also renders every package's documentation, runs the `Example` tests and a
short fuzz smoke for each registered fuzz target.

The live Redis and Valkey adapter tests live in the non-releasable
`integration` module and carry the `integration` build tag. They start their
servers through testcontainers, so they need Docker. CI runs them through the
repository's `go.work`, against the code in the checkout rather than the cache
release pinned in that module's `go.mod`:

```bash
GOWORK="$PWD/go.work" go test -tags integration -count=1 ./integration/...
```

See [backend integration guidance](docs/backends.md#supported-integration-matrix)
for the supported service versions and backend assertions.

Documentation changes need relevant structure, links and examples, not unrelated
runtime work. Public API, concurrency and backend/lease boundaries retain their
affected compatibility, race or real-service integration checks.

For active exploration, select one fuzz target and a small budget:

```bash
GOMAXPROCS=2 go test -run '^$' -fuzz '^FuzzKeySpace$' -fuzztime=2s -parallel=1 -timeout=2m .
```

glippy accepts the existing findings recorded in each module's
`.glippy-baseline.json`; new findings fail. Fix a finding, or suppress it
inline with `//glippy:ignore <rule> <reason>`. Secret scanning runs gitleaks
with `.gitleaks.toml`:

```bash
GOWORK=off go tool -modfile=tools/go.mod gitleaks git --config=.gitleaks.toml --redact --no-banner .
```

Reviewed false positives go in `.gitleaksignore` as exact finding fingerprints.
Report unavailable or failed checks honestly; a fast local pass is not
hosted-CI qualification.

## Adding A Module

Follow [repository structure policy](AGENTS.md#repository-structure). New modules
require an explicit purpose, ownership boundary, dependency review, full
quality gates, documentation, changelog, license, security policy and
compatibility plan.
