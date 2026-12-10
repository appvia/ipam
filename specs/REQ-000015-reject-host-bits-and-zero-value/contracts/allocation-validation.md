# Contract: Caller allocation validation

**Consumers**: Go callers of `Client.Allocate` and the `ipam alloc create` CLI.
**Trace**: FR-1..FR-8, AC-1..AC-20, NFR-1..NFR-4.

## Public Go request contract

`Client.Allocate(ctx, poolID, spec)` continues to accept `AllocationSpec`.
For ordinary allocation requests, exactly one network selector is required:

| Selected mode | Fields | Accepted shape |
| --- | --- | --- |
| Next available | `CIDR` invalid/zero; `PrefixLength != 0` | The nonzero value passes existing address-family and pool-range checks. |
| Explicit | `CIDR` valid; `PrefixLength == 0` | The network address is already masked in its effective family. The existing canonical representation is then recorded. |

Both fields selected and neither field selected return an error matching
`ErrInvalidArgument`. Every nonzero `PrefixLength` counts as the next selector,
including negative and out-of-range values; once shape succeeds, those invalid
values retain the existing `ErrInvalidCIDR` classification. Selector-shape
validation precedes explicit CIDR canonicality validation. A full-family next
allocation is represented by an explicit canonical `/0` CIDR; a zero
`PrefixLength` is not itself a request for `/0`.

## Shared allocation seam dispatch

`Client.Allocate` calls `allocateWithStatus(..., allowChildID=false)`. At that
branch, the strict ordinary-allocation parser enforces the request contract
above before `allocateAttempt`. The internal child carve-out from
`CreatePool` calls the same function with `allowChildID=true`; that branch must
continue to call `canonicalAllocationRequest`, preserving the existing masking
and zero-value next-request behavior. `validatePoolSpec` and `poolMatchesSpec`
also continue to use `canonicalAllocationRequest` for child-pool validation and
replay. The boolean dispatch is part of the design contract, not an incidental
implementation choice, because the two public products deliberately have
different behavior (FR-7, AC-13, AC-14).

## Joined local diagnostics

The ordinary `Client.Allocate` boundary validates independent local inputs in a
deterministic order: pool ID; allocation ID, including the reserved `pool:`
namespace; metadata; then the strict request parser. A failed check does not
short-circuit another independent check. Each check produces the same contextual
`*OpError` it would produce if returned alone.

The result shape depends on the number of failures:

- With exactly one failure, `Client.Allocate` returns that field-specific
  `*OpError` unchanged, including its current `Op`, `Pool`, `ID`, `Reason` and
  sentinel. A sole metadata failure therefore retains
  `Reason == "invalid_metadata"` (proposed BASE-0006 overlay of AC-35).
- With two or more failures, `Client.Allocate` returns one outer `OpError` with
  `Op`, `Pool` and `ID` set as for an ordinary allocation error,
  `Reason == "invalid_request"`, and `Err == errors.Join(causes...)`. The causes
  retain the local order: pool ID, allocation ID/reserved-ID, metadata, then
  request. Every cause is an `*OpError`, so a caller can walk the join tree to
  find, for example, the `invalid_metadata` cause.

`errors.Is` follows the outer `Unwrap` into the join and matches every contained
`ErrInvalidArgument` and `ErrInvalidCIDR`. Rendering the outer `OpError` keeps
the operation, pool and allocation context; `errors.Join` then renders each
cause in deterministic newline-separated order. The aggregate's complete text
must omit rejected metadata values, keys and descriptions (proposed BASE-0006
overlay extending AC-35 and AC-36). No existing reason or sentinel is renamed.

This aggregation is local and deterministic. It does not read pool documents,
look up an existing allocation ID, decide replay/conflict, select a range or
issue a CAS. State-dependent ID conflict/replay remains after the aggregate is
empty, as required by AC-7. Inside the request parser, selector-shape validation
still precedes and suppresses CIDR validation: selecting both modes produces the
shape diagnosis, not a speculative host-bit correction (AC-17).

