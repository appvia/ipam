# Input validation

## Purpose

Input validation checks pool identifiers, CIDRs, allocation identities, allocation requests and caller metadata before the library or CLI changes stored state. Pool CIDRs are canonicalized on creation, while allocation requests must already be canonical and must select an explicit allocation mode. Stored allocation records are checked for consistency with their pool when they are read.

## Requirements

### Requirement: VALIDATION-R001 Pool identifier format

The library SHALL accept a pool identifier only when it matches `^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$` and SHALL reject any other identifier with an error matching `ErrInvalidArgument`.

#### Scenario: VALIDATION-R001.S1 Pool identifier grammar

- **GIVEN** a proposed pool identifier
- **WHEN** a caller passes it to `CreatePool`
- **THEN** the identifier is accepted only when it is 1 to 63 ASCII characters, starts and ends with a lowercase letter or digit, and contains only lowercase letters, digits or hyphens between them
- **AND** any other identifier fails with an error matching `ErrInvalidArgument`

### Requirement: VALIDATION-R002 Allocation identities

The library SHALL generate lowercase UUIDv7 allocation identifiers and SHALL accept as an allocation identity only a canonical lowercase hyphenated UUID or a well-formed reserved carve-out identifier, rejecting any other identifier with an error matching `ErrInvalidArgument`.

#### Scenario: VALIDATION-R002.S1 Generated identifier

- **GIVEN** a caller needs an allocation identifier
- **WHEN** the caller invokes `NewAllocationID()`
- **THEN** the result is a lowercase UUID of version 7 that allocation identity validation accepts

#### Scenario: VALIDATION-R002.S2 Any canonical UUID version accepted

- **GIVEN** an allocation identifier that is a valid UUID in canonical lowercase hyphenated form, including a UUID whose version is not 7
- **WHEN** a caller supplies the identifier to `GetAllocation`
- **THEN** the identifier is accepted without requiring UUID version 7

#### Scenario: VALIDATION-R002.S3 Reserved carve-out identifier accepted

- **GIVEN** a stored carve-out identifier of the form `pool:<child>:<incarnation>`, where the child is a valid pool identifier and the incarnation is exactly 32 lowercase hexadecimal characters
- **WHEN** a caller supplies the identifier to `GetAllocation` or `Release`, or reads the stored carve-out through `ListAllocations`
- **THEN** identity validation accepts the reserved identifier
- **AND** public `Allocate` and `UpdateAllocationMetadata` reject reserved identifiers with `ErrInvalidArgument`

#### Scenario: VALIDATION-R002.S4 Names and uppercase UUIDs rejected

- **GIVEN** an allocation identifier that is an arbitrary name rather than a UUID, or an uppercase rendering of a UUID containing letters
- **WHEN** a caller supplies the identifier to `GetAllocation`
- **THEN** the call fails with an error matching `ErrInvalidArgument`

#### Scenario: VALIDATION-R002.S5 Malformed carve-out identifier rejected

- **GIVEN** a carve-out identifier missing its incarnation, containing an invalid child identifier, or containing a short, long, uppercase or non-hexadecimal incarnation
- **WHEN** a caller supplies the identifier to `GetAllocation`
- **THEN** the call fails with an error matching `ErrInvalidArgument`

#### Scenario: VALIDATION-R002.S6 Non-canonical UUID spellings rejected

- **GIVEN** an allocation identifier using a compact, braced or URN UUID spelling, or a reserved `pool:` identifier with more than three colon-separated components
- **WHEN** a caller supplies the identifier to `GetAllocation`
- **THEN** the call fails with an error matching `ErrInvalidArgument`

### Requirement: VALIDATION-R003 Pool prefix canonicalization

The library SHALL canonicalize each prefix supplied to `CreatePool` by clearing host bits and converting IPv4-mapped IPv6 prefixes to IPv4, and SHALL reject an invalid prefix with an error matching `ErrInvalidCIDR`.

