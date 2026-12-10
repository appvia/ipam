# Technical Design: Reject ambiguous allocation requests

**Spec**: `specs/REQ-000015-reject-host-bits-and-zero-value/spec.md`
**Created**: 2026-12-09
**Status**: Draft for G3
**Risk rating**: See [threat-model.md](threat-model.md); the threat model is authoritative.

## Summary

Add a strict caller-request boundary for allocation only. At the shared
`allocateWithStatus` seam, ordinary `Client.Allocate` requests use strict
validation, while the `allowChildID=true` child-carve-out path dispatches to the
existing canonical parser. Strict validation rejects an invalid selector shape
before parsing a CIDR, rejects an explicit CIDR whose host bits would be
removed, and suggests the exact masked network. The check runs before pool-state
idempotency and selection, so rejected requests do not change allocation or
release state. Independent local validation failures are evaluated together and
returned as one joined `OpError`, so a retry can report an invalid ID, metadata
and host-bit selector in the same operation without reading pool state. Exactly
one local failure retains its existing `OpError` shape; multiple causes use an
outer `invalid_request` reason while each joined `*OpError` keeps its own
reason and sentinel. The CLI continues to pass parsed input to the library,
inherits the joined categories and corrections, and keeps usage exit status
`2`. Child-pool creation, replay and stored-document decoding retain their
canonicalizing behavior. This satisfies AC-1..AC-20 and NFR-1..NFR-4 without
changing storage or document schemas.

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
| `allocation.go:25-104`, `Client.Allocate` / `allocateWithStatus` | `Client.Allocate` passes `allowChildID=false`; `createPoolAttempt` passes `true`. Dispatch there: ordinary calls use strict parsing, while child carve-outs use the existing canonical helper. Both paths run before the pool lock and before `allocateAttempt`. | FR-1, FR-2, FR-3, FR-6, AC-1..AC-3, AC-7, AC-12, AC-14, NFR-1 |
| `allocation.go:723-741`, `canonicalAllocationRequest` | This helper currently interprets `PrefixLength == 0` as next `/0` and calls `canonicalNetPrefix`, which masks host bits. Preserve it for internal child-pool creation and replay; do not replace it globally with the strict caller parser. | FR-1..FR-4, FR-7, AC-6, AC-13, AC-14, AC-18 |
| `canonical.go:23-51`, `canonicalPrefix` / `canonicalNetPrefix` | Reuse the canonical representation, mapped-IPv4 conversion and masking rules, but compare before applying the canonical result for a caller allocation. | FR-2, FR-5, AC-1, AC-2, AC-16, AC-20, NFR-2 |
| `allocation.go:109-147`, `allocateAttempt` | Existing-ID replay reads state only after boundary validation. Preserve canonical-request idempotency and reject invalid retries before `requestsEqual`. | FR-5, FR-6, AC-7, AC-19 |
| `cmd/ipam/commands.go:668-731`, `allocCreateCommand` | CLI already requires exactly one changed flag, parses an explicit CIDR, and delegates to `Client.Allocate`; preserve this single validation owner. | FR-5, AC-8..AC-11, AC-17 |
| `cmd/ipam/main.go:111-133`, `exitCode` | `ErrInvalidCIDR` and `ErrInvalidArgument` already map to usage status `2`; no exit-code change is required. | AC-8..AC-11, NFR-3 |
| `pool.go:219-228`, `pool.go:775-814` and `pool.go:842-856`, `createPoolAttempt` / `validatePoolSpec` / `poolMatchesSpec` | Child creation calls `allocateWithStatus(..., allowChildID=true)` and child validation/replay call `canonicalAllocationRequest`. The boolean dispatch must preserve masking and zero-value request semantics on all three paths. | FR-7, AC-13, AC-14 |
| `errors.go:17-42`, public sentinels and `OpError` | Wrap `ErrInvalidCIDR` and `ErrInvalidArgument` so direct callers can use `errors.Is`; keep the operation/pool/allocation context. | FR-2, FR-5, AC-1..AC-3, AC-8, AC-9 |
| `errors.Join` usage in `pool.go`, `client.go` and migration flows | The repository already aggregates independent failures into one error value while preserving `errors.Is` traversal. Use the same standard-library pattern for local allocation validation. | FR-2, FR-5, FR-6, AC-1..AC-3, AC-7, AC-8..AC-12 |
| `client_test.go:206-251` and `cmd/ipam/main_test.go:1083-1160` | Extend existing allocation/idempotency and CLI validation suites rather than creating a parallel test style. | AC-1..AC-12, AC-19, NFR-1..NFR-3 |
| `specs/BASE-0003-allocations/spec.md:40-68` and `specs/BASE-0005-input-validation/spec.md:23-58` | The allocation baseline's deprecated masked replay and zero-value `/0` interpretation are superseded for caller allocations; pool canonicalization remains intact. | FR-7, AC-5..AC-7, AC-13, AC-14 |
| `CHANGELOG.md` and `README.md` allocation examples | Add one breaking-change migration note adjacent to existing release constraints; keep normal canonical examples. | FR-8, AC-15, NFR-4 |

