# Allocation policy

## Purpose

Allocation policy decides where prefix-length allocations are placed in a pool and when released address space can be reused. Each pool carries a concrete policy made of a placement strategy (`best-fit` or `lowest`) and an optional cooldown (`strict` or `fit-aware`) that delays reuse of released ranges. Callers set the policy when they create a pool and change it later with `UpdatePoolPolicy`.

## Requirements

### Requirement: ALLOCATION-POLICY-R001 Pool policy at creation and read

The library SHALL give every pool a concrete `PoolPolicy`, defaulting to `best-fit` with cooldown disabled when creation leaves the strategy and cooldown unset.

#### Scenario: ALLOCATION-POLICY-R001.S1 Unset policy defaults to best-fit

- **GIVEN** a new pool with an unset allocation strategy and no cooldown
- **WHEN** a caller creates it and subsequently reads it
- **THEN** the returned policy is `best-fit` with cooldown disabled

#### Scenario: ALLOCATION-POLICY-R001.S2 Explicit policy is stored

- **GIVEN** a new pool with an explicit supported strategy and cooldown
- **WHEN** a caller creates and reads the pool
- **THEN** both returned policies contain the supplied strategy, cooldown mode and duration

#### Scenario: ALLOCATION-POLICY-R001.S3 Pre-policy v1 pools read as lowest

- **GIVEN** a pool stored in the pre-policy v1 document format
- **WHEN** a caller gets or lists it
- **THEN** its concrete policy is `lowest` with cooldown disabled
- **AND** these reads perform no writes

#### Scenario: ALLOCATION-POLICY-R001.S4 Child does not inherit parent policy

- **GIVEN** a parent pool with a non-default policy
- **WHEN** a caller creates a child without an explicit child policy
- **THEN** the child's own policy is `best-fit` with cooldown disabled, not the parent's policy

### Requirement: ALLOCATION-POLICY-R002 Policy on repeated creation

The library SHALL treat a repeated pool creation as matching only when each set policy field equals the stored policy, treating unset strategy or cooldown fields as matching the stored values.

#### Scenario: ALLOCATION-POLICY-R002.S1 Unset fields match stored policy

- **GIVEN** an existing pool whose other creation settings match
- **WHEN** a caller repeats creation with an unset strategy or unset cooldown
- **THEN** each unset field matches the stored value, the stored concrete policy is returned, and no document is written

#### Scenario: ALLOCATION-POLICY-R002.S2 Different policy is rejected

- **GIVEN** an existing pool whose other creation settings match
- **WHEN** repeated creation specifies a different strategy or a different enabled cooldown
- **THEN** the call fails with `OpError.Reason` `pool_exists` and `errors.Is` matching `ErrConflict` rather than changing the stored policy
- **AND** changing strategy or adding cooldown to the existing no-cooldown pool performs no writes

### Requirement: ALLOCATION-POLICY-R003 Policy validation

The library SHALL reject with `ErrInvalidArgument` any policy with an unknown strategy or cooldown mode, a mode without a valid duration, a duration without a mode, or an enabled cooldown duration that is fractional or outside 1 second to 8760 hours inclusive, and any `UpdatePoolPolicy` request with an unset strategy.

#### Scenario: ALLOCATION-POLICY-R003.S1 Invalid policy at creation

- **GIVEN** a create request with an unknown strategy or cooldown mode, an enabled mode without a valid duration, a duration without a mode, fractional seconds, or a duration outside the permitted range
- **WHEN** the caller creates the pool
- **THEN** creation fails with `ErrInvalidArgument` before performing any writes

#### Scenario: ALLOCATION-POLICY-R003.S2 Update requires an explicit strategy

- **GIVEN** an existing pool
- **WHEN** the caller invokes `UpdatePoolPolicy` with an unset strategy
- **THEN** the call fails with `ErrInvalidArgument` and does not change the pool document

#### Scenario: ALLOCATION-POLICY-R003.S3 Invalid policy on update

- **GIVEN** an update request with an unknown strategy, unknown cooldown mode, mode/duration mismatch, fractional-second duration or out-of-range duration
- **WHEN** the caller invokes `UpdatePoolPolicy`
- **THEN** it fails with `ErrInvalidArgument` before reading or writing storage

### Requirement: ALLOCATION-POLICY-R004 Placement strategies

The library SHALL place prefix-length allocations by the pool's strategy, with `best-fit` choosing the smallest fitting free block and `lowest` choosing the lowest available address, independent of input ordering.

#### Scenario: ALLOCATION-POLICY-R004.S1 Best-fit chooses the tightest block

