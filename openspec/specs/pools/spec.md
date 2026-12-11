# Pools

## Purpose

Pools let callers create, read, list, update and delete named, single-family address pools, either as root pools from explicit CIDRs or as child pools carved from a parent. Root pools in one store and address family never overlap, their named ranges can be added, removed, changed or renamed in place without disturbing existing use, and pool statistics report utilisation and fragmentation without changing stored state.

## Requirements

### Requirement: POOLS-R001 Root pool creation

The library SHALL create a root pool from valid CIDRs of one address family and retain the supplied description and labels.

#### Scenario: POOLS-R001.S1 Create a root pool

- **GIVEN** an unused valid pool ID and valid root CIDRs from one address family
- **WHEN** a caller invokes `CreatePool`
- **THEN** the returned pool has that ID, canonical network CIDRs, and an inferred family of `4` for IPv4 or `6` for IPv6

#### Scenario: POOLS-R001.S2 Description and labels retained

- **GIVEN** a new valid pool specification with a description and labels
- **WHEN** creation succeeds and the caller retrieves the pool
- **THEN** the description and label entries supplied at creation are retained

#### Scenario: POOLS-R001.S3 Root specification with a child request

- **GIVEN** a root pool specification without `ParentPool` but with a request kind, a valid request CIDR or a nonzero request prefix length
- **WHEN** a caller invokes `CreatePool`
- **THEN** the call fails with `ErrInvalidArgument`

### Requirement: POOLS-R002 Root overlap rejection

The library SHALL reject creation of a root pool when any of its canonical CIDRs shares an address with a CIDR of a usable root pool in the same store and address family, and the rejected pool SHALL NOT become usable.

#### Scenario: POOLS-R002.S1 Overlapping IPv4 root rejected

- **GIVEN** an existing usable IPv4 root pool in a store
- **WHEN** a second IPv4 root pool in that store contains a CIDR whose address range is equal to, contains, is contained by, or partially intersects an existing CIDR
- **THEN** creation is rejected with an overlap conflict (`ErrConflict`, reason `overlap`) and the rejected pool does not become usable

#### Scenario: POOLS-R002.S2 Overlapping IPv6 root rejected

- **GIVEN** an existing usable IPv6 root pool in a store
- **WHEN** a second IPv6 root pool in that store contains a CIDR whose address range is equal to, contains, is contained by, or partially intersects an existing CIDR
- **THEN** creation is rejected with an overlap conflict (`ErrConflict`, reason `overlap`) and the rejected pool does not become usable

#### Scenario: POOLS-R002.S3 Overlap conflict is distinguishable

- **GIVEN** an overlap create rejection
- **WHEN** a caller checks the public result category
- **THEN** the caller can distinguish the overlap conflict from an invalid CIDR, an unrelated write conflict, and an existing-pool identifier conflict

#### Scenario: POOLS-R002.S4 One overlapping CIDR rejects the whole pool

- **GIVEN** a proposed root pool with multiple CIDRs, one of which overlaps an existing root while the others are disjoint
- **WHEN** the root is created
- **THEN** the entire create is rejected and none of the proposed root becomes usable

#### Scenario: POOLS-R002.S5 Overlap judged on canonical ranges

- **GIVEN** root CIDRs that represent the same address range using non-canonical input accepted by existing CIDR conventions
- **WHEN** the second root is created in the same store and address family
- **THEN** the canonical ranges are evaluated and the overlapping root is rejected

### Requirement: POOLS-R003 Root overlap scope

The library SHALL allow a root pool to become usable when none of its CIDRs shares an address with a usable root pool of the same store and address family.

#### Scenario: POOLS-R003.S1 First root in an empty store

- **GIVEN** a valid store with no root pools
- **WHEN** a platform team creates a root pool
- **THEN** that pool becomes usable and subsequent overlap checks include it

#### Scenario: POOLS-R003.S2 Disjoint root in the same family

- **GIVEN** an existing usable root pool with one or more CIDRs
- **WHEN** a second root pool is created in the same store and address family with only disjoint CIDRs
- **THEN** the second pool becomes usable

#### Scenario: POOLS-R003.S3 Overlap in a different store

- **GIVEN** an existing usable root pool
- **WHEN** a new root pool in a different store is created with an overlapping CIDR
- **THEN** the new pool becomes usable

#### Scenario: POOLS-R003.S4 Different address family

- **GIVEN** an existing usable IPv4 root pool
- **WHEN** an IPv6 root pool is created in the same store
- **THEN** the IPv6 root pool becomes usable regardless of the presence of the IPv4 pool

#### Scenario: POOLS-R003.S5 Adjacent ranges do not overlap

- **GIVEN** an existing usable root CIDR and a proposed root CIDR that is adjacent with no shared address
- **WHEN** the proposed root pool is created in the same store and address family
- **THEN** the proposed pool becomes usable

#### Scenario: POOLS-R003.S6 Unusable incarnations

- **GIVEN** an existing root pool whose lifecycle state is not usable
- **WHEN** a disjoint or overlapping root is created
- **THEN** lifecycle conventions determine its participation consistently and the unusable incarnation is not treated as an independently allocatable root

### Requirement: POOLS-R004 Root overlap protection state

The library SHALL keep stored overlap-protection state so that concurrent root creates cannot produce two overlapping usable roots, establishing that state from existing usable roots when it is absent.

