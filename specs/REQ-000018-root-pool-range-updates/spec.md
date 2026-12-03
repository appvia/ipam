# Feature Specification: Root pool range updates

**Requirement**: REQ-000018 ([appvia/ipam#18](https://github.com/appvia/ipam/issues/18))
**Spec path**: `specs/REQ-000018-root-pool-range-updates/spec.md`
**Created**: 2026-12-03
**Status**: Draft
**Input**: Approved brief `specs/REQ-000018-root-pool-range-updates/brief.md` and `clarifications.md`

## User journeys *(mandatory)*

### Journey 1 - Add address space to a root pool (Priority: P1)

As a platform team member, I add one or more valid named ranges to an existing root pool through the library, CLI or Terraform provider. The added space becomes available while the pool keeps the same identity, policy, metadata and allocations.

**Why this priority**: Expanding an exhausted pool without replacement is the primary outcome of the Requirement.

### Journey 2 - Remove or change unused address space in a root pool (Priority: P1)

As a platform team member, I remove an unused named range or change its CIDR through a supported update surface. The updated named range set becomes authoritative while the remaining ranges and all allocations continue to work.

**Why this priority**: Operators must be able to reduce or correct assigned address space without moving or disturbing its current use.

### Journey 3 - Reject a range update that would invalidate a pool (Priority: P1)

As an IPAM maintainer, I submit an invalid or disruptive range update and receive a clear failure that leaves the pool unchanged. The failure identifies whether a name or range is invalid, the proposed set overlaps applicable address space, a removed address is in use, or the target is an unsupported child pool.

**Why this priority**: A rejected range update must not make existing allocations unavailable or leave the pool in a partially updated state.

### Journey 4 - Migrate existing pools to named ranges (Priority: P1)

As a platform team member, I continue to use existing root and child pools after upgrade. Each pool gains stable named range entries without manual steps, and its addresses, allocation identities and child carve-outs remain unchanged.

**Why this priority**: Existing stored pools and Terraform state must adopt the new public shape without replacement or loss of existing use.

### Journey 5 - Reject child-pool range updates without breaking future compatibility (Priority: P2)

As an IPAM maintainer, I request a named-range update for an existing child pool through the library, CLI or Terraform provider. This Requirement rejects the update as unsupported for child pools without changing the child, its parent carve-out or any allocations, while the same named-range contract can support child updates later.

**Why this priority**: The current rejection must be safe and must not force another breaking public change when child-pool range updates are introduced.

## Functional requirements

- **FR-1**: The library, CLI and Terraform provider must manage a pool's ranges as a set of named range entries; range additions, removals and changes are addressed by name.
- **FR-2**: Every range name must be stable, unique within its pool and valid according to the documented public name rules.
- **FR-3**: A range entry must contain either an explicit CIDR or, in a later child-pool capability, a prefix-length request. Root pools in this Requirement accept only explicit-CIDR entries.
- **FR-4**: The library, CLI and Terraform provider must expose the named range set for a pool by pool identity; the operation, flags and Terraform attribute must be usable for root and child pool identities without a root-only name or shape.
- **FR-5**: Each supported surface must canonicalize explicit CIDRs and validate the complete resulting named range set before making it visible as the pool's range set.
- **FR-6**: Every explicit range in a proposed root-pool update must use the pool's existing address family.
- **FR-7**: The resulting root-pool range set must contain no duplicate or overlapping CIDRs.
- **FR-8**: Any proposed CIDR not already present in the root pool must not overlap a range in another root pool in the same store and address family.
- **FR-9**: The system must allow removal or change of an existing named range only when neither an allocation nor a child carve-out uses any address removed by that operation.
- **FR-10**: A request that adds named ranges may succeed when the resulting set is valid and disjoint as required by FR-6 through FR-8, regardless of allocations in retained ranges.
- **FR-11**: A range-only root-pool update must preserve the pool's identity, address family, parent state, policy, metadata and existing allocations, including their identities and assigned ranges.
- **FR-12**: A rejected range update must leave the pool's names, ranges, metadata, policy and allocations unchanged.
- **FR-13**: An invalid or disruptive update must return an identifiable failure that distinguishes invalid or duplicate range name, invalid CIDR or address-family input, overlap, removal of address space in use and unsupported child-pool range updates.
- **FR-14**: The library, CLI and Terraform provider must expose the same accepted and rejected range-update outcomes.
- **FR-15**: An existing root pool must accept an in-place named-range update that adds a name, removes an unused name or changes an unused entry's CIDR; an operation that removes used address space must not be converted into replacement.
- **FR-16**: Repeating an already applied desired named range set must not replace the pool, change its identity or duplicate or alter any allocation.
- **FR-17**: Updating only a root pool's named ranges must not create, move or release any allocation or child pool; moving current use between ranges remains unsupported.
- **FR-18**: Existing root pools must gain one deterministic, documented default name for each stored CIDR without changing the CIDR, pool identity, policy, metadata or allocations; repeating migration must produce no change.
- **FR-19**: Existing child pools must gain one named entry for their current carve-out without releasing or recreating the carve-out, changing its allocation identity or changing allocations in either the child or parent pool; repeating migration must produce no change.
- **FR-20**: Pools written before the named-range migration must remain usable for opening, reading and allocation and must gain names without a manual data conversion step.
- **FR-21**: Upgrading an existing Terraform state to the named range set must plan no replacement for either root or child pools, and the state-upgrade default names must match those produced by the library migration.
- **FR-22**: After introduction of the named range set, the existing flat Terraform CIDR set may remain available as computed output for consumers but is not the range-update input.
- **FR-23**: In this Requirement, any named-range update on an existing child pool must be rejected as unsupported for child pools, with an identifiable failure, through every supported surface.
- **FR-24**: A rejected child-pool range update must not replace or otherwise change the child pool, its carve-out in the parent or any allocation in either pool; a Terraform change to a child range must not plan as a replacement.

## Acceptance criteria *(mandatory)*

- **AC-1**: **Given** an existing usable IPv4 root pool with one named range and live allocations in that range, **When** an operator adds a named disjoint IPv4 range through the library, CLI or Terraform provider, **Then** the update succeeds, the new range is part of the same pool, and every existing allocation retains its identity and assigned address range.
- **AC-2**: **Given** an existing usable IPv6 root pool, **When** an operator adds a named disjoint IPv6 range, **Then** the update succeeds and the pool remains in the IPv6 address family.
- **AC-3**: **Given** an existing root pool, **When** an added named range is supplied in a non-canonical form accepted by the existing CIDR input rules, **Then** the resulting pool contains the canonical form of that range under its name and does not retain an equivalent duplicate.
- **AC-4**: **Given** an existing IPv4 root pool, **When** an operator adds an IPv6 range, **Then** the update is rejected as an address-family mismatch and the pool is unchanged.
- **AC-5**: **Given** an existing IPv6 root pool, **When** an operator adds an IPv4 range, **Then** the update is rejected as an address-family mismatch and the pool is unchanged.
- **AC-6**: **Given** a proposed update whose resulting range set contains duplicate CIDRs, **When** a caller attempts to apply it, **Then** the update is rejected and the pool is unchanged.
- **AC-7**: **Given** a proposed update whose resulting range set contains one range that is equal to, contains, is contained by, or partially intersects another range, **When** a caller attempts to apply it, **Then** the update is rejected and the pool is unchanged.
- **AC-8**: **Given** another root pool in the same store and address family, **When** a proposed added CIDR overlaps any range in that other root pool, **Then** the update is rejected and both pools retain their previous names, ranges and allocations.
- **AC-9**: **Given** another root pool in a different address family or a different store, **When** a proposed range overlaps its textual or numerical address space, **Then** the other-family or other-store pool does not prevent the update from succeeding when all applicable validation otherwise passes.
- **AC-10**: **Given** an existing root pool with a named range unused by allocations and child carve-outs, **When** an operator removes that name while retaining at least one valid range, **Then** the update succeeds in place and the removed range is no longer part of the pool.
- **AC-11**: **Given** an allocation whose assigned range is wholly or partly in a named range proposed for removal, **When** an operator requests that removal, **Then** the update is rejected, the allocation remains usable, and the pool's named range set is unchanged.
- **AC-12**: **Given** a child carve-out whose assigned range is wholly or partly in a named range proposed for removal, **When** an operator requests that removal, **Then** the update is rejected, the child remains associated with its parent, and the pool's named range set is unchanged.
- **AC-13**: **Given** a mixed update that adds a valid unused named range and removes a name containing a live allocation, **When** the update is requested, **Then** the whole update is rejected, the added name and range do not appear, and the existing name, range and allocation remain unchanged.
- **AC-14**: **Given** a successful range-only update, **When** an operator retrieves the pool and its allocations, **Then** the pool identity, address family, parent state, policy and metadata are unchanged and every pre-existing allocation has the same identity and assigned range.
- **AC-15**: **Given** a root pool and an already applied desired named range set, **When** the same update is repeated, **Then** the result succeeds or reports no change without replacing the pool or changing any allocation, policy, metadata or stored pool identity.
- **AC-16**: **Given** an addition-only Terraform change for an existing root pool, **When** the provider reconciles the change, **Then** it completes in place, reports the same pool identity, and preserves every existing allocation.
- **AC-17**: **Given** a Terraform change that removes or mixes added and removed names where a removed range is in use, **When** the provider reconciles the change, **Then** it reports a range-in-use failure, does not plan or perform a replacement, and leaves the pool and its allocations unchanged.
- **AC-18**: **Given** an update rejected for an invalid or duplicate name, invalid CIDR input, address-family mismatch, applicable overlap, removal of address space in use or unsupported child-pool update, **When** a caller inspects the result from any supported surface, **Then** the result identifies the applicable category and does not require the caller to infer it from a partial update.
- **AC-19**: **Given** equivalent valid, invalid and rejected named-range updates, **When** each is submitted through the library, CLI and Terraform provider, **Then** all three surfaces accept or reject the same proposed outcome and leave the same observable pool and allocation state.
- **AC-20**: **Given** an existing root pool with multiple named ranges and allocations in the retained ranges, **When** an operator removes one unused named range through the library, CLI or Terraform provider, **Then** the update occurs in place, allocations continue to use their original ranges and the remaining named range set is usable as a complete pool.
- **AC-21**: **Given** a named range with no address in use, **When** its CIDR is changed through any supported surface, **Then** the name remains stable and the root pool updates in place without changing pool identity or allocations.
- **AC-22**: **Given** a named range whose current CIDR contains an allocation or child carve-out, **When** an operator changes that name's CIDR, **Then** the whole update is rejected without replacement and the old name, CIDR and existing use are unchanged.
- **AC-23**: **Given** a Terraform update that adds a name, removes an unused name or changes an unused entry's CIDR on an existing root pool, **When** the provider plans and reconciles the update, **Then** no replacement is planned and the pool identity and existing allocations remain unchanged.
- **AC-24**: **Given** an update addressed to an existing child pool's identity, **When** the request is submitted through any supported surface, **Then** the operation returns the identifiable unsupported-for-child-pools failure rather than not-found or invalid-argument and the child, parent carve-out and allocations are unchanged.
- **AC-25**: **Given** an existing child pool managed by Terraform, **When** an operator changes its named range set, **Then** the plan does not propose replacement and reconciliation rejects the update as unsupported for child pools while preserving the child, its parent carve-out and all allocations.
- **AC-26**: **Given** an existing child pool with allocations, **When** an operator requests a named-range update through the library or CLI, **Then** the request is rejected as unsupported for child pools and the child pool, its parent carve-out and all allocations are unchanged.
- **AC-27**: **Given** a pre-migration root pool with one or more CIDRs, allocations, policy and metadata, **When** the pool is migrated, **Then** each CIDR has a deterministic documented default name and all addresses, identities, policy, metadata and allocations are unchanged.
- **AC-28**: **Given** a pre-migration child pool with a parent carve-out, **When** the child is migrated, **Then** it has one named range entry for its current carve-out and the child, parent, carve-out allocation identity and all allocations are unchanged.
- **AC-29**: **Given** the same pool migrated for a second time, **When** migration runs again, **Then** it changes no stored pool value, range name, identity or allocation and reports no migration change.
- **AC-30**: **Given** a pool stored in the pre-migration form, **When** a caller opens, reads or allocates from it, **Then** the operation succeeds without manual conversion and the caller observes the pool through the named-range contract with no change to existing use.
- **AC-31**: **Given** existing Terraform state for a root or child pool created before the named range set, **When** the state is upgraded to the named-range contract, **Then** the plan contains no replacement, the pool identity is unchanged and the migrated names equal the library migration's deterministic names.
- **AC-32**: **Given** an existing consumer reading the flat Terraform CIDR set, **When** the named range set is introduced, **Then** the flat set remains available as a computed value matching the CIDRs represented by the named entries.
- **AC-33**: **Given** a proposed named range set with a missing, invalid or duplicate name, **When** an update is requested, **Then** it is rejected with an identifiable range-name failure and the existing pool remains unchanged.

### Edge cases

- **AC-34**: **Given** a proposed update whose resulting named range set contains zero ranges, **When** an update is requested, **Then** it is rejected and the existing root pool is unchanged.
- **AC-35**: **Given** a proposed range adjacent to, but not sharing any address with, an existing range in the same root or another root pool, **When** the update is requested, **Then** adjacency alone does not make the proposed set invalid or overlapping.
- **AC-36**: **Given** a proposed update that uses an already-existing canonical range and name but changes only the textual CIDR spelling or entry order, **When** the update is applied, **Then** the system treats the set as unchanged and preserves the pool and all allocations.
- **AC-37**: **Given** a proposed addition whose address is contained within a removed unused range in a mixed update, **When** the resulting range set is otherwise valid, **Then** the addition and removal are evaluated as one update and the final named set, rather than intermediate steps, determines the result.
- **AC-38**: **Given** a stored allocation or child carve-out outside the retained range set, **When** the update is validated, **Then** the system rejects the update even if another proposed range contains an alternative non-overlapping address for that use.
- **AC-39**: **Given** an update that fails after it has been accepted for processing, **When** the caller observes the root pool and its allocations, **Then** the operation has either the complete new named range set or the complete previous named range set and never a partially applied combination.

## Non-functional requirements *(mandatory)*

- **NFR-1**: Across 100 deterministic update-failure trials, 100% of rejected updates preserve the previous root named range set and all existing allocation identities and assigned ranges.
- **NFR-2**: Across 100 deterministic equivalent updates, the library, CLI and Terraform provider produce the same accepted or rejected outcome in 100% of cases.
- **NFR-3**: Across 100 deterministic addition, removal and unused-entry CIDR-change Terraform reconciliations, each root-pool update has 0 replacements and 0 changes to existing allocation identities.
- **NFR-4**: Validation covers 100% of proposed named ranges before 1 successful root-pool range update is visible; an update exposes 0 partially applied named range sets.
- **NFR-5**: Each of the 3 supported surfaces reports a distinguishable rejection category for 100% of the 6 required failure classes: invalid or duplicate name, invalid CIDR, address-family mismatch, overlap, removal of address space in use and unsupported child-pool range updates.
- **NFR-6**: Across 100 deterministic migration and repeated-migration trials covering both root and child pools, 100% preserve addresses, pool identities, allocation identities and parent carve-out relationships, and the second migration produces 0 changes.
- **NFR-7**: Across 100 deterministic pre-migration Terraform state upgrades covering root and child pools, 100% plan 0 replacements and produce names that match the library migration.

## Key entities *(include if the feature involves data)*

- **Root pool**: An existing top-level, single-family pool identified by its stable identity and containing one or more named explicit CIDR entries, policy, metadata and allocations.
- **Range name**: A stable, operator-chosen name that uniquely identifies one range entry within a pool and is retained when that entry's unused explicit CIDR changes.
- **Range request**: One named entry containing an explicit CIDR, or a prefix-length request reserved for later child-pool support.
- **Named range set**: The complete set of name-to-range-request entries authoritative for a pool at a point in time.
- **Proposed range update**: A request keyed by range name to add, remove or change named entries, evaluated against the complete resulting set and existing use.
- **Allocation**: Existing use of address space within a pool, with a stable identity and assigned CIDR.
- **Child carve-out**: Address space reserved from a parent pool for one child pool; the parent may itself be a child pool.
- **Child pool**: An existing pool whose range is carved from its parent pool; named-range changes remain unsupported for it in this Requirement.
- **In-place update**: A successful named-range change whose visible pool identity and existing allocation state remain the same.

## Out of scope *(mandatory)*

- Moving allocations or child carve-outs between ranges, whether automatically or at an operator's request.
- Supporting removal, narrowing or changing a named range while any allocation or child carve-out uses the removed address space.
- Adding, removing or changing named ranges on child pools, including multiple carve-outs per child; this is a follow-on Requirement.
- Changing address family, pool identity, parentage, policy or metadata as part of a range update.
- Adding, changing or removing allocation strategy or cooldown behavior.
- Automatically migrating existing allocations or child carve-outs to newly added or retained ranges.
- Automatically repairing overlapping root pools that pre-date root-overlap prevention.
- Storage backend, endpoint, authentication, credential or deployment changes.
- Choosing the concrete public operation names, CLI flag spellings or Terraform provider names; their shape remains subject to FR-1 through FR-4.
- Internal migration or update design beyond the observable behaviour in FR-18 through FR-22.

## Assumptions *(mandatory; may be empty)*

- **ASM-1**: Range additions are canonicalized and checked for the pool address family, overlap within the proposed range set and overlap with other root pools; this follows existing CIDR canonicalisation and overlap conventions. (confirm in review)
- **ASM-2**: A range can be removed or changed only when no allocation or child carve-out uses removed address space; a request that removes used address space is rejected without changing the pool. (confirm in review)
- **ASM-3**: A range-only update preserves pool identity, policy, metadata and every unaffected allocation; moving allocations between ranges remains out of scope. (confirm in review)
- **ASM-4**: The Terraform named range set updated in place for root pools is the same attribute a child pool will use when child range updates are supported later; root changes apply in place and child changes are rejected without replacement in this Requirement. (accepted review correction; see clarifications.md)

## Open questions *(blockers only, at most 3; empty before G2)*

- None.
