# Brief: Root pools support adding and removing CIDRs

**Requirement**: REQ-000018 ([appvia/ipam#18](https://github.com/appvia/ipam/issues/18))
**Created**: 2026-12-03
**Status**: Draft

## Problem

Platform teams can exhaust the address ranges assigned to an existing root pool. A pool's ranges cannot currently change after creation, so Terraform replacement fails after the pool has allocations and leaves teams unable to expand or reduce address space without disturbing existing use.

## Outcome metric

- **OM-1**: From release, an operator can add one or more ranges to an existing root pool in the library, CLI and Terraform provider without replacing the pool or changing allocations, with a range-only addition completed in place.
- **OM-2**: At release, every proposed range update is canonical and valid for the pool's address family, and a range removal is accepted only while no allocation or child carve-out uses that range or its address space.

## Users

- **Platform teams**: Need address space for existing pools to grow or shrink as operational needs change while current allocations remain usable.
- **IPAM maintainers**: Need range updates to preserve pool identity and stored lifecycle state and to return a clear rejection when an update would disturb used address space.

## Constraints

- An added range must match the pool address family.
- An added range must not overlap another range within the proposed pool or another root pool.
- Removing or changing a range that is in use by an allocation or child carve-out remains unsupported.
- Range-only updates must preserve pool identity, policy, metadata and unaffected allocations.
- Moving allocations between ranges is out of scope.
- Range updates must remain consistent across the library, CLI and Terraform provider.

## Out of scope

- Moving allocations or child carve-outs between ranges.
- Support for removing or changing ranges that contain allocations or child carve-outs.
- Changing address-family, pool identity, parent, policy or metadata semantics as part of a range update.
- Storage backend, network endpoint, authentication or credential changes.

## Assumptions *(mandatory; may be empty)*

- **ASM-1**: Range additions are canonicalized and checked for the pool address family, overlap within the proposed range set and overlap with other root pools; this follows existing CIDR canonicalisation and overlap conventions. (confirm in review)
- **ASM-2**: A range can be removed only when no allocation or child carve-out uses it or its address space; a request that removes or changes a used range is rejected without changing the pool. (confirm in review)
- **ASM-3**: A range-only update preserves pool identity, policy, metadata and every unaffected allocation; moving allocations between ranges remains out of scope. (confirm in review)
- **ASM-4**: In the Terraform provider, a change that only adds ranges uses an in-place update; range removal or mixed changes follow the existing provider update path and fail safely if allocations are in the affected range. (confirm in review)

## Open questions *(blockers only, at most 3)*

- None.