#### Scenario: POOLS-R004.S1 Concurrent overlapping creates

- **GIVEN** two concurrent create requests for overlapping root pools in the same store and address family, neither previously usable
- **WHEN** both requests finish
- **THEN** exactly one request succeeds, at most one of the proposed pools becomes usable, and the other request reports a conflict or retryable contention outcome rather than success

#### Scenario: POOLS-R004.S2 Store without protection state

- **GIVEN** an existing store containing usable root pools but no overlap-protection state
- **WHEN** that store is updated
- **THEN** overlap-protection state representing every usable root is created, every existing usable root is preserved, and that state applies to subsequent root-pool overlap decisions

### Requirement: POOLS-R005 Root overlap diagnostics

The CLI SHALL report, through `ipam doctor`, same-store same-family overlap among usable root pools and any inconsistency in stored overlap-protection state.

#### Scenario: POOLS-R005.S1 Pre-existing overlap reported

- **GIVEN** a store that contains two overlapping usable root pools created before overlap prevention was available
- **WHEN** `ipam doctor` checks the store
- **THEN** the doctor reports the overlap with enough information to identify both affected pools

#### Scenario: POOLS-R005.S2 Inconsistent protection state reported

- **GIVEN** a store in which stored overlap-protection state is inconsistent with the usable root pools
- **WHEN** `ipam doctor` checks the store
- **THEN** the doctor reports the inconsistency

### Requirement: POOLS-R006 Root overlap documentation

The pool CIDR documentation SHALL state the root overlap rule and the diagnostic role of `ipam doctor`.

#### Scenario: POOLS-R006.S1 Documentation describes overlap behaviour

- **GIVEN** the pool CIDR documentation
- **WHEN** a reader looks up root-pool overlap behaviour
- **THEN** the documentation states that root creation is rejected for same-store, same-family overlap and that `ipam doctor` checks pre-existing overlap and coordination inconsistencies

### Requirement: POOLS-R007 Child pool creation

The library SHALL create a child pool by reserving one range from a usable parent, as a prefix-length or explicit-CIDR request, and record a parent reference to that carve-out.

#### Scenario: POOLS-R007.S1 Child by prefix length

- **GIVEN** a usable parent with space satisfying a prefix-length request
- **WHEN** a caller creates a child using `ParentPool` and that request
- **THEN** the child has one CIDR of the requested prefix length and a parent reference naming the parent pool and its `pool:<child>:<incarnation>` carve-out

#### Scenario: POOLS-R007.S2 Child by explicit CIDR

- **GIVEN** a usable parent in which an explicit CIDR can be reserved
- **WHEN** a caller creates a child requesting that CIDR
- **THEN** the child's sole CIDR is the canonical requested range and its parent reference identifies the carve-out of that range

#### Scenario: POOLS-R007.S3 Omitted kind with a prefix length

- **GIVEN** a usable parent with space satisfying a prefix-length request and an otherwise valid child specification with no valid request CIDR and an omitted `Request.Kind`
- **WHEN** a caller invokes `CreatePool`
- **THEN** creation succeeds using `RequestNext` and the child's sole CIDR has the requested prefix length

#### Scenario: POOLS-R007.S4 Omitted kind with an explicit CIDR

- **GIVEN** a usable parent in which an explicit CIDR can be reserved and an otherwise valid child specification with that valid request CIDR, zero request prefix length and an omitted `Request.Kind`
- **WHEN** a caller invokes `CreatePool`
- **THEN** creation succeeds using `RequestExplicit` and the child's sole CIDR is the canonical requested range

#### Scenario: POOLS-R007.S5 Carve-out carries child metadata

- **GIVEN** a new child specification with a description and labels
- **WHEN** creation succeeds and the caller retrieves the carve-out identified by the returned child's parent reference using `GetAllocation` or `ListAllocations`
- **THEN** that carve-out carries the description and label entries supplied in the creation specification

#### Scenario: POOLS-R007.S6 Invalid child specification

- **GIVEN** a child specification that names itself as parent, also supplies root CIDRs, or supplies an invalid or inconsistent child request
- **WHEN** a caller invokes `CreatePool`
- **THEN** the call fails with `ErrInvalidArgument`

#### Scenario: POOLS-R007.S7 Parent reservation fails

- **GIVEN** that reserving a requested child range fails
- **WHEN** `CreatePool` returns that failure
- **THEN** creation fails and preserves the underlying allocation error as defined in `ERRORS-R008.S2` and `ERRORS-R008.S3`

### Requirement: POOLS-R008 Repeated pool creation

The library SHALL return an existing complete pool when `CreatePool` is repeated with a matching specification and SHALL reject a differing specification without writing.

#### Scenario: POOLS-R008.S1 Matching repeat returns the existing pool

- **GIVEN** a complete pool matching the requested CIDRs or child request, parent, description, labels and policy
- **WHEN** a caller repeats `CreatePool`
- **THEN** it returns the existing pool without writing pool documents or reserving another child range

#### Scenario: POOLS-R008.S2 Changed CIDRs, parent or prefix length

- **GIVEN** a usable pool and an otherwise valid repeated creation specification that changes its root CIDRs, parent pool or requested child prefix length
- **WHEN** a caller invokes `CreatePool` with that specification
- **THEN** creation fails with `ErrConflict` and reason `pool_exists` without writing pool documents or reserving another parent range

