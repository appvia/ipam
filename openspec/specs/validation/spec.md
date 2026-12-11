# Input validation

## Purpose

Input validation checks pool identifiers, CIDRs, allocation identities, allocation requests and caller metadata before the library or CLI changes stored state. Pool CIDRs are canonicalized on creation, while allocation requests must already be canonical and must select an explicit allocation mode. Stored allocation records are checked for consistency with their pool when they are read.

| Input | Accepted when | Otherwise |
| --- | --- | --- |
| Pool ID | it matches `^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$` | `ErrInvalidArgument` |
| Allocation ID | a canonical lowercase hyphenated UUID, or a reserved carve-out ID | `ErrInvalidArgument` |
| Pool CIDRs | valid, non-empty, one address family, not overlapping; host bits are cleared on create | `ErrInvalidCIDR` for an invalid prefix |
| Allocation request | it selects exactly one of a prefix length or an explicit range | `ErrInvalidArgument` |
| Explicit allocation range | it has no host bits | `ErrInvalidCIDR`, naming the masked network |
| Description and labels | within the metadata limits | `ErrInvalidArgument` |

## Requirements

### Requirement: Pool identifier format [VALIDATION-R001]

The library SHALL accept a pool identifier only when it matches `^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$` and SHALL reject any other identifier with an error matching `ErrInvalidArgument`.

#### Scenario: Pool identifier grammar [VALIDATION-R001.S1]

- **GIVEN** a proposed pool identifier
- **WHEN** a caller passes it to `CreatePool`
- **THEN** the identifier is accepted only when it is 1 to 63 ASCII characters, starts and ends with a lowercase letter or digit, and contains only lowercase letters, digits or hyphens between them
- **AND** any other identifier fails with an error matching `ErrInvalidArgument`

### Requirement: Allocation identities [VALIDATION-R002]

The library SHALL generate lowercase UUIDv7 allocation identifiers and SHALL accept as an allocation identity only a canonical lowercase hyphenated UUID or a well-formed reserved carve-out identifier, rejecting any other identifier with an error matching `ErrInvalidArgument`.

#### Scenario: Generated identifier [VALIDATION-R002.S1]

- **GIVEN** a caller needs an allocation identifier
- **WHEN** the caller invokes `NewAllocationID()`
- **THEN** the result is a lowercase UUID of version 7 that allocation identity validation accepts

#### Scenario: Any canonical UUID version accepted [VALIDATION-R002.S2]

- **GIVEN** an allocation identifier that is a valid UUID in canonical lowercase hyphenated form, including a UUID whose version is not 7
- **WHEN** a caller supplies the identifier to `GetAllocation`
- **THEN** the identifier is accepted without requiring UUID version 7

#### Scenario: Reserved carve-out identifier accepted [VALIDATION-R002.S3]

- **GIVEN** a stored carve-out identifier of the form `pool:<child>:<incarnation>`, where the child is a valid pool identifier and the incarnation is exactly 32 lowercase hexadecimal characters
- **WHEN** a caller supplies the identifier to `GetAllocation` or `Release`, or reads the stored carve-out through `ListAllocations`
- **THEN** identity validation accepts the reserved identifier

#### Scenario: Names and uppercase UUIDs rejected [VALIDATION-R002.S4]

- **GIVEN** an allocation identifier that is an arbitrary name rather than a UUID, or an uppercase rendering of a UUID containing letters
- **WHEN** a caller supplies the identifier to `GetAllocation`
- **THEN** the call fails with an error matching `ErrInvalidArgument`

#### Scenario: Malformed carve-out identifier rejected [VALIDATION-R002.S5]

- **GIVEN** a carve-out identifier missing its incarnation, containing an invalid child identifier, or containing a short, long, uppercase or non-hexadecimal incarnation
- **WHEN** a caller supplies the identifier to `GetAllocation`
- **THEN** the call fails with an error matching `ErrInvalidArgument`

#### Scenario: Non-canonical UUID spellings rejected [VALIDATION-R002.S6]

- **GIVEN** an allocation identifier using a compact, braced or URN UUID spelling, or a reserved `pool:` identifier with more than three colon-separated components
- **WHEN** a caller supplies the identifier to `GetAllocation`
- **THEN** the call fails with an error matching `ErrInvalidArgument`