## Components

| Component | Repo | Responsibility | Acceptance criteria / constraint |
| --- | --- | --- | --- |
| Strict caller request parser | appvia/ipam | Determine exactly one ordinary allocation mode, treat every nonzero prefix as selected, distinguish explicit host bits from canonical input, produce the canonical request, and preserve wrapped sentinels. | FR-1..FR-4, AC-1..AC-9, AC-16..AC-20, NFR-1..NFR-3 |
| Public allocation boundary | appvia/ipam | In `allocateWithStatus`, dispatch `allowChildID=false` to strict parsing and `allowChildID=true` to `canonicalAllocationRequest`. For ordinary allocation, evaluate independent pool/ID/reserved-ID, metadata and request validations, join every failure, and return it before identity replay, pool-state reads and CAS. | FR-5, FR-6, FR-7, AC-7, AC-12, AC-14, AC-19 |
| CLI allocation delegation | appvia/ipam | Preserve exactly-one-flag validation, delegate valid syntax to the strict library boundary, and display the resulting actionable error with status `2`. | FR-5, AC-8..AC-11, AC-17, NFR-3 |
| Regression suite | appvia/ipam | Cover IPv4, IPv6, mapped IPv4, shape, omission, full-width, replay and no-write/state-preservation paths through library and CLI. | AC-1..AC-20, NFR-1..NFR-3 |
| Release guidance | appvia/ipam | Add the breaking behavior, migration actions and provider-compatible release warning to `CHANGELOG.md`. | FR-8, AC-15, NFR-4 |

## Caller allocation protocol

1. Keep `AllocationSpec` as the public request type. Its `PrefixLength == 0`
   and invalid `CIDR` values represent no selected next-available mode; an
   explicit full-family range is selected through `CIDR` (`0.0.0.0/0` or `::/0`)
   (FR-3, FR-4; AC-3, AC-6, AC-18).
2. For an ordinary `Client.Allocate` request, run the independent local
   validations without state access: pool ID, allocation ID and reserved-ID
   policy, metadata, and request parsing. Preserve each field-specific cause as
   an `*OpError` and never short-circuit one local failure and hide another.
   If exactly one check fails, return that original `OpError` unchanged. If two
   or more fail, return one outer `OpError` with the existing operation/pool/ID
   context, `Reason == "invalid_request"`, and `Err == errors.Join(causes...)`
   in that deterministic field order. Client validity remains a prerequisite
   and selector/request parsing does not require pool state (FR-2, FR-5, FR-6;
   AC-1..AC-3, AC-7, AC-12, NFR-1; proposed BASE-0006 overlay).
3. Within request parsing, validate selector shape first: a
   valid explicit `CIDR` plus any nonzero `PrefixLength` is
   `ErrInvalidArgument`; neither a valid explicit `CIDR` nor a nonzero
   `PrefixLength` is also `ErrInvalidArgument`. Every nonzero value is a
   selected next mode; after shape succeeds, negative or family/out-of-range
   values retain existing `ErrInvalidCIDR` classification. Do not inspect or
   normalize the CIDR after a shape failure (AC-3, AC-9, AC-17; BASE-0003
   AC-17).
4. For an explicit request, derive its canonical representation with the
   existing `canonicalNetPrefix` rules. Determine host-bit loss in the request's
   effective address family: native IPv4/IPv6 compares the original prefix to
   its mask; mapped IPv6 compares the unmapped address and adjusted prefix
   length to its mask. Preserve invalid-syntax, zone and mapped-prefix-shorter-
   than-`/96` classification as `ErrInvalidCIDR` (FR-1, FR-2; AC-1, AC-2,
   AC-20, NFR-2).
5. If masking would change the network address, return an `OpError` wrapping
   `ErrInvalidCIDR`. Its text names one correction, using canonical IPv4 for a
   mapped input and canonical native notation otherwise. Do not return a request
   or continue to storage (AC-1, AC-2, AC-7, AC-8, AC-16, AC-20).
6. If all local validations succeed and the request is canonical, return the
   same `Request` currently produced.
   Existing explicit and next-request idempotency, containment, overlap,
   cooldown, retry and CAS behavior then continue unchanged (AC-4, AC-5,
   AC-18, AC-19).
