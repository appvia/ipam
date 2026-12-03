# Contract: Named ranges, migration and updates

**Source**: FR-1..FR-31; AC-1..AC-52; NFR-1..NFR-8.
**Consumers**: Go library, Cobra CLI, Terraform provider and migration tooling.

## Public Go surface

The exact exported spellings are implementation choices, but these semantics are
fixed by this contract:

```go
type RangeRequest struct {
    CIDR         netip.Prefix
    PrefixLength int
}

type NamedRange struct {
    Name    string
    Request RangeRequest
}

type Pool struct {
    // Existing fields.
    Ranges []NamedRange
    CIDRs  []netip.Prefix // derived compatibility view
}

func (c *Client) UpdatePoolRanges(
    ctx context.Context, poolID string, desired []NamedRange,
) (Pool, error)

func (c *Client) MigrateRanges(ctx context.Context) (RangeMigrationReport, error)
func DefaultRangeName(cidr netip.Prefix) (string, error)
```

`RangeRequest` exactly one field is valid. `PoolSpec` gains named ranges for new
creators while retaining legacy `CIDRs` as a bridge-only input that can be
converted to deterministic default names. A root create/update never accepts a
prefix request; child creation may (FR-3).

`UpdatePoolRanges` always replaces the complete resulting set. It returns the
canonical public pool on success and makes no write for an equivalent set.
Validation occurs before any mutation and is shared by library, CLI and
provider (FR-5, FR-18; AC-15, AC-19).

## Name and range outcomes

| Condition | Result |
| --- | --- |
| Name missing, invalid or duplicated | `ErrInvalidArgument`, reason `invalid_range_name` |
| Empty set, invalid request/CIDR or root prefix request | `ErrInvalidArgument` or `ErrInvalidCIDR`, reason `invalid_range_request` |
| Proposed family differs from pool | `ErrInvalidCIDR`, reason `address_family_mismatch` |
| Duplicate/overlapping ranges in the resulting pool | `ErrInvalidCIDR` for `invalid_range_request` or `overlap` when externally distinguishable from name/family failures |
| Proposed added CIDR overlaps another root | `ErrConflict`, reason `overlap` |
| Destination excludes existing allocation/carve-out address | `ErrConflict`, reason `range_in_use` |
| Existing pool is a child | `ErrConflict`, reason `unsupported_child_range_update` |
| Pool is not explicitly migrated | `ErrConflict`, reason `range_migration_required` |
| On-disk schema is unknown | Existing `ErrUnsupportedSchema` |

The stable reason set is: `invalid_range_name`, `invalid_range_request`,
`address_family_mismatch`, `overlap`, `range_in_use`,
`unsupported_child_range_update`, and `unsupported_schema` (represented by the
existing sentinel rather than a duplicated reason). CLI text and provider hints
preserve each category (AC-18, NFR-5).

## Canonicalisation and validation order

1. Validate the pool identity and operation preconditions.
2. Validate each name and exactly-one request shape.
3. Parse/mask each CIDR with the existing `canonicalPrefix`; reject zones,
   mixed family, root prefix requests and invalid encodings.
4. Sort by name and reject duplicate names; derive and sort flat CIDRs.
5. Reject duplicate or overlapping canonical CIDRs inside the resulting set.
6. For a root addition, compare every newly introduced CIDR to active,
   pending, deleting and updating reservations in the same store/family.
7. Validate that every allocation and parent child-carve-out remains fully
   contained in one destination range.

All checks happen on the final set, not intermediate CLI/Terraform diffs. Two
adjacent ranges remain valid; different family/store roots are independent
(AC-8, AC-9, AC-48, AC-50, AC-51).

## Rename and idempotency

A canonical CIDR present in source and destination under different names is a
rename. It does not count as address-space removal. A CIDR update that widens
an existing used entry is allowed only when every existing use remains fully
contained. A no-change update, including reordered entries or equivalent CIDR
spelling, returns the stored state without writing (AC-21, AC-22, AC-35,
AC-38, AC-49).

## Root update transaction

The successful allocation-state v4 `PutIfMatch` is the pool update's commit
point. The root registry v2 transaction orders it as follows:

1. CAS an `active` registry entry to `updating` with `update_id`, source and
   destination CIDR sets. A same-store addition that overlaps another entry
   returns `overlap` before state changes.
2. Read/re-read v4 state and validate use against destination. CAS v4 state at
   its latest opaque version, stamping the same update ID. Stale state retries
   the complete validation; an existing different committed range change is
   not merged.
3. On a definite failure before the state CAS commits, CAS the exact
   `update_id` back to `active` with the source set. The public ranges and all
   allocation/carve-out bytes remain unchanged.
4. On `ErrUnknownOutcome`, read v4 state. Commit is proven only when the state
   has the exact update ID and destination ranges. Otherwise retry/rollback.
5. CAS `updating -> active` with destination. If that write fails after a proven
   state commit, return the committed pool; recovery/retry completes the
   conservative registry state.

The registry reserves source union destination for the full transition. This
prevents a removed range being handed to another root before the pool CAS is
decided (FR-8, FR-31; AC-41, AC-52).

## Allocation and child-carve-out races

`Allocate` and child creation continue to CAS the authoritative state object.
Each re-read derives allocation input from that object's current v4 ranges.
Consequently:

- allocation first: range validation on the new state sees the allocation and
  rejects a removal/narrowing;
- range update first: an allocation's stale state CAS loses and recomputes
  against retained ranges;
- two root-range removals/updates: one CAS wins; the other retries from the
  latest state or returns the existing contention result.

Correctness is required with the in-process pool lock disabled (AC-39, AC-40,
AC-42, NFR-8).

## Explicit migration

`MigrateRanges` lists pools and reports sorted `migrated`, `unchanged`,
`conflicted` and `unresolved` IDs. For each pool:

1. Read usable legacy/v3/v4 state without changing it.
2. Derive every default range name solely from canonical CIDR.
3. CAS-create v3 pool marker. This is the old-client cut-off.
4. Create or update equivalent v4 state and remove the old state key only after
   the new exact value is verified. Resume only the matching incarnation.
5. A repeat verifies equivalence and writes zero objects.

Any pre-migration `GetPool`, `ListPools` or allocation read/write presents
synthetic names without persistence. A migrated pool is wholly v3/v4; an old
client fails read, allocation and update with `ErrUnsupportedSchema` and does no
write (FR-23..FR-25; AC-27..AC-30, AC-43..AC-45).

## CLI

- `ipam pool update <id> --range NAME=CIDR...`: complete desired set; at least
  one `--range`. Policy/metadata flags may not partially coexist with a range
  failure unless their implementation sequences are explicitly idempotent;
  range validation and update run first.
- `ipam pool get/list` JSON gains `ranges` (name-keyed); table gains a `RANGES`
  column. `cidrs` remains computed JSON output for consumers.
- `ipam migrate ranges --confirm-all-clients-upgraded`: explicit idempotent
  action, with JSON/table report matching `RangeMigrationReport`.
- Existing exit codes remain: invalid input 2, not found 3, conflict 4. Reason
  text on stderr identifies the seven categories; URLs, backend credentials and
  raw document bytes are never emitted.
