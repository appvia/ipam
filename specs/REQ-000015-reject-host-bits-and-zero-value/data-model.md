# Data model: Reject ambiguous allocation requests

**Source**: [spec.md](spec.md)
**Design**: [plan.md](plan.md), [allocation validation contract](contracts/allocation-validation.md)

## Changed semantic entity: allocation selector

No persisted schema changes. The change narrows which caller-side
`AllocationSpec` values can produce the existing `Request` entity.

| Field | Current Go shape | Caller-allocation rule | Trace |
| --- | --- | --- | --- |
| `CIDR` | `netip.Prefix`; zero value is invalid | When valid, selects explicit mode. Native or mapped input may be represented by the existing canonical result only if masking would not change the submitted network address. | FR-1, FR-2, FR-4, AC-1, AC-2, AC-5, AC-6, AC-20 |
| `PrefixLength` | `int` | Every nonzero value selects next-available mode. Positive valid values proceed to existing family and pool-range checks; negative or other out-of-range values remain selected and fail as `ErrInvalidCIDR`, not as omitted mode. Zero means no next mode was selected. | FR-3, FR-4, AC-3, AC-4, AC-6, AC-17, AC-18 |
| Selector shape | Derived from the two fields | Exactly one selector must be selected. Both or neither returns `ErrInvalidArgument` before CIDR canonicality is considered. | FR-3, FR-5, AC-3, AC-9, AC-17 |
| Corrected range | Error-time derived `netip.Prefix` | Exactly one masked network string. It is a suggestion only and is never applied to the failed request. | FR-1, FR-2, AC-1, AC-2, AC-16, AC-20, NFR-2 |

## Unchanged persisted entities

| Entity | Invariant | Trace |
| --- | --- | --- |
| `Request` | `RequestNext` retains a prefix length; `RequestExplicit` retains a canonical CIDR. Recorded requests and canonical equality remain unchanged for successful allocations. | FR-4, FR-5, AC-4, AC-5, AC-19 |
| `Allocation` | ID, pool, request, CIDR, metadata and creation time are written only after validation and a successful CAS. Rejected requests do not alter it. | FR-6, AC-12, NFR-1 |
| Allocation-state `released` records | Rejected requests do not prune, add or mutate release/cooldown records because strict validation precedes `allocateAttempt`. | FR-6, AC-12, NFR-1 |
| Pool and stored document records | Their decoding, normalization and schema behavior do not change. Historical noncanonical caller representations in storage remain governed by existing rules. | FR-7, AC-13, AC-14 |
| Child-pool request | Pool lifecycle continues to use the existing canonical parser and may mask an explicit child range exactly as before. Child creation reaches the shared allocation seam with `allowChildID=true`; child validation and replay call the legacy parser directly. | FR-7, AC-14 |

## Validation state flow

```text
ordinary Client.Allocate
  -> independent pool/ID/metadata/request checks
       -> strict selector shape: both/neither => ErrInvalidArgument
       -> selected explicit/next request validation
            -> host bits or invalid selected length:
               ErrInvalidCIDR + one masked correction where defined
  -> local failures, if any, joined in one OpError
  -> canonical Request
  -> existing-ID replay / pool read / placement / policy / CAS

child pool carve-out (allowChildID=true)
  -> existing validation + canonicalAllocationRequest
  -> canonical Request
  -> existing child replay / pool read / placement / policy / CAS
```

The ordinary boundary runs all independent local checks even when one fails.
It returns a sole cause unchanged or, for multiple causes, joins every cause in
deterministic field order: pool ID, allocation ID and reserved-ID policy,
metadata, then request. The strict request parser itself does not mutate its
input or return a partially corrected request; it either produces the ordinary
canonical `Request` or returns its highest-precedence request error. Every
nonzero `PrefixLength`, including an invalid value, counts as the next selector
being present. For mapped IPv4, host-bit detection runs after unmapping and
adjusting the prefix length, while the correction is emitted in the resulting
native IPv4 form; a canonical mapped request instead succeeds and uses that
native form as its effective `Request` (AC-20; BASE-0005 AC-4).
The CLI's explicit `--prefix-length 0` flag is not retained in `AllocationSpec`
as presence metadata: it produces the same zero field as omission and is rejected
by the strict parser, after the changed-flag check but before state access
(AC-9, AC-11).

## Public error values

| Condition | Error identity | Diagnostic content |
| --- | --- | --- |
| Neither explicit CIDR nor nonzero prefix length | `ErrInvalidArgument` | Identifies that an allocation mode is required. |
| Both selectors | `ErrInvalidArgument` | Identifies that the selectors are mutually exclusive. |
| Explicit network address has host bits | `ErrInvalidCIDR` | Names the submitted range and exactly one canonical masked network to use deliberately. |
| Invalid CIDR family/shape or negative/out-of-range nonzero next length under existing rules | `ErrInvalidCIDR` | The nonzero value is a selected mode; existing validation reason plus operation/pool/allocation context. |
| Exactly one independent local validation failure | Original field-specific `OpError` | Its existing operation, pool, ID, reason and sentinel are unchanged; sole metadata failure keeps `invalid_metadata`. |
| Two or more independent local validation failures | One outer `OpError` with `Reason == "invalid_request"` and joined `*OpError` causes | The outer context is operation/pool/ID. Causes remain in pool/ID/metadata/request order with their own reasons; `errors.Is` matches every contained sentinel; no state-derived existing-ID conflict is added. |

Every library value remains compatible with `errors.Is`. CLI errors keep the
same text and map to exit status `2` under `main.go:exitCode` (AC-8, AC-9,
NFR-3). For multiple causes, the CLI renders the outer line once and then the
joined causes on separate lines; the complete block contains no rejected
metadata values.

## State consistency

- Independent local failures, including a joined set, happen before
  `readPoolStateWithKey`, so no pool state is
  pruned, no allocation is added, no release is consumed and no CAS is issued.
- A canonical request with an existing ID still reaches ordinary idempotency and
  returns the existing allocation without mutation (AC-19).
- A noncanonical request with an existing ID is rejected before idempotency can
  return or conflict with that allocation (AC-7).
- Existing stored state continues to use document validation. The new rule is
  not retroactively applied while reading a document (AC-13).
