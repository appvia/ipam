# Feature Specification: Named pool ranges and root range updates

**Requirement**: REQ-000018 ([appvia/ipam#18](https://github.com/appvia/ipam/issues/18))
**Spec path**: `specs/REQ-000018-root-pool-range-updates/spec.md`
**Created**: 2026-12-03
**Status**: Draft
**Input**: Approved brief `specs/REQ-000018-root-pool-range-updates/brief.md` and `clarifications.md`

**Scope**: The library and CLI in `appvia/ipam`. Terraform provider behaviour is deferred to a follow-up Requirement in `appvia/terraform-provider-ipam`, which is a separate registered product (see D1 in `clarifications.md`). FR-13, FR-26, FR-27, AC-16, AC-17, AC-23, AC-25, AC-31, AC-32, AC-36, AC-37, NFR-3 and NFR-7 describe only provider behaviour. They keep their ids so later citations stay stable, but no Story or Enabler in this Requirement delivers or cites them. Provider wording left in other requirements is the hand-off for that follow-up and is not acceptance for this Requirement.

## User journeys *(mandatory)*

### Journey 1 - Add address space to a root pool (Priority: P1)

As a platform team member, I add one or more valid named ranges to an existing root pool through the library or CLI. The added space becomes available while the pool keeps the same identity, policy, metadata and allocations.

**Why this priority**: Expanding an exhausted pool without replacement is the primary outcome of the Requirement.

### Journey 2 - Remove, change or rename root range entries (Priority: P1)

As a platform team member, I remove an unused name, change an entry that does not remove address in use, or rename an entry that retains its CIDR. The update occurs in place and the retained addresses, allocations and child carve-outs continue to work.

**Why this priority**: Operators must be able to reduce, correct and migrate configuration for assigned address space without moving or disturbing current use.

### Journey 3 - Reject a range update that would invalidate a pool (Priority: P1)

As an IPAM maintainer, I submit an invalid, disruptive or unsupported range update and receive a clear failure that leaves stored state unchanged. The failure identifies the applicable category rather than requiring the caller to infer it from a partial update.

**Why this priority**: A rejected update must not make existing allocations unavailable or create a partially updated pool.

### Journey 4 - Migrate existing pools to named ranges (Priority: P1)

As a platform team member, after every client sharing the store is upgraded, I run the supported migration once. Existing root and child pools gain stable named entries, and addresses, allocation identities and child carve-outs remain unchanged.

**Why this priority**: Stored pools must adopt the new public shape without replacement or loss of existing use.

### Journey 5 - Reject child-pool range updates safely (Priority: P2)

As an IPAM maintainer, I request a named-range update for an existing child pool. This Requirement rejects it as unsupported through the library and CLI without changing the child, its parent carve-out or any allocation, while preserving a contract that can support child updates later.

**Why this priority**: The current rejection must be safe and must not force another breaking public change when child-pool range updates are introduced.

## Functional requirements

- **FR-1**: The library and CLI must manage each pool's ranges as a set of named range entries; adding, removing, changing and renaming ranges are addressed by name.
- **FR-2**: Every range name must be stable and unique within its pool and must satisfy the documented public range-name rules.
- **FR-3**: Each range entry must be either an explicit CIDR or a prefix-length request reserved for later child-pool support; root pools accept only explicit CIDRs in this Requirement.
- **FR-4**: Range management must address a pool by identity. The operation and CLI flags must use a shape that can later support child pools and must not be named or structured as root-only.
- **FR-5**: Every supported surface must canonicalize explicit CIDRs and validate the complete resulting named range set before making it authoritative.
- **FR-6**: Every explicit range in a proposed root-pool update must use the pool's existing address family.
- **FR-7**: The resulting root-pool range set must contain no duplicate or overlapping CIDRs.
- **FR-8**: A proposed CIDR not already present in a root pool must not overlap a range in another root pool in the same store and address family.
- **FR-9**: A root range can be removed or changed only when no allocation or child carve-out uses an address removed by that operation. Widening a range so that it retains every address in use is allowed.
- **FR-10**: A rejected range update must leave the pool's names, ranges, identity, metadata, policy, allocations and child carve-outs unchanged.
- **FR-11**: A root-pool range update must preserve the pool's identity, address family, parent state, policy, metadata and every existing allocation and child carve-out, including their identities and assigned ranges.
- **FR-12**: An update may change an entry's name while retaining the same canonical explicit CIDR. This is a rename that does not remove address space in use and does not replace the pool, entry, allocation or child carve-out.
- **FR-13**: *(Deferred to the provider follow-up; see Scope. Not delivered or sliced here.)* In one Terraform plan, removing one name and adding another name for the identical canonical explicit CIDR must be treated as a rename rather than as a removal and addition.
- **FR-14**: Repeating an already applied desired named range set must not replace the pool, change its identity or duplicate or alter any allocation.
- **FR-15**: Updating only a root pool's named ranges must not create, move or release any allocation or child pool; moving current use between ranges remains unsupported.
- **FR-16**: Root-pool name additions, unused-name removals, unused-address CIDR changes, safe widening and renames must complete in place on every supported surface. None of these operations, and no rejection, may be converted into a replacement.
- **FR-17**: An invalid or disruptive update must return an identifiable failure category for invalid or duplicate range name, invalid range request or CIDR, address-family mismatch, overlap, removed address space in use or unsupported child-pool range update.
- **FR-18**: The library and CLI must expose the same accepted and rejected range-update outcomes.
- **FR-19**: Existing root pools must migrate to one deterministic default name for each stored CIDR. The default depends only on the canonical CIDR, not on its order, containing pool, store or migration attempt.
- **FR-20**: The default name for a canonical IPv4 CIDR must be `cidr-v4-` followed by the address bytes as 8 lowercase hexadecimal digits, a hyphen and the prefix length as 2 lowercase hexadecimal digits. The IPv6 form must be `cidr-v6-`, the 16 address bytes as 32 lowercase hexadecimal digits, a hyphen and the prefix length as 2 lowercase hexadecimal digits. For example, `192.0.2.0/24` maps to `cidr-v4-c0000200-18`.
- **FR-21**: Existing child pools must migrate to one named entry for the current carve-out. The existing carve-out allocation identity remains valid; no release, recreation or allocation change occurs in either the child or its parent.
- **FR-22**: Migration must preserve every pool's addresses, identity, policy, metadata, allocation identities and assigned ranges, and child-parent carve-out relationship; running it again must make no stored change.
- **FR-23**: Named-range migration is an explicit, idempotent operator action and is not triggered by opening or reading a pool. Before migration, a supported new client must continue to open, read and allocate from the pre-migration form and present the deterministic names defined by FR-19 and FR-20 without persisting conversion during a read.
- **FR-24**: Operators must upgrade every client that shares a store before or during the migration action. Once migrated, a stored pool uses a new named-range schema version that older clients cannot partially read, ignore or rewrite.
- **FR-25**: A library or CLI client that does not support the named-range schema must fail reading, allocating from or updating a migrated pool with the existing unsupported-schema category. It must not return partial pool data or write the pool back without names.
- **FR-26**: *(Deferred to the provider follow-up; see Scope. Not delivered or sliced here.)* Upgrading existing Terraform state for a root or child pool to the named range set must plan no replacement and must derive the same default names as FR-19 and FR-20. Users may rewrite legacy inputs using either those defaults or a rename in the same plan.
- **FR-27**: *(Deferred to the provider follow-up; see Scope. Not delivered or sliced here.)* After introduction of the named range set, an existing flat Terraform CIDR set may remain as computed output for consumers but is no longer the range-update input; existing `cidr` and `prefix_length` inputs are also represented by the named set after state upgrade.
- **FR-28**: In this Requirement, any named-range update on an existing child pool is unsupported and must be rejected by the library and CLI with the identifiable unsupported-for-child-pools category.
- **FR-29**: A rejected child-pool update must not replace or otherwise change the child, its parent carve-out or any allocation. Terraform planning of a child range change is deferred to the provider follow-up.
- **FR-30**: Simultaneous allocation or child carve-out and range removal, narrowing or change must resolve as one operation completing before the other or the later operation failing; no allocation or carve-out may exist outside the pool's final range set.
- **FR-31**: When two root pools concurrently add overlapping ranges, at most one update succeeds; the failed update leaves its pool unchanged. Concurrent updates to the same root pool must each apply to the latest state or fail with a conflict, and neither may silently lose the other update.

## Acceptance criteria *(mandatory)*

- **AC-1**: **Given** an existing usable IPv4 root pool with one named range and live allocations in that range, **When** an operator adds a named disjoint IPv4 range through the library or CLI, **Then** the update succeeds, the new range is part of the same pool and every existing allocation retains its identity and assigned address range.
- **AC-2**: **Given** an existing usable IPv6 root pool, **When** an operator adds a named disjoint IPv6 range, **Then** the update succeeds and the pool remains in the IPv6 address family.
- **AC-3**: **Given** an existing root pool, **When** an added named range is supplied in a non-canonical form accepted by the existing CIDR input rules, **Then** the resulting pool contains the canonical form under its name and does not retain an equivalent duplicate.
- **AC-4**: **Given** an existing IPv4 root pool, **When** an operator adds an IPv6 range, **Then** the update is rejected as an address-family mismatch and the pool is unchanged.
- **AC-5**: **Given** an existing IPv6 root pool, **When** an operator adds an IPv4 range, **Then** the update is rejected as an address-family mismatch and the pool is unchanged.
- **AC-6**: **Given** a proposed update whose resulting range set contains duplicate CIDRs, **When** a caller attempts to apply it, **Then** the update is rejected and the pool is unchanged.
- **AC-7**: **Given** a proposed update whose resulting set contains one range equal to, containing, contained by or partially intersecting another, **When** a caller attempts to apply it, **Then** the update is rejected and the pool is unchanged.
- **AC-8**: **Given** another root pool in the same store and address family, **When** a proposed added CIDR overlaps one of that pool's ranges, **Then** the update is rejected and both pools retain their previous state.
- **AC-9**: **Given** another pool in a different address family or store, **When** a proposed root range overlaps its textual or numerical address space, **Then** that pool does not prevent the update when all applicable validation passes.
- **AC-10**: **Given** an existing root pool with an unused named range, **When** an operator removes that name while retaining at least one valid range, **Then** the update succeeds in place and the removed range is no longer part of the pool.
- **AC-11**: **Given** an allocation whose assigned range is wholly or partly in a named range proposed for removal, **When** an operator requests removal, **Then** the update is rejected, the allocation remains usable and the named set is unchanged.
- **AC-12**: **Given** a child carve-out whose assigned range is wholly or partly in a named range proposed for removal, **When** an operator requests removal, **Then** the update is rejected, the child remains associated with its parent and the named set is unchanged.
- **AC-13**: **Given** a mixed update that adds a valid range and removes a name containing a live allocation, **When** the update is requested, **Then** the whole update is rejected and neither the addition nor any other proposed change appears.
- **AC-14**: **Given** a successful range-only update, **When** an operator retrieves the pool and its allocations, **Then** pool identity, address family, parent state, policy, metadata, allocation identities and allocation ranges are unchanged except for the intended named range set.
- **AC-15**: **Given** an already applied desired named range set, **When** the same update is repeated, **Then** the result reports success or no change without replacement or changes to pool or allocation state.
- **AC-16**: *(Deferred to the provider follow-up; see Scope. Not delivered or sliced here.)* **Given** an addition-only Terraform change for an existing root pool, **When** the provider reconciles it, **Then** it completes in place and preserves pool identity and every allocation.
- **AC-17**: *(Deferred to the provider follow-up; see Scope. Not delivered or sliced here.)* **Given** a Terraform change that removes a range containing used address space, with or without other changes, **When** the provider plans or reconciles it, **Then** it reports range-in-use, does not plan or perform replacement and leaves state unchanged.
- **AC-18**: **Given** an update rejected for invalid or duplicate name, invalid range request or CIDR, address-family mismatch, overlap, removed address space in use or unsupported child-pool update, **When** a caller inspects the result on any supported surface, **Then** the applicable category is distinguishable from every other category.
- **AC-19**: **Given** equivalent valid, invalid and rejected named-range updates, **When** each is submitted through the library and CLI, **Then** both surfaces accept or reject the same proposed outcome and produce the same observable state.
- **AC-20**: **Given** a root pool with multiple named ranges and allocations in retained ranges, **When** an operator removes one unused name, **Then** the update occurs in place and remaining ranges and allocations stay usable.
- **AC-21**: **Given** a named range with no address in use, **When** its CIDR is changed through any supported surface, **Then** the name remains stable and the pool updates in place without changing identity or allocations.
- **AC-22**: **Given** a named range whose current CIDR contains an allocation or child carve-out, **When** its CIDR changes to a CIDR that excludes any address in that use, **Then** the whole update is rejected without replacement and the prior name, CIDR and use remain unchanged.
- **AC-23**: *(Deferred to the provider follow-up; see Scope. Not delivered or sliced here.)* **Given** a Terraform update that adds a name, removes an unused name, changes an unused entry's CIDR or performs a safe rename on a root pool, **When** the provider plans and reconciles it, **Then** no replacement is planned and pool identity and existing allocations remain unchanged.
- **AC-24**: **Given** an update addressed to an existing child pool identity, **When** the request is submitted through any supported surface, **Then** it returns unsupported-for-child-pools rather than not-found or invalid-argument and leaves child, parent carve-out and allocations unchanged.
- **AC-25**: *(Deferred to the provider follow-up; see Scope. Not delivered or sliced here.)* **Given** an existing child pool managed by Terraform, **When** an operator changes its named range set, **Then** planning rejects the change as unsupported for child pools, proposes no replacement and stores no state change.
- **AC-26**: **Given** an existing child pool with allocations, **When** an operator requests a named-range update through the library or CLI, **Then** the request is rejected as unsupported for child pools and the child, its parent carve-out and all allocations are unchanged.
- **AC-27**: **Given** a pre-migration root pool with one or more CIDRs and existing state, **When** migration completes, **Then** every CIDR has a default name defined by FR-20 and addresses, identities, policy, metadata and allocations are unchanged.
- **AC-28**: **Given** a pre-migration child pool with a parent carve-out, **When** migration completes, **Then** the child has one named entry, the existing carve-out identity remains valid and the child, parent and all allocations are unchanged.
- **AC-29**: **Given** a migrated pool, **When** the migration action is run again, **Then** it reports no change and alters no stored value, name, identity, allocation or carve-out relationship.
- **AC-30**: **Given** an unmigrated pool, **When** a new client opens, reads or allocates from it before the explicit migration action, **Then** the operation succeeds, presents deterministic names and leaves any read-only operation from persisting migration.
- **AC-31**: *(Deferred to the provider follow-up; see Scope. Not delivered or sliced here.)* **Given** existing Terraform state for a root or child pool created before named ranges, **When** the state is upgraded, **Then** planning contains no replacement, pool identity is unchanged and names equal the default names produced by library migration.
- **AC-32**: *(Deferred to the provider follow-up; see Scope. Not delivered or sliced here.)* **Given** a consumer reading the flat Terraform CIDR set, **When** the named range set is introduced, **Then** the flat set remains available as computed output matching the named entries' CIDRs.
- **AC-33**: **Given** a proposed named range set with a missing, invalid or duplicate name, **When** an update is requested, **Then** it is rejected with an identifiable range-name failure and the existing pool is unchanged.
- **AC-34**: **Given** a root or child pool with one canonical CIDR, **When** each supported migration surface derives its default name, **Then** the same CIDR always produces the same name regardless of entry order, pool identity, store or migration attempt.
- **AC-35**: **Given** an existing named entry with an explicit CIDR in use and no other proposed change, **When** its operator-chosen name is changed, **Then** the rename succeeds in place and the CIDR, allocation identities, assigned ranges and any child carve-out remain unchanged through the library and CLI.
- **AC-36**: *(Deferred to the provider follow-up; see Scope. Not delivered or sliced here.)* **Given** a Terraform plan that removes one range name and adds another name with the identical canonical explicit CIDR, **When** the provider plans and reconciles it, **Then** it identifies the change as a rename, proposes no replacement and preserves the range's use.
- **AC-37**: *(Deferred to the provider follow-up; see Scope. Not delivered or sliced here.)* **Given** rewritten Terraform configuration that uses either migrated default names or a rename for each prior range, **When** the provider upgrades and reconciles the state, **Then** planning has no replacement and every existing allocation and carve-out remains unchanged.
- **AC-38**: **Given** a range currently containing an allocation or child carve-out, **When** that entry's CIDR is widened to retain every address in use, **Then** the update succeeds in place and the same allocation and carve-out remain unchanged.
- **AC-39**: **Given** a range removal and an allocation request for address space that removal would eliminate occurring concurrently, **When** both operations finish, **Then** either the allocation exists before the removal and forces rejection, or the removal finishes first and the allocation fails or uses retained address space, and the final pool never lacks an allocated address.
- **AC-40**: **Given** a range removal or narrowing and a child carve-out for address space that would be removed occurring concurrently, **When** both finish, **Then** either the carve-out exists before the update and forces rejection, or the update finishes first and carve-out creation fails, and the final parent never lacks a child's reserved address.
- **AC-41**: **Given** two different root pools concurrently add CIDRs that overlap, **When** both updates finish, **Then** at most one succeeds and the other leaves its pool unchanged.
- **AC-42**: **Given** two range updates to the same root pool occurring concurrently, **When** both finish, **Then** each update either applies to the latest state or returns conflict, and neither successful update is silently lost or combined from stale state.
- **AC-43**: **Given** a pool migrated to the named-range schema, **When** an older library client attempts to read or allocate from it, **Then** the client returns unsupported-schema rather than partial data or a successful allocation.
- **AC-44**: **Given** a pool migrated to the named-range schema, **When** an older CLI client attempts to read or update it, **Then** the operation fails with the existing unsupported-schema category and the pool is unchanged.
- **AC-45**: **Given** a migrated pool, **When** an older client attempts any operation that would persist pool data, **Then** no write occurs that could omit the named range entries.
- **AC-46**: **Given** a prefix-length range request on a root pool, **When** an update is requested, **Then** it is rejected as an invalid range request and the pool is unchanged.

### Edge cases

- **AC-47**: **Given** a proposed update whose resulting named range set contains zero ranges, **When** an update is requested, **Then** it is rejected and the root pool is unchanged.
- **AC-48**: **Given** a proposed range adjacent to but not sharing an address with another range in the same root or another root pool, **When** the update is requested, **Then** adjacency alone does not cause rejection.
- **AC-49**: **Given** an update that uses the same canonical range and name but changes only textual CIDR spelling or entry order, **When** it is applied, **Then** the system reports no change and preserves the pool and all allocations.
- **AC-50**: **Given** a proposed addition contained within a removed unused range in a mixed update, **When** the resulting set is otherwise valid, **Then** the final set is evaluated as one update rather than through intermediate invalid states.
- **AC-51**: **Given** a stored allocation or child carve-out outside the retained range set, **When** an update is validated, **Then** the update is rejected even if another proposed range provides alternative address space.
- **AC-52**: **Given** an update that fails after processing begins, **When** the pool and allocations are observed, **Then** the complete new state or complete previous state is visible and never a partially applied named range set.

## Non-functional requirements *(mandatory)*

- **NFR-1**: Across 100 deterministic update trials with a definite failure before the range-state commit, 100% preserve the previous named range set and all existing allocation identities and assigned ranges; unknown-outcome trials resolve by exact reread to either the complete committed state or the complete previous state.
- **NFR-2**: Across 100 deterministic equivalent updates, the library and CLI produce the same accepted or rejected outcome in 100% of cases.
- **NFR-3**: *(Deferred to the provider follow-up; see Scope. Not delivered or sliced here.)* Across 100 deterministic additions, removals, safe CIDR changes and renames, root-pool Terraform updates produce 0 replacements and 0 changes to existing allocation identities.
- **NFR-4**: Validation covers 100% of proposed ranges before 1 successful root range update is visible; an update exposes 0 partially applied named range sets.
- **NFR-5**: Each of the 2 supported surfaces (library and CLI) distinguishes 100% of 7 failure classes: range name, invalid range request or CIDR, address family, overlap, address space in use, unsupported child-pool update and unsupported schema.
- **NFR-6**: Across 100 deterministic migration and repeated-migration trials covering root and child pools, 100% preserve addresses, pool identities, allocation identities and parent carve-out relationships, and each second migration produces 0 stored changes.
- **NFR-7**: *(Deferred to the provider follow-up; see Scope. Not delivered or sliced here.)* Across 100 deterministic pre-migration Terraform state upgrades, 100% plan 0 replacements and produce names matching the library migration.
- **NFR-8**: Across 100 deterministic concurrent same-store overlap races, at most 1 of 2 root-pool additions succeeds and the other produces 0 state changes; across 100 same-pool update races, 0 successful updates are silently lost.

## Key entities *(include if the feature involves data)*

- **Root pool**: A top-level, single-family pool identified by a stable identity and containing named explicit-CIDR entries, policy, metadata and allocations.
- **Range name**: A stable operator-chosen identifier unique within one pool; it remains attached to an entry when the unused explicit CIDR changes and can be renamed when the CIDR is retained.
- **Range request**: A named entry containing an explicit CIDR, or a prefix-length request reserved for later child-pool support.
- **Named range set**: The complete name-to-range-request set authoritative for a pool at a point in time.
- **Proposed range update**: A request keyed by range name to add, remove, change or rename entries, evaluated against the complete resulting set and existing use.
- **Allocation**: Existing use of pool address space with a stable identity and assigned CIDR.
- **Child carve-out**: Address space reserved from a parent pool for one child pool; the parent may itself be a child pool.
- **Child pool**: A pool whose range is carved from its parent; named-range changes remain unsupported for it in this Requirement.
- **In-place update**: A successful change with unchanged visible pool identity and existing allocation and carve-out state.

## Out of scope *(mandatory)*

- Terraform provider changes in `appvia/terraform-provider-ipam`: the named `ranges` schema, state upgrade, plan and in-place update behaviour, and provider diagnostics. A follow-up Requirement in that product delivers them against the released library; [contracts/terraform-pool-ranges.md](contracts/terraform-pool-ranges.md) is the hand-off contract.
- Moving allocations or child carve-outs between ranges, automatically or at an operator's request.
- Adding, removing, narrowing or otherwise changing ranges on child pools, including multiple carve-outs per child; this is a follow-on Requirement.
- Changing address family, pool identity, parentage, policy or metadata as part of a range update.
- Changing allocation strategy or cooldown behavior.
- Automatically migrating existing allocations or child carve-outs to newly added or retained ranges.
- Automatically repairing overlapping root pools that pre-date root-overlap prevention.
- Storage backend, endpoint, authentication, credential or deployment changes.
- Choosing concrete operation names, CLI flag spellings and Terraform attribute names; their observable shape remains governed by FR-1 through FR-4 and the named range set.
- Internal migration, concurrency and update design beyond the observable behavior in the requirements and acceptance criteria.

## Assumptions *(mandatory; may be empty)*

- **ASM-1**: Range additions are canonicalized and checked for address family, overlap within the proposed set and overlap with other root pools; existing CIDR conventions provide the safe default. (confirm in review)
- **ASM-2**: A range can be removed or changed only when the operation removes no address used by an allocation or child carve-out; a rejected disruptive update makes no pool change. (confirm in review)
- **ASM-3**: A range-only update preserves pool identity, policy, metadata and existing allocation and carve-out state; moving current use between ranges remains out of scope. (confirm in review)
- **ASM-4**: The named range set updated in place for root pools is the same library and CLI shape a child pool will use when child range changes are supported, and the provider follow-up exposes it as the one Terraform range attribute for both; see R1 and R2 in `clarifications.md`.
- **ASM-5**: Migration is initiated by one explicit operator action after compatible client rollout, rather than by a read or an unannounced first access; this provides a clear upgrade boundary while preserving pre-migration use. See R3 in `clarifications.md`. (confirm in review)
- **ASM-6**: Default names use the documented family, canonical address-byte and prefix encoding in FR-20 because it is deterministic, collision-free for distinct canonical CIDRs and can be derived without store access. (confirm in review)
- **ASM-7**: An older Terraform provider embeds an older library, so AC-43 and AC-45 already stop it from reading or rewriting a migrated pool; operators do not migrate a store that a provider writes to until the provider follow-up ships. See D1 in `clarifications.md`.

## Open questions *(blockers only, at most 3; empty before G2)*

- None.
