# Agent Instructions

## Project

`envtest-start` is a Go CLI that starts a controller-runtime envtest environment (API server + etcd) and writes a kubeconfig file. It lives at `github.com/feloy/envtest-start`.

## Build & test

```bash
# Build
go build -o envtest-start main.go

# Unit tests (no envtest binaries needed)
go test ./pkg/...

# Integration prereqs — must set KUBEBUILDER_ASSETS first:
go install sigs.k8s.io/controller-runtime/tools/setup-envtest@release-0.22
export KUBEBUILDER_ASSETS=$(setup-envtest use -p path)
```

Unit tests in `pkg/` use mocks and run without envtest binaries. Never skip them.

## Package design rules

Every new package under `pkg/` must follow this pattern:

- **Export a Go interface** (e.g. `type Interface interface { ... }`) that defines the package's public API.
- **Keep the concrete struct unexported** (e.g. `type myImpl struct { ... }`).
- **Constructor returns the interface** (e.g. `func New() Interface { ... }`).
- **Define internal interfaces for every external dependency** so they can be replaced by mocks in unit tests. Wrap concrete third-party types in a thin adapter if needed (see `pkg/envtestenv/envtestenv.go` for the pattern with `environment` / `envtestAdapter`).
- **Write unit tests** using mock structs (no real network, no real binaries). Cover the success path, error propagation from each dependency, and any non-trivial logic.

## CI

The GitHub Actions workflow (`.github/workflows/test.yml`) runs:
1. `go test ./pkg/...` — unit tests, before any envtest setup
2. Install + configure envtest binaries
3. `go build`
4. Integration smoke tests against a real envtest cluster

When adding a new package, no CI changes are needed — `./pkg/...` already covers it.

## Conventions

- `main.go` is a thin CLI shell: flag parsing and orchestration only. No business logic.
- No comments unless the *why* is non-obvious.
- Prefer Go stdlib and the already-present `k8s.io/*` and `sigs.k8s.io/controller-runtime` packages; add external dependencies only when they provide clear value.
- Module path: `github.com/feloy/envtest-start`.
