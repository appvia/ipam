# Technical Design: Reject ambiguous allocation requests

**Spec**: `specs/REQ-000015-reject-host-bits-and-zero-value/spec.md`
**Created**: 2026-12-09
**Status**: Draft for G3
**Risk rating**: See [threat-model.md](threat-model.md); the threat model is authoritative.

## Summary

Add a strict caller-request boundary for allocation only. It rejects an invalid
selector shape before parsing a CIDR, rejects an explicit CIDR whose host bits
would be removed, and suggests the exact masked network. The check runs before
pool-state idempotency and selection, so rejected requests do not change
allocation or release state. `ipam alloc create` continues to pass parsed input
to the library and inherits the same error category and correction; the existing
CLI mapping keeps usage exit status `2`. Existing child-pool creation and stored
document decoding retain their canonicalizing behavior. This satisfies
AC-1..AC-20 and NFR-1..NFR-4 without changing storage or document schemas.

## Technical context

**Languages and versions**: Go 1.27.3 and golangci-lint 2.14.0, exact-pinned in
`mise.toml`; Cobra v1.10.2 and runtime dependencies remain exact-pinned in
`go.mod` and `go.sum`.

**Stack decision**: [ADR-0001-stack.md](decisions/ADR-0001-stack.md). Retain
the existing Go library and Cobra CLI, using the `go`, `programming` and
`ac-test-mapping` skills. Build with `make build`, test with `make test`, and
lint with `make lint` and `make lint-docs`.

**Repositories touched**: `appvia/ipam` only.

**Storage**: No storage, schema, key, backend or region change. Rejected caller
input is stopped before `readPoolStateWithKey` and the allocation CAS path.

**Testing**: Existing Go unit, race, CLI harness and cross-platform suites;
deterministic in-memory and recording stores with synthetic CIDRs.

**Constraints**: AC-1..AC-20, NFR-1..NFR-4; preserve storage reads,
pool-creation canonicalization, child-pool behavior, idempotent canonical
replay, release state, existing placement and policy, and provider compatibility.

## Constitution check

| Principle | How the design complies | Exception (approved at G3 when listed here) |
| --- | --- | --- |
| I. Security baseline | All untrusted range input is parsed once at the public boundary. Selector-shape and canonicality checks occur before storage idempotency or mutation. Error text exposes only caller input and its deterministic masked correction; no endpoint, credential or stored metadata is added. No dependency, authentication, authorisation or external integration changes. | None. |
| II. Test standards | Every behavioral AC maps below to a named test that exercises the library or CLI. State preservation is checked through repository-owned storage APIs, not prose assertions. | None. |
| III. Technology choice | Existing exact-pinned Go/Cobra stack is retained and recorded in ADR-0001-stack. No package, tool or CI change is needed. | None. |
| IV. Accessibility | The user interface is text-only CLI output. Diagnostics remain plain, actionable and independent of colour or formatting. | None. |
| V. Data handling | Design and tests use synthetic RFC-style CIDRs and contain no personal data, client identifiers, credentials or production values. | None. |

## Existing code and patterns

