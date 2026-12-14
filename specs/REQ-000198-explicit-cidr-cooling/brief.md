# Brief: Explicit CIDR allocation and cooldown

**Requirement**: REQ-000198 ([appvia/ipam#198](https://github.com/appvia/ipam/issues/198))
**Created**: 2026-12-14
**Status**: Draft

## Problem

Strict cooldown does not stop callers naming an explicit CIDR that is still cooling, so it can be reused before the pool's protection period ends. The existing explicit allocation can also retain an overlapping release record, making pool statistics count the range as both allocated and cooling.

## Outcome metric

- **OM-1**: At release, 100% of explicit CIDR allocations overlapping an unexpired release record are accepted, rejected or adopted according to strict mode and the per-request override, and no overlapping range remains counted as both allocated and cooling.
- **OM-2**: The strict-mode breaking change and override migration are documented in the changelog before the release.

## Users

- **Platform teams**: Need strict cooldown to prevent deliberate reuse of an explicitly named cooling range and a deliberate override for adoption of existing address space.
- **IPAM maintainers**: Need allocation writes to keep release records and capacity statistics consistent across every cooldown mode.

## Constraints

- Explicit CIDR allocation must clear every release record overlapping the allocated CIDR in the same conditional allocation write.
- Strict mode must reject an explicit CIDR overlapping an unexpired cooling range unless the caller opts into the override.
- Non-strict modes must retain existing allocation behaviour while clearing overlapping release records.
- The rejection must follow the existing error contract and identify the cooling range and expiry.
- This requirement modifies `ALLOCATION-POLICY-R007` and `BASE-0002-allocation-policy` scenario S2 and `BASE-0002-allocation-policy` AC-18.

## Out of scope

- Cooldown behaviour for prefix-length allocation requests and replay handling.

## Assumptions *(mandatory; may be empty)*

- **ASM-1**: The per-request override is `IgnoreCooldown bool` on `AllocationSpec`; it follows the issue example and keeps opt-in explicit. (confirm in review)
- **ASM-2**: Strict mode rejects an explicit CIDR when it overlaps any unexpired release record, including partial overlap. (confirm in review)
- **ASM-3**: Adoption or explicit allocation of a cooling range clears every release record overlapping the allocated CIDR in the same conditional allocation write. (confirm in review)
- **ASM-4**: A strict rejection remains `ErrPoolExhausted` with reason `cooldown`, names the overlapping range and expiry, and identifies `IgnoreCooldown`. (confirm in review)
- **ASM-5**: The changelog entry is in the existing Unreleased Changed section and describes strict explicit-CIDR behaviour as a breaking change. (confirm in review)

## Open questions *(blockers only, at most 3)*

- None.