#### Scenario: POOLS-R008.S3 Changed description, labels or explicit CIDR

- **GIVEN** a usable pool and an otherwise valid repeated creation specification that changes its description, labels or requested explicit child CIDR
- **WHEN** a caller invokes `CreatePool` with that specification
- **THEN** creation fails with `ErrConflict` and reason `pool_exists` without writing pool documents or reserving another parent range

### Requirement: POOLS-R009 Reading and listing pools

The library SHALL return only usable pools from `GetPool` and `ListPools`, where a usable pool has a pool document and an allocation-state document of the same incarnation.

#### Scenario: POOLS-R009.S1 Get a created pool

- **GIVEN** a successfully created pool
- **WHEN** a caller invokes `GetPool` with its ID
- **THEN** the call returns the saved pool ID and description

#### Scenario: POOLS-R009.S2 List in ID order

- **GIVEN** readable pools in storage
- **WHEN** a caller invokes `ListPools`
- **THEN** the readable results are returned in ascending pool-ID order

#### Scenario: POOLS-R009.S3 Incomplete pair is not found

- **GIVEN** otherwise decodable documents where the pool document or allocation-state document is absent, or where their incarnations differ
- **WHEN** a caller invokes `GetPool`
- **THEN** the call fails with `ErrNotFound` rather than returning a usable pool

#### Scenario: POOLS-R009.S4 Unusable entries omitted from listing

- **GIVEN** listing entries that do not identify valid pool documents, or pools whose documents are absent or decodable but form incomplete incarnation pairs when read
- **WHEN** a caller invokes `ListPools`
- **THEN** those entries are omitted
- **AND** if no readable or unsupported-schema pools remain, the call returns an empty result without error

#### Scenario: POOLS-R009.S5 Unsupported schema pools skipped

- **GIVEN** readable pools alongside pools whose documents use unsupported schema versions
- **WHEN** a caller invokes `ListPools`
- **THEN** it returns the readable pools together with a non-nil `UnsupportedPoolsError` naming the skipped pool IDs and matching `ErrUnsupportedSchema`

#### Scenario: POOLS-R009.S6 Malformed document aborts listing

- **GIVEN** a malformed pool document rather than an unsupported schema version
- **WHEN** a caller invokes `ListPools`
- **THEN** listing fails with a non-schema error and returns a nil pool result rather than valid partial results

#### Scenario: POOLS-R009.S7 Read failures are reported

- **GIVEN** a backend list failure or a read or decode failure, other than a missing document, for a pool document or allocation-state document
- **WHEN** a caller invokes `GetPool` or `ListPools` and the failure occurs during that read
- **THEN** the call reports the error rather than treating the failed read as an absent pool, except for the unsupported-schema handling of `ListPools`

### Requirement: POOLS-R010 Pool metadata updates

The library SHALL replace a pool's description and labels through `UpdatePoolMetadata` without changing any other pool attribute.

#### Scenario: POOLS-R010.S1 Update description and labels

- **GIVEN** an existing pool
- **WHEN** a caller successfully invokes `UpdatePoolMetadata` with a new description and labels
- **THEN** a subsequent `GetPool` returns the new description and supplied label values

#### Scenario: POOLS-R010.S2 Replace rather than merge

- **GIVEN** a pool with existing description and labels
- **WHEN** a caller successfully invokes `UpdatePoolMetadata`
- **THEN** the supplied description and label set replace the old values rather than merge with them
- **AND** an empty description and nil or empty labels clear those values, while ID, family, CIDRs, parent reference and policy remain unchanged

#### Scenario: POOLS-R010.S3 Missing pool document

- **GIVEN** a valid pool ID whose pool document is absent, whether or not an allocation-state document exists
- **WHEN** a caller invokes `UpdatePoolMetadata`
- **THEN** the call fails with `ErrNotFound` without creating a pool or changing any allocation-state document left as residue

### Requirement: POOLS-R011 Pool deletion

The library SHALL delete a pool through `DeletePool` only when it has no live allocations, releasing a child's carve-out in its parent.

#### Scenario: POOLS-R011.S1 Delete an empty pool

- **GIVEN** a complete pool whose allocations have all been released
- **WHEN** a caller invokes `DeletePool`
- **THEN** deletion succeeds and a subsequent `GetPool` fails with `ErrNotFound`

#### Scenario: POOLS-R011.S2 Delete a child releases its carve-out

- **GIVEN** an empty child pool and a parent whose only allocation is that child's carve-out
- **WHEN** the caller deletes the child
- **THEN** that carve-out is removed and the parent can subsequently be deleted

#### Scenario: POOLS-R011.S3 Pool with live allocations

- **GIVEN** a usable pool with a live allocation, including a child's carve-out
- **WHEN** a caller invokes `DeletePool`
- **THEN** deletion is refused with `ErrConflict` and reason `pool_not_empty`

#### Scenario: POOLS-R011.S4 Nothing to delete

- **GIVEN** a pool ID for which neither the pool document nor the allocation-state document exists
- **WHEN** a caller invokes `DeletePool`
- **THEN** the call fails with `ErrNotFound`

#### Scenario: POOLS-R011.S5 Cooldown records do not block deletion

- **GIVEN** a complete pool with no live allocations but with cooldown release records
- **WHEN** a caller invokes `DeletePool`
- **THEN** those release records do not make the pool non-empty and do not by themselves prevent deletion