- **GIVEN** multiple free blocks that fit a prefix-length request
- **WHEN** selection uses `best-fit` without cooldown restrictions
- **THEN** it ranks free blocks within each configured pool CIDR independently, without merging adjacent configured CIDRs, selects the smallest free CIDR block that fits across those candidates and places the allocation at that block's lowest address, breaking equal-size ties by lowest address
- **AND** for an empty pool containing `10.0.0.0/24`, `10.0.2.0/25` and `10.0.2.128/25`, a `/26` request returns `10.0.2.0/26`

#### Scenario: ALLOCATION-POLICY-R004.S2 Lowest chooses the lowest address

- **GIVEN** a low-address free block and a smaller higher-address free block that both fit
- **WHEN** selection uses `lowest` without cooldown restrictions
- **THEN** the allocation starts at the lowest available address rather than preferring the smaller block

#### Scenario: ALLOCATION-POLICY-R004.S3 Selection is order-independent

- **GIVEN** the same sets of pool CIDRs, live allocations and cooling ranges
- **WHEN** their ordering changes
- **THEN** selection returns the same CIDR or error for each supported strategy and cooldown mode

### Requirement: ALLOCATION-POLICY-R005 Cooldown-aware selection

The library SHALL apply the pool's cooldown mode to prefix-length selection, excluding cooling ranges under `strict`, preferring equally tight non-cooling space under `fit-aware`, and ignoring release records when cooldown is disabled.

#### Scenario: ALLOCATION-POLICY-R005.S1 Strict excludes cooling ranges

- **GIVEN** free space containing cooling ranges and a fitting range outside them
- **WHEN** a caller requests an allocation by prefix length under `strict` cooldown
- **THEN** selection excludes the cooling ranges and applies the chosen strategy to the remaining space, including smaller free pieces exposed by that exclusion

#### Scenario: ALLOCATION-POLICY-R005.S2 Fit-aware prefers equally tight clean space

- **GIVEN** `fit-aware` cooldown and a prefix-length request
- **WHEN** a non-cooling candidate fits inside a free block whose size before excluding cooling space equals the block selected without cooldown
- **THEN** selection prefers such non-cooling space and applies the configured strategy to the remaining non-cooling pieces

#### Scenario: ALLOCATION-POLICY-R005.S3 Fit-aware falls back to the ordinary choice

- **GIVEN** `fit-aware` cooldown and no fitting non-cooling candidate from a free block of the same original size as the ordinary selection
- **WHEN** a caller requests an allocation by prefix length
- **THEN** selection keeps the choice it would make without cooldown, even if that choice is cooling and a differently sized non-cooling block exists, or all fitting space is cooling

#### Scenario: ALLOCATION-POLICY-R005.S4 Disabled cooldown ignores release records

- **GIVEN** cooldown is disabled
- **WHEN** selection encounters otherwise free ranges with release records
- **THEN** those ranges remain eligible for immediate selection

#### Scenario: ALLOCATION-POLICY-R005.S5 Exhaustion is not blamed on cooldown

- **GIVEN** live allocations leave no free block large enough for a request even when cooldown is ignored
- **WHEN** selection runs with cooldown disabled, strict or fit-aware
- **THEN** it reports exhaustion from unavailable free space rather than classifying cooldown as the sole blocker

### Requirement: ALLOCATION-POLICY-R006 Release records

The library SHALL record a cooldown expiry, measured on the releasing client's clock, for each range released under an enabled cooldown and SHALL prune expired records whenever an allocation, release, allocation metadata update, child creation or child deletion writes the pool's allocation-state document.

#### Scenario: ALLOCATION-POLICY-R006.S1 Release sets expiry

- **GIVEN** a live allocation in a pool with cooldown enabled and no later release expiry for the same CIDR
- **WHEN** the caller releases it
- **THEN** the released CIDR has a cooldown expiry equal to the releasing client's current time plus the configured duration

#### Scenario: ALLOCATION-POLICY-R006.S2 Release keeps the later expiry

- **GIVEN** a release record already exists for a CIDR being released
- **WHEN** the caller releases that live allocation under an enabled cooldown
- **THEN** its expiry is the later of the existing expiry and the releasing client's current time plus the configured duration

#### Scenario: ALLOCATION-POLICY-R006.S3 Repeated release after lost response

- **GIVEN** a release write succeeded but its response was lost
- **WHEN** release recovers and the caller later repeats release for the same allocation ID
- **THEN** the landed release record is retained without extending its expiry or writing the release a second time

#### Scenario: ALLOCATION-POLICY-R006.S4 Expired records are pruned on write

