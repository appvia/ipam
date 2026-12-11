# Allocations

## Purpose

Allocations reserve non-overlapping CIDRs from a pool, either the next free aligned prefix of a requested length or an explicit CIDR. Callers can supply an allocation ID so repeating a request returns the existing reservation, and they can retrieve, list, annotate and release allocations. Carve-outs that back child pools are visible as allocations and can be released only through a guarded recovery path.

| Request | Reserves | Fails with |
| --- | --- | --- |
| Prefix length | an aligned free CIDR of that length within one pool CIDR, placed by the pool's policy | `ErrPoolExhausted` when none fits |
| Explicit CIDR | that canonical CIDR, when it lies within one same-family pool CIDR | `ErrConflict` with reason `overlap` when it intersects a live allocation |

## Requirements

### Requirement: Allocate by prefix length [ALLOCATIONS-R001]

The library SHALL reserve, for a prefix-length request, an aligned free CIDR of that length wholly within one pool CIDR, and SHALL fail with `ErrPoolExhausted` when no such CIDR exists.

#### Scenario: Aligned non-overlapping prefix [ALLOCATIONS-R001.S1]

- **GIVEN** a pool whose policy permits a free prefix of the requested length
- **WHEN** a caller allocates by prefix length
- **THEN** the returned CIDR is aligned, has that length, lies wholly within one pool CIDR, and does not overlap a live allocation

#### Scenario: IPv6 length and explicit requests [ALLOCATIONS-R001.S2]

- **GIVEN** an IPv6 pool whose policy permits matching free space
- **WHEN** a caller requests a `/64` by length or requests an available explicit contained IPv6 CIDR
- **THEN** the length request succeeds with an aligned `/64` wholly within a pool CIDR
- **AND** the explicit request succeeds with its canonical requested IPv6 CIDR

#### Scenario: Host-sized prefixes [ALLOCATIONS-R001.S3]

- **GIVEN** an available host-sized IPv4 or IPv6 pool CIDR
- **WHEN** a caller requests a `/32` or `/128` respectively
- **THEN** the host-sized CIDR can be allocated

#### Scenario: Concurrent generated IDs [ALLOCATIONS-R001.S4]

- **GIVEN** sufficient space and an ID generator producing distinct valid IDs
- **WHEN** concurrent callers omit the allocation ID
- **THEN** each successful call returns a distinct ID and a distinct non-overlapping CIDR

#### Scenario: No free aligned prefix [ALLOCATIONS-R001.S5]

- **GIVEN** an unused allocation ID and a prefix length that fits the pool's dimensions but no sufficiently large free aligned CIDR
- **WHEN** the caller allocates by length
- **THEN** the call fails with `ErrPoolExhausted` and does not reserve space, including when fragmentation prevents a fit despite sufficient aggregate free addresses
- **AND** cooldown is not reported as the cause, as defined in `ALLOCATION-POLICY-R005.S5`

### Requirement: Allocate an explicit CIDR [ALLOCATIONS-R002]

The library SHALL reserve an explicit canonical CIDR only when it lies wholly within one same-family pool CIDR and does not intersect a live allocation.

#### Scenario: Available explicit CIDR [ALLOCATIONS-R002.S1]

- **GIVEN** an unused allocation ID and an available explicit CIDR wholly contained within one same-family pool CIDR
- **WHEN** a caller first allocates with that ID and explicit CIDR
- **THEN** the call succeeds and returns that exact canonical CIDR, for both IPv4 and IPv6

#### Scenario: Explicit CIDR not contained in one pool CIDR [ALLOCATIONS-R002.S2]

- **GIVEN** a new allocation ID and a valid explicit CIDR not wholly contained within any single same-family pool CIDR, including ranges outside the pool, larger than its blocks, or spanning adjacent blocks
- **WHEN** the caller allocates
- **THEN** the call fails with `ErrInvalidCIDR`, carrying the diagnostic defined in `ERRORS-R005.S1`, and does not reserve space

#### Scenario: Explicit CIDR intersecting a live allocation [ALLOCATIONS-R002.S3]

- **GIVEN** a new allocation ID and an explicit CIDR wholly contained in one pool CIDR but intersecting a live allocation, whether equal to it, contained by it, or containing it
- **WHEN** the caller allocates
- **THEN** the call fails as defined in `ERRORS-R007.S5` and does not reserve another allocation

