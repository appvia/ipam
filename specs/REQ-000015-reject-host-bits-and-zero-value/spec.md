# Feature Specification: Reject ambiguous allocation requests

**Requirement**: REQ-000015 (appvia/ipam#15)
**Spec path**: `specs/REQ-000015-reject-host-bits-and-zero-value/spec.md`
**Created**: 2026-12-08
**Status**: Draft
**Input**: Approved brief `specs/REQ-000015-reject-host-bits-and-zero-value/brief.md` and `clarifications.md`

## User journeys *(mandatory)*

### Journey 1 - Reject an unintended network request (Priority: P1)

A caller asks to allocate a range whose address includes host bits. The request fails without reserving space, identifies `ErrInvalidCIDR`, and names the masked network the caller could submit deliberately.

**Why this priority**: Silent correction can allocate a different range than the caller intended.

### Journey 2 - Require a deliberate allocation mode (Priority: P1)

A caller submits an allocation request without selecting either a next-available range of a specified size or an explicit range. The request fails as an invalid argument without reserving space, while a deliberate request for the full address width remains available.

**Why this priority**: Treating an omitted mode as a whole-address-space request is especially costly and difficult to notice.

### Journey 3 - Correct an invalid command (Priority: P2)

A command-line operator submits either a range with host bits or an allocation request with no mode. The command fails, gives the same actionable diagnosis as the library caller, and leaves the pool's allocation state unchanged.

**Why this priority**: Operators need to detect and correct input mistakes through the product's interactive interface, not only through a caller integration.

### Journey 4 - Migrate dependent callers safely (Priority: P2)

A maintainer preparing the provider-compatible release reviews migration guidance describing the two rejected patterns, the need to submit canonical ranges, and the need to make the allocation mode explicit.

**Why this priority**: This is a breaking change for callers that relied on silent masking or omitted-selector behavior.

## Functional requirements

- **FR-1**: Allocation requests containing host bits must be rejected rather than changed to the corresponding network range.
- **FR-2**: A rejected host-bit request must identify the applicable `ErrInvalidCIDR` category and name the exact masked network as a correction.
- **FR-3**: Allocation requests must explicitly select either a next-available range size or an exact range; an omitted mode is invalid.
- **FR-4**: A deliberate full-width request must remain representable through an explicit selector.
- **FR-5**: Library and command-line allocation entry points must apply the same input rejection and diagnostic behavior.
- **FR-6**: Rejected allocation requests must leave allocation and release state unchanged.
- **FR-7**: Existing behavior for reading stored documents and creating pools remains unchanged.
- **FR-8**: Release migration guidance must describe the new rejection behavior and the required caller actions.

## Acceptance criteria *(mandatory)*

- **AC-1**: **Given** a usable pool and an IPv4 range containing host bits, **When** a caller submits that range for allocation, **Then** the request fails with `ErrInvalidCIDR`, the error names the corresponding masked network, and no allocation is created.
- **AC-2**: **Given** a usable pool and an IPv6 range containing host bits, **When** a caller submits that range for allocation, **Then** the request fails with `ErrInvalidCIDR`, the error names the corresponding masked network, and no allocation is created.
- **AC-3**: **Given** a usable pool and an allocation specification with neither a selected next-available size nor an explicit range, **When** the caller submits it, **Then** the request fails with `ErrInvalidArgument`, identifies that an allocation mode is required, and no allocation is created.
- **AC-4**: **Given** an allocation specification that selects a next-available range by a valid nonzero size, **When** the caller submits it to a pool with matching space, **Then** the allocation follows the existing placement and policy rules without requiring a change to the request.
- **AC-5**: **Given** an allocation specification that selects an explicit canonical range, **When** the caller submits it to a pool where that range is available, **Then** the allocation follows the existing explicit-range rules and records the requested canonical range.
- **AC-6**: **Given** an available whole-family range, **When** a caller deliberately requests that full-width range using an explicit selector, **Then** the request remains representable and is evaluated by the existing pool, containment, and availability rules.
- **AC-7**: **Given** an allocation request already associated with a caller-supplied allocation identity, **When** a caller repeats that identity with a range containing host bits, **Then** the invalid range is rejected before idempotency can return or conflict with the existing allocation, and the existing allocation remains unchanged.
- **AC-8**: **Given** a range containing host bits, **When** any supported allocation entry point receives it, **Then** each entry point reports the same public error category and masked-network correction, without one path silently accepting or normalizing the range.
- **AC-9**: **Given** an allocation request with no selected mode, **When** any supported allocation entry point receives it, **Then** each entry point reports the same invalid-argument diagnosis and creates no allocation.
- **AC-10**: **Given** a command-line allocation command and a range containing host bits, **When** the operator runs the command, **Then** it exits unsuccessfully, writes an actionable diagnostic naming the masked network, and emits no successful allocation result.
- **AC-11**: **Given** a command-line allocation command with neither allocation mode selected, **When** the operator runs the command, **Then** it exits unsuccessfully, writes a diagnostic that identifies the missing allocation mode, and emits no successful allocation result.
- **AC-12**: **Given** a rejected host-bit or mode-omission request, **When** the caller inspects the pool immediately after the failure, **Then** its allocation count, allocated ranges, and release state are identical to their state before the request.
- **AC-13**: **Given** a stored pool or allocation document containing a historically accepted non-canonical range or omitted-mode representation, **When** that document is read under the existing document rules, **Then** this requirement does not change whether the document is accepted, normalized, or rejected.
- **AC-14**: **Given** a caller creating a pool with a CIDR containing host bits, **When** pool creation runs, **Then** the existing pool-creation canonicalization behavior remains unchanged.
- **AC-15**: **Given** the release prepared for this behavior, **When** a maintainer reviews the release documentation, **Then** it states that host-bit allocation requests and omitted allocation modes now fail, identifies canonical-range submission and explicit mode selection as migration actions, and warns callers and the dependent provider release process of the breaking change.

### Edge cases

- **AC-16**: **Given** an IPv4 range whose address has host bits and an IPv6 range whose address has host bits, **When** either range is submitted in the same request stream, **Then** each request is rejected independently with its own exact masked-network suggestion.
- **AC-17**: **Given** an explicit canonical range and a next-available size selected together, **When** the caller submits the allocation request, **Then** the request remains invalid because the selectors are mutually exclusive and no allocation is created.
- **AC-18**: **Given** a full-width range that lies outside or conflicts with the pool under existing rules, **When** a caller deliberately selects that range, **Then** the request is evaluated by and fails under the existing containment or availability rules rather than being treated as an omitted mode.

## Non-functional requirements *(mandatory)*

- **NFR-1**: Rejected host-bit and omitted-mode requests cause 0 allocation-state changes per request.
- **NFR-2**: Each host-bit rejection names exactly 1 corresponding masked network, sufficient for the caller to resubmit without guessing the correction.
- **NFR-3**: Library and command-line handling provide 100% agreement on the public error category for the same invalid request kind.
- **NFR-4**: The breaking behavior is accompanied by 1 release migration note before the provider-compatible release is declared ready.

## Key entities *(include if the feature involves data)*

- **Allocation request**: Caller-supplied intent to reserve address space, including an optional identity, a selected allocation mode, and optional descriptive metadata.
- **Next-available request**: An explicit mode that asks for an available range of a stated size.
- **Explicit-range request**: A mode that asks for one exact, canonical network range.
- **Corrected range**: The network-address form of a submitted range after host bits are removed; it is suggested for a deliberate retry but is never applied automatically to the original request.
- **Allocation state**: The current set of reserved ranges and associated release records for a pool.

## Out of scope *(mandatory)*

- Changing how already-stored pool or allocation documents are read, normalized, or rejected, including the separate stored-document requirement.
- Changing the Terraform provider implementation or its input validation.
- Changing allocation placement, policy, cooldown, retry, storage, or pool lifecycle behavior except to reject ambiguous input before those behaviors run.
- Adding a general-purpose public validation operation.
- Changing pool-creation CIDR canonicalization.
- Selecting a release version number or release date.

## Assumptions *(mandatory; may be empty)*

- **ASM-1**: A zero-value allocation specification is invalid and an allocation mode must be explicit. A deliberate whole-address-space request remains available through an explicit selector; this replaces the baseline interpretation of an omitted mode as a next-available full-width request.
- **ASM-2**: Caller-supplied ranges containing host bits are rejected before normalization. The allocation operation and command-line entry point identify the error as `ErrInvalidCIDR` and name the masked network, replacing baseline equivalence between masked and unmasked explicit requests.
- **ASM-3**: The command-line allocation path applies the same validation as direct callers and translates that result into an unsuccessful command with an actionable diagnostic.
- **ASM-4**: Release guidance records the caller migration and the dependency on a provider-compatible release.
- **ASM-5**: Validation applies only to caller-supplied allocation requests; stored-document and pool-creation behavior remains unchanged.

## Open questions *(blockers only, at most 3; empty before G2)*

- None.