## Explicit CIDR correction

When host bits are present, the operation returns an `OpError` matching
`ErrInvalidCIDR` before reading allocation state. The error names the submitted
prefix and exactly one canonical masked correction. The corrected value is not
silently used, returned as an allocation or written to state.

Examples use synthetic documentation ranges:

| Submitted | Correction |
| --- | --- |
| `192.0.2.129/24` | `192.0.2.0/24` |
| `2001:db8::abcd/64` | `2001:db8::/64` |
| `::ffff:192.0.2.129/120` | `192.0.2.0/24` |

A canonical mapped IPv4 prefix has no host-bit error and follows the existing
conversion to native IPv4. The proof covers a canonical mapped selector that
is contained in the pool and asserts successful allocation using the converted
native IPv4 CIDR through both direct and CLI entry points. This success case is
separate from the mapped host-bit case above. Invalid syntax, zones and mapped
prefixes shorter than `/96` remain `ErrInvalidCIDR` under the existing
canonicalization rules, without a masked correction unless one is well-defined.

## Idempotency and state order

Strict request validation completes before `allocateAttempt` reads the pool or
checks for an existing ID. Therefore:

- Repeating an existing ID with host-bit input fails as `ErrInvalidCIDR` instead
  of replaying or conflicting with the allocation.
- Repeating an existing ID with the same canonical request retains existing
  idempotent replay.
- A rejected request does not add or remove allocations, does not prune or add
  release records, and does not issue an allocation-state conditional write.
- Existing containment, overlap, cooldown, retry and pool-exhaustion behavior
  evaluates only a successfully parsed request.
- A request that independently violates ID/metadata rules and contains host
  bits returns all those local diagnoses in one result rather than requiring
  one retry per field. No state-derived ID conflict is included alongside them.

## CLI contract

`ipam alloc create <pool>` already requires exactly one of `--prefix-length N`
and `--cidr CIDR`. A syntactically valid explicit CIDR is passed to
`Client.Allocate` without a second canonicality implementation.

For host-bit input, the CLI:

1. exits with status `2`;
2. writes one `ipam: ...` diagnostic to stderr naming the same correction as
   the direct Go call;
3. writes no successful allocation output;
4. leaves allocation and release state unchanged.

For omitted mode, the CLI's existing changed-flag check rejects the command
before opening the client with status `2` and an actionable exactly-one-selector
diagnostic. If the operator explicitly supplies `--prefix-length 0`, the flag
is changed and the command passes the structural check, constructs
`AllocationSpec{PrefixLength: 0}`, opens the client and delegates to the strict
library boundary. That path returns `ErrInvalidArgument`, so the CLI exits with
status `2`, emits the missing-mode diagnostic, writes no successful output and
performs no storage/state access. A direct Go call with neither selector has
the same library outcome. The no-flag and explicit-zero cases therefore have
separate CLI proof even though both express rejection of an omitted mode.

For a syntactically valid CLI request with multiple independent local errors,
the command passes the outer `invalid_request` library error through unchanged,
exits `2`, emits every local diagnosis, emits no successful allocation result
and performs no pool-state read or write. The formatter prepends one `ipam: ` to
the outer line and prints the joined causes unchanged below it in deterministic
newline-separated order; it does not reclassify or deduplicate the causes. If
an aggregate contains `ErrInvalidArgument`, `ErrInvalidCIDR`, or both, status
`2` wins under the existing sentinel-chain mapping, then the standard usage
hint follows. CLI flag/selector-shape errors remain local Cobra errors; they do
not cause speculative CIDR parsing.

For both selectors, selector-shape validation runs first. The command never
produces a CIDR correction for the invalid shape and no storage operation is
attempted.

## Excluded boundaries

This contract does not tighten:

- root or child pool creation;
- stored pool or allocation document decoding;
- child-pool replay and canonicalization;
- placement, cooldown, retry, storage or CAS behavior after validation;
- Terraform provider implementation; or
- release version selection.