### Requirement: Reject malformed allocation requests [ALLOCATIONS-R003]

The library SHALL reject an allocation request with conflicting selectors or an out-of-range prefix length without reserving space, and SHALL reject a reserved `pool:` ID in `Allocate` or `UpdateAllocationMetadata` without creating or editing a carve-out.

#### Scenario: Both selectors supplied [ALLOCATIONS-R003.S1]

- **GIVEN** a valid explicit CIDR and a nonzero `PrefixLength` in the same allocation specification
- **WHEN** the caller allocates
- **THEN** the call fails with `ErrInvalidArgument` because the selectors are mutually exclusive

#### Scenario: Prefix length out of range [ALLOCATIONS-R003.S2]

- **GIVEN** a prefix-length request that is negative or exceeds 128 regardless of whether its allocation ID is already in use, or a request with an unused allocation ID whose prefix length exceeds the pool family's address width or is shorter than every individual pool CIDR's prefix length
- **WHEN** the caller allocates
- **THEN** the call fails with `ErrInvalidCIDR`, carrying the diagnostic defined in `ERRORS-R005.S2` or `ERRORS-R005.S3`, and does not reserve space
- **AND** adjacent pool CIDRs are not joined to satisfy an oversized request

#### Scenario: Reserved pool namespace [ALLOCATIONS-R003.S3]

- **GIVEN** an allocation ID in the reserved `pool:` namespace
- **WHEN** a caller uses it with public `Allocate` or `UpdateAllocationMetadata`
- **THEN** the call fails with `ErrInvalidArgument` and does not create or edit a carve-out

### Requirement: Pool-scoped allocation ID idempotency [ALLOCATIONS-R004]

The library SHALL return the existing allocation when a caller repeats the same canonical network request with the same allocation ID in the same pool, and SHALL fail when that ID is reused for a different request.

#### Scenario: Repeat of the same canonical request [ALLOCATIONS-R004.S1]

- **GIVEN** an allocation created with a supplied ID
- **WHEN** callers repeat the same canonical request with that ID in the same pool, including concurrently or with an explicit canonical CIDR
- **THEN** the calls succeed with the existing CIDR rather than creating another allocation

#### Scenario: ID reused for a different request [ALLOCATIONS-R004.S2]

- **GIVEN** an existing allocation ID in a pool
- **WHEN** a caller reuses that ID for a different request, such as a different prefix length
- **THEN** allocation fails as defined in `ERRORS-R007.S4`

#### Scenario: Different metadata does not update [ALLOCATIONS-R004.S3]

- **GIVEN** an existing allocation and a request with the same ID and canonical network request but different valid description or labels
- **WHEN** the caller repeats `Allocate`
- **THEN** it returns the existing allocation and does not use the new metadata to update it

#### Scenario: Same ID in different pools [ALLOCATIONS-R004.S4]

- **GIVEN** two usable pools with sufficient available space
- **WHEN** callers allocate with the same supplied allocation ID in both pools
- **THEN** each pool contains its own allocation under that ID
- **AND** idempotency and ID-reuse conflicts apply only within each pool

### Requirement: Allocation record contents [ALLOCATIONS-R005]

The library SHALL record each new allocation with its ID, pool ID, canonical request, CIDR, metadata and UTC creation time, and SHALL isolate saved labels from caller-held maps and returned snapshots.

#### Scenario: Recorded fields of a new allocation [ALLOCATIONS-R005.S1]

- **GIVEN** a request that creates a new allocation
- **WHEN** allocation succeeds
- **THEN** its result records the chosen ID, requested pool ID, canonical request, assigned CIDR, supplied description and labels, and a creation timestamp from the client's configured clock expressed in UTC

#### Scenario: Label maps are copied [ALLOCATIONS-R005.S2]

- **GIVEN** labels supplied to successful `Allocate` or `UpdateAllocationMetadata` calls and allocation snapshots returned by `Allocate`, `GetAllocation`, or `ListAllocations`
- **WHEN** a caller subsequently changes a supplied labels map or one snapshot's labels
- **THEN** the saved labels and labels in other snapshots remain unchanged

### Requirement: Retrieve and list allocations [ALLOCATIONS-R006]

The library SHALL return saved allocations, including carve-outs, through `GetAllocation` and through `ListAllocations` ordered by allocation ID.

