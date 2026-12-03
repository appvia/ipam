# Data model: Named pool ranges and updates

**Source**: [spec.md](spec.md)
**Contracts**: [named ranges](contracts/named-ranges.md),
[Terraform pool ranges](contracts/terraform-pool-ranges.md)

## Public entities

### Range name

| Field | Shape | Rules | Trace |
| --- | --- | --- | --- |
| `name` | String | Same 1..63 lowercase identifier grammar as pool ID; unique in one pool; never inferred by entry position. | FR-2, AC-33, ASM-2 |

### Range request

One request is present in every named entry:

| Variant | Fields | Rules | Trace |
| --- | --- | --- | --- |
| `explicit` | `cidr: netip.Prefix` | Canonical masked prefix, matching the pool family. The only variant accepted by root updates. | FR-3, FR-5, FR-6, AC-3..AC-7, AC-46 |
| `prefix` | `prefix_length: int` | Accepted only for child creation/future child-range support; existing child named-range updates remain unsupported. Stored child state records the resulting explicit CIDR. | FR-3, FR-21, FR-28 |

### Named range

| Field | Shape | Rules |
| --- | --- | --- |
| `name` | String key/field | Stable; used for update, removal, CIDR change and rename diffing. |
| `request` | Explicit or prefix request | Exactly one variant. |

In-memory, ranges are sorted by name for deterministic equality/encoding. The
legacy/public flat `CIDRs` view is derived by sorting the explicit request CIDRs
and is never independently mutated.

### Named range set

The complete authoritative desired set for a pool. It must be non-empty;
names are unique; explicit CIDRs are canonical, same-family and internally
disjoint. Prefix requests are valid only where the child creation contract
permits them. A range update uses whole-set replacement.

### Pool

The existing public `Pool` keeps identity, family, parent, description, labels
and policy and adds `Ranges []NamedRange`. `CIDRs []netip.Prefix` remains a flat
compatibility view derived from explicit entries for allocation algorithms,
CLI output and existing consumers (FR-1, FR-27; AC-32). A v3/v4 pool must not be
partially assembled from one document.

## Persisted formats

### Pool definition, schema v3

| Field | Meaning/invariant |
| --- | --- |
| `schema_version` | `3`; old clients return `ErrUnsupportedSchema`. |
| `kind`, `pool_id`, `incarnation` | Existing envelope and stable identity. |
| `family` | Existing 4/6 family. |
| `parent` | Existing child carve-out identity or null for roots. |
| `description`, `labels`, `strategy` | Existing metadata/policy behavior. |
| no authoritative `cidrs` | Consumers obtain current names and ranges only from authoritative allocation-state v4. |
| `migration_cidrs` | Frozen canonical CIDR list copied from the legacy pool definition when the v3 marker is written. It is non-authoritative migration evidence used only to resume a marker-v3/pre-v4 interruption, including a child's single resolved carve-out. It is never read as the current range set once v4 exists and is never changed by a range update. |

The v3 marker is written by migration before v4 state so an old client cannot
read or update a migrated pool's metadata while silently omitting names. A new
client that sees v3 plus pre-v4 state fails closed with
`range_migration_unresolved`; it never treats `migration_cidrs` as a public
range set. Migration resumes from that frozen source and verifies it still
matches any surviving legacy state or parent carve-out before writing v4.

### Allocation state, schema v4

Schema v4 extends the existing v3 fields with:

| Field | Shape | Rules | Trace |
| --- | --- | --- | --- |
| `ranges` | Name-keyed named range object | One or more deterministic entries, canonical and valid. Authoritative after migration. | FR-1..FR-7, AC-1..AC-7 |
| `range_revision` | 32 lowercase hex | Opaque CAS fence. A successful range update writes its operation ID; a recovery takeover writes a new ID without changing ranges. Unrelated allocation/release/policy writes preserve it. | FR-30, FR-31, AC-39..AC-42 |
| `allocations` | Existing ID map | Every CIDR must be wholly inside the resulting range set. | FR-9, FR-15, AC-11, AC-12, AC-51 |
| `cooldown`, `released` | Existing policy state | Preserved byte-semantically as applicable across range-only updates. | FR-11, AC-14 |

The existing reservation and v3 allocation codecs remain readable for
pre-migration bridging but are never rewritten into v4 on a read.

### Root registry, schema v2

