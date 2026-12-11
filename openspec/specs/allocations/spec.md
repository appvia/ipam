# Allocations

## Purpose

Allocations reserve non-overlapping CIDRs from a pool, either the next free aligned prefix of a requested length or an explicit CIDR. Callers can supply an allocation ID so repeating a request returns the existing reservation, and they can retrieve, list, annotate and release allocations. Carve-outs that back child pools are visible as allocations and can be released only through a guarded recovery path.

## Requirements

### Requirement: ALLOCATIONS-R001 Allocate by prefix length

The library SHALL reserve, for a prefix-length request, an aligned free CIDR of that length wholly within one pool CIDR, and SHALL fail with `ErrPoolExhausted` when no such CIDR exists.

#### Scenario: ALLOCATIONS-R001.S1 Aligned non-overlapping prefix

- **GIVEN** a pool whose policy permits a free prefix of the requested length
- **WHEN** a caller allocates by prefix length
- **THEN** the returned CIDR is aligned, has that length, lies wholly within one pool CIDR, and does not overlap a live allocation

#### Scenario: ALLOCATIONS-R001.S2 IPv6 length and explicit requests

- **GIVEN** an IPv6 pool whose policy permits matching free space
- **WHEN** a caller requests a `/64` by length or requests an available explicit contained IPv6 CIDR
- **THEN** the length request succeeds with an aligned `/64` wholly within a pool CIDR
- **AND** the explicit request succeeds with its canonical requested IPv6 CIDR

#### Scenario: ALLOCATIONS-R001.S3 Host-sized prefixes

- **GIVEN** an available host-sized IPv4 or IPv6 pool CIDR
- **WHEN** a caller requests a `/32` or `/128` respectively
- **THEN** the host-sized CIDR can be allocated

#### Scenario: ALLOCATIONS-R001.S4 Concurrent generated IDs

- **GIVEN** sufficient space and an ID generator producing distinct valid IDs
- **WHEN** concurrent callers omit the allocation ID
- **THEN** each successful call returns a distinct ID and a distinct non-overlapping CIDR

#### Scenario: ALLOCATIONS-R001.S5 No free aligned prefix

- **GIVEN** an unused allocation ID and a prefix length that fits the pool's dimensions but no sufficiently large free aligned CIDR
- **WHEN** the caller allocates by length
- **THEN** the call fails with `ErrPoolExhausted` and does not reserve space, including when fragmentation prevents a fit despite sufficient aggregate free addresses
- **AND** cooldown is not reported as the cause, as defined in `ALLOCATION-POLICY-R005.S5`

### Requirement: ALLOCATIONS-R002 Allocate an explicit CIDR

The library SHALL reserve an explicit canonical CIDR only when it lies wholly within one same-family pool CIDR and does not intersect a live allocation.

#### Scenario: ALLOCATIONS-R002.S1 Available explicit CIDR

- **GIVEN** an unused allocation ID and an available explicit CIDR wholly contained within one same-family pool CIDR
- **WHEN** a caller first allocates with that ID and explicit CIDR
- **THEN** the call succeeds and returns that exact canonical CIDR, for both IPv4 and IPv6

#### Scenario: ALLOCATIONS-R002.S2 Explicit CIDR not contained in one pool CIDR

- **GIVEN** a new allocation ID and a valid explicit CIDR not wholly contained within any single same-family pool CIDR, including ranges outside the pool, larger than its blocks, or spanning adjacent blocks
- **WHEN** the caller allocates
- **THEN** the call fails with `ErrInvalidCIDR`, carrying the diagnostic defined in `ERRORS-R005.S1`, and does not reserve space

#### Scenario: ALLOCATIONS-R002.S3 Explicit CIDR intersecting a live allocation

- **GIVEN** a new allocation ID and an explicit CIDR wholly contained in one pool CIDR but intersecting a live allocation, whether equal to it, contained by it, or containing it
- **WHEN** the caller allocates
- **THEN** the call fails as defined in `ERRORS-R007.S5` and does not reserve another allocation

### Requirement: ALLOCATIONS-R003 Reject malformed allocation requests