### Requirement: Pool prefix canonicalization [VALIDATION-R003]

The library SHALL canonicalize each prefix supplied to `CreatePool` by clearing host bits and converting IPv4-mapped IPv6 prefixes to IPv4, and SHALL reject an invalid prefix with an error matching `ErrInvalidCIDR`.

#### Scenario: IPv4 host bits masked on pool creation [VALIDATION-R003.S1]

- **GIVEN** an IPv4 CIDR containing host bits, such as `10.0.0.5/16`
- **WHEN** a caller supplies the prefix to `CreatePool`
- **THEN** the pool holds the corresponding network prefix, such as `10.0.0.0/16`

#### Scenario: IPv4-mapped prefix converted [VALIDATION-R003.S2]

- **GIVEN** an IPv4-mapped IPv6 CIDR whose prefix length is at least 96
- **WHEN** a caller supplies the prefix to `CreatePool`
- **THEN** it becomes an IPv4 CIDR with the prefix length reduced by 96 and host bits cleared, so `::ffff:10.0.0.0/104` becomes `10.0.0.0/8`

#### Scenario: Boundary prefix lengths accepted [VALIDATION-R003.S3]

- **GIVEN** an IPv4 `/0` CIDR or an IPv6 `/128` CIDR
- **WHEN** a caller supplies the prefix to `CreatePool`
- **THEN** the prefix is accepted, with IPv4 host bits cleared for `/0` and the full IPv6 host address kept for `/128`

#### Scenario: Invalid prefix rejected [VALIDATION-R003.S4]

- **GIVEN** an invalid prefix value, including an out-of-range prefix length
- **WHEN** a caller supplies it to `CreatePool`
- **THEN** the call fails with an error matching `ErrInvalidCIDR`

#### Scenario: Short IPv4-mapped prefix rejected [VALIDATION-R003.S5]

- **GIVEN** an IPv4-mapped IPv6 CIDR with a prefix length shorter than 96
- **WHEN** a caller supplies it to `CreatePool`
- **THEN** the call fails with an error matching `ErrInvalidCIDR`

### Requirement: Pool CIDR set [VALIDATION-R004]

The library SHALL require the CIDRs supplied to `CreatePool` to be a non-empty, single-family set of non-overlapping prefixes, returned masked and sorted by network address with the pool family set to `4` or `6`.

#### Scenario: IPv4 prefixes sorted and masked [VALIDATION-R004.S1]

- **GIVEN** a valid pool identifier and disjoint IPv4 CIDRs supplied out of order or with host bits
- **WHEN** a caller creates the pool through `CreatePool`
- **THEN** the returned pool has masked CIDRs in ascending network-address order and family `4`

#### Scenario: IPv6 prefixes sorted and masked [VALIDATION-R004.S2]

- **GIVEN** an otherwise valid pool specification containing only disjoint IPv6 CIDRs
- **WHEN** a caller supplies it to `CreatePool`
- **THEN** the CIDRs are accepted, masked and sorted, and the returned pool has family `6`

#### Scenario: Adjacent prefixes kept separate [VALIDATION-R004.S3]

- **GIVEN** adjacent but non-overlapping prefixes, such as `10.0.0.0/25` and `10.0.0.128/25`
- **WHEN** a caller supplies them to `CreatePool`
- **THEN** both prefixes are accepted and kept as separate entries

#### Scenario: Empty pool rejected [VALIDATION-R004.S4]

- **GIVEN** a pool with no CIDRs
- **WHEN** a caller supplies it to `CreatePool`
- **THEN** the call fails with an error matching `ErrInvalidCIDR`

#### Scenario: Mixed families rejected [VALIDATION-R004.S5]

- **GIVEN** a pool containing both IPv4 and IPv6 CIDRs
- **WHEN** a caller supplies the CIDRs to `CreatePool`
- **THEN** the call fails with an error matching `ErrInvalidCIDR`

#### Scenario: Overlapping or duplicate CIDRs rejected [VALIDATION-R004.S6]

- **GIVEN** a pool containing overlapping or duplicate CIDRs
- **WHEN** a caller supplies the CIDRs to `CreatePool`
- **THEN** the call fails with an error matching `ErrInvalidCIDR`

