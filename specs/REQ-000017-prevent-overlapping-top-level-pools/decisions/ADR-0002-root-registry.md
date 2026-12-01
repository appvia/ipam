# ADR-0002: Serialize root overlap decisions in a CAS registry

**Status**: Proposed for G3
**Trace**: FR-1..FR-6, FR-9; AC-1..AC-8, AC-12..AC-14; NFR-1.

## Context

Each root pool is currently represented by an allocation-state document and a
pool definition. There is no shared object across roots. A creator can list
current pools and still race another creator that observed the same snapshot,
so sequential overlap checking is insufficient. The approved requirement
permits only storage conditional writes for correctness.

## Decision

Add one versioned document at `pools/.root-registry.json`. It lists every root
reservation with ID, incarnation, family, canonical CIDRs and lifecycle state.
Root creates read the registry, reject same-family `netip.Prefix.Overlaps`
matches and CAS-add a `pending` entry before publishing pool documents. A
successful reservation is unique by storage conditional semantics. The
document lives below the existing `pools/` capability and uses a basename that
cannot be a valid pool ID.

## Alternatives considered

- List-then-create was rejected because two creators can both observe no roots.
- One object per possible prefix was rejected because intersection spans
  arbitrary, nested and partial ranges with no finite precomputed key set.
- A lock file or in-process mutex was rejected because it is not shared reliably
  across processes and violates the CAS-only constraint.
- Creating the registry under a new top-level prefix was rejected to avoid
  expanding the permissions needed for existing root writers.

## Consequences

All root operations share a small contention point. Disjoint roots may retry
when their registry versions race, bounded by existing client semantics. A
storage backend that ignores CAS cannot provide the invariant; the existing
backend qualification and doctor write probe remain mandatory. The registry's
full CIDR list supports a future CAS replacement when prefix add/remove is
introduced, without changing this design.