### Requirement: POOLS-R012 Interrupted lifecycle recovery

The library SHALL leave incomplete pool residue untouched on create, let `DeletePool` clear removable residue, and converge retried child creates and deletes without leaking carve-outs.

#### Scenario: POOLS-R012.S1 Create leaves residue unmodified

- **GIVEN** an allocation-state document without a pool document, or a pool document that matches the creation specification but lacks a matching-incarnation allocation-state document
- **WHEN** `CreatePool` encounters that residue
- **THEN** it leaves the residue unmodified and, once its attempts are exhausted, fails with `ErrConflict` and reason `pool_incomplete`
- **AND** the caller recovers by using `DeletePool` to clear removable residue and retrying creation

#### Scenario: POOLS-R012.S2 Retry an interrupted child deletion

- **GIVEN** an interrupted child deletion that removed its allocation-state document but left its pool document
- **WHEN** the caller retries `DeletePool`
- **THEN** the remaining pool document and its carve-out are removed and the child is no longer retrievable

#### Scenario: POOLS-R012.S3 Empty orphaned allocation state

- **GIVEN** an empty allocation-state document without its pool document
- **WHEN** a caller invokes `DeletePool` without concurrent changes
- **THEN** deletion succeeds and removes that residue

#### Scenario: POOLS-R012.S4 Mismatched incarnations

- **GIVEN** a pool document and an empty allocation-state document carrying different incarnations
- **WHEN** a caller invokes `DeletePool` without concurrent changes
- **THEN** deletion clears both documents rather than leaving the mismatched pair in place

#### Scenario: POOLS-R012.S5 Non-empty orphaned allocation state

- **GIVEN** a non-empty allocation-state document without a matching-incarnation pool document
- **WHEN** a caller invokes `DeletePool`
- **THEN** it refuses to discard that document with `ErrConflict` and reason `pool_not_empty`

#### Scenario: POOLS-R012.S6 Retry an interrupted child creation

- **GIVEN** child creation that returned an error while creating the child's allocation-state document
- **WHEN** a caller retries the same child request and creation succeeds
- **THEN** the returned child's carve-out exists and reserves the same CIDR as the child

#### Scenario: POOLS-R012.S7 Retry after a partial child deletion

- **GIVEN** child deletion that returned an error after removing only the child's allocation-state document, or after removing its carve-out
- **WHEN** a caller retries deletion without intervening creation
- **THEN** the retry succeeds or reports `ErrNotFound`, and retrieving the child reports `ErrNotFound`

#### Scenario: POOLS-R012.S8 Child publication failure

- **GIVEN** child creation that has newly reserved a range from its parent
- **WHEN** publishing the child fails with a storage or encoding error and cleanup succeeds
- **THEN** `CreatePool` returns an error preserving the original publication failure and removes that call's new carve-out only when no document from that call's incarnation remains
- **AND** otherwise release is refused as `pool_in_use`, the carve-out stays, and only the publication error is returned, while losing the creation race to another incarnation's document is retried as defined in `CONCURRENCY-R002.S4`

### Requirement: POOLS-R013 Named pool ranges

The library and CLI SHALL manage each pool's ranges as a non-empty set of uniquely named entries, and adding a named range to a root pool SHALL extend the same pool in place.

#### Scenario: POOLS-R013.S1 Add an IPv4 range

- **GIVEN** an existing usable IPv4 root pool with one named range and live allocations in that range
- **WHEN** an operator adds a named disjoint IPv4 range through the library or CLI
- **THEN** the update succeeds, the new range is part of the same pool and every existing allocation retains its identity and assigned address range

#### Scenario: POOLS-R013.S2 Add an IPv6 range

- **GIVEN** an existing usable IPv6 root pool
- **WHEN** an operator adds a named disjoint IPv6 range
- **THEN** the update succeeds and the pool remains in the IPv6 address family

#### Scenario: POOLS-R013.S3 Added range is canonicalised

- **GIVEN** an existing root pool
- **WHEN** an added named range is supplied in a non-canonical form accepted by the existing CIDR input rules
- **THEN** the resulting pool contains the canonical form under its name and does not retain an equivalent duplicate

#### Scenario: POOLS-R013.S4 Range update preserves everything else

- **GIVEN** a successful range-only update
- **WHEN** an operator retrieves the pool and its allocations
- **THEN** pool identity, address family, parent state, policy, metadata, allocation identities and allocation ranges are unchanged except for the intended named range set

### Requirement: POOLS-R014 Range set validation

The library SHALL validate the complete resulting named range set before applying a root range update and SHALL reject an invalid set without changing the pool.

#### Scenario: POOLS-R014.S1 IPv6 range on an IPv4 pool

- **GIVEN** an existing IPv4 root pool
- **WHEN** an operator adds an IPv6 range
- **THEN** the update is rejected as an address-family mismatch and the pool is unchanged

#### Scenario: POOLS-R014.S2 IPv4 range on an IPv6 pool

- **GIVEN** an existing IPv6 root pool
- **WHEN** an operator adds an IPv4 range
- **THEN** the update is rejected as an address-family mismatch and the pool is unchanged

#### Scenario: POOLS-R014.S3 Duplicate CIDRs

- **GIVEN** a proposed update whose resulting range set contains duplicate CIDRs
- **WHEN** a caller attempts to apply it
- **THEN** the update is rejected and the pool is unchanged