| Evidence | Pattern relied on | Trace |
| --- | --- | --- |
| `allocation.go:25-104`, `Client.Allocate` / `allocateWithStatus` | Public allocation validation happens before the pool lock and before `allocateAttempt`; keep the strict boundary there so every rejection precedes idempotency and CAS. | FR-1, FR-2, FR-3, FR-6, AC-1..AC-3, AC-7, AC-12, NFR-1 |
| `allocation.go:723-741`, `canonicalAllocationRequest` | This helper currently interprets `PrefixLength == 0` as next `/0` and calls `canonicalNetPrefix`, which masks host bits. Do not change its output for internal child-pool canonicalization; add a strict caller policy at the public boundary. | FR-1..FR-4, FR-7, AC-6, AC-13, AC-14, AC-18 |
| `canonical.go:23-51`, `canonicalPrefix` / `canonicalNetPrefix` | Reuse the canonical representation, mapped-IPv4 conversion and masking rules, but compare before applying the canonical result for a caller allocation. | FR-2, FR-5, AC-1, AC-2, AC-16, AC-20, NFR-2 |
| `allocation.go:109-147`, `allocateAttempt` | Existing-ID replay reads state only after boundary validation. Preserve canonical-request idempotency and reject invalid retries before `requestsEqual`. | FR-5, FR-6, AC-7, AC-19 |
| `cmd/ipam/commands.go:668-731`, `allocCreateCommand` | CLI already requires exactly one changed flag, parses an explicit CIDR, and delegates to `Client.Allocate`; preserve this single validation owner. | FR-5, AC-8..AC-11, AC-17 |
| `cmd/ipam/main.go:111-133`, `exitCode` | `ErrInvalidCIDR` and `ErrInvalidArgument` already map to usage status `2`; no exit-code change is required. | AC-8..AC-11, NFR-3 |
| `pool.go:775-814` and `pool.go:842-856`, `validatePoolSpec` / `poolMatchesSpec` | Child-pool requests and replay intentionally use the existing canonical helper. Preserve their host-bit and mode behavior because pool creation is explicitly out of scope. | FR-7, AC-13, AC-14 |
| `errors.go:17-42`, public sentinels and `OpError` | Wrap `ErrInvalidCIDR` and `ErrInvalidArgument` so direct callers can use `errors.Is`; keep the operation/pool/allocation context. | FR-2, FR-5, AC-1..AC-3, AC-8, AC-9 |
| `client_test.go:206-251` and `cmd/ipam/main_test.go:1083-1160` | Extend existing allocation/idempotency and CLI validation suites rather than creating a parallel test style. | AC-1..AC-12, AC-19, NFR-1..NFR-3 |
| `specs/BASE-0003-allocations/spec.md:40-68` and `specs/BASE-0005-input-validation/spec.md:23-58` | The allocation baseline's deprecated masked replay and zero-value `/0` interpretation are superseded for caller allocations; pool canonicalization remains intact. | FR-7, AC-5..AC-7, AC-13, AC-14 |
| `CHANGELOG.md` and `README.md` allocation examples | Add one breaking-change migration note adjacent to existing release constraints; keep normal canonical examples. | FR-8, AC-15, NFR-4 |

## Components

| Component | Repo | Responsibility | Acceptance criteria / constraint |
| --- | --- | --- | --- |
| Strict caller request parser | appvia/ipam | Determine exactly one allocation mode, distinguish explicit host bits from canonical input, produce the canonical request, and preserve wrapped sentinels. | FR-1..FR-4, AC-1..AC-9, AC-16..AC-20, NFR-1..NFR-3 |
| Public allocation boundary | appvia/ipam | Invoke strict parsing before identity replay, pool-state reads and CAS; leave generated-ID, metadata and normal selection behavior intact. | FR-5, FR-6, AC-7, AC-12, AC-19 |
| CLI allocation delegation | appvia/ipam | Preserve exactly-one-flag validation, delegate valid syntax to the strict library boundary, and display the resulting actionable error with status `2`. | FR-5, AC-8..AC-11, AC-17, NFR-3 |
| Regression suite | appvia/ipam | Cover IPv4, IPv6, mapped IPv4, shape, omission, full-width, replay and no-write/state-preservation paths through library and CLI. | AC-1..AC-20, NFR-1..NFR-3 |
| Release guidance | appvia/ipam | Add the breaking behavior, migration actions and provider-compatible release warning to `CHANGELOG.md`. | FR-8, AC-15, NFR-4 |

## Caller allocation protocol

1. Keep `AllocationSpec` as the public request type. Its `PrefixLength == 0`
   and invalid `CIDR` values represent no selected next-available mode; an
   explicit full-family range is selected through `CIDR` (`0.0.0.0/0` or `::/0`)
   (FR-3, FR-4; AC-3, AC-6, AC-18).