#### Scenario: VALIDATION-R003.S1 IPv4 host bits masked on pool creation

- **GIVEN** an IPv4 CIDR containing host bits, such as `10.0.0.5/16`
- **WHEN** a caller supplies the prefix to `CreatePool`
- **THEN** the pool holds the corresponding network prefix, such as `10.0.0.0/16`

#### Scenario: VALIDATION-R003.S2 IPv4-mapped prefix converted

- **GIVEN** an IPv4-mapped IPv6 CIDR whose prefix length is at least 96
- **WHEN** a caller supplies the prefix to `CreatePool`
- **THEN** it becomes an IPv4 CIDR with the prefix length reduced by 96 and host bits cleared, so `::ffff:10.0.0.0/104` becomes `10.0.0.0/8`

#### Scenario: VALIDATION-R003.S3 Boundary prefix lengths accepted

- **GIVEN** an IPv4 `/0` CIDR or an IPv6 `/128` CIDR
- **WHEN** a caller supplies the prefix to `CreatePool`
- **THEN** the prefix is accepted, with IPv4 host bits cleared for `/0` and the full IPv6 host address kept for `/128`

#### Scenario: VALIDATION-R003.S4 Invalid prefix rejected

- **GIVEN** an invalid prefix value, including an out-of-range prefix length
- **WHEN** a caller supplies it to `CreatePool`
- **THEN** the call fails with an error matching `ErrInvalidCIDR`

#### Scenario: VALIDATION-R003.S5 Short IPv4-mapped prefix rejected

- **GIVEN** an IPv4-mapped IPv6 CIDR with a prefix length shorter than 96
- **WHEN** a caller supplies it to `CreatePool`
- **THEN** the call fails with an error matching `ErrInvalidCIDR`

### Requirement: VALIDATION-R004 Pool CIDR set

The library SHALL require the CIDRs supplied to `CreatePool` to be a non-empty, single-family set of non-overlapping prefixes, returned masked and sorted by network address with the pool family set to `4` or `6`.

#### Scenario: VALIDATION-R004.S1 IPv4 prefixes sorted and masked

- **GIVEN** a valid pool identifier and disjoint IPv4 CIDRs supplied out of order or with host bits
- **WHEN** a caller creates the pool through `CreatePool`
- **THEN** the returned pool has masked CIDRs in ascending network-address order and family `4`

#### Scenario: VALIDATION-R004.S2 IPv6 prefixes sorted and masked

- **GIVEN** an otherwise valid pool specification containing only disjoint IPv6 CIDRs
- **WHEN** a caller supplies it to `CreatePool`
- **THEN** the CIDRs are accepted, masked and sorted, and the returned pool has family `6`

#### Scenario: VALIDATION-R004.S3 Adjacent prefixes kept separate

- **GIVEN** adjacent but non-overlapping prefixes, such as `10.0.0.0/25` and `10.0.0.128/25`
- **WHEN** a caller supplies them to `CreatePool`
- **THEN** both prefixes are accepted and kept as separate entries

#### Scenario: VALIDATION-R004.S4 Empty pool rejected

- **GIVEN** a pool with no CIDRs
- **WHEN** a caller supplies it to `CreatePool`
- **THEN** the call fails with an error matching `ErrInvalidCIDR`

#### Scenario: VALIDATION-R004.S5 Mixed families rejected

- **GIVEN** a pool containing both IPv4 and IPv6 CIDRs
- **WHEN** a caller supplies the CIDRs to `CreatePool`
- **THEN** the call fails with an error matching `ErrInvalidCIDR`

#### Scenario: VALIDATION-R004.S6 Overlapping or duplicate CIDRs rejected

- **GIVEN** a pool containing overlapping or duplicate CIDRs
- **WHEN** a caller supplies the CIDRs to `CreatePool`
- **THEN** the call fails with an error matching `ErrInvalidCIDR`

### Requirement: VALIDATION-R005 Pool labels isolation

