# PROJECT KNOWLEDGE BASE

**Generated:** 2026-10-30
**Commit:** none (no commits yet; tree untracked)
**Branch:** main

## OVERVIEW

Go IPAM client library (`github.com/appvia/ipam`, module root = client entrypoint) that keeps CIDR pools as JSON documents in object storage and coordinates writers only through conditional writes (CAS). Ships the cobra CLI `ipam`. Go 1.27.3 / golangci-lint 2.14.0 pinned in `mise.toml`.

## STRUCTURE

```text
ipam/
├── *.go              # package ipam: Client, pools, allocations, Open URL parser
├── internal/alloc    # pure in-memory CIDR math (Next/explicit, netipx); no I/O
├── internal/document # v1 JSON codec, envelope + schema_version check, testdata/*_v1.json
├── storage/          # Storage interface + memory/local/s3/azblob backends + storagetest contract
├── cmd/ipam/         # CLI (cobra), exit codes, `ipam doctor`
└── scripts/emulators # Azurite/MinIO start/stop + Go probe for integration runs
```

## WHERE TO LOOK

| Task | Location | Notes |
|------|----------|-------|
| Client options, retry/backoff, per-pool mutex | `client.go` | defaults: 8 attempts, 10ms base, 250ms cap |
| Pool create/delete/update, incarnations, residue | `pool.go`, `doc.go` | `doc.go` is the design contract; read it first |
| Allocate/Release/update allocation | `allocation.go` | CAS on the authoritative `allocations/<id>.json` is the linearization point after migration |
| Backend URL grammar | `open.go` (`OpenStorage`, `parseOpenURL`) | security boundary, see ANTI-PATTERNS |
| Sentinels, `OpError{Op,Pool,ID,Reason,Err}` | `errors.go` | Reasons: `contention`, `pool_incomplete`, `pool_exists`, ... |
| ID/CIDR canonicalisation | `canonical.go`, `validate.go` | pool ID `^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`; alloc IDs UUIDv7 |
| Doc encode/decode | `document.go` -> `internal/document` | |
| Runnable examples | `example_test.go` | `go test -run Example .` |

## CODE MAP

Centrality unmeasured (gopls not used); roles from source.

| Symbol | Type | Location | Role |
|--------|------|----------|------|
| `Client` / `New` / `Option` | struct/func | `client.go` | entrypoint over a `storage.Storage` |
| `Open` / `OpenStorage` | func | `open.go` | URL -> backend (-> Client) |
| `WithMaxAttempts` | Option | `client.go` | `0` = retry until ctx ends; negative rejected |
| `ErrNotFound/ErrConflict/ErrPoolExhausted/ErrInvalidCIDR/ErrInvalidArgument/ErrUnsupportedSchema` | var | `errors.go` | public sentinels; CLI maps them to exit codes |
| `storage.Storage` | interface | `storage/storage.go` | Get / CreateIfAbsent / PutIfMatch / DeleteIfMatch / List |
| `storagetest.Run` | func | `storage/storagetest/contract.go` | backend contract suite |

## CONVENTIONS

