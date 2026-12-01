# Feature Specification: Prevent overlapping top-level pools

**Requirement**: REQ-000017 ([appvia/ipam#17](https://github.com/appvia/ipam/issues/17))
**Spec path**: `specs/REQ-000017-prevent-overlapping-top-level-pools/spec.md`
**Created**: 2026-12-01
**Status**: Draft
**Input**: Approved brief `specs/REQ-000017-prevent-overlapping-top-level-pools/brief.md` and `clarifications.md`

## User journeys *(mandatory)*

### User story 1 - Create a disjoint top-level pool (Priority: P1)

As a platform team member, I want a new top-level pool to become usable when its address ranges are disjoint from every existing top-level pool of the same address family in the same store, so that I can divide address space without assigning duplicate addresses.

**Why this priority**: This is the normal path that must remain available while overlap is prevented.

### User story 2 - Reject an overlapping top-level pool (Priority: P1)

As a platform team member, I want an overlapping top-level pool create to fail with a distinguishable reason and leave the existing pool usable, so that I can resolve the conflict without allocating the same address twice.

**Why this priority**: Preventing the overlapping pool from becoming usable protects allocation correctness.

### User story 3 - Preserve correctness during concurrent creates (Priority: P1)

As an IPAM maintainer, I want concurrent attempts to create overlapping top-level pools to produce at most one usable pool, so that create correctness does not depend on request ordering.

**Why this priority**: A rule that succeeds only for sequential creates would still permit duplicate address use.

### User story 4 - Diagnose legacy overlap (Priority: P2)

As an IPAM maintainer, I want `ipam doctor` to report a pre-existing overlap or inconsistency among top-level pools, so that data created before this rule can be identified and repaired.

**Why this priority**: Diagnosis provides recovery coverage without changing existing pool contents automatically.

## Functional requirements

- **FR-1**: The system must determine whether any canonical CIDR in a proposed root pool intersects any canonical CIDR in an existing root pool in the same store and address family.
- **FR-2**: The system must allow a root pool whose CIDRs do not overlap any applicable existing root CIDR to become usable.
- **FR-3**: The system must reject a proposed root pool when one or more of its CIDRs overlap an applicable existing root CIDR, and the rejected pool must not become usable.
- **FR-4**: The create result for an overlap rejection must identify the result as a public, caller-distinguishable conflict.
- **FR-5**: Concurrent overlapping root-pool creates in the same store and address family must result in no more than one of those pools becoming usable.
- **FR-6**: Overlap decisions for top-level pools must be scoped to one store and one address family.
- **FR-7**: `ipam doctor` must report same-store, same-family overlap among usable root pools and any stored coordination inconsistency that could undermine overlap prevention.
- **FR-8**: The pool CIDR documentation must state that root creation is rejected for same-store, same-family overlap and that `ipam doctor` checks pre-existing overlap and coordination inconsistencies.
- **FR-9**: Creating the first root pool in an otherwise valid empty store must establish the required overlap-protection state and complete normally.
- **FR-10**: Existing CIDR canonicalisation and pool lifecycle conventions must continue to determine which address ranges and pool incarnations participate in overlap decisions.
- **FR-11**: Updating an existing store that contains usable root pools but lacks overlap-protection state must establish that state from the existing usable roots, preserve those roots and complete normally.

## Acceptance criteria *(mandatory)*

- **AC-1**: **Given** a valid store with no root pools, **When** a platform team creates a root pool, **Then** that pool becomes usable and subsequent overlap checks include it.
- **AC-2**: **Given** an existing usable root pool with one or more CIDRs, **When** a second root pool is created in the same store and address family with only disjoint CIDRs, **Then** the second pool becomes usable.
- **AC-3**: **Given** an existing usable IPv4 root pool in a store, **When** a second IPv4 root pool in that store contains a CIDR whose address range is equal to, contains, is contained by, or partially intersects an existing CIDR, **Then** creation is rejected with a caller-distinguishable overlap conflict and the rejected pool does not become usable.
- **AC-4**: **Given** an existing usable IPv6 root pool in a store, **When** a second IPv6 root pool in that store contains a CIDR whose address range is equal to, contains, is contained by, or partially intersects an existing CIDR, **Then** creation is rejected with a caller-distinguishable overlap conflict and the rejected pool does not become usable.
- **AC-5**: **Given** two concurrent create requests for overlapping root pools in the same store and address family, **When** both requests start with neither pool previously usable, **Then** exactly one request succeeds and at most one of the proposed pools becomes usable, and the other request reports a conflict or retryable contention outcome rather than success.
- **AC-6**: **Given** an existing usable root pool, **When** a new root pool in a different store is created with an overlapping CIDR, **Then** the new pool becomes usable.
- **AC-7**: **Given** an existing usable IPv4 root pool, **When** an IPv6 root pool is created in the same store, **Then** the IPv6 root pool becomes usable regardless of the presence of the IPv4 pool.
- **AC-8**: **Given** an existing usable root CIDR and a proposed root CIDR that is merely adjacent with no shared address, **When** the proposed root pool is created in the same store and address family, **Then** the proposed pool becomes usable.
- **AC-9**: **Given** a store that contains two overlapping usable root pools created before overlap prevention was available, **When** `ipam doctor` checks the store, **Then** the doctor reports the overlap with enough information to identify both affected pools.
- **AC-10**: **Given** a store in which stored overlap-protection state is inconsistent with the usable root pools, **When** `ipam doctor` checks the store, **Then** the doctor reports the inconsistency.
- **AC-11**: **Given** the provider's pool CIDR documentation, **When** a reader looks up root-pool overlap behaviour, **Then** the documentation states the same-store and same-family rejection rule and the diagnostic role of `ipam doctor`.
- **AC-12**: **Given** an overlap create rejection, **When** a caller checks the public result category, **Then** the caller can distinguish the overlap conflict from an invalid CIDR, an unrelated write conflict, and an existing-pool identifier conflict.

### Edge cases

- **AC-13**: **Given** a proposed root pool contains multiple CIDRs and one overlaps an existing root while the others are disjoint, **When** the root is created, **Then** the entire create is rejected and none of the proposed root becomes usable.
- **AC-14**: **Given** root CIDRs that represent the same address range using non-canonical input accepted by existing CIDR conventions, **When** the second root is created in the same store and address family, **Then** the system evaluates the canonical ranges and rejects the overlapping root.
- **AC-15**: **Given** an existing usable root pool whose lifecycle state is not usable, **When** a disjoint or overlapping root is created, **Then** lifecycle conventions determine participation consistently and the unusable incarnation is not treated as an independently allocatable root.
- **AC-16**: **Given** an existing store containing usable root pools but no overlap-protection state, **When** that store is updated, **Then** the system creates overlap-protection state representing every usable root, preserves every existing usable root and applies that state to subsequent root-pool overlap decisions.

## Non-functional requirements *(mandatory)*

- **NFR-1**: Overlap correctness is 100% across at least 1,000 deterministic trials of concurrent overlapping root-pool create pairs: at most 1 pool becomes usable in 100% of trials.
- **NFR-2**: Caller classification is 100% for at least 100 deterministic overlap-rejection trials: each result is distinguishable as an overlap conflict.
- **NFR-3**: Diagnostic coverage is 100% for a deterministic fixture set containing at least 10 examples across equal, nested, enclosing and partial same-family CIDR overlap: `ipam doctor` reports every seeded overlap.
- **NFR-4**: Diagnostic false-positive count is 0 across a deterministic fixture set containing at least 10 same-store, same-family root sets whose CIDRs are disjoint or adjacent.

## Key entities *(include if the feature involves data)*

- **Root pool**: A top-level address pool with one or more canonical CIDRs and a lifecycle state that determines whether its addresses are usable.
- **Store**: The boundary within which root-pool CIDRs are compared for overlap.
- **Address family**: The IPv4 or IPv6 classification used to scope overlap comparisons.
- **Overlap protection state**: The stored state used to make root-pool overlap decisions consistent across callers; its observable contract is to prevent two overlapping usable roots.
- **Overlap diagnostic**: A report that identifies overlapping root pools or inconsistency in overlap protection state.

## Out of scope *(mandatory)*

- Overlap prevention across different stores or between different address families.
- Child-pool containment or overlap rules owned by the existing allocation and pool lifecycle behaviour.
- Resizing an existing pool, adding or removing its CIDRs, or changing its parent.
- Automatically repairing or deleting pools reported as overlapping or inconsistent by `ipam doctor`.
- Changing storage backends, storage locations, network endpoints, authentication or credentials.
- Changing existing CIDR canonicalisation rules or pool lifecycle conventions.

## Assumptions *(mandatory; may be empty)*

- **ASM-1**: Root-pool creation rejects overlap rather than relying only on `ipam doctor` - create-time rejection directly delivers the approved outcome and prevents a newly rejected root from becoming usable. (confirm in review)
- **ASM-2**: For concurrent overlapping creates, exactly one request may succeed while the others report a conflict or retryable contention outcome - this gives the minimum observable concurrency guarantee required for at most one usable overlapping root. (confirm in review)
- **ASM-3**: Overlap includes equal ranges and full or partial intersection after canonicalisation; adjacent ranges with no shared address are not overlapping - this follows the stated address-duplication risk. (confirm in review)
- **ASM-4**: The overlap scope excludes other stores, other address families and child pools - this preserves the approved requirement boundary. (confirm in review)
- **ASM-5**: An overlap rejection is a stable, distinguishable public conflict while unrelated write contention remains separate - callers need to choose an appropriate response to the cause. (confirm in review)
- **ASM-6**: `ipam doctor` reports both pre-existing root overlap and protection-state inconsistency but does not modify data - the diagnostic can identify legacy or interrupted states without expanding the requested repair scope. (confirm in review)

## Open questions *(blockers only, at most 3; empty before G2)*

- None.