#### Scenario: POOLS-R014.S4 Overlapping ranges within the pool

- **GIVEN** a proposed update whose resulting set contains one range equal to, containing, contained by or partially intersecting another
- **WHEN** a caller attempts to apply it
- **THEN** the update is rejected and the pool is unchanged

#### Scenario: POOLS-R014.S5 Invalid range names

- **GIVEN** a proposed named range set with a missing, invalid or duplicate name
- **WHEN** an update is requested
- **THEN** it is rejected with an identifiable range-name failure and the existing pool is unchanged

#### Scenario: POOLS-R014.S6 Prefix-length request on a root pool

- **GIVEN** a prefix-length range request on a root pool
- **WHEN** an update is requested
- **THEN** it is rejected as an invalid range request and the pool is unchanged

#### Scenario: POOLS-R014.S7 Empty range set

- **GIVEN** a proposed update whose resulting named range set contains zero ranges
- **WHEN** an update is requested
- **THEN** it is rejected and the root pool is unchanged

### Requirement: POOLS-R015 Range update overlap with other roots

The library SHALL reject a root range update whose newly added CIDR shares an address with another root pool in the same store and address family.

#### Scenario: POOLS-R015.S1 Overlap with another root

- **GIVEN** another root pool in the same store and address family
- **WHEN** a proposed added CIDR overlaps one of that pool's ranges
- **THEN** the update is rejected and both pools retain their previous state

#### Scenario: POOLS-R015.S2 Other family or store

- **GIVEN** another pool in a different address family or store
- **WHEN** a proposed root range overlaps its textual or numerical address space
- **THEN** that pool does not prevent the update when all applicable validation passes

#### Scenario: POOLS-R015.S3 Adjacency is allowed

- **GIVEN** a proposed range adjacent to but not sharing an address with another range in the same root or another root pool
- **WHEN** the update is requested
- **THEN** adjacency alone does not cause rejection

### Requirement: POOLS-R016 In-place range changes

The library SHALL apply root range removals, CIDR changes, widening and renames in place when no address in use is removed.

#### Scenario: POOLS-R016.S1 Remove an unused range

- **GIVEN** an existing root pool with an unused named range
- **WHEN** an operator removes that name while retaining at least one valid range
- **THEN** the update succeeds in place and the removed range is no longer part of the pool

#### Scenario: POOLS-R016.S2 Remove one of several ranges

- **GIVEN** a root pool with multiple named ranges and allocations in retained ranges
- **WHEN** an operator removes one unused name
- **THEN** the update occurs in place and remaining ranges and allocations stay usable

#### Scenario: POOLS-R016.S3 Change an unused range

- **GIVEN** a named range with no address in use
- **WHEN** its CIDR is changed through any supported surface
- **THEN** the name remains stable and the pool updates in place without changing identity or allocations

#### Scenario: POOLS-R016.S4 Rename a range in use

- **GIVEN** an existing named entry with an explicit CIDR in use and no other proposed change
- **WHEN** its operator-chosen name is changed
- **THEN** the rename succeeds in place and the CIDR, allocation identities, assigned ranges and any child carve-out remain unchanged through the library and CLI

#### Scenario: POOLS-R016.S5 Widen a range in use

- **GIVEN** a range currently containing an allocation or child carve-out
- **WHEN** that entry's CIDR is widened to retain every address in use
- **THEN** the update succeeds in place and the same allocation and carve-out remain unchanged

### Requirement: POOLS-R017 Protecting address space in use

The library SHALL reject, as one whole update, any root range update whose resulting set no longer wholly contains every existing allocation and child carve-out.

#### Scenario: POOLS-R017.S1 Remove a range holding an allocation

- **GIVEN** an allocation whose assigned range is wholly or partly in a named range proposed for removal
- **WHEN** an operator requests removal
- **THEN** the update is rejected, the allocation remains usable and the named set is unchanged

#### Scenario: POOLS-R017.S2 Remove a range holding a child carve-out

- **GIVEN** a child carve-out whose assigned range is wholly or partly in a named range proposed for removal
- **WHEN** an operator requests removal
- **THEN** the update is rejected, the child remains associated with its parent and the named set is unchanged

#### Scenario: POOLS-R017.S3 Mixed update with a disruptive removal

- **GIVEN** a mixed update that adds a valid range and removes a name containing a live allocation
- **WHEN** the update is requested
- **THEN** the whole update is rejected and neither the addition nor any other proposed change appears

#### Scenario: POOLS-R017.S4 Narrowing a range in use

- **GIVEN** a named range whose current CIDR contains an allocation or child carve-out
- **WHEN** its CIDR changes to a CIDR that excludes any address in that use
- **THEN** the whole update is rejected without replacement and the prior name, CIDR and use remain unchanged

#### Scenario: POOLS-R017.S5 Mixed update evaluated as a whole

- **GIVEN** a proposed addition contained within a removed unused range in a mixed update
- **WHEN** the resulting set is otherwise valid
- **THEN** the final set is evaluated as one update rather than through intermediate invalid states

#### Scenario: POOLS-R017.S6 No relocation of use

- **GIVEN** a stored allocation or child carve-out outside the retained range set
- **WHEN** an update is validated
- **THEN** the update is rejected even if another proposed range provides alternative address space