- Two docs per pool: `pools/<id>.json` + `allocations/<id>.json`, same random 16-byte hex `incarnation`; bridge reads use the legacy `reservations/<id>.json` key before explicit migration. Usable only when exactly one authoritative allocation-state document exists and matches the pool incarnation. Mismatch on every attempt -> `pool_incomplete` (wraps `ErrNotFound`); both keys -> migration conflict.
- Child pool create order: parent carve-out (`pool:<child>:<incarnation>`) -> child allocation-state document -> child pool doc. Before migration the bridge keeps the legacy `reservations` key for compatibility. `CreatePool` only ever `CreateIfAbsent`s and never adopts a doc it did not write; `DeletePool` clears all residue shapes; it never scans for abandoned carve-outs.
- Retry loop: read version -> mutate -> `PutIfMatch`/`DeleteIfMatch`; `ErrPreconditionFailed` -> re-read + full-jitter backoff (`waitRetry`); exhaustion -> `contentionError`.
- `storage.ErrUnknownOutcome` (request may have landed): treat like a conflict but FIRST re-read and check whether our own write landed (allocation ID / incarnation / metadata equality). Never treat it as success or as a plain failure.
- In-process per-pool mutex (`poolLock`) is only a contention optimisation; correctness must hold with `withoutPoolLocks()` (model tests run both ways).
- Long-lived callers (Terraform provider, services): `WithMaxAttempts(0)` + `context.WithTimeout`; default 8 attempts can surface transient `pool_incomplete` on concurrent same-spec creates.
- Documents validate `schema_version`; missing is invalid and unknown values -> `ErrUnsupportedSchema`. Pool doc: v1 iff strategy is `lowest`, else v2 with `strategy`. Migrated allocation-state doc: v3 with kind `allocations`, `cooldown` (nullable) and `released`; the bridge's legacy reservations doc uses v1 iff no cooldown/release records, else v2. v1 bytes of lowest/no-cooldown pools must stay unchanged. A new schema needs a new codec branch + `internal/document/testdata/*_vN.json`, never a silent reinterpretation.
- `UpdatePoolPolicy` = up to two non-atomic CAS writes (pool doc, then the authoritative allocation-state doc); repeating the call completes a partial update. `--no-cooldown` clears all release records.
- `ListPools` returns partial results plus `*UnsupportedPoolsError` for pools it can't decode.
- Every file starts with the `Copyright 2026 Appvia Ltd.` / `SPDX-License-Identifier: Apache-2.0` header (goheader lint). `wsl_v5` is on: blank lines around blocks/returns.
- Errors wrap with `%w` and keep sentinel identity; `errors.Join` for multi-cause.

## ANTI-PATTERNS (THIS PROJECT)

- NEVER weaken `open.go` guards: user-info, fragments, control chars, `//`/`.`/`..` segments, unknown query keys, repeated params, azblob query (SAS) and ports, non-http(s) S3 endpoints, IP-literal buckets are all rejected on purpose. Tests in `open_test.go`/`open_message_test.go` pin them.
- NEVER echo the raw URL, connection string, keys or tokens in error text (`argumentError`, `invalidURL` give reasons only). Credentials come from env, never the URL.
- NEVER add locks/leases as a correctness mechanism; storage CAS is the only one.
- NEVER let `DeletePool`/`Release` remove a document carrying another incarnation (`deleteOwnDocument`).
- Do not release a `pool:<child>:<incarnation>` carve-out while a `CreatePool` for that child may still run.

## COMMANDS

```bash
make build              # go build -ldflags "-X main.version=$(VERSION)" -o ipam ./cmd/ipam
make test               # go test ./... -count=1 -race -timeout 20m
make test-integration   # emulator tests only: ./storage/azblob, ./storage/s3, cmd/ipam TestDoctor{Azurite,S3Emulator} (needs emulators/env)
make lint               # golangci-lint run + scripts/license-headers.sh --check
make license-headers    # add missing Copyright/SPDX headers to tracked files (.go .sh .tf .yml .yaml .toml Makefile .gitignore)
make test-scripts       # scenario tests for scripts/license-headers.sh
make lint-docs          # markdownlint-cli2 over every Markdown file (.markdownlint-cli2.jsonc)
go test -run Example .
GATE_SEEDS=200 go test -run 'TestLifecycleStressMemory' -race .   # memory stress seeds (default 20; GATE_OFFSET shifts)
GATE_LOCAL_SEEDS=10 go test -run TestLifecycleStressLocal -race . # local seeds (default 3; GATE_LOCAL_START)
GATE_CREATE_ITERATIONS=1000 go test -run TestCreatePoolRaceLocalLoop .
```

## NOTES