- **GIVEN** release records expiring at or before the client's current time
- **WHEN** an allocation, release, allocation metadata update, child creation or child deletion writes that pool's allocation-state document
- **THEN** expired records are removed, whether cooldown is disabled or strict

### Requirement: ALLOCATION-POLICY-R007 Strict cooldown enforcement

The library SHALL refuse prefix-length allocations that only cooling space could satisfy under `strict` cooldown, reporting when the request could fit, while letting explicit CIDR requests and replays proceed.

#### Scenario: ALLOCATION-POLICY-R007.S1 Strict cooldown blocks reuse until expiry

- **GIVEN** a released range is the only fitting space and remains in strict cooldown
- **WHEN** a caller requests it by prefix length
- **THEN** allocation fails with `OpError.Reason` `cooldown` and `errors.Is` matching `ErrPoolExhausted`
- **AND** after its expiry has passed, the range can be allocated again

#### Scenario: ALLOCATION-POLICY-R007.S2 Explicit CIDR bypasses cooldown

- **GIVEN** an otherwise available CIDR is in active strict cooldown
- **WHEN** a caller requests that explicit CIDR
- **THEN** cooldown does not prevent allocation and its unexpired release record is preserved

#### Scenario: ALLOCATION-POLICY-R007.S3 Replay wins over cooldown

- **GIVEN** an allocation already exists for the supplied ID and matching request, with no additional fitting space outside strict cooldown
- **WHEN** the caller repeats that allocation request
- **THEN** the original allocation is returned without a cooldown failure

#### Scenario: ALLOCATION-POLICY-R007.S4 Error reports first fitting expiry

- **GIVEN** strict cooldown is the only reason no requested prefix fits
- **WHEN** allocation fails
- **THEN** the error is an `OpError` with operation `allocate`, the pool ID and the allocation ID, `Reason` `cooldown` and `errors.Is` matching `ErrPoolExhausted`
- **AND** its text includes the first release expiry at which the requested size could fit, rounded upward to a whole second in RFC3339 form, not merely the earliest record expiry

#### Scenario: ALLOCATION-POLICY-R007.S5 Availability waits for the last needed expiry

- **GIVEN** the only requested `/24` is blocked by 256 cooling `/32` ranges with distinct expiries
- **WHEN** a strict allocation fails
- **THEN** its reported availability time reflects the last expiry needed to free that `/24`, rounded upward to a whole second

### Requirement: ALLOCATION-POLICY-R008 Parent policy governs child carve-outs

The library SHALL carve child pool ranges from the parent using the parent's strategy and cooldown, while the child's own policy governs allocations within the child.

#### Scenario: ALLOCATION-POLICY-R008.S1 Parent strict cooldown blocks child reuse

- **GIVEN** a parent pool with strict cooldown
- **WHEN** a child using the parent's only fitting range is deleted and another child requests that range by prefix length before expiry
- **THEN** the parent's policy prevents reuse, failing with an outer `OpError` whose `Op` is `create pool`, `Pool` is the child pool identifier, `ID` is empty and `Reason` is `cooldown`, and `errors.Is` matching `ErrPoolExhausted`

#### Scenario: ALLOCATION-POLICY-R008.S2 Carve-out rollback and cooldown

- **GIVEN** child creation fails after acquiring its parent carve-out
- **WHEN** rollback of the carve-out completes
- **THEN** rollback does not create a cooldown record and the range remains immediately available if child pool publication is known not to have occurred
- **AND** if publication may have occurred, including an unknown write outcome followed by a not-found read, the rollback instead applies the parent's cooldown

#### Scenario: ALLOCATION-POLICY-R008.S3 Parent strategy places the child

- **GIVEN** a `best-fit` parent pool without cooldown contains `10.0.0.0/24` with live allocations for `10.0.0.128/26` and `10.0.0.224/27`
- **WHEN** a caller creates a child by requesting a `/28` and sets the child's own strategy to `lowest`
- **THEN** the child's range is `10.0.0.192/28`, from the parent's tightest fitting free block, rather than `10.0.0.0/28`
- **AND** the child's `lowest` strategy governs subsequent prefix-length allocations within the child

### Requirement: ALLOCATION-POLICY-R009 Updating a pool's policy

The library SHALL let `UpdatePoolPolicy` replace an existing pool's strategy and cooldown while preserving its CIDRs, parent reference, metadata and live allocations, without rewriting a pool whose policy has already converged.

#### Scenario: ALLOCATION-POLICY-R009.S1 Update applies the requested policy

