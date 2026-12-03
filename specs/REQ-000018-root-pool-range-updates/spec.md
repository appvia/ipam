# Feature Specification: Root pool range updates

**Requirement**: REQ-000018 ([appvia/ipam#18](https://github.com/appvia/ipam/issues/18))
**Spec path**: `specs/REQ-000018-root-pool-range-updates/spec.md`
**Created**: 2026-12-03
**Status**: Draft
**Input**: Approved brief `specs/REQ-000018-root-pool-range-updates/brief.md` and `clarifications.md`

## User journeys *(mandatory)*

### Journey 1 - Add address space to a root pool (Priority: P1)

As a platform team member, I add one or more valid ranges to an existing root pool through the library, CLI or Terraform provider. The added space becomes available while the pool keeps the same identity, policy, metadata and allocations.

**Why this priority**: Expanding an exhausted pool without replacement is the primary outcome of the Requirement.

### Journey 2 - Remove unused address space from a root pool (Priority: P1)

As a platform team member, I remove a range that contains no allocation or child carve-out through a supported update surface. The range stops belonging to the pool while the remaining ranges and all unaffected allocations continue to work.

**Why this priority**: Operators must be able to reduce an assigned address space as operational needs change without moving or disturbing its current use.

### Journey 3 - Reject a range update that would invalidate a pool (Priority: P1)

As an IPAM maintainer, I submit an invalid or disruptive range update and receive a clear failure that leaves the pool unchanged. The failure identifies whether the proposed ranges are invalid for the pool, overlap applicable address space, or remove a range that is in use.

**Why this priority**: A rejected range update must not make existing allocations unavailable or leave the pool in a partially updated state.

### Journey 4 - Reject child-pool range updates without breaking future compatibility (Priority: P2)

As an IPAM maintainer, I request a range update for an existing child pool through the library, CLI or Terraform provider. This Requirement rejects the update as unsupported for child pools without changing the child, its parent carve-out or its allocations, while the public update contract remains usable for child pools in a later Requirement.

**Why this priority**: The current rejection must be safe and must not force a breaking public change when child-pool range updates are introduced later.

## Functional requirements

- **FR-1**: The system must allow an operator or caller to request the addition or removal of one or more ranges on an existing root pool through each supported surface: the library, CLI and Terraform provider.
- **FR-2**: Each supported surface must canonicalize proposed ranges and validate the resulting range set before making it visible as the pool's range set.
- **FR-3**: Every range in a proposed update must use the root pool's existing address family.
- **FR-4**: The resulting range set must contain no duplicate or overlapping ranges.
- **FR-5**: Any proposed range not already present in the root pool must not overlap a range in another root pool in the same store and address family.
- **FR-6**: The system must allow removal of an existing range only when neither an allocation nor a child carve-out uses any address in that range.
- **FR-7**: A request that adds ranges may succeed when the resulting range set is valid and disjoint as required by FR-3 through FR-5, regardless of allocations in retained ranges.
- **FR-8**: A range-only update must preserve the root pool's identity, address family, parent state, policy, metadata and existing allocations, including their identities and assigned ranges.
- **FR-9**: A rejected range update must leave the root pool's ranges, metadata, policy and allocations unchanged.
- **FR-10**: An invalid or disruptive update must return an identifiable failure whose observable explanation distinguishes invalid CIDR or address-family input, overlap with applicable root-pool space, and attempted removal of address space in use.
- **FR-11**: The library, CLI and Terraform provider must expose the same accepted and rejected range-update outcomes.
- **FR-12**: A Terraform change that only adds ranges to an existing root pool must reconcile in place without destroying or replacing that pool.
- **FR-13**: Repeating an already applied desired range set must not replace the pool, change its identity or duplicate or alter any allocation.
- **FR-14**: Range removal and mixed add/remove updates must fail safely when a removed address is used; the Terraform provider must report the failure instead of replacing the pool to evade the restriction.
- **FR-15**: Updating only a root pool's ranges must not create, move or release any allocation or child pool; moving current use between ranges remains unsupported.
- **FR-16**: The library operation, CLI flags and Terraform range attribute must address a pool by identity and must not be designed or named as root-only; the same public range-update shape must remain available for a later Requirement to add child-pool support without a breaking change.
- **FR-17**: In this Requirement, a range update on an existing child pool must be rejected as unsupported for child pools, with an identifiable failure, through every supported surface.
- **FR-18**: A rejected child-pool range update must not replace or otherwise change the child pool, its carve-out in the parent, or any allocation in either pool; a Terraform change to a child range must not plan as a replacement.

## Acceptance criteria *(mandatory)*

- **AC-1**: **Given** an existing usable IPv4 root pool with one range and live allocations in that range, **When** an operator adds a disjoint IPv4 range through the library, CLI or Terraform provider, **Then** the update succeeds, the new range is part of the same pool, and every existing allocation retains its identity and assigned address range.
- **AC-2**: **Given** an existing usable IPv6 root pool, **When** an operator adds a disjoint IPv6 range, **Then** the update succeeds and the pool remains in the IPv6 address family.
- **AC-3**: **Given** an existing root pool, **When** an added range is supplied in a non-canonical form accepted by the existing CIDR input rules, **Then** the resulting pool contains the canonical form of that range and does not retain an equivalent duplicate.
- **AC-4**: **Given** an existing IPv4 root pool, **When** an operator adds an IPv6 range, **Then** the update is rejected as an address-family mismatch and the pool is unchanged.
- **AC-5**: **Given** an existing IPv6 root pool, **When** an operator adds an IPv4 range, **Then** the update is rejected as an address-family mismatch and the pool is unchanged.
- **AC-6**: **Given** a proposed update whose resulting range set contains duplicate ranges, **When** a caller attempts to apply it to an existing root pool, **Then** the update is rejected and the pool is unchanged.
- **AC-7**: **Given** a proposed update whose resulting range set contains one range that is equal to, contains, is contained by, or partially intersects another range, **When** a caller attempts to apply it, **Then** the update is rejected and the pool is unchanged.
- **AC-8**: **Given** another root pool in the same store and address family, **When** a proposed added range overlaps any range in that other root pool, **Then** the update is rejected and both pools retain their previous ranges and allocations.
- **AC-9**: **Given** another root pool in a different address family or a different store, **When** a proposed range overlaps its textual or numerical address space, **Then** the other-family or other-store pool does not prevent the update from succeeding when all applicable validation otherwise passes.
- **AC-10**: **Given** an existing root pool with a range that is unused by allocations and child carve-outs, **When** an operator removes that range while retaining at least one valid range, **Then** the update succeeds and the removed range is no longer part of the pool.
- **AC-11**: **Given** an allocation whose assigned range is wholly or partly in a range proposed for removal, **When** an operator requests that removal, **Then** the update is rejected, the allocation remains usable, and the pool's range set is unchanged.
- **AC-12**: **Given** a child carve-out whose assigned range is wholly or partly in a range proposed for removal, **When** an operator requests that removal, **Then** the update is rejected, the child remains associated with the root pool, and the pool's range set is unchanged.
- **AC-13**: **Given** a mixed update that adds a valid unused range and removes a range containing a live allocation, **When** the update is requested, **Then** the whole update is rejected, the added range does not appear, and the existing range and allocation remain unchanged.
- **AC-14**: **Given** a successful range-only update, **When** an operator retrieves the pool and its allocations, **Then** the pool identity, address family, parent state, policy and metadata are unchanged and every pre-existing allocation has the same identity and assigned range.
- **AC-15**: **Given** a root pool and an already applied desired range set, **When** the same range update is repeated, **Then** the result succeeds or reports no change without replacing the pool or changing any allocation, policy, metadata or stored pool identity.
- **AC-16**: **Given** an addition-only Terraform change for an existing root pool, **When** the provider reconciles the change, **Then** it completes in place, reports the same pool identity, and preserves every existing allocation.
- **AC-17**: **Given** a Terraform change that removes or mixes added and removed ranges where a removed range is in use, **When** the provider reconciles the change, **Then** it reports a range-in-use failure, does not replace the pool, and leaves the pool and its allocations unchanged.
- **AC-18**: **Given** an update rejected for invalid CIDR input, an address-family mismatch, applicable root-pool overlap, or removal of address space in use, **When** a caller inspects the result from any supported surface, **Then** the result identifies which category caused the failure and does not require the caller to infer it from a partial update.
- **AC-19**: **Given** equivalent valid add, remove and rejected range updates, **When** each is submitted through the library, CLI and Terraform provider, **Then** all three surfaces accept or reject the same proposed outcome and leave the same observable pool and allocation state.
- **AC-20**: **Given** an existing root pool with multiple ranges and allocations in the retained ranges, **When** an operator removes one unused range through the library or CLI, **Then** allocations continue to use their original ranges and the remaining range set is usable as a complete pool.

### Edge cases

- **AC-21**: **Given** a proposed update whose resulting range set contains zero ranges, **When** an update is requested, **Then** it is rejected and the existing root pool is unchanged.
- **AC-22**: **Given** a proposed range that is adjacent to, but does not share any address with, an existing range in the same root or another root pool, **When** the update is requested, **Then** adjacency alone does not make the proposed set invalid or overlapping.
- **AC-23**: **Given** a proposed update that uses an already-existing canonical range but changes its textual spelling or input order only, **When** the update is applied, **Then** the system treats the set as unchanged and preserves the pool and all allocations.
- **AC-24**: **Given** a proposed addition whose address is contained within a removed unused range in a mixed update, **When** the resulting range set is otherwise valid, **Then** the addition and removal are evaluated as one update and the final range set, rather than the intermediate steps, determines the result.
- **AC-25**: **Given** a stored allocation or child carve-out outside a retained range in the proposed set, **When** the update is validated, **Then** the system rejects the update even if another proposed range contains a non-overlapping alternative address for that use.
- **AC-26**: **Given** an update that fails after it has been accepted for processing, **When** the caller observes the root pool and its allocations, **Then** the operation has either the complete new range set or the complete previous range set and never a partially applied combination.
- **AC-27**: **Given** an existing child pool with allocations, **When** an operator requests a range update through the library, **Then** the request is rejected as unsupported for child pools and the child pool, its parent carve-out and all allocations are unchanged.
- **AC-28**: **Given** an existing child pool with allocations, **When** an operator requests a range update through the CLI, **Then** the request is rejected as unsupported for child pools and the child pool, its parent carve-out and all allocations are unchanged.
- **AC-29**: **Given** an existing child pool managed by Terraform, **When** an operator changes its range attribute, **Then** the plan does not propose replacement and reconciliation rejects the update as unsupported for child pools while preserving the child, its parent carve-out and all allocations.
- **AC-30**: **Given** a range-update request for a pool, **When** a reviewer inspects the public library operation, CLI flags and Terraform range attribute presented for this feature, **Then** each addresses the pool by identity and none is named or shaped as root-only.

## Non-functional requirements *(mandatory)*

- **NFR-1**: Across 100 deterministic update-failure trials, 100% of rejected updates preserve the previous root range set and all existing allocation identities and assigned ranges.
- **NFR-2**: Across 100 deterministic equivalent updates, the library, CLI and Terraform provider produce the same accepted or rejected outcome in 100% of cases.
- **NFR-3**: An addition-only Terraform update has 0 pool replacements and 0 changes to existing allocation identities across 100 deterministic reconciliations.
- **NFR-4**: Validation covers 100% of proposed ranges before 1 successful root-pool range update is visible; an update exposes 0 partially applied range sets.
- **NFR-5**: Each of the 3 supported surfaces reports a distinguishable rejection category for 100% of the 5 required failure classes: invalid CIDR input, address-family mismatch, overlap, removal of address space in use and unsupported child-pool range updates.

## Key entities *(include if the feature involves data)*

- **Root pool**: An existing top-level, single-family pool identified by its stable identity and containing one or more canonical CIDRs, policy, metadata and allocations.
- **Range**: One canonical CIDR that belongs to a pool and defines address space available for use.
- **Proposed range update**: A request to add or remove ranges from a root pool, evaluated against the complete resulting canonical range set and not against movement of existing use.
- **Allocation**: Existing use of address space within a pool, with a stable identity and assigned CIDR.
- **Child carve-out**: Existing address space reserved from a root pool for a child pool.
- **Child pool**: An existing pool whose range is carved from a root pool; range updates remain unsupported for this Requirement.
- **In-place update**: A successful range change whose visible pool identity and existing allocation state remain the same.

## Out of scope *(mandatory)*

- Moving allocations or child carve-outs between ranges, whether automatically or at an operator's request.
- Supporting removal or narrowing of a range while any allocation or child carve-out uses the removed address space.
- Changing address family, pool identity, parentage, policy or metadata as part of a range update.
- Adding, changing or removing allocation strategy or cooldown behavior.
- Automatically migrating existing allocations or child pools to newly added or retained ranges.
- Automatically repairing overlapping root pools that pre-date root-overlap prevention.
- Storage backend, endpoint, authentication, credential or deployment changes.
- Adding, removing or changing ranges on child pools, including multiple carve-outs per child; this is a follow-on Requirement.
- Choosing the public operation names, CLI flags, provider schema or internal design, except that each must satisfy the child-pool compatibility requirements in FR-16 through FR-18 and must not be root-only in shape.

## Assumptions *(mandatory; may be empty)*

- **ASM-1**: Range additions are canonicalized and checked for the pool address family, overlap within the proposed range set and overlap with other root pools; this follows existing CIDR canonicalisation and overlap conventions. (confirm in review)
- **ASM-2**: A range can be removed only when no allocation or child carve-out uses it or its address space; a request that removes or changes a used range is rejected without changing the pool. (confirm in review)
- **ASM-3**: A range-only update preserves pool identity, policy, metadata and every unaffected allocation; moving allocations between ranges remains out of scope. (confirm in review)
- **ASM-4**: Correcting the brief's assumption line "In the Terraform provider, a change that only adds ranges uses an in-place update", the Terraform range attribute changed in place for root pools is the same attribute a child pool will use when child range updates are supported later; addition-only root changes are in place, while child changes are rejected without replacement in this Requirement. (accepted review correction; see clarifications.md)

## Open questions *(blockers only, at most 3; empty before G2)*

- None.