The library SHALL return a created pool with its own non-nil labels map that shares no storage with the caller's map.

#### Scenario: VALIDATION-R005.S1 Nil labels become an empty map

- **GIVEN** a valid new pool specification whose labels are `nil`
- **WHEN** a caller successfully creates the pool through `CreatePool`
- **THEN** the returned pool has a non-nil empty labels map

#### Scenario: VALIDATION-R005.S2 Labels maps are independent

- **GIVEN** a valid new pool specification with a supplied labels map
- **WHEN** a caller successfully creates the pool through `CreatePool` and then changes either the supplied map or the returned pool's labels map
- **THEN** the other map keeps its entries unchanged

### Requirement: VALIDATION-R006 Metadata write limits

The library SHALL reject caller-written descriptions and labels that exceed the metadata limits with an error matching `ErrInvalidArgument` before changing stored state, while leaving stored metadata readable unchanged.

#### Scenario: VALIDATION-R006.S1 Description limits

- **GIVEN** caller-supplied pool or allocation metadata
- **WHEN** its description is validated
- **THEN** it is accepted only when it is valid UTF-8, at most 1024 bytes, and contains no Unicode control characters except tab and newline
- **AND** otherwise the operation fails with an error matching `ErrInvalidArgument`

#### Scenario: VALIDATION-R006.S2 Label limits

- **GIVEN** caller-supplied labels
- **WHEN** the labels are validated
- **THEN** they are accepted only when there are at most 64 entries, each key is non-empty, at most 63 bytes and matches `^[A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9])?$`, and each value, including an empty value, has at most 63 Unicode runes
- **AND** otherwise the operation fails with an error matching `ErrInvalidArgument`

#### Scenario: VALIDATION-R006.S3 Invalid metadata changes nothing

- **GIVEN** a caller supplies metadata that breaks the description or label limits to `CreatePool`, `UpdatePoolMetadata`, `Allocate` or `UpdateAllocationMetadata`, including an `Allocate` that replays an existing allocation ID
- **WHEN** the operation runs
- **THEN** it fails before changing stored state

#### Scenario: VALIDATION-R006.S4 Stored metadata stays readable

- **GIVEN** a stored pool or allocation document contains metadata outside the description or label limits
- **WHEN** a caller reads that record
- **THEN** it remains readable and the stored description and labels are returned unchanged

### Requirement: VALIDATION-R007 Stored allocation record consistency

The library SHALL reject allocation records read through `ListAllocations(ctx, poolID)` that name another pool, fall outside the pool, overlap each other or do not match their recorded request.

#### Scenario: VALIDATION-R007.S1 Consistent records accepted

- **GIVEN** a valid pool document and a consistent allocation-state document containing a canonical in-pool allocation whose recorded next-prefix request matches its CIDR
- **WHEN** a caller reads the records through `ListAllocations(ctx, poolID)`
- **THEN** record validation succeeds

#### Scenario: VALIDATION-R007.S2 Pool identifier mismatch

- **GIVEN** an otherwise valid allocation-state document that names a pool different from the pool being read
- **WHEN** a caller reads it through `ListAllocations(ctx, poolID)`
- **THEN** the call fails with an error matching `ErrInvalidArgument`

#### Scenario: VALIDATION-R007.S3 Allocation outside the pool

- **GIVEN** a stored canonical allocation CIDR in a different address family from its pool, or not wholly contained in any one pool CIDR
- **WHEN** a caller reads the records through `ListAllocations(ctx, poolID)`
- **THEN** the call fails with an error matching `ErrInvalidCIDR`

#### Scenario: VALIDATION-R007.S4 Overlapping allocations

- **GIVEN** individually valid stored allocation records with overlapping CIDRs
- **WHEN** a caller reads the records through `ListAllocations(ctx, poolID)`
- **THEN** the call fails with an error matching `ErrInvalidCIDR`

#### Scenario: VALIDATION-R007.S5 Next-prefix request length mismatch

