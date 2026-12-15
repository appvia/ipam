---
name: go
description: Use when building, testing or fixing Go code whose toolchain is pinned in mise.toml. Covers the module and toolchain pins, the gofmt, vet, golangci-lint and test loop, and Appvia type, error, context and test conventions. Load with the programming skill.
---

# Go with a mise-pinned toolchain

## Setup

- Go comes from mise (`go = "<exact>"` in `mise.toml`) and `GOTOOLCHAIN=local`, so the `go` and `toolchain` lines in `go.mod` must not ask for a newer Go than the pin. Never let `go` download a toolchain.
- Modules are already downloaded. Don't run `go get -u` or widen a version: add or bump a dependency only when the Story needs it, then run `go mod tidy` and commit `go.mod` and `go.sum`.
- `golangci-lint` is installed. Use the repo's `.golangci.yml` as it is; don't disable linters to get a clean run.

## The loop

Run these before every commit, and fix what fails before moving on. Use the repo's `Makefile`, `Taskfile.yml` or CI targets when it has them.

1. `gofmt -l .` must print nothing (`gofmt -w <files>` to fix)
2. `go vet ./...`
3. `golangci-lint run --fix ./...` to apply the auto-fixes for whitespace and style linters such as `wsl_v5` and `godot`, then review what it changed
4. `golangci-lint run ./...` must pass; fix what `--fix` could not by hand
5. `go test ./...`, with `-race` when the repo's CI uses it

## Type and design rules

- Parse at the boundary. HTTP, CLI, config and queue input becomes a domain type built by a `NewX(...) (X, error)` constructor that rejects bad values. Inside the domain, trust the type.
- Give distinct concepts their own named types (`type UserID string`) and convert explicitly at the boundary.
- Model a closed set of variants as a sealed interface (an unexported marker method) handled with a `type switch`. Handle every case; if the repo runs the `exhaustive` linter, keep it passing.
- `context.Context` is the first parameter of anything that does I/O or may block. Never call `context.Background()` below `main` or a test. Every goroutine has a way to stop; prefer `errgroup` over bare `go` statements.
- Inject the clock (`func() time.Time` or a small interface) instead of calling `time.Now()` in domain code.
- Accept interfaces where the caller needs to substitute, and return concrete types. Define an interface in the package that uses it, not the one that implements it.
- Keep `main` thin: it wires configuration and dependencies, and the logic lives in `internal/`.

## Error conventions

- Return `(T, error)`. Never `panic` in library code, and never discard an error with `_ =` unless a comment says why it is safe.
- Wrap with context: `fmt.Errorf("load tenant %s: %w", id, err)`. Check with `errors.Is` and `errors.As`, never by comparing strings.
- Export a sentinel (`var ErrNotFound = errors.New("not found")`) or a typed error struct for anything a caller branches on.
- Handle an error once: either return it or log it and recover, never both.
- Give every HTTP client and server timeouts; don't use `http.DefaultClient` for outbound calls.
- Log with `log/slog` unless the repo already uses another logger.

## Test conventions

- Tests sit beside the code in `_test.go` files. Use table-driven tests with `t.Run(tc.name, ...)` for cases that differ only in inputs.
- Name a test after the behaviour, and cite the acceptance criterion's scenario ID when there is one: `t.Run("TENANT-R002.S1 rejects invites from non-admins", ...)`.
- Every bug fix starts with a failing regression test.
- Use `t.TempDir()`, `t.Setenv()` and `httptest.NewServer` for isolation. No fixed sleeps: wait on a channel or condition with a timeout.
- Use the assertion library the repo already uses (`testing` alone or `testify`). Don't add a second one.

## Data rule

Never put real data, client identifiers or credentials in code, tests, fixtures, commits or logs. Use made-up names (`tenant-a`, `user@example.com`) and obviously fake secrets (`dummy-token`).