### Requirement: POOLS-R018 Idempotent range updates

The library SHALL treat a repeated or textually equivalent named range set as no change.

#### Scenario: POOLS-R018.S1 Repeat an applied update

- **GIVEN** an already applied desired named range set
- **WHEN** the same update is repeated
- **THEN** the result reports success or no change without replacement or changes to pool or allocation state

#### Scenario: POOLS-R018.S2 Spelling or order only

- **GIVEN** an update that uses the same canonical range and name but changes only textual CIDR spelling or entry order
- **WHEN** it is applied
- **THEN** the system reports no change and preserves the pool and all allocations

### Requirement: POOLS-R019 Range update failure categories

The library and CLI SHALL report each rejected range update with a distinguishable category and SHALL produce the same outcome for equivalent updates.

#### Scenario: POOLS-R019.S1 Distinguishable categories

- **GIVEN** an update rejected for invalid or duplicate name, invalid range request or CIDR, address-family mismatch, overlap, removed address space in use or unsupported child-pool update
- **WHEN** a caller inspects the result on any supported surface
- **THEN** the applicable category is distinguishable from every other category

#### Scenario: POOLS-R019.S2 Library and CLI parity

- **GIVEN** equivalent valid, invalid and rejected named-range updates
- **WHEN** each is submitted through the library and CLI
- **THEN** both surfaces accept or reject the same proposed outcome and produce the same observable state

### Requirement: POOLS-R020 Child pool range updates unsupported

The library and CLI SHALL reject any named-range update addressed to an existing child pool as unsupported for child pools without changing any state.

#### Scenario: POOLS-R020.S1 Child update category

- **GIVEN** an update addressed to an existing child pool identity
- **WHEN** the request is submitted through any supported surface
- **THEN** it returns unsupported-for-child-pools rather than not-found or invalid-argument and leaves child, parent carve-out and allocations unchanged

#### Scenario: POOLS-R020.S2 Child with allocations

- **GIVEN** an existing child pool with allocations
- **WHEN** an operator requests a named-range update through the library or CLI
- **THEN** the request is rejected as unsupported for child pools and the child, its parent carve-out and all allocations are unchanged

### Requirement: POOLS-R021 Atomic and concurrent range updates

The library SHALL make each root range update atomic and SHALL resolve it against concurrent allocations, carve-outs and range updates so that no use falls outside a pool's final range set and no update is silently lost.

#### Scenario: POOLS-R021.S1 Removal racing an allocation

- **GIVEN** a range removal and an allocation request for address space that removal would eliminate occurring concurrently
- **WHEN** both operations finish
- **THEN** either the allocation exists before the removal and forces rejection, or the removal finishes first and the allocation fails or uses retained address space, and the final pool never lacks an allocated address

#### Scenario: POOLS-R021.S2 Removal racing a child carve-out

- **GIVEN** a range removal or narrowing and a child carve-out for address space that would be removed occurring concurrently
- **WHEN** both finish
- **THEN** either the carve-out exists before the update and forces rejection, or the update finishes first and carve-out creation fails, and the final parent never lacks a child's reserved address

#### Scenario: POOLS-R021.S3 Two roots add overlapping ranges

- **GIVEN** two different root pools concurrently add CIDRs that overlap
- **WHEN** both updates finish
- **THEN** at most one succeeds and the other leaves its pool unchanged

#### Scenario: POOLS-R021.S4 Concurrent updates to one root

- **GIVEN** two range updates to the same root pool occurring concurrently
- **WHEN** both finish
- **THEN** each update either applies to the latest state or returns conflict, and neither successful update is silently lost or combined from stale state

#### Scenario: POOLS-R021.S5 Failure after processing begins

- **GIVEN** an update that fails after processing begins
- **WHEN** the pool and allocations are observed
- **THEN** the complete new state or complete previous state is visible and never a partially applied named range set

### Requirement: POOLS-R022 Named-range migration

The library and CLI SHALL migrate existing pools to named ranges only through an explicit, idempotent operator action that preserves every address, identity, allocation and carve-out.

#### Scenario: POOLS-R022.S1 Migrate a root pool

- **GIVEN** a pre-migration root pool with one or more CIDRs and existing state
- **WHEN** migration completes
- **THEN** every CIDR has a default name and addresses, identities, policy, metadata and allocations are unchanged
- **AND** the default name for IPv4 is `cidr-v4-` followed by the address bytes as 8 lowercase hexadecimal digits, a hyphen and the prefix length as 2 lowercase hexadecimal digits, and for IPv6 is `cidr-v6-` followed by 32 lowercase hexadecimal digits, a hyphen and 2 lowercase hexadecimal prefix digits, so `192.0.2.0/24` maps to `cidr-v4-c0000200-18`

#### Scenario: POOLS-R022.S2 Migrate a child pool

- **GIVEN** a pre-migration child pool with a parent carve-out
- **WHEN** migration completes
- **THEN** the child has one named entry, the existing carve-out identity remains valid and the child, parent and all allocations are unchanged

#### Scenario: POOLS-R022.S3 Migration rerun

- **GIVEN** a migrated pool
- **WHEN** the migration action is run again
- **THEN** it reports no change and alters no stored value, name, identity, allocation or carve-out relationship

#### Scenario: POOLS-R022.S4 Deterministic default names