- CI (`.github/workflows/test.yml`): `go test ./...` on ubuntu, macos and windows (`-race` on ubuntu only via `make test`); a separate ubuntu `lint` job runs golangci-lint and the license header check; a `lint-docs` job runs `make lint-docs`; emulators + probe + `make test-integration` on ubuntu. Test and release jobs install tools only through SHA-pinned `jdx/mise-action`, with `MISE_LOCKED=1`, `GOTOOLCHAIN=local`, and setup caching disabled. Versions live only in `mise.toml`; commit `mise.lock` and `.mise/locks/` alongside pin changes. `TestConstitutionCIII4Toolchain` guards this policy.
- Headers: `scripts/license-headers.sh` adds/checks the Apache-2.0 header on non-Go files too (CI step `License headers`); golangci `goheader` enforces Go files. `testdata/`, `docs/` and `templates/` are skipped.
- Cross-process tests re-exec the test binary via `IPAM_CROSS_PROCESS_WORKER`/`IPAM_CROSS_PROCESS_DIRECTORY` (root) and `IPAM_LOCAL_CROSS_PROCESS_DIR`/`IPAM_LOCAL_FRESH_DIR` (storage/local); do not set them by hand.
- `.omo/` and `.codegraph/` are gitignored tooling state; the probe writes `.omo/evidence/emulators.json`.
- `client_attempt*_test.go`, `client_gate_regression_test.go` are regression suites for past races; keep them when refactoring.

<!-- BEGIN agentic-delivery -->
This repository takes part in Appvia spec-driven agentic delivery. `appvia/agentic-delivery` manages the section between the markers through repo-sync; the rest of this file belongs to this repository.

## How work arrives

- Requirements become OpenSpec changes under `openspec/` (in this repo or the product's spec repo). Each change is sliced into Story, Enabler and Bug issues in the repo that changes.
- Each Story has six sections: Spec, What to build, Acceptance criteria, Constraints, Test expectations, Hints. Those sections are the whole build contract. Dependencies are GitHub Blocked by links on the issue.
- A delivery engineer applies `gate:ready` (G4) to a Story, Enabler or Bug once it is `stage:ready`. The build starts straight away unless a Blocked by issue is still open; then the router comments and waits, and builds once every blocker is closed as completed. A blocker closed as not planned or duplicate is refused with `needs:human`. It's refused if the issue carries `needs:split`, `needs:human` or `needs:clarification`, its Project Size is L or XL, it fails Story lint, or its Project Agent is unset.
- The Project's **Agent** field picks the build agent: `implementer-low` for small work confined to one module, `implementer-high` for everything else. Slicing sets it through materialise, from `executor:` in `tasks.md`. When it's unset, readiness-check or a delivery engineer sets it.
- Stories larger than M are refused with `needs:split`. A delivery engineer can apply `agent:split` to a Story or Enabler with `needs:split` and Size L or XL, and the control plane replaces it with 2 to 6 siblings of size M or smaller and closes it as not planned. Or split it by hand. Bugs are never split.
- One Story is one agent session and one pull request.

## Rules for agents

1. Follow the constitution, `openspec/constitution.md` in the product's spec repo.
2. Build exactly what the Story asks: every acceptance criterion, within every constraint, and nothing more.
3. Prove each cited scenario with the proof kind the Story's Test expectations name, within what constitution C-II.1 allows (C-II.7): a named test that carries its ID, such as `AUTH-R007.S2`, for behaviour, otherwise a CI check, inspection or review. Write no test C-II.6 rules out. A Bug fix starts with a failing regression test, committed alone as `test: reproduce <ID>` before the fix. A Bug that cites a constitution rule (`openspec/constitution.md#C-n.m`) instead commits `test: reproduce C-n.m` first, adding or tightening the automated check that proves the rule.
4. Respect the Story's Constraints. If the Story is contradictory or can't be built as written, say so instead of improvising.
5. End the PR description with a `## Final verification` section holding four unticked rows: F1 Story compliance, F2 Code quality, F3 Test evidence, F4 Spec fidelity. Under F1, justify every changed file outside the Story's Hints; under F4, map each AC to its proof. pr-verify reviews and ticks the rows.
6. The control plane's implement stage opens the ready pull request or updates the existing one after review. Agents never write closing keywords; the control plane supplies the Story reference. Never merge, approve reviews or add `gate:*` labels.
7. Never commit real data, client identifiers or credentials.
8. Pin dependencies to exact versions and actions to full commit SHAs.
9. Use the skills in `.github/skills/` for stack conventions (build, test, lint commands).
<!-- END agentic-delivery -->