The library SHALL reject an allocation request with conflicting selectors or an out-of-range prefix length without reserving space, and SHALL reject a reserved `pool:` ID in `Allocate` or `UpdateAllocationMetadata` without creating or editing a carve-out.

#### Scenario: ALLOCATIONS-R003.S1 Both selectors supplied

- **GIVEN** a valid explicit CIDR and a nonzero `PrefixLength` in the same allocation specification
- **WHEN** the caller allocates
- **THEN** the call fails with `ErrInvalidArgument` because the selectors are mutually exclusive

#### Scenario: ALLOCATIONS-R003.S2 Prefix length out of range

- **GIVEN** a prefix-length request that is negative or exceeds 128 regardless of whether its allocation ID is already in use, or a request with an unused allocation ID whose prefix length exceeds the pool family's address width or is shorter than every individual pool CIDR's prefix length
- **WHEN** the caller allocates
- **THEN** the call fails with `ErrInvalidCIDR`, carrying the diagnostic defined in `ERRORS-R005.S2` or `ERRORS-R005.S3`, and does not reserve space
- **AND** adjacent pool CIDRs are not joined to satisfy an oversized request

#### Scenario: ALLOCATIONS-R003.S3 Reserved pool namespace

- **GIVEN** an allocation ID in the reserved `pool:` namespace
- **WHEN** a caller uses it with public `Allocate` or `UpdateAllocationMetadata`
- **THEN** the call fails with `ErrInvalidArgument` and does not create or edit a carve-out

### Requirement: ALLOCATIONS-R004 Pool-scoped allocation ID idempotency

The library SHALL return the existing allocation when a caller repeats the same canonical network request with the same allocation ID in the same pool, and SHALL fail when that ID is reused for a different request.

#### Scenario: ALLOCATIONS-R004.S1 Repeat of the same canonical request

- **GIVEN** an allocation created with a supplied ID
- **WHEN** callers repeat the same canonical request with that ID in the same pool, including concurrently or with an explicit canonical CIDR
- **THEN** the calls succeed with the existing CIDR rather than creating another allocation

#### Scenario: ALLOCATIONS-R004.S2 ID reused for a different request

- **GIVEN** an existing allocation ID in a pool
- **WHEN** a caller reuses that ID for a different request, such as a different prefix length
- **THEN** allocation fails as defined in `ERRORS-R007.S4`

#### Scenario: ALLOCATIONS-R004.S3 Different metadata does not update

- **GIVEN** an existing allocation and a request with the same ID and canonical network request but different valid description or labels
- **WHEN** the caller repeats `Allocate`
- **THEN** it returns the existing allocation and does not use the new metadata to update it

#### Scenario: ALLOCATIONS-R004.S4 Same ID in different pools

- **GIVEN** two usable pools with sufficient available space
- **WHEN** callers allocate with the same supplied allocation ID in both pools
- **THEN** each pool contains its own allocation under that ID
- **AND** idempotency and ID-reuse conflicts apply only within each pool

### Requirement: ALLOCATIONS-R005 Allocation record contents

The library SHALL record each new allocation with its ID, pool ID, canonical request, CIDR, metadata and UTC creation time, and SHALL isolate saved labels from caller-held maps and returned snapshots.

#### Scenario: ALLOCATIONS-R005.S1 Recorded fields of a new allocation

- **GIVEN** a request that creates a new allocation
- **WHEN** allocation succeeds
- **THEN** its result records the chosen ID, requested pool ID, canonical request, assigned CIDR, supplied description and labels, and a creation timestamp from the client's configured clock expressed in UTC

#### Scenario: ALLOCATIONS-R005.S2 Label maps are copied

- **GIVEN** labels supplied to successful `Allocate` or `UpdateAllocationMetadata` calls and allocation snapshots returned by `Allocate`, `GetAllocation`, or `ListAllocations`
- **WHEN** a caller subsequently changes a supplied labels map or one snapshot's labels
- **THEN** the saved labels and labels in other snapshots remain unchanged

### Requirement: ALLOCATIONS-R006 Retrieve and list allocations

The library SHALL return saved allocations, including carve-outs, through `GetAllocation` and through `ListAllocations` ordered by allocation ID.

#### Scenario: ALLOCATIONS-R006.S1 Get an existing allocation