- **GIVEN** a root or child pool with one canonical CIDR
- **WHEN** each supported migration surface derives its default name
- **THEN** the same CIDR always produces the same name regardless of entry order, pool identity, store or migration attempt

#### Scenario: POOLS-R022.S5 Unmigrated pools stay usable

- **GIVEN** an unmigrated pool
- **WHEN** a new client opens, reads or allocates from it before the explicit migration action
- **THEN** the operation succeeds, presents the deterministic default names and no read-only operation persists migration

### Requirement: POOLS-R023 Older clients and migrated pools

A library or CLI client that does not support the named-range schema SHALL fail on a migrated pool with `ErrUnsupportedSchema` and SHALL NOT write it back without its named ranges.

#### Scenario: POOLS-R023.S1 Older library client

- **GIVEN** a pool migrated to the named-range schema
- **WHEN** an older library client attempts to read or allocate from it
- **THEN** the client returns unsupported-schema rather than partial data or a successful allocation

#### Scenario: POOLS-R023.S2 Older CLI client

- **GIVEN** a pool migrated to the named-range schema
- **WHEN** an older CLI client attempts to read or update it
- **THEN** the operation fails with the unsupported-schema category and the pool is unchanged

#### Scenario: POOLS-R023.S3 No unnamed writes

- **GIVEN** a migrated pool
- **WHEN** an older client attempts any operation that would persist pool data
- **THEN** no write occurs that could omit the named range entries

### Requirement: POOLS-R024 Read-only pool statistics

The library SHALL return statistics for a pool through `Client.PoolStats(ctx, poolID, referenceLength)` with 0 storage writes per call, reporting the pool identity, current policy and allocation count.

#### Scenario: POOLS-R024.S1 No writes

- **GIVEN** an existing pool, including one with expired release records
- **WHEN** a caller requests statistics
- **THEN** the request makes no storage writes and does not persist removal of expired release records

#### Scenario: POOLS-R024.S2 Identity and policy

- **GIVEN** a usable pool
- **WHEN** a caller requests statistics
- **THEN** `PoolID` identifies the requested pool and `Policy` reports the allocation strategy from the pool document and the cooldown mode and duration from the allocation-state document
- **AND** after a partially applied `UpdatePoolPolicy`, these can pair the new strategy with the previous cooldown

#### Scenario: POOLS-R024.S3 Allocation count

- **GIVEN** a pool containing allocation records
- **WHEN** a caller requests statistics
- **THEN** `Allocations` reports the number of those records, so a pool with three recorded allocations reports three

#### Scenario: POOLS-R024.S4 Explicit allocations and carve-outs count

- **GIVEN** recorded explicit-CIDR allocations or allocations backing child-pool carve-outs
- **WHEN** a caller requests statistics for their containing pool
- **THEN** those records contribute to `Allocations` and their address ranges are excluded from free space like other allocation records
- **AND** carve-outs requested by prefix length count toward reference-length inference, while explicit-CIDR carve-outs do not

### Requirement: POOLS-R025 Address totals and free-space geometry

The library SHALL report exact address totals, free addresses, the largest free block and a histogram of maximal free blocks for a pool.

#### Scenario: POOLS-R025.S1 Total and free counts

- **GIVEN** a pool with CIDRs and allocated ranges
- **WHEN** a caller requests statistics
- **THEN** `Total` counts the addresses in the pool and `Free` counts addresses remaining after allocated ranges are excluded, so a `/16` with two `/24` allocations and one `/26` allocation reports `Total = 65536` and `Free = 64960`

#### Scenario: POOLS-R025.S2 Free-block histogram

- **GIVEN** free space of different subnet sizes
- **WHEN** a caller requests statistics
- **THEN** `Histogram` counts maximal free CIDR blocks by ascending prefix length and omits lengths with no blocks, so `10.0.0.0/24` with `10.0.0.64/26` allocated has one `/25` block followed by one `/26` block

#### Scenario: POOLS-R025.S3 Largest free block

- **GIVEN** a pool with free space
- **WHEN** a caller requests statistics
- **THEN** `Largest` is the free CIDR with the shortest prefix length, choosing the lowest address when that length is tied

#### Scenario: POOLS-R025.S4 Fully allocated pool

- **GIVEN** a fully allocated pool and a selected reference length
- **WHEN** a caller requests statistics
- **THEN** `Free`, `Allocatable` and `Capacity` are zero, `Largest` is the invalid zero-value prefix, `Histogram` has no entries and `FragmentationIndex` is nil

#### Scenario: POOLS-R025.S5 Separate pool CIDRs are not merged

- **GIVEN** adjacent CIDRs belonging to the same pool
- **WHEN** a caller requests statistics
- **THEN** free blocks from separate pool CIDRs are not merged, so two unused adjacent `/25` pool CIDRs report two `/25` histogram blocks and a `/25` largest block rather than a `/24`

#### Scenario: POOLS-R025.S6 Whole IPv6 space

- **GIVEN** an unused IPv6 `::/0` pool and reference length `64`
- **WHEN** a caller requests statistics
- **THEN** `Total` and `Free` each represent exactly `2^128` addresses, `Allocatable` and `Capacity` each represent exactly `2^64` subnets and `Largest` is `::/0`

### Requirement: POOLS-R026 Reference length selection

The library SHALL use a nonzero reference length supplied by the caller, or infer the most frequent prefix length among allocations requested by prefix length when the caller supplies `0`.