7. The shared parser dispatch is explicit: `Client.Allocate` reaches
   `allocateWithStatus(..., false)` and uses the strict parser, while child-pool
   `createPoolAttempt` reaches `allocateWithStatus(..., true)` and continues to
   call `canonicalAllocationRequest`. Child validation and replay use that same
   legacy helper directly. This distinction prevents strict ordinary-allocation
   semantics from leaking into pool lifecycle behavior (FR-7, AC-13, AC-14).
8. The CLI keeps its exact-one-changed-flag check before opening the client.
   A missing flag fails there, while an explicitly supplied
   `--prefix-length 0` passes the flag-shape check, creates a zero-valued
   next selector and reaches `Client.Allocate`, which rejects it as missing
   mode before storage access. For syntactically valid host-bit input, the CLI
   calls the same boundary and passes through the resulting `OpError`, giving
   direct and command-line callers the same category or correction and the
   existing `2` exit status. A multi-cause local failure is rendered as the outer
   `ipam:` error followed by newline-separated joined causes, and still exits
   `2` whether the aggregate matches `ErrInvalidArgument`, `ErrInvalidCIDR`, or
   both (AC-8..AC-11, AC-17, NFR-3; proposed BASE-0014 overlay).

## Child-pool and stored-document boundary

The parser dispatch is the public/internal boundary. `Client.Allocate` supplies
`allowChildID=false` and uses strict semantics. The internal child carve-out in
`createPoolAttempt` supplies `allowChildID=true`, so `allocateWithStatus` keeps
using `canonicalAllocationRequest`; `validatePoolSpec` and `poolMatchesSpec`
also keep calling that helper for child validation and replay. These paths keep
accepting and canonicalizing child-pool requests exactly as before. Document
decoding and stored-record validation also remain unchanged (FR-7, AC-13,
AC-14; spec out of scope).

## Contracts

- [contracts/allocation-validation.md](contracts/allocation-validation.md):
  public `AllocationSpec`, errors, CLI translation, mapped-address correction
  and state guarantees.
- Proposed overlays in `specs/BASE-0006-error-contract/spec.md` and
  `specs/BASE-0014-cli/spec.md`: preserve sole-failure compatibility, define
  the multi-cause `invalid_request` shape, and extend CLI aggregate rendering
  and status rules without renumbering baseline acceptance criteria.

## Data model

See [data-model.md](data-model.md). No persisted entity or wire format changes.

## Decisions

