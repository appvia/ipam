# ADR-0002: Store authoritative named ranges with allocation state

**Status**: Proposed for G3
**Trace**: FR-9..FR-11, FR-15, FR-30; AC-11..AC-15, AC-39, AC-40, AC-52; NFR-1, NFR-4, NFR-8.

## Context

The existing pool definition and authoritative allocation state are separate
objects. A range removal racing allocation creation can otherwise validate an
old pool snapshot and CAS different documents. The requirement forbids a final
pool whose allocated or child-carved address lies outside the new range set and
forbids partially applied updates.

## Decision

After named-range migration, allocation-state schema v4 owns the complete named
set and range revision beside allocations, child carve-outs, cooldown and
released records. Pool-definition schema v3 is identity/parent/policy/metadata
and carries no authoritative CIDR copy. A frozen `migration_cidrs` field exists
only to resume a marker-v3/pre-v4 interruption and is never used as a live or
public range set. Public `Pool` values are assembled from v3 metadata plus v4
ranges. An allocation, carve-out or range CAS changes one state version; the
winner is final and every loser re-reads/revalidates.

## Alternatives considered

- Updating ranges in the pool definition was rejected: allocation CAS could
  still win against stale pool data in a different object.
- Duplicating authoritative ranges in both documents was rejected: completing
  or rolling back two writes cannot be atomic and creates stale copies.
- A persistent lock or lease was rejected: CAS plus stale-version retry is
  already the cross-process correctness primitive, and leases depend on
  ownership/expiry decisions not needed here.

## Consequences

Every allocator must decode v4 range data, and range migration becomes a
required upgrade boundary. The public flat `CIDRs` field remains derived. A
range-only update has one authoritative write and preserves identity, policy,
allocations and carve-out records by construction. Old clients reject the v3
pool marker and cannot perform metadata-only writes that omit names.