#### Scenario: POOLS-R026.S1 Most frequent length

- **GIVEN** allocations requested by prefix length with one length occurring most frequently
- **WHEN** a caller supplies reference length `0`
- **THEN** `ReferenceLength` is that most frequent length, so lengths `24`, `24` and `26` select `24`

#### Scenario: POOLS-R026.S2 Tie breaks to the smaller length

- **GIVEN** a tie for the most frequent length among allocations requested by prefix length
- **WHEN** a caller supplies reference length `0`
- **THEN** the smaller numerical prefix length wins, so lengths `26`, `24` and `25` select `24`

#### Scenario: POOLS-R026.S3 Explicit reference length

- **GIVEN** a valid nonzero reference length
- **WHEN** a caller supplies it explicitly
- **THEN** `ReferenceLength` uses that value instead of the automatically inferred length

#### Scenario: POOLS-R026.S4 No inferable reference

- **GIVEN** a pool with no allocations requested by prefix length
- **WHEN** a caller supplies reference length `0`
- **THEN** `ReferenceLength` remains `0` and `Allocatable`, `Capacity` and `FragmentationIndex` are nil, because explicit-CIDR allocations do not supply an inferred reference

#### Scenario: POOLS-R026.S5 Out-of-range reference length

- **GIVEN** a nonzero reference length less than the pool's shortest CIDR length or greater than its address-family width
- **WHEN** a caller requests statistics
- **THEN** the request fails with an error matching `ErrInvalidArgument`, so for an IPv4 `/16` pool `-1`, `8`, `33` and `40` are rejected

### Requirement: POOLS-R027 Reference capacity and fragmentation

The library SHALL report, for a selected reference length, the whole aligned subnets that fit in free blocks, the capacity implied by free addresses and an exact fragmentation index.

#### Scenario: POOLS-R027.S1 Allocatable and capacity

- **GIVEN** a selected reference length
- **WHEN** a caller requests statistics
- **THEN** `Allocatable` counts non-overlapping, aligned subnets of that length obtainable from whole free blocks, while `Capacity` is the integer floor of `Free` divided by the address count of one reference-sized subnet
- **AND** an unused `/24` at reference `/26` reports four for both, while a `/24` with its second and fourth `/26` blocks allocated at reference `/25` reports `Allocatable = 0` and `Capacity = 1`

#### Scenario: POOLS-R027.S2 Fragmentation index

- **GIVEN** a selected reference length and positive `Capacity`
- **WHEN** a caller requests statistics
- **THEN** `FragmentationIndex` is the exact rational value `1 - Allocatable / Capacity`, including `0` when the counts match, `1` when no whole reference-sized subnet fits, and fractional values such as `1/2` and `1/3`

#### Scenario: POOLS-R027.S3 Less free space than one subnet

- **GIVEN** a selected reference length but fewer free addresses than one subnet of that length
- **WHEN** a caller requests statistics
- **THEN** `Allocatable` and `Capacity` are zero and `FragmentationIndex` is nil even if some addresses remain free

### Requirement: POOLS-R028 Cooling ranges in statistics

The library SHALL count unexpired release records in `Cooling` while still treating cooling ranges as free space in every geometric statistic.

#### Scenario: POOLS-R028.S1 Only unexpired records count

- **GIVEN** release records expiring before, exactly at and after the client's current clock time
- **WHEN** a caller requests statistics
- **THEN** `Cooling` counts only records whose expiry is strictly later than that time, and later requests cease counting those records after their expiry

#### Scenario: POOLS-R028.S2 Cooling ranges are free space

- **GIVEN** otherwise unallocated released ranges that are still cooling
- **WHEN** a caller requests statistics
- **THEN** those ranges are included in `Free` and the free-space geometry used for `Largest`, `Histogram`, `Allocatable`, `Capacity` and `FragmentationIndex`
- **AND** `Cooling` reports them separately, so a positive `Allocatable` value does not guarantee a request subject to strict cooldown can succeed

### Requirement: POOLS-R029 Statistics errors

The library SHALL fail a statistics request with an error matching the applicable sentinel when the pool ID is invalid, the pool is missing or unreadable, or the reference length is out of range, returning a zero-value result without retrying when validation or pool-state loading fails.

#### Scenario: POOLS-R029.S1 Missing pool

- **GIVEN** a pool ID that does not exist
- **WHEN** a caller requests statistics
- **THEN** the request fails with an error matching `ErrNotFound`

#### Scenario: POOLS-R029.S2 Invalid pool ID

- **GIVEN** an invalid pool ID
- **WHEN** a caller requests statistics
- **THEN** the request fails with an error matching `ErrInvalidArgument`

#### Scenario: POOLS-R029.S3 No partial statistics

- **GIVEN** a statistics request that fails client validation or cannot load usable pool state
- **WHEN** the request fails
- **THEN** the call returns the validation or state-read error and a zero-value statistics result rather than successful partial statistics, without retrying

#### Scenario: POOLS-R029.S4 Reference rejection error shape

- **GIVEN** a usable pool and an out-of-range reference length
- **WHEN** statistics calculation rejects the reference
- **THEN** the error is an `*OpError` with `Op = "stats"` and the requested `Pool` ID, and matches `ErrInvalidArgument`
- **AND** calculation errors matching `ErrInvalidCIDR` receive the same wrapping and preserve that sentinel