- [ADR-0001-stack.md](decisions/ADR-0001-stack.md): retain the exact-pinned Go/Cobra stack.
- [ADR-0002-caller-allocation-boundary.md](decisions/ADR-0002-caller-allocation-boundary.md): validate caller allocation requests before canonicalization and scope the change to `Client.Allocate`.
- [ADR-0003-selector-and-migration.md](decisions/ADR-0003-selector-and-migration.md): reserve zero `PrefixLength` for omission and migrate callers through release guidance.
- [ADR-0004-validation-diagnostics.md](decisions/ADR-0004-validation-diagnostics.md): join independent local validation failures before state-dependent behavior.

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
| AC-1, AC-2, AC-16, AC-20 | test | `TestAllocateAC1RejectsHostBitsIPv4`, `TestAllocateAC2RejectsHostBitsIPv6`, `TestAllocateAC16RejectsEachHostBitRange`, and `TestAllocateAC20RejectsMappedHostBits`; each verifies one exact correction, `errors.Is(ErrInvalidCIDR)` and unchanged state. `TestAllocateAC20AcceptsCanonicalMappedIPv4` separately proves a canonical mapped selector contained in the pool succeeds and stores the converted native IPv4 CIDR. |
| AC-3, AC-9, AC-17 | test | `TestAllocateAC3RejectsOmittedMode` and `TestAllocateAC17SelectorShapePrecedesCIDR`; assert `ErrInvalidArgument`, actionable missing/shape diagnosis, and no allocation. Add CLI variants in `TestAllocCreateRejectedRequestsExitTwo`, including no flags and explicit `--prefix-length 0`. |
| AC-4 | test | `TestAllocateAC4KeepsNextAvailableAllocation`; valid nonzero prefix lengths follow existing placement/policy and exact-result checks. |
| AC-5 | test | `TestAllocateAC5KeepsExplicitCanonicalRequest`; canonical explicit requests still allocate and record the requested prefix. |
| AC-6, AC-18 | test | `TestAllocateAC6KeepsExplicitFullWidthMode`; `/0` is accepted only as an explicit selector and then follows existing containment/availability rules. |
| AC-7, AC-19 | test | `TestAllocateAC7RejectsHostBitsBeforeIdempotency`; an existing ID with invalid input returns `ErrInvalidCIDR`, while identical canonical replay remains the pre-existing success path. |
| AC-8, AC-10, AC-20 | test | `TestAllocCreateAC8AndAC10HostBitDiagnosis`; CLI output has the same masked correction, status `2`, and no success output. `TestAllocCreateAC20AcceptsCanonicalMappedIPv4` additionally proves a canonical mapped selector succeeds and emits the converted native IPv4 CIDR. |
| AC-9, AC-11 | test | `TestAllocCreateAC9AndAC11MissingMode` covers the no-flag check; `TestAllocCreateAC9RejectsExplicitPrefixLengthZero` covers the changed-flag path. Both require status `2`, a missing-mode diagnosis, no successful result and no storage/state access. |
| AC-1..AC-3, AC-7, AC-8, AC-9, AC-12; BASE-0006 overlay | test | `TestAllocateSingleMetadataFailureKeepsExistingOpError` proves the sole-failure shape remains unchanged. `TestAllocateReportsAllIndependentLocalValidationErrors` supplies a reserved/invalid ID, invalid metadata and a host-bit selector, then asserts one outer `OpError` has `Reason == "invalid_request"`, the joined `invalid_metadata` cause is findable with `errors.As`/tree walking, both sentinels match with `errors.Is`, the cause and diagnostic order is pool/ID/metadata/request, rejected metadata is absent, and zero state access occurred. `TestAllocCreateReportsAllLocalValidationErrors` proves the same multiline joined outcome, stderr ordering/redaction and exit `2` through the CLI. State-dependent ID replay/conflict is not consulted. |
| AC-12, NFR-1 | test | `TestAllocateAC12RejectedRequestsPreserveState`; compare allocation and release views before and after library host-bit and omission failures. |
| AC-13 | test | Existing document-codec/read suites remain unchanged and a `TestAllocateAC13DoesNotChangeStoredReads` regression fixture reads the historically accepted shape. No read policy is edited. |
| AC-14 | test | `TestPoolCreateAC14StillMasksHostBits` covers root creation; `TestCreatePoolAC14ChildCarveOutAndReplayStillUseCanonicalRequest` covers a child host-bit carve-out and same-spec replay, proving the `allowChildID=true` branch and `poolMatchesSpec` retain masking. |
| BASE-0003 AC-17 (retained constraint) | test | `TestAllocateRetainsSelectedInvalidPrefixClassification`; negative and otherwise out-of-range nonzero lengths remain selected and match `ErrInvalidCIDR`, while an actually omitted selector matches `ErrInvalidArgument`. |
| AC-15, NFR-4 | review | G3 reviewer reads `CHANGELOG.md` against AC-15: host-bit/mode rejection, canonical/explicit migration actions and provider-compatible breaking-release warning. CI lint checks Markdown structure and links, not wording. |
| NFR-2 | test | The AC-1, AC-2 and AC-20 tests count and compare the one masked network named by each host-bit error. |
| NFR-3 | test | `TestLibraryValidationErrorsExitTwo` and the named CLI cases exercise 100% of table entries for the two sentinel/exit pairs. |

## Risks

| Risk | Likelihood | Impact | Mitigation |
| --- | --- | --- | --- |
| Strict validation is accidentally reused by child-pool creation | Low | Medium | Dispatch on `allowChildID` inside the shared `allocateWithStatus` seam: false uses strict parsing, true and direct child validation/replay keep `canonicalAllocationRequest`; pin root, child create and child replay under AC-14. |
| A mapped-address comparison converts before checking host-bit loss or rejects all mapped input | Low | Medium | Named direct-library and CLI tests cover mapped noncanonical rejection and canonical mapped acceptance/conversion separately; derive any correction in native IPv4 after prefix adjustment. |
| Callers use `PrefixLength: 0` intentionally for `/0` | Medium | Medium | Error names the required mode; release note gives the explicit `/0` CIDR migration. |
| Library and CLI diagnoses diverge | Low | Low | CLI delegates syntactically parsed explicit ranges to the library and tests the same correction string. |
| Validation aggregation hides a cause or reads state too early | Low | Medium | Join independent field errors in a deterministic order and test each cause with `errors.Is`/diagnostic text; only continue to idempotency and pool-state reads when the aggregate is empty. |
| Aggregate error context departs from the established metadata or CLI error contract | Low | Medium | Use the outer `invalid_request` reason only for two or more causes, preserve every inner field-specific `OpError`, and add proposed BASE-0006 and BASE-0014 overlays that pin single-failure compatibility, rendering, redaction and exit `2`. |

Design assumptions (`ASM-n`) and adapted analysis findings are in
[research.md](research.md).