- **GIVEN** a stored next-prefix request that passes document-boundary checks but has a prefix length different from its allocated CIDR
- **WHEN** a caller reads the records through `ListAllocations(ctx, poolID)`
- **THEN** the call fails with an error matching `ErrInvalidArgument`

#### Scenario: VALIDATION-R007.S6 Explicit request CIDR mismatch

- **GIVEN** a stored explicit request that passes document-boundary checks
- **WHEN** a caller reads the records through `ListAllocations(ctx, poolID)`
- **THEN** a request CIDR different from the allocated CIDR fails with an error matching `ErrInvalidCIDR`
- **AND** a request CIDR equal to the allocated CIDR passes the request check

#### Scenario: VALIDATION-R007.S7 Allocation-request checks not applied to stored documents

- **GIVEN** a stored pool or allocation document containing a non-canonical range or an omitted-mode request representation
- **WHEN** that document is read
- **THEN** the allocation-request host-bit and allocation-mode checks are not applied, and the document is accepted, normalized or rejected only under the stored-document rules

### Requirement: VALIDATION-R008 Allocation requests with host bits rejected

The library SHALL reject an explicit allocation range containing host bits with an error matching `ErrInvalidCIDR` that names exactly one corresponding masked network, without normalizing the range or creating an allocation.

#### Scenario: VALIDATION-R008.S1 IPv4 range with host bits

- **GIVEN** a usable pool and an otherwise valid request with exactly one explicit-selector IPv4 range containing host bits
- **WHEN** a caller submits the request for allocation
- **THEN** it fails with `ErrInvalidCIDR`, the error names the corresponding masked network, and no allocation is created

#### Scenario: VALIDATION-R008.S2 IPv6 range with host bits

- **GIVEN** a usable pool and an otherwise valid request with exactly one explicit-selector IPv6 range containing host bits
- **WHEN** a caller submits the request for allocation
- **THEN** it fails with `ErrInvalidCIDR`, the error names the corresponding masked network, and no allocation is created

#### Scenario: VALIDATION-R008.S3 IPv4-mapped range with host bits

- **GIVEN** an otherwise valid request whose single explicit IPv4-mapped IPv6 range contains host bits after conversion
- **WHEN** it is submitted by a direct caller or through the CLI
- **THEN** the direct caller receives `ErrInvalidCIDR` and the command exits with status `2`
- **AND** both diagnoses suggest the unmapped canonical IPv4 masked network, with the prefix length reduced by 96, and no allocation is created

#### Scenario: VALIDATION-R008.S4 Each request corrected independently

- **GIVEN** an IPv4 range with host bits and an IPv6 range with host bits
- **WHEN** either range is submitted in the same request stream
- **THEN** each request is rejected independently with its own masked-network suggestion

#### Scenario: VALIDATION-R008.S5 Host bits rejected before idempotent replay

- **GIVEN** an existing allocation created with a caller-supplied allocation identity
- **WHEN** a caller repeats that identity with a range containing host bits
- **THEN** the invalid range is rejected before idempotency can return or conflict with the existing allocation, and the existing allocation remains unchanged

### Requirement: VALIDATION-R009 Explicit allocation mode required

The library SHALL reject an allocation request that does not select exactly one of a next-available size or an explicit range with an error matching `ErrInvalidArgument`, checking selector shape before CIDR validity.

#### Scenario: VALIDATION-R009.S1 Omitted mode rejected

- **GIVEN** a usable pool and an allocation specification with neither a next-available size nor an explicit range selected
- **WHEN** the caller submits it
- **THEN** the request fails with `ErrInvalidArgument`, identifies that an allocation mode is required, and no allocation is created

#### Scenario: VALIDATION-R009.S2 Both modes rejected before CIDR checks

- **GIVEN** an explicit range, canonical or containing host bits, and a next-available size selected together
- **WHEN** the request is submitted through a supported allocation entry point
- **THEN** selector-shape validation runs before CIDR validation, so a direct call fails with `ErrInvalidArgument` and a CLI call exits with status `2`
- **AND** no allocation or CIDR-correction result is produced

