# Error contract

## Purpose

The error contract gives Go library callers stable public error identities and contextual error types so they can classify a failed operation without parsing message text. Sentinel errors identify the category through `errors.Is`, `OpError` adds operation, pool, allocation and reason context, and `UnsupportedPoolsError` reports pools omitted from an otherwise valid listing. Allocation diagnostics name the network facts a caller needs to correct a request while omitting pool and caller metadata.

| Sentinel | Means |
| --- | --- |
| `ErrNotFound` | the pool or allocation does not exist |
| `ErrConflict` | a state or identity conflict |
| `ErrPoolExhausted` | no free CIDR matches the request |
| `ErrInvalidCIDR` | malformed or inconsistent CIDR data |
| `ErrInvalidArgument` | an invalid argument other than a CIDR |
| `ErrUnsupportedSchema` | a stored document has an unknown schema version |

| `OpError.Reason` | Matches | When |
| --- | --- | --- |
| `pool_exists` | `ErrConflict` | creation finds a different pool with the same ID |
| `pool_not_empty` | `ErrConflict` | deletion finds live allocations or carve-outs |
| `pool_in_use` | `ErrConflict` | release targets a carve-out its child pool still claims |
| `id_reused` | `ErrConflict` | an allocation ID is reused for a different request |
| `overlap` | `ErrConflict` | an explicit CIDR overlaps a live allocation |
| `cooldown` | `ErrPoolExhausted` | only cooling space fits the request |
| `pool_incomplete` | `ErrConflict` on create, `ErrNotFound` otherwise | attempts run out while an incomplete pool remains |

## Requirements

### Requirement: Public sentinel errors [ERRORS-R001]

The library SHALL expose the sentinels `ErrNotFound`, `ErrConflict`, `ErrPoolExhausted`, `ErrInvalidCIDR`, `ErrInvalidArgument` and `ErrUnsupportedSchema` as distinct error identities usable with `errors.Is`, alongside the unverified-backend refusal category defined in `BACKENDS-R012.S1`.

#### Scenario: Six distinct sentinels with fixed messages [ERRORS-R001.S1]

- **GIVEN** a caller using the public error contract
- **WHEN** it selects an error category
- **THEN** six distinct sentinels are available: `ErrNotFound` (`ipam: not found`) for a missing pool or allocation, `ErrConflict` (`ipam: conflict`) for a state or identity conflict, `ErrPoolExhausted` (`ipam: pool exhausted`) for no matching free CIDR, `ErrInvalidCIDR` (`ipam: invalid CIDR`) for malformed or inconsistent CIDR data, `ErrInvalidArgument` (`ipam: invalid argument`) for an invalid non-CIDR argument, and `ErrUnsupportedSchema` (`ipam: unsupported schema`) for an unknown stored schema version

### Requirement: OpError rendering [ERRORS-R002]

The library SHALL render an `OpError`, which carries string fields `Op`, `Pool`, `ID` and `Reason` and an underlying `Err`, as operation and resource context, an optional parenthesised reason and an optional cause, including caller-supplied values verbatim.

#### Scenario: Pool operation does not repeat the pool label [ERRORS-R002.S1]

- **GIVEN** an `OpError` with a pool identifier, an underlying cause and a pool operation such as `create pool` or `get pool`
- **WHEN** the caller renders the error
- **THEN** the message has the form `<operation> <pool-id>: <cause>`, without repeating the word `pool` between the operation and identifier

#### Scenario: Reason appears in parentheses [ERRORS-R002.S2]

- **GIVEN** an `OpError` with a non-empty reason such as `pool_not_empty`
- **WHEN** the caller renders the error
- **THEN** the reason appears in parentheses after the operation and resource context and before the underlying cause

#### Scenario: Allocate keeps pool and allocation labels [ERRORS-R002.S3]

- **GIVEN** an `OpError` with `Op` equal to `allocate`, non-empty `Pool` and `ID`, a non-nil `Err` and an empty `Reason`
- **WHEN** the caller renders it
- **THEN** the message has the form `allocate pool <pool-id> allocation <allocation-id>: <cause>`

#### Scenario: Empty fields add nothing [ERRORS-R002.S4]

- **GIVEN** an `OpError` with a non-empty operation and some empty context fields
- **WHEN** the caller renders it
- **THEN** an empty `Pool` adds no pool label or identifier, an empty `ID` adds no allocation label or identifier, an empty `Reason` adds no parentheses, and a nil `Err` adds no colon or cause text

#### Scenario: Operation named exactly pool [ERRORS-R002.S5]

- **GIVEN** an `OpError` whose operation is exactly `pool` and whose pool identifier is non-empty
- **WHEN** the caller renders it
- **THEN** the identifier follows that operation without inserting another `pool` label

#### Scenario: Supplied values are not redacted [ERRORS-R002.S6]

- **GIVEN** caller-supplied operation, pool, allocation, reason or underlying-cause text in an `OpError`
- **WHEN** the caller renders it
- **THEN** those supplied values are included verbatim within the error's formatting, without automatic redaction

### Requirement: OpError unwrapping [ERRORS-R003]

