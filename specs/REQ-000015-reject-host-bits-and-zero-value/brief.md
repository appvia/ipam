# Brief: Reject host-bit ranges and zero-value allocation requests

**Requirement**: REQ-000015 (appvia/ipam#15)
**Created**: 2026-12-03
**Status**: Draft

## Problem

IPAM can silently change a caller's allocation request. A request such as `10.0.5.77/24` is masked to `10.0.5.0/24`, while an allocation specification with neither an explicit range nor an explicit next-free mode may mean the whole address space. A typo or omitted mode can therefore allocate address space the caller did not deliberately select.

## Outcome metric

- **OM-1**: At release, every allocation request containing host bits is rejected with `ErrInvalidCIDR` and an actionable masked network suggestion, rather than reserving the masked range.
- **OM-2**: Every allocation with no explicit allocation mode is rejected, while an explicit `/0` or full-width range remains representable and is rejected or accepted according to the pool and allocation rules.
- **OM-3**: Library and CLI callers receive consistent, testable diagnostics for invalid CIDRs and allocation modes, including a failing CLI command and no allocation state change.
- **OM-4**: The breaking behavior is documented in the changelog and release migration guidance before the provider-compatible release.

## Users

- **Go library callers**: Need invalid CIDRs and incomplete allocation selectors to fail before storage state changes, with stable public errors and a clear corrected range.
- **CLI operators**: Need the CLI to use the same allocation validation and return a nonzero, actionable result for a host-bit CIDR or omitted allocation mode.
- **Terraform provider maintainers**: Need a provider-compatible release boundary: provider input validation remains separate, but the library and CLI behavior gives providers a clear migration target.
- **IPAM maintainers**: Need the breaking change to have a focused contract and release note.

## Constraints

- Reject non-canonical CIDR input at the allocation API boundary before any allocation state is changed.
- Use `ErrInvalidCIDR` for host-bit and invalid CIDR allocation requests, with the error text naming the corresponding masked network.
- Reject a zero-value allocation specification unless it is replaced by an explicit allocation mode or an explicit CIDR.
- IPv4 `/0` and the full width of an address family remain expressible through an explicit, valid allocation request.
- Apply the same validation to library and CLI paths. The provider is not required to change as part of this Requirement.
- Keep stored-document read behavior, including #32, unchanged; this Requirement covers caller input at the API boundary.
- Preserve or add a provider-compatible `CHANGELOG.md` migration note and note that existing callers relying on masking or omitted modes may fail after upgrade.

## Out of scope

- Reading or normalizing already-stored pool or allocation documents, including issue #32.
- Changing the Terraform provider implementation or provider input validation itself.
- Changing allocation placement, policy, cooldown, retry, storage, or pool lifecycle behavior.
- Adding a general-purpose public validation API.
- Changing pool-creation CIDR canonicalization behavior.

## Assumptions *(mandatory; may be empty)*

- **ASM-1**: A zero-value allocation specification is invalid and an allocation mode must be explicit. A new explicit mode or explicit CIDR must preserve a deliberate way to request the whole address space without making the zero value valid. This replaces the BASE-0003 baseline that treated a zero prefix length as an omitted-selector `/0` request.
- **ASM-2**: Host-bit CIDRs are rejected before normalization. `Allocate` and CLI entry points return `ErrInvalidCIDR` and name the masked network, for example `10.0.5.0/24`. This replaces the BASE-0003 behavior that considered masked and unmasked explicit CIDRs equivalent.
- **ASM-3**: The CLI uses the library allocation validation rather than maintaining a separate permissive path, then translates the library error into a failing command diagnostic.
- **ASM-4**: The breaking change is documented in `CHANGELOG.md` and release guidance identifies the caller and provider migration: update callers that depended on masking or zero-value allocation behavior.
- **ASM-5**: Stored-document behavior remains outside this change, so document reads continue existing behavior while the API-boundary validation is implemented only for caller-supplied allocation requests.

## Open questions *(blockers only, at most 3)*

- None.