- **GIVEN** an existing allocation
- **WHEN** a caller uses `GetAllocation` with its pool and ID
- **THEN** the result contains the saved ID, pool ID, request, CIDR, description, labels, and creation time

#### Scenario: ALLOCATIONS-R006.S2 Get an unknown allocation

- **GIVEN** a usable pool and a valid ordinary allocation ID that has never been allocated in it
- **WHEN** a caller uses `GetAllocation` with that pool and ID
- **THEN** the call fails with `ErrNotFound`

#### Scenario: ALLOCATIONS-R006.S3 List includes saved allocations

- **GIVEN** an existing allocation in a pool
- **WHEN** a caller uses `ListAllocations`
- **THEN** the list includes that allocation with its saved fields

#### Scenario: ALLOCATIONS-R006.S4 List order and empty pool

- **GIVEN** a usable pool
- **WHEN** a caller lists its allocations
- **THEN** the results are ordered lexicographically by allocation ID, and a pool with no allocations produces an empty successful result

#### Scenario: ALLOCATIONS-R006.S5 Carve-outs are visible

- **GIVEN** a carve-out recorded as an allocation in a parent pool
- **WHEN** a caller retrieves its reserved ID or lists the parent's allocations
- **THEN** the carve-out is visible as an allocation rather than being filtered out

### Requirement: ALLOCATIONS-R007 Update allocation metadata

The library SHALL let `UpdateAllocationMetadata` replace an existing ordinary allocation's description and labels without changing its ID, CIDR, request or creation time.

#### Scenario: ALLOCATIONS-R007.S1 Metadata replaced, identity kept

- **GIVEN** an existing ordinary allocation
- **WHEN** a caller changes its description and labels with `UpdateAllocationMetadata`
- **THEN** the supplied metadata is available on retrieval while its ID, CIDR, recorded request, and creation time remain unchanged

#### Scenario: ALLOCATIONS-R007.S2 Clearing and replacing metadata

- **GIVEN** an ordinary allocation with existing metadata
- **WHEN** a caller updates it with an empty description and nil or empty labels
- **THEN** its metadata is cleared
- **AND** supplying a new labels map replaces the old labels rather than merging them

#### Scenario: ALLOCATIONS-R007.S3 Unknown allocation

- **GIVEN** a usable pool without the specified ordinary allocation ID
- **WHEN** a caller uses `UpdateAllocationMetadata`
- **THEN** the call fails with `ErrNotFound` rather than creating an allocation

### Requirement: ALLOCATIONS-R008 Release allocations

The library SHALL release an allocation idempotently within an existing pool, and SHALL release a carve-out only when no child document with its incarnation remains.

#### Scenario: ALLOCATIONS-R008.S1 Repeated release

- **GIVEN** an existing ordinary allocation
- **WHEN** a caller releases it and repeats the release while the pool still exists
- **THEN** both releases succeed and subsequent retrieval fails with `ErrNotFound`

#### Scenario: ALLOCATIONS-R008.S2 Carve-out with a live child

- **GIVEN** a carve-out whose child still has either a pool document or an allocation-state document with the carve-out's incarnation
- **WHEN** a caller attempts to release the carve-out
- **THEN** release fails as defined in `ERRORS-R007.S3`

#### Scenario: ALLOCATIONS-R008.S3 Orphaned carve-out recovery

- **GIVEN** a carve-out in a usable parent pool, no child creation still running, and no child pool document or allocation-state document with that carve-out's incarnation
- **WHEN** an operator releases the reserved allocation ID
- **THEN** release removes the orphaned carve-out, including when remaining child documents belong to a different incarnation

### Requirement: ALLOCATIONS-R009 Missing pool

The library SHALL fail every allocation operation on a nonexistent pool with `ErrNotFound`.

#### Scenario: ALLOCATIONS-R009.S1 Operations on a nonexistent pool

- **GIVEN** valid identifiers for a nonexistent pool and an ordinary allocation
- **WHEN** a caller allocates, retrieves, lists, releases, or updates allocation metadata in that pool
- **THEN** the operation fails with `ErrNotFound`
- **AND** absence of the pool is not treated as an already completed release