The library SHALL expose an `OpError`'s `Err` through `Unwrap` so that a wrapped sentinel stays identifiable with `errors.Is`.

#### Scenario: Wrapped sentinel stays identifiable [ERRORS-R003.S1]

- **GIVEN** an `OpError` wrapping a sentinel
- **WHEN** the caller checks the error using `errors.Is` for that sentinel
- **THEN** the sentinel remains identifiable despite the added operation, resource or reason context

#### Scenario: Empty OpError [ERRORS-R003.S2]

- **GIVEN** a non-nil `OpError` with all fields empty and no underlying cause
- **WHEN** the caller renders or unwraps it
- **THEN** its message is `ipam operation failed` and its underlying cause is nil

### Requirement: Nil error receivers [ERRORS-R004]

The library SHALL make `Error` return `<nil>` and `Unwrap` return nil on a nil `*OpError` or nil `*UnsupportedPoolsError` receiver.

#### Scenario: Nil receivers [ERRORS-R004.S1]

- **GIVEN** a nil `*OpError` or nil `*UnsupportedPoolsError` receiver
- **WHEN** the caller invokes `Error` or `Unwrap`
- **THEN** `Error` returns `<nil>` and `Unwrap` returns nil

### Requirement: Allocation request diagnostics [ERRORS-R005]

The library SHALL give an allocation request rejected as incompatible with a pool a diagnostic naming the relevant requested and pool network facts and omitting the pool description and labels.

#### Scenario: Explicit CIDR outside the pool [ERRORS-R005.S1]

- **GIVEN** an explicit allocation CIDR outside a pool, including an IPv4 CIDR supplied for an IPv6 pool
- **WHEN** allocation fails as defined in `ALLOCATIONS-R002.S2`
- **THEN** its diagnostic identifies the requested CIDR, names the pool and lists all of that pool's CIDRs

#### Scenario: Prefix shorter than the pool [ERRORS-R005.S2]

- **GIVEN** a requested allocation prefix shorter than a pool can supply
- **WHEN** allocation fails as defined in `ALLOCATIONS-R003.S2`
- **THEN** its diagnostic reports the requested prefix length and pool identifier
- **AND** for a single-CIDR pool it names the pool's prefix length, and for a multi-CIDR pool it explicitly names the largest block and its prefix length, for both IPv4 and IPv6

#### Scenario: Prefix longer than the address width [ERRORS-R005.S3]

- **GIVEN** an IPv4 pool and a requested allocation prefix length of 33
- **WHEN** allocation fails as defined in `ALLOCATIONS-R003.S2`
- **THEN** its diagnostic reports that the requested length exceeds the pool's `/32` addresses, naming the pool for either a single-CIDR or multi-CIDR pool

#### Scenario: Pool metadata omitted [ERRORS-R005.S4]

- **GIVEN** a pool with a description and labels
- **WHEN** allocation fails because an explicit CIDR is outside the pool or the requested prefix length is shorter than the pool or longer than its address width
- **THEN** its text omits the pool description and label keys and values

### Requirement: Unsupported pools error [ERRORS-R006]

The library SHALL expose `UnsupportedPoolsError`, which `ListPools` returns as defined in `POOLS-R009.S5`, with a `PoolIDs` list, a sorted rendering and `ErrUnsupportedSchema` as its category.

#### Scenario: Sorted rendering [ERRORS-R006.S2]

- **GIVEN** a non-nil `UnsupportedPoolsError` with pool identifiers
- **WHEN** the caller renders it
- **THEN** its message is `ipam: unsupported pools: ` followed by the identifiers in ascending string order, separated by `, `, and rendering leaves the caller-visible `PoolIDs` order unchanged

#### Scenario: Unwraps to ErrUnsupportedSchema [ERRORS-R006.S3]

- **GIVEN** a non-nil `UnsupportedPoolsError`
- **WHEN** the caller unwraps it or checks it with `errors.Is`
- **THEN** its underlying category is `ErrUnsupportedSchema`

#### Scenario: Empty and repeated identifiers [ERRORS-R006.S4]

- **GIVEN** a non-nil `UnsupportedPoolsError` with an empty `PoolIDs` list or repeated identifiers
- **WHEN** the caller renders it
- **THEN** an empty list produces exactly `ipam: unsupported pools: `, including the final space, and repeated identifiers remain repeated in the sorted output

### Requirement: Conflict reasons [ERRORS-R007]

The library SHALL report pool and allocation state conflicts as `ErrConflict` with an `OpError.Reason` of `pool_exists`, `pool_not_empty`, `pool_in_use`, `id_reused` or `overlap` according to the conflict.

#### Scenario: Existing pool differs [ERRORS-R007.S1]

- **GIVEN** pool creation rejected because the existing pool differs from the requested specification
- **WHEN** the caller inspects the error
- **THEN** `OpError.Reason` is `pool_exists` and `errors.Is` matches `ErrConflict`

#### Scenario: Pool still has allocations [ERRORS-R007.S2]