2. Validate selector shape first: a valid explicit `CIDR` plus nonzero
   `PrefixLength` is `ErrInvalidArgument`; neither a valid explicit `CIDR` nor
   a nonzero `PrefixLength` is also `ErrInvalidArgument`. Do not inspect or
   normalize the CIDR after the shape failure (AC-3, AC-9, AC-17).
3. For an explicit request, derive its canonical representation with the
   existing `canonicalNetPrefix` rules. Determine host-bit loss in the request's
   effective address family: native IPv4/IPv6 compares the original prefix to
   its mask; mapped IPv6 compares the unmapped address and adjusted prefix
   length to its mask. Preserve invalid-syntax, zone and mapped-prefix-shorter-
   than-`/96` classification as `ErrInvalidCIDR` (FR-1, FR-2; AC-1, AC-2,
   AC-20, NFR-2).
4. If masking would change the network address, return an `OpError` wrapping
   `ErrInvalidCIDR`. Its text names one correction, using canonical IPv4 for a
   mapped input and canonical native notation otherwise. Do not return a request
   or continue to storage (AC-1, AC-2, AC-7, AC-8, AC-16, AC-20).
5. If the request is canonical, return the same `Request` currently produced.
   Existing explicit and next-request idempotency, containment, overlap,
   cooldown, retry and CAS behavior then continue unchanged (AC-4, AC-5,
   AC-18, AC-19).
6. The CLI keeps its exact-one-changed-flag check before opening the client.
   For syntactically valid host-bit input it calls `Client.Allocate` and passes
   through the resulting `OpError`, giving the library and CLI the same
   correction and the existing `2` exit status (AC-8..AC-11, AC-17, NFR-3).

## Child-pool and stored-document boundary

The strict caller request parser is not substituted for the helper used by
`validatePoolSpec` or child-pool replay. Those paths keep accepting and
canonicalizing child-pool requests exactly as before. Document decoding and
stored-record validation also remain unchanged. This is a deliberate boundary,
not a second public allocation policy: only `Client.Allocate` creates an
ordinary caller allocation, while child-pool creation is part of pool lifecycle
(FR-7, AC-13, AC-14; spec out of scope).

## Contracts

- [contracts/allocation-validation.md](contracts/allocation-validation.md):
  public `AllocationSpec`, errors, CLI translation, mapped-address correction
  and state guarantees.

## Data model

See [data-model.md](data-model.md). No persisted entity or wire format changes.

## Decisions

- [ADR-0001-stack.md](decisions/ADR-0001-stack.md): retain the exact-pinned Go/Cobra stack.
- [ADR-0002-caller-allocation-boundary.md](decisions/ADR-0002-caller-allocation-boundary.md): validate caller allocation requests before canonicalization and scope the change to `Client.Allocate`.
- [ADR-0003-selector-and-migration.md](decisions/ADR-0003-selector-and-migration.md): reserve zero `PrefixLength` for omission and migrate callers through release guidance.

## Rollout

1. Release the library and CLI together with strict validation, named tests and
   the breaking `CHANGELOG.md` note (FR-8, AC-15, NFR-4).
2. State that ordinary allocation callers must submit a canonical `CIDR` or a
   nonzero `PrefixLength`, and that whole-family next requests use an explicit
   `/0` `CIDR` (AC-3, AC-6; ASM-1 and ASM-2).
3. Coordinate the dependent Terraform provider release even though provider
   CIDR validation is unchanged: the provider must consume a version compatible
   with the library behavior and the release must not advertise a mismatched
   dependency set (FR-8, provider-compatible constraint).
4. No data migration is required or performed. Rollback is a normal product
   release rollback; already rejected requests have written no state and stored
   documents have not changed (FR-7, NFR-1).

## Validation and AC-to-test map

