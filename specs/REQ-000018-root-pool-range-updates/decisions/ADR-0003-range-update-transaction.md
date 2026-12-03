# ADR-0003: Serialize root range updates with an operation-stamped registry

**Status**: Proposed for G3
**Trace**: FR-8, FR-30, FR-31; AC-8, AC-39..AC-42, AC-52; NFR-8.

## Context

Allocation-state CAS protects one pool, but two different roots need a shared
point to prevent concurrent additions of overlapping CIDRs. Updating the root
registry and that pool state cannot be one object-storage transaction.

## Decision

Evolve the existing root registry to v2 and add an `updating` record with an
opaque operation ID, source and destination CIDR sets. A root update first CASes
this record; overlap checks reserve the union of both sets. It then CASes v4
state with the same operation ID. Each registry `updating` transaction permits
at most one state CAS attempt. A known precondition loss ends that transaction:
the updater rolls back its exact record if it still exists, or accepts that a
recoverer already removed it. A caller retry starts a new registry transaction
with a new operation ID; unknown-outcome handling may reread the original
attempt but never issue a second state CAS. Exact reread evidence permits only
that operation to commit-complete or roll back. Once state commits, the registry
may remain conservatively `updating` after an activation failure and a retry
can finish it. A later operation can safely take over an abandoned record
without a clock: it CAS-fences the current v4 state at a new revision without
changing range/use data. If the old update had committed, exact observation
activates its destination. Otherwise the fence invalidates the transaction's
sole prior-version state CAS and the exact old registry record is restored to
its source. Next same-root updates, root create/overlap checks and `ipam doctor`
invoke this recovery.

## Alternatives considered

- Replacing active registry CIDRs before state update without an operation ID
  was rejected because recovery cannot tell a peer update from its own work.
- Writing state before registry was rejected because another root can claim an
  overlapping addition in the gap.
- A store-wide lock or allocator coordinator was rejected because the current
  registry already supplies the shared CAS boundary and no lock service exists.

## Consequences

Global root decisions retain a small contention point. A crash can temporarily
reserve a union of old and new ranges, favouring false contention over duplicate
use. Operation IDs and exact-state observation avoid clocks, leases and unsafe
peer recovery. Allocation/child carve-out races on the updated pool are decided
by the v4 state CAS, not by the registry. Fault-store coverage must include
death before state commit, after commit, during registry activation, and during
fencing, including the interleaving where the fence wins, the stale operation's
state CAS loses and recovery restores source. That test must prove the stale
operation issues no second state CAS under its old operation ID. Recovery
remains conservative under repeated unknown outcomes.