### Requirement: Pool labels isolation [VALIDATION-R005]

The library SHALL return a created pool with its own non-nil labels map that shares no storage with the caller's map.

#### Scenario: Nil labels become an empty map [VALIDATION-R005.S1]

- **GIVEN** a valid new pool specification whose labels are `nil`
- **WHEN** a caller successfully creates the pool through `CreatePool`
- **THEN** the returned pool has a non-nil empty labels map

#### Scenario: Labels maps are independent [VALIDATION-R005.S2]

- **GIVEN** a valid new pool specification with a supplied labels map
- **WHEN** a caller successfully creates the pool through `CreatePool` and then changes either the supplied map or the returned pool's labels map
- **THEN** the other map keeps its entries unchanged

### Requirement: Metadata write limits [VALIDATION-R006]

The library SHALL reject caller-written descriptions and labels that exceed the metadata limits with an error matching `ErrInvalidArgument` before changing stored state.

#### Scenario: Description limits [VALIDATION-R006.S1]

- **GIVEN** caller-supplied pool or allocation metadata
- **WHEN** its description is validated
- **THEN** it is accepted only when it is valid UTF-8, at most 1024 bytes, and contains no Unicode control characters except tab and newline
- **AND** otherwise the operation fails with an error matching `ErrInvalidArgument`

#### Scenario: Label limits [VALIDATION-R006.S2]

- **GIVEN** caller-supplied labels
- **WHEN** the labels are validated
- **THEN** they are accepted only when there are at most 64 entries, each key is non-empty, at most 63 bytes and matches `^[A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9])?$`, and each value, including an empty value, has at most 63 Unicode runes
- **AND** otherwise the operation fails with an error matching `ErrInvalidArgument`

#### Scenario: Invalid metadata changes nothing [VALIDATION-R006.S3]

- **GIVEN** a caller supplies metadata that breaks the description or label limits to `CreatePool`, `UpdatePoolMetadata`, `Allocate` or `UpdateAllocationMetadata`, including an `Allocate` that replays an existing allocation ID
- **WHEN** the operation runs
- **THEN** it fails before changing stored state

### Requirement: Stored allocation record consistency [VALIDATION-R007]

The library SHALL reject allocation records read through `ListAllocations(ctx, poolID)` that fall outside the pool, overlap each other or do not match their recorded request.

#### Scenario: Consistent records accepted [VALIDATION-R007.S1]

- **GIVEN** a valid pool document and a consistent allocation-state document containing a canonical in-pool allocation whose recorded next-prefix request matches its CIDR
- **WHEN** a caller reads the records through `ListAllocations(ctx, poolID)`
- **THEN** record validation succeeds

#### Scenario: Allocation outside the pool [VALIDATION-R007.S3]

- **GIVEN** a stored canonical allocation CIDR in a different address family from its pool, or not wholly contained in any one pool CIDR
- **WHEN** a caller reads the records through `ListAllocations(ctx, poolID)`
- **THEN** the call fails with an error matching `ErrInvalidCIDR`

#### Scenario: Overlapping allocations [VALIDATION-R007.S4]

- **GIVEN** individually valid stored allocation records with overlapping CIDRs
- **WHEN** a caller reads the records through `ListAllocations(ctx, poolID)`
- **THEN** the call fails with an error matching `ErrInvalidCIDR`

#### Scenario: Next-prefix request length mismatch [VALIDATION-R007.S5]

- **GIVEN** a stored next-prefix request that passes document-boundary checks but has a prefix length different from its allocated CIDR
- **WHEN** a caller reads the records through `ListAllocations(ctx, poolID)`
- **THEN** the call fails with an error matching `ErrInvalidArgument`

#### Scenario: Explicit request CIDR mismatch [VALIDATION-R007.S6]

- **GIVEN** a stored explicit request that passes document-boundary checks
- **WHEN** a caller reads the records through `ListAllocations(ctx, poolID)`
- **THEN** a request CIDR different from the allocated CIDR fails with an error matching `ErrInvalidCIDR`
- **AND** a request CIDR equal to the allocated CIDR passes the request check

#### Scenario: Allocation-request checks not applied to stored documents [VALIDATION-R007.S7]