- **GIVEN** pool deletion rejected because allocations remain, including a child-pool carve-out
- **WHEN** the caller inspects the error
- **THEN** `OpError.Reason` is `pool_not_empty` and `errors.Is` matches `ErrConflict`

#### Scenario: Carve-out claimed by a child pool [ERRORS-R007.S3]

- **GIVEN** release rejected because the allocation is a carve-out still claimed by its child pool
- **WHEN** the caller inspects the error
- **THEN** `OpError.Reason` is `pool_in_use` and `errors.Is` matches `ErrConflict`

#### Scenario: Identifier reused for a different request [ERRORS-R007.S4]

- **GIVEN** allocation rejected because a supplied identifier already belongs to a different request
- **WHEN** the caller inspects the error
- **THEN** `OpError.Reason` is `id_reused` and `errors.Is` matches `ErrConflict`

#### Scenario: Explicit CIDR overlaps a live allocation [ERRORS-R007.S5]

- **GIVEN** an explicit allocation rejected because its CIDR overlaps a live allocation
- **WHEN** the caller inspects the error
- **THEN** `OpError.Reason` is `overlap` and `errors.Is` matches `ErrConflict`

### Requirement: Cooldown and child-pool allocation errors [ERRORS-R008]

The library SHALL report allocation refused because only cooling space fits as `ErrPoolExhausted` with `OpError.Reason` `cooldown`, and SHALL wrap a parent allocation failure during child-pool creation in a `create pool` `OpError` for the child pool.

#### Scenario: Only cooling space fits [ERRORS-R008.S1]

- **GIVEN** allocation rejected because only cooling space fits the requested prefix length, as defined in `ALLOCATION-POLICY-R007.S1`
- **WHEN** the caller inspects the error
- **THEN** `OpError.Reason` is `cooldown` and `errors.Is` matches `ErrPoolExhausted`

#### Scenario: Child-pool creation refused by parent cooldown [ERRORS-R008.S2]

- **GIVEN** child-pool creation is rejected because only cooling space in its parent fits the requested prefix length
- **WHEN** the caller inspects the error
- **THEN** the outer `OpError` has `Op` equal to `create pool`, `Pool` equal to the child pool identifier, an empty `ID`, and `Reason` equal to `cooldown`, and `errors.Is` matches `ErrPoolExhausted`

#### Scenario: Child-pool creation refused by another parent error [ERRORS-R008.S3]

- **GIVEN** child-pool creation is rejected by a parent allocation error whose reason is not `cooldown`
- **WHEN** the caller inspects the error
- **THEN** the outer `OpError` has `Op` equal to `create pool`, `Pool` equal to the child pool identifier, an empty `ID` and an empty `Reason`, and wraps the parent allocation error

### Requirement: Incomplete pool on creation [ERRORS-R009]

The library SHALL report pool creation that exhausts its attempts while an incomplete pool remains with `OpError.Reason` `pool_incomplete` matching `ErrConflict`, alongside the exhaustion reasons defined in `CONCURRENCY-R004`, `CONCURRENCY-R012.S3` and `ALLOCATION-POLICY-R011`.

#### Scenario: Pool creation leaves an incomplete pool [ERRORS-R009.S1]

- **GIVEN** pool creation has exhausted its attempts while an incomplete pool remains
- **WHEN** the caller inspects the error
- **THEN** `OpError.Reason` is `pool_incomplete` and `errors.Is` matches `ErrConflict`

### Requirement: Local validation errors [ERRORS-R010]

The library SHALL report rejected caller metadata as `ErrInvalidArgument` with reason `invalid_metadata`, SHALL join two or more independent local `Client.Allocate` failures under one outer `OpError` with reason `invalid_request`, and SHALL never render rejected metadata values.

#### Scenario: Invalid metadata [ERRORS-R010.S1]

- **GIVEN** a write rejected because caller-supplied pool or allocation metadata violates the metadata limits in `VALIDATION-R006.S1` or `VALIDATION-R006.S2`
- **WHEN** the caller inspects the error
- **THEN** it matches `ErrInvalidArgument`
- **AND** when metadata is the sole failure, `OpError.Reason` is `invalid_metadata`; in an aggregate, the metadata cause carries the `invalid_metadata` reason

#### Scenario: Rejected metadata is not rendered [ERRORS-R010.S2]

- **GIVEN** caller-supplied metadata rejected as invalid, alone or within an aggregate
- **WHEN** the error is rendered
- **THEN** no part of its complete rendered text includes the rejected description, label key or label value

#### Scenario: Multiple independent allocation failures [ERRORS-R010.S3]

- **GIVEN** an ordinary `Client.Allocate` call with two or more independent local validation failures
- **WHEN** the caller inspects the error
- **THEN** it is one outer `OpError` with the ordinary allocation `Op`, `Pool` and `ID`, `Reason` equal to `invalid_request`, and `Err` equal to `errors.Join` of the causes in the order pool ID, allocation ID or reserved ID, metadata, then request
- **AND** each cause is an `*OpError` keeping its own reason and sentinel, `errors.Is` matches every contained sentinel, and rendering shows the outer context followed by each cause on its own line