- **GIVEN** an existing pool and a valid replacement policy
- **WHEN** `UpdatePoolPolicy` succeeds
- **THEN** a subsequent pool read returns the requested strategy and cooldown, including a change from `lowest` without cooldown to `best-fit` with strict cooldown

#### Scenario: ALLOCATION-POLICY-R009.S2 Converged update does not rewrite

- **GIVEN** the requested policy has already converged
- **WHEN** the caller repeats `UpdatePoolPolicy`
- **THEN** the call succeeds without rewriting the pool document

#### Scenario: ALLOCATION-POLICY-R009.S3 Non-policy values are preserved

- **GIVEN** a pool with existing CIDRs, parent reference, metadata and live allocations
- **WHEN** `UpdatePoolPolicy` changes its policy
- **THEN** those non-policy values are preserved

### Requirement: ALLOCATION-POLICY-R010 Cooldown changes and release records

The library SHALL keep the absolute expiry of unexpired release records when `UpdatePoolPolicy` changes an enabled cooldown, prune expired records when cooldown settings change, and clear all records when cooldown is disabled.

#### Scenario: ALLOCATION-POLICY-R010.S1 Disabling cooldown clears records

- **GIVEN** a pool has enabled cooldown and release records
- **WHEN** `UpdatePoolPolicy` changes cooldown to disabled
- **THEN** every release record is cleared and the returned pool policy has cooldown disabled

#### Scenario: ALLOCATION-POLICY-R010.S2 Duration change keeps record expiry

- **GIVEN** an enabled cooldown with existing unexpired release records
- **WHEN** `UpdatePoolPolicy` changes only the cooldown duration
- **THEN** the new duration is reported in the pool policy and the existing records retain their original absolute expiry times

#### Scenario: ALLOCATION-POLICY-R010.S3 Mode change keeps record expiry

- **GIVEN** enabled cooldown has unexpired release records
- **WHEN** a caller changes its mode between `strict` and `fit-aware` using `UpdatePoolPolicy`
- **THEN** the new mode is applied while the existing records retain their absolute expiry times

#### Scenario: ALLOCATION-POLICY-R010.S4 Cooldown change prunes expired records

- **GIVEN** an enabled cooldown has both expired and unexpired release records
- **WHEN** a caller successfully changes its mode or duration using `UpdatePoolPolicy` while keeping cooldown enabled
- **THEN** records expiring at or before the updating client's current time are removed, while unexpired records retain their original absolute expiry times
- **AND** this pruning does not occur when identical settings are requested

### Requirement: ALLOCATION-POLICY-R011 Policy update failures

The library SHALL fail `UpdatePoolPolicy` without changing a missing, incomplete or replaced pool, and SHALL let a repeated identical update complete a partially applied change.

#### Scenario: ALLOCATION-POLICY-R011.S1 Unknown pool

- **GIVEN** the requested pool does not exist
- **WHEN** the caller invokes `UpdatePoolPolicy` with a valid policy
- **THEN** the call fails with `ErrNotFound`

#### Scenario: ALLOCATION-POLICY-R011.S2 Incomplete pool exhausts attempts

- **GIVEN** a valid requested policy and an existing pool document whose allocation-state document is absent or belongs to a different incarnation
- **WHEN** `UpdatePoolPolicy` exhausts its finite configured attempt budget without obtaining a usable pair
- **THEN** it fails with `OpError.Reason` `pool_incomplete` and `errors.Is` matching `ErrNotFound`, and leaves the existing documents unchanged, including the remaining pool document when the allocation-state document is absent

#### Scenario: ALLOCATION-POLICY-R011.S3 Partial update can be completed

- **GIVEN** both strategy and cooldown need changing
- **WHEN** the strategy change succeeds but the cooldown change fails
- **THEN** the pool can expose the new strategy with the old cooldown, the returned error wraps the underlying failure, and repeating the same policy update can complete the change

#### Scenario: ALLOCATION-POLICY-R011.S4 Cooldown-only failure is reported plainly

- **GIVEN** the requested strategy already matches and only cooldown needs changing
- **WHEN** the cooldown write fails
- **THEN** the underlying error is returned without claiming a partially applied strategy change, the pool document remains unchanged, and retrying the same update can succeed

#### Scenario: ALLOCATION-POLICY-R011.S5 Replaced pool is not changed

- **GIVEN** a policy update has identified one pool incarnation and the pool is replaced by another incarnation before a subsequent phase or retry reads it
- **WHEN** the update observes that replacement
- **THEN** it fails with `OpError.Reason` `pool_incomplete` and `errors.Is` matching `ErrNotFound`, without exhausting its retry budget, rather than changing the replacement pool's policy