The v1 fields remain for `active`, `pending` and `deleting`. v2 adds:

| Field | Shape | Meaning |
| --- | --- | --- |
| `range_migration` | `in_progress` or `complete` | Store-wide named-range cutover state. Version 2 is selected at the start of `MigrateRanges`; `complete` is the evidence that new pools and children must be created directly as v3/v4. Creates fail closed while migration is in progress. |
| `state` | plus `updating` | The root's range update transaction has reserved source and destination. |
| `update_id` | 32 lowercase hex | Owns exactly one transition. Empty outside `updating`. |
| `source_cidrs` | Canonical strings | Last committed CIDR set. |
| `destination_cidrs` | Canonical strings | Proposed set reserved while updating. |
| `cidrs` | Canonical strings | Active committed set, or destination after activation. |

While `updating`, overlap checks use the union of `source_cidrs` and
`destination_cidrs`. It is never less restrictive than either state and is
conservative until completion/recovery (FR-8, FR-31; AC-41).

Example with fictional data:

```json
{
  "schema_version": 4,
  "kind": "allocations",
  "pool_id": "tenant-example",
  "incarnation": "0123456789abcdef0123456789abcdef",
  "ranges": {
    "primary": {"cidr": "192.0.2.0/24"},
    "expansion": {"cidr": "198.51.100.0/24"}
  },
  "range_revision": "fedcba9876543210fedcba9876543210",
  "allocations": {},
  "cooldown": null,
  "released": {}
}
```

## Derived state and operations

### Migration default name

For canonical IPv4 `address/prefix`, take four network address bytes as eight
lowercase hex digits and the prefix as two lowercase hex digits. IPv6 uses 32
digits. Prefix examples from the approved spec are unchanged; `198.51.100.0/24`
maps to `cidr-v4-c6336400-18` (FR-19, FR-20; AC-27, AC-28, AC-34).

### Range diff

Normalize to name-sorted entries and classify a destination item as:

- same name + same CIDR: no change;
- same name + different CIDR: CIDR change;
- old name missing + new name with the same CIDR: rename;
- new unique CIDR: addition;
- old unique CIDR absent: removal.

Every proposed state is nevertheless validated as a whole. A rename never
changes allocation ownership merely because the name changed (FR-12, FR-13;
AC-35, AC-36).

### Use check

Every stored allocation and parent child-carve-out allocation is tested for
full containment in at least one destination explicit range. It is not enough
that another range offers equivalent address space elsewhere; moving use is
out of scope. A removed allocation-ID identity or changed `Allocation.CIDR` is
always a failure (FR-9, FR-15; AC-11, AC-12, AC-51).

## Consistency and transitions

1. A usable migrated pool requires a v3 pool and v4 state with the same pool ID
   and incarnation.
2. Reads return either the complete named range set from v4 state or a complete
   synthesized legacy view; they never persist a missing name conversion.
3. A state CAS that wins changes ranges and allocation writes in one version.
   Allocation and child-carve-out losers may reread and retry. A range update
   has at most one state CAS attempt per registry `update_id`; a precondition
   loss ends that transaction and can be retried only after exact registry
   rollback and creation of a fresh transaction with a new `update_id`.
4. A migration rerun performs no write when the v3/v4 pair is already equivalent.
5. A root registry `updating` transaction is recoverable without a clock. The
   recovering caller rereads v4 state, then CASes the current state to a fresh
   fence revision without changing ranges. If the stale state CAS had already
   committed, recovery completes the destination; otherwise the fencing CAS
   makes its sole state attempt lose and the registry transition returns to
   source. On that loss the stale updater ends its transaction: it restores its
   own registry record only if that exact `update_id` remains, otherwise it
   accepts recovery's rollback. It never retries the state CAS under the old
   `update_id`; a later retry starts a fresh registry transaction. Recovery runs
   when a next update of that root, a root create or overlap check, or
   `ipam doctor` encounters the record.
6. Before registry v2 exists, new roots and children use legacy pool/state
   formats. A v2 registry with `range_migration: in_progress` rejects new
   creates. After it becomes `complete`, new roots and children are created
   directly as v3/v4 and never re-enter `range_migration_required`.
7. An unsupported child update, migration-required update or any validation
   failure occurs before the first storage write (AC-24, AC-25, AC-33, AC-46,
   AC-47).
