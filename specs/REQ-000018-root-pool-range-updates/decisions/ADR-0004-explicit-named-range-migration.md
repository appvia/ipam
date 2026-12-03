# ADR-0004: Migrate named ranges explicitly and resumably

**Status**: Proposed for G3
**Trace**: FR-19..FR-27; AC-27..AC-34, AC-37, AC-43..AC-45; NFR-6, NFR-7.

## Context

Existing pool documents store flat CIDRs and the store may contain either
legacy reservation state or migrated v3 allocation state. The spec requires an
explicit idempotent action, compatible pre-migration reads, old-client refusal
after migration and matching Terraform state names.

## Decision

Use a library migration that first moves the root registry to v2 with named-range
migration `in_progress`; v2 is the store-level format marker and new creates
fail until cutover completes. Derive deterministic names from canonical CIDRs,
write each v3 pool marker with a frozen, non-authoritative `migration_cidrs`
list, and then establish equivalent v4 state. If the state is legacy, preserve
the established create-new-state/delete-old-state protocol; if it is v3
allocation state, CAS it to v4. A v3 marker without v4 state is unresolved and
fail-closed to readers, never an empty range set; rerun resumes from
`migration_cidrs` after matching any surviving legacy state or parent carve-out.
After all existing pools are migrated, set registry migration `complete`, so new
roots and children write v3/v4 directly. Per-pool
`migrated`/`unchanged`/`conflicted`/`unresolved` results and strict equivalence
make every transition resumable. Reads synthesize names before this command but
do not write. Terraform state uses the same exported name helper.

## Alternatives considered

- Read-time migration was rejected by FR-23 and would let incidental access
  determine the rollout boundary.
- State v4 before pool v3 was rejected because an old client could still update
  a v1/v2 pool document without names after encountering only that object.
- Pool v3 and v4 in one provider-side rewrite was rejected because only the
  library can validate allocations/incarnations and coordinate old state keys.

## Consequences

Operators must upgrade/quiesce all clients. Migration is one-way: rollback to
old clients is unsupported, because a safe downgrade cannot be guaranteed once
schema markers or registry v2 are written. Recovery is forward by rerunning the
explicit migration. The transition intentionally blocks old clients after the
registry or pool marker lands. Re-running migration is safe and creates no
stored change once registry v2 and every v3/v4 pair match. Provider and library
derive one exact naming function, so state upgrade does not depend on store
access or entry order.