- **GIVEN** a stored pool or allocation document containing a non-canonical range or an omitted-mode request representation
- **WHEN** that document is read
- **THEN** the allocation-request host-bit and allocation-mode checks are not applied, and the document is accepted, normalized or rejected only under the stored-document rules

### Requirement: Allocation requests with host bits rejected [VALIDATION-R008]

The library SHALL reject an explicit allocation range containing host bits with an error matching `ErrInvalidCIDR` that names exactly one corresponding masked network, without normalizing the range or creating an allocation.

#### Scenario: IPv4 range with host bits [VALIDATION-R008.S1]

- **GIVEN** a usable pool and an otherwise valid request with exactly one explicit-selector IPv4 range containing host bits
- **WHEN** a caller submits the request for allocation
- **THEN** it fails with `ErrInvalidCIDR`, the error names the corresponding masked network, and no allocation is created

#### Scenario: IPv6 range with host bits [VALIDATION-R008.S2]

- **GIVEN** a usable pool and an otherwise valid request with exactly one explicit-selector IPv6 range containing host bits
- **WHEN** a caller submits the request for allocation
- **THEN** it fails with `ErrInvalidCIDR`, the error names the corresponding masked network, and no allocation is created

#### Scenario: IPv4-mapped range with host bits [VALIDATION-R008.S3]

- **GIVEN** an otherwise valid request whose single explicit IPv4-mapped IPv6 range contains host bits after conversion
- **WHEN** a caller submits it
- **THEN** it fails with `ErrInvalidCIDR`
- **AND** the error suggests the unmapped canonical IPv4 masked network, with the prefix length reduced by 96, and no allocation is created

#### Scenario: Each request corrected independently [VALIDATION-R008.S4]

- **GIVEN** an IPv4 range with host bits and an IPv6 range with host bits
- **WHEN** either range is submitted in the same request stream
- **THEN** each request is rejected independently with its own masked-network suggestion

#### Scenario: Host bits rejected before idempotent replay [VALIDATION-R008.S5]

- **GIVEN** an existing allocation created with a caller-supplied allocation identity
- **WHEN** a caller repeats that identity with a range containing host bits
- **THEN** the invalid range is rejected before idempotency can return or conflict with the existing allocation, and the existing allocation remains unchanged

### Requirement: Explicit allocation mode required [VALIDATION-R009]

The library SHALL reject an allocation request that selects neither a next-available size nor an explicit range with an error matching `ErrInvalidArgument`, SHALL check selector shape before CIDR validity, and SHALL treat an explicitly selected full-width range as a selected mode.

#### Scenario: Omitted mode rejected [VALIDATION-R009.S1]

- **GIVEN** a usable pool and an allocation specification with neither a next-available size nor an explicit range selected
- **WHEN** the caller submits it
- **THEN** the request fails with `ErrInvalidArgument`, identifies that an allocation mode is required, and no allocation is created

#### Scenario: Both modes rejected before CIDR checks [VALIDATION-R009.S2]

- **GIVEN** an explicit range, canonical or containing host bits, and a next-available size selected together
- **WHEN** the request is submitted through a supported allocation entry point
- **THEN** selector-shape validation runs before CIDR validation, so the request is rejected as defined in `ALLOCATIONS-R003.S1` for a direct call and in `CLI-R003.S4` for a CLI call
- **AND** no allocation or CIDR-correction result is produced

#### Scenario: Explicit full-width range is a selected mode [VALIDATION-R009.S3]

- **GIVEN** an allocation specification that explicitly selects a whole-family range
- **WHEN** the caller submits it
- **THEN** the request is not rejected as an omitted allocation mode
- **AND** it succeeds or fails under the explicit-range rules defined in `ALLOCATIONS-R002`

### Requirement: Rejected requests leave state unchanged [VALIDATION-R011]

The library SHALL leave a pool's allocation and release state unchanged when it rejects an allocation request for host bits or a missing allocation mode.

#### Scenario: State identical after rejection [VALIDATION-R011.S1]

- **GIVEN** a rejected host-bit or missing-mode allocation request
- **WHEN** the caller inspects the pool immediately after the failure
- **THEN** its allocation count, allocated ranges and release state are identical to their state before the request