### Requirement: VALIDATION-R010 CLI and library agree on rejected requests

The CLI SHALL reject the allocation requests the library rejects for host bits or a missing allocation mode with exit status `2` and a diagnostic naming the same masked-network correction or the missing allocation mode, emitting no successful allocation result.

#### Scenario: VALIDATION-R010.S1 Host-bit outcome parity

- **GIVEN** an otherwise valid allocation request with exactly one explicit selector whose range contains host bits
- **WHEN** a supported allocation entry point receives it
- **THEN** a direct caller receives an error matching `ErrInvalidCIDR` and a CLI invocation exits with status `2`
- **AND** both diagnoses name the same masked-network correction without accepting or normalizing the range

#### Scenario: VALIDATION-R010.S2 Missing-mode outcome parity

- **GIVEN** an allocation request with no selected mode
- **WHEN** a supported allocation entry point receives it
- **THEN** a direct caller receives an error matching `ErrInvalidArgument` and a CLI invocation exits with status `2`
- **AND** both diagnoses identify the missing allocation mode and neither entry point creates an allocation

#### Scenario: VALIDATION-R010.S3 CLI host-bit diagnostic

- **GIVEN** an otherwise valid CLI allocation command with exactly one explicit CIDR selector whose range contains host bits
- **WHEN** the operator runs the command
- **THEN** it exits with status `2`, writes an actionable diagnostic naming the masked network, and emits no successful allocation result

#### Scenario: VALIDATION-R010.S4 CLI missing-mode diagnostic

- **GIVEN** a CLI allocation command with neither allocation mode selected
- **WHEN** the operator runs the command
- **THEN** it exits with status `2`, writes a diagnostic that identifies the missing allocation mode, and emits no successful allocation result

### Requirement: VALIDATION-R011 Rejected requests leave state unchanged

The library SHALL leave a pool's allocation and release state unchanged when it rejects an allocation request for host bits or a missing allocation mode.

#### Scenario: VALIDATION-R011.S1 State identical after rejection

- **GIVEN** a rejected host-bit or missing-mode allocation request
- **WHEN** the caller inspects the pool immediately after the failure
- **THEN** its allocation count, allocated ranges and release state are identical to their state before the request

### Requirement: VALIDATION-R012 Explicit valid requests evaluated normally

The library SHALL evaluate allocation requests that explicitly select a valid next-available size or a canonical range, including a full-width range, under the placement, policy, containment, availability and idempotency rules.

#### Scenario: VALIDATION-R012.S1 Next-available size

- **GIVEN** an allocation specification that selects a next-available range by a valid nonzero size
- **WHEN** the caller submits it to a pool with matching space
- **THEN** the allocation follows the placement and policy rules

#### Scenario: VALIDATION-R012.S2 Explicit canonical range

- **GIVEN** an allocation specification that selects an explicit canonical range
- **WHEN** the caller submits it to a pool where that range is available
- **THEN** the allocation follows the explicit-range rules and records the requested canonical range

#### Scenario: VALIDATION-R012.S3 Full-width range representable

- **GIVEN** an available whole-family range
- **WHEN** a caller deliberately requests that full-width range with an explicit selector
- **THEN** the request is evaluated by the pool, containment and availability rules

#### Scenario: VALIDATION-R012.S4 Full-width range that does not fit

- **GIVEN** a full-width range that lies outside or conflicts with the pool
- **WHEN** a caller deliberately selects that range
- **THEN** the request fails under the containment or availability rules rather than being treated as an omitted mode

#### Scenario: VALIDATION-R012.S5 Canonical replay returns existing allocation

- **GIVEN** an allocation created with a caller-supplied identity and an explicit canonical range
- **WHEN** the caller repeats the same identity and canonical range in the same pool
- **THEN** the operation returns the existing allocation and creates no additional allocation