These are proposed proof names; this design does not claim they have run.

| Acceptance criteria | Proof | Named test, check or review |
| --- | --- | --- |
| AC-1, AC-2, AC-16, AC-20 | test | `TestAllocateAC1RejectsHostBitsIPv4`, `TestAllocateAC2RejectsHostBitsIPv6`, `TestAllocateAC16RejectsEachHostBitRange`, and `TestAllocateAC20RejectsMappedHostBits`; each verifies one exact correction, `errors.Is(ErrInvalidCIDR)` and unchanged state. |
| AC-3, AC-9, AC-17 | test | `TestAllocateAC3RejectsOmittedMode` and `TestAllocateAC17SelectorShapePrecedesCIDR`; assert `ErrInvalidArgument`, actionable missing/shape diagnosis, and no allocation. Add CLI variants in `TestAllocCreateRejectedRequestsExitTwo`. |
| AC-4 | test | `TestAllocateAC4KeepsNextAvailableAllocation`; valid nonzero prefix lengths follow existing placement/policy and exact-result checks. |
| AC-5 | test | `TestAllocateAC5KeepsExplicitCanonicalRequest`; canonical explicit requests still allocate and record the requested prefix. |
| AC-6, AC-18 | test | `TestAllocateAC6KeepsExplicitFullWidthMode`; `/0` is accepted only as an explicit selector and then follows existing containment/availability rules. |
| AC-7, AC-19 | test | `TestAllocateAC7RejectsHostBitsBeforeIdempotency`; an existing ID with invalid input returns `ErrInvalidCIDR`, while identical canonical replay remains the pre-existing success path. |
| AC-8, AC-10, AC-20 | test | `TestAllocCreateAC8AndAC10HostBitDiagnosis`; CLI output has the same masked correction, status `2`, and no success output. |
| AC-9, AC-11 | test | `TestAllocCreateAC9AndAC11MissingMode`; CLI status `2`, missing-mode diagnosis and no successful result. |
| AC-12, NFR-1 | test | `TestAllocateAC12RejectedRequestsPreserveState`; compare allocation and release views before and after library host-bit and omission failures. |
| AC-13 | test | Existing document-codec/read suites remain unchanged and a `TestAllocateAC13DoesNotChangeStoredReads` regression fixture reads the historically accepted shape. No read policy is edited. |
| AC-14 | test | Existing pool-creation canonicalization tests, supplemented by `TestPoolCreateAC14StillMasksHostBits`, proving the new strict helper is not used by root or child pool creation. |
| AC-15, NFR-4 | review | G3 reviewer reads `CHANGELOG.md` against AC-15: host-bit/mode rejection, canonical/explicit migration actions and provider-compatible breaking-release warning. CI lint checks Markdown structure and links, not wording. |
| NFR-2 | test | The AC-1, AC-2 and AC-20 tests count and compare the one masked network named by each host-bit error. |
| NFR-3 | test | `TestLibraryValidationErrorsExitTwo` and the named CLI cases exercise 100% of table entries for the two sentinel/exit pairs. |

## Risks

| Risk | Likelihood | Impact | Mitigation |
| --- | --- | --- | --- |
| Strict validation is accidentally reused by child-pool creation | Low | Medium | Keep the strict policy on the public `Client.Allocate` call and pin AC-14 with regression coverage. |
| A mapped-address comparison converts before checking host-bit loss | Low | Medium | Test mapped noncanonical and mapped canonical input separately; derive correction in native IPv4 after prefix adjustment. |
| Callers use `PrefixLength: 0` intentionally for `/0` | Medium | Medium | Error names the required mode; release note gives the explicit `/0` CIDR migration. |
| Library and CLI diagnoses diverge | Low | Low | CLI delegates syntactically parsed explicit ranges to the library and tests the same correction string. |

Design assumptions (`ASM-n`) and adapted analysis findings are in
[research.md](research.md).
