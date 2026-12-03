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
prefix request; child creation may (FR-3). Child creation accepts exactly one
named entry; a multi-entry request returns `unsupported_child_range_update`
before allocating a parent carve-out, creating state or creating a pool
document. A create re-run treats a configured prefix-length request as equal to
the stored resolved explicit CIDR when their prefix lengths match, following
the existing `poolMatchesSpec`/`matchesRequest` convention.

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
| Pool marker is v3 but v4 state is not complete | `ErrConflict`, reason `range_migration_unresolved`; no public/empty range set is returned |
| On-disk schema is unknown | Existing `ErrUnsupportedSchema` |

The stable range-update reason set is: `invalid_range_name`, `invalid_range_request`,
`address_family_mismatch`, `overlap`, `range_in_use`,
`unsupported_child_range_update`, and `unsupported_schema` (represented by the
existing sentinel rather than a duplicated reason).
`range_migration_unresolved` is an additional migration-state read outcome, not
a range-update validation category. CLI text and provider hints preserve each
category (AC-18, NFR-5).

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
2. Read v4 state, validate use against destination and issue exactly one CAS of
   v4 state, stamping the same update ID. That is the only state CAS permitted
   for this registry transaction; stale state is not re-read into a second CAS.
3. On a known `ErrPreconditionFailed` from that one state CAS, end the
   transaction and CAS the exact `update_id` back to `active` with the source
   set. If recovery has already removed or activated the exact record, accept
   recovery's outcome. Any complete validation retry starts a new registry
   transaction with a fresh `update_id`, after the old reservation is known to
   be absent or restored. The public ranges and all allocation/carve-out bytes
   remain unchanged by the lost attempt.
4. On `ErrUnknownOutcome`, repeat only state rereads for this same CAS attempt.
   Commit is proven only when state has the exact update ID and destination
   ranges; otherwise roll the exact registry record back. No second state CAS is
   allowed while proving or rejecting the unknown outcome.
5. CAS `updating -> active` with destination. If that write fails after a proven
   state commit, return the committed pool; recovery/retry completes the
   conservative registry state.

An operation never needs a lease or clock to take over an abandoned record.
When any later range update for that root, root create/overlap check or `doctor`
encounters `updating`, recovery first fences the state:

1. Read the v4 state and remember its opaque version, ranges and
   `range_revision`.
2. CAS that exact state back to itself with a fresh recovery revision. This is
   the fencing write and changes no range, allocation or carve-out value.
3. If the pre-fence state already has the stale `update_id` and destination,
   complete its registry entry to `active` destination. Otherwise, the fresh
   fence makes the stale operation's sole prior-version state CAS lose; recover
   the exact stale registry record to `active` source. On contention, restart
   recovery by exact reread; on unknown outcome, prove the fresh fence revision
   before proceeding.

Every registry recovery CAS includes the observed stale `update_id`. The stale
operation can neither commit state after a successful fence nor activate a
different update. Its precondition loss terminates the old transaction; it may
roll back only its own still-present record and cannot issue another state CAS
until a caller starts a new registry transaction. No completed run can be aged
out.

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
- two root-range removals/updates: one state CAS wins. The other ends and rolls
  back its `updating` transaction, then may return contention or retry as a new
  registry transaction with a fresh `update_id`; it never retries the state CAS
  under the old transaction.

Correctness is required with the in-process pool lock disabled (AC-39, AC-40,
AC-42, NFR-8).

## Explicit migration

`MigrateRanges` lists pools and reports sorted `migrated`, `unchanged`,
`conflicted` and `unresolved` IDs. For each pool:

1. CAS the root registry from v1 to v2 at `range_migration: in_progress`.
   This is the store-level cutover marker. New creates fail closed while the
   marker is in progress; legacy operations from upgraded clients remain able
   to read the existing stores only through the bridge.
2. Read usable legacy/v3/v4 state without changing it and derive every default
   range name solely from canonical CIDR.
3. CAS-create a v3 pool marker carrying frozen `migration_cidrs`. This is the
   per-pool old-client cut-off. The frozen list is retained as non-authoritative
   recovery evidence, not as a public range source.
4. Create or update equivalent v4 state, verifying its ranges, IDs and
   incarnation against the frozen source and surviving legacy/parent state, and
   remove the old state key only after the exact new value is verified. Resume
   only the matching incarnation. A marker paired with pre-v4 state is
   `range_migration_unresolved` to readers and can be completed only by rerun.
5. After every existing root and child is v3/v4, CAS the registry to
   `range_migration: complete`. New roots and children are then created directly
   as v3/v4. A repeat verifies equivalence and writes zero objects.

Any pre-migration `GetPool`, `ListPools` or allocation read/write presents
synthetic names without persistence. A migrated pool is wholly v3/v4; an old
client fails read, allocation and update with `ErrUnsupportedSchema` and does no
write (FR-23..FR-25; AC-27..AC-30, AC-43..AC-45).

## CLI

- `ipam pool update <id>` accepts explicit repeatable mutators:
  `--add-range NAME=CIDR`, `--remove-range NAME` and
  `--rename-range OLD=NEW`. The command reads the current set, resolves the
  mutators to one complete destination and calls `UpdatePoolRanges` once.
  Conflicting operations, duplicate resulting names and unknown removal names
  are usage errors.
- Whole-set replacement is opt-in: `--replace-ranges` is required together
  with repeatable `--range NAME=CIDR`; omitted names are removals only after
  that explicit intent. `--replace-ranges` cannot coexist with individual
  mutators.
- Range flags and policy/metadata flags are mutually exclusive. Combining them
  is a Cobra usage error (exit 2), so a failed range validation cannot leave a
  policy or metadata update partially applied.
- `ipam pool get/list` JSON gains `ranges` (name-keyed); table gains a `RANGES`
  column. `cidrs` remains computed JSON output for consumers.
- `ipam migrate ranges --confirm-all-clients-upgraded`: explicit idempotent
  action, with JSON/table report matching `RangeMigrationReport`.
- Existing exit codes remain: invalid input 2, not found 3, conflict 4. Reason
  text on stderr identifies the seven categories; URLs, backend credentials and
  raw document bytes are never emitted.
