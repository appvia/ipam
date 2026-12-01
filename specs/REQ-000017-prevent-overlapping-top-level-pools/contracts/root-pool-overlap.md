# Contract: Root-pool overlap coordination

**Source**: [spec.md](../spec.md), FR-1..FR-6, FR-9..FR-11 and AC-1..AC-8,
AC-12..AC-16.
**Consumers**: Root `ipam.Client`, CLI callers and doctor diagnostics.

## Existing public API

Keep these signatures and semantics:

```go
func (c *Client) CreatePool(ctx context.Context, spec PoolSpec) (Pool, error)
func (c *Client) DeletePool(ctx context.Context, poolID string) error
func (c *Client) ListPools(ctx context.Context) ([]Pool, error)
```

No new API is needed to create or configure the registry. The path is internal,
and ordinary reads continue to return `Pool` values without coordination
metadata (FR-2, FR-10; AC-1, AC-2, AC-15).

## Root create outcomes

| Condition | Result | Trace |
| --- | --- | --- |
| Valid disjoint root in a store with no registry/roots | Pool becomes usable; registry contains one `active` entry | AC-1 |
| Disjoint from all applicable roots | Pool becomes usable; its own reservation transitions to `active` | FR-2, AC-2 |
| Same-family canonical range intersects another registry reservation | No proposed pool/state document becomes usable; `*OpError`, `Reason == "overlap"`, `errors.Is(err, ErrConflict)` | FR-3, FR-4, AC-3, AC-4, AC-12, AC-13 |
| Equal/adjacent/mixed scenario | Equal ranges conflict; adjacent ranges succeed; another family succeeds | FR-1, FR-6, AC-3, AC-4, AC-7, AC-8 |
| Concurrent overlapping proposals with normal CAS | Exactly one reservation may become active; loser returns overlap or retries to the existing contention result; never two usable roots | FR-5, AC-5, NFR-1 |
| Identical exact root already usable and active | Existing idempotent success, zero replacement pool-doc writes | FR-10, AC-15 |
| Present registry cannot be decoded | No overwrite or adoption; return the existing unsupported/document error category | FR-7, AC-10 |

The overlap category must not match `ErrInvalidCIDR` or the `pool_exists`
reason. Contention remains a separate result as defined by `client.go` and
BASE-0004. (AC-12.)

## Registry protocol

At every CAS transition, decode the complete current registry, validate the
entry invariants, mutate an isolated copy and encode deterministic JSON before
writing. Opaque `storage.Version` values are round-tripped, never parsed.

Bootstrap and create reservation are one conditional creation when possible:

1. `Get(rootRegistryKey)`.
2. If missing, list/decode all usable roots and build an active snapshot.
3. Check the proposal against every same-family reservation.
4. `CreateIfAbsent` a sorted document containing existing active roots plus the
   proposed `pending` entry.
5. If creation loses, reread and repeat the check/`PutIfMatch` transition; never
   overwrite an existing key without its exact version.

For an existing registry, add or transition the claim with `PutIfMatch`.
On `ErrUnknownOutcome`, reread and treat the operation as success only if the
exact own entry and document version-independent fields prove this call's write
landed. This follows `CreatePool` and backend-contract patterns; it is not a
blind success fallback. (FR-5, AC-5, NFR-1.)

## Lifecycle integration

- A child pool never reserves a registry entry; its parent allocation remains
  the overlap boundary (FR-6 and out of scope).
- A root pending claim precedes both pool document writes. The existing
  state/pool `CreateIfAbsent` order and own-incarnation cleanup remain (FR-5,
  FR-10; AC-1..AC-5).
- A failed root publication removes only a matching `pending` entry for this
  call and only after its own pool documents are absent. Cleanup failure is
  joined to the original error so it remains explicit (AC-10, AC-15).
- A root delete checks nonempty and incarnation rules first, CAS-writes
  `active|pending -> deleting`, runs the existing document deletion, then
  removes the matching `deleting` entry (FR-10; AC-15).
- `pending`, `active` and `deleting` all reserve their ranges. Only removal
  after successful lifecycle completion releases a range (FR-3; AC-5).

## Prefix matching

Reuse `canonicalPool` before comparison. For same-family entries and every pair
of prefixes, overlap is `netip.Prefix.Overlaps`; equal, enclosing, contained and
partial intersections all match. Adjacent prefixes and an IPv4/IPv6 pair do
not match. Existing CIDR input acceptance and mapped IPv4 normalization are
unchanged. (FR-1, FR-6, FR-10; AC-3, AC-4, AC-7, AC-8, AC-14.)

## Compatibility and storage permissions

The reserved key starts below the existing `pools/` prefix, uses a leading-dot
basename invalid as a pool ID, and requires the same object capability already
needed to create/delete root pool definitions. Pool listing filters it through
the existing pool-ID parser. Doctor discovery must likewise ignore keys whose
basename is not a valid pool ID (C-I.1, FR-6; AC-6, AC-7).

Pool and allocation-state documents retain existing schema bytes. Existing
stores bootstrap lazily on a root mutation. Mixed old/new writers are not safe
and are outside the concurrent-client guarantee; rollout must quiesce old
versions (ASM-4; FR-5, AC-5, NFR-1).

## Public and documentation vocabulary

Documentation identifies the rule as: “A root pool is rejected when any
canonical CIDR overlaps a root pool of the same address family in the same
store. Doctor reports legacy overlap and registry inconsistency.” It does not
claim cross-store, cross-family or child-pool coordination (FR-8, AC-11 and
out-of-scope set).