#### Scenario: Get an existing allocation [ALLOCATIONS-R006.S1]

- **GIVEN** an existing allocation
- **WHEN** a caller uses `GetAllocation` with its pool and ID
- **THEN** the result contains the saved ID, pool ID, request, CIDR, description, labels, and creation time

#### Scenario: Get an unknown allocation [ALLOCATIONS-R006.S2]

- **GIVEN** a usable pool and a valid ordinary allocation ID that has never been allocated in it
- **WHEN** a caller uses `GetAllocation` with that pool and ID
- **THEN** the call fails with `ErrNotFound`

#### Scenario: List includes saved allocations [ALLOCATIONS-R006.S3]

- **GIVEN** an existing allocation in a pool
- **WHEN** a caller uses `ListAllocations`
- **THEN** the list includes that allocation with its saved fields

#### Scenario: List order and empty pool [ALLOCATIONS-R006.S4]

- **GIVEN** a usable pool
- **WHEN** a caller lists its allocations
- **THEN** the results are ordered lexicographically by allocation ID, and a pool with no allocations produces an empty successful result

#### Scenario: Carve-outs are visible [ALLOCATIONS-R006.S5]

- **GIVEN** a carve-out recorded as an allocation in a parent pool
- **WHEN** a caller retrieves its reserved ID or lists the parent's allocations
- **THEN** the carve-out is visible as an allocation rather than being filtered out

### Requirement: Update allocation metadata [ALLOCATIONS-R007]

The library SHALL let `UpdateAllocationMetadata` replace an existing ordinary allocation's description and labels without changing its ID, CIDR, request or creation time.

#### Scenario: Metadata replaced, identity kept [ALLOCATIONS-R007.S1]

- **GIVEN** an existing ordinary allocation
- **WHEN** a caller changes its description and labels with `UpdateAllocationMetadata`
- **THEN** the supplied metadata is available on retrieval while its ID, CIDR, recorded request, and creation time remain unchanged

#### Scenario: Clearing and replacing metadata [ALLOCATIONS-R007.S2]

- **GIVEN** an ordinary allocation with existing metadata
- **WHEN** a caller updates it with an empty description and nil or empty labels
- **THEN** its metadata is cleared
- **AND** supplying a new labels map replaces the old labels rather than merging them

#### Scenario: Unknown allocation [ALLOCATIONS-R007.S3]

- **GIVEN** a usable pool without the specified ordinary allocation ID
- **WHEN** a caller uses `UpdateAllocationMetadata`
- **THEN** the call fails with `ErrNotFound` rather than creating an allocation

### Requirement: Release allocations [ALLOCATIONS-R008]

The library SHALL release an allocation idempotently within an existing pool, and SHALL release a carve-out only when no child document with its incarnation remains.

#### Scenario: Repeated release [ALLOCATIONS-R008.S1]

- **GIVEN** an existing ordinary allocation
- **WHEN** a caller releases it and repeats the release while the pool still exists
- **THEN** both releases succeed and subsequent retrieval fails with `ErrNotFound`

#### Scenario: Carve-out with a live child [ALLOCATIONS-R008.S2]

- **GIVEN** a carve-out whose child still has either a pool document or an allocation-state document with the carve-out's incarnation
- **WHEN** a caller attempts to release the carve-out
- **THEN** release fails as defined in `ERRORS-R007.S3`

#### Scenario: Orphaned carve-out recovery [ALLOCATIONS-R008.S3]

- **GIVEN** a carve-out in a usable parent pool, no child creation still running, and no child pool document or allocation-state document with that carve-out's incarnation
- **WHEN** an operator releases the reserved allocation ID
- **THEN** release removes the orphaned carve-out, including when remaining child documents belong to a different incarnation

### Requirement: Missing pool [ALLOCATIONS-R009]

The library SHALL fail every allocation operation on a nonexistent pool with `ErrNotFound`.

#### Scenario: Operations on a nonexistent pool [ALLOCATIONS-R009.S1]

- **GIVEN** valid identifiers for a nonexistent pool and an ordinary allocation
- **WHEN** a caller allocates, retrieves, lists, releases, or updates allocation metadata in that pool
- **THEN** the operation fails with `ErrNotFound`
- **AND** absence of the pool is not treated as an already completed release
