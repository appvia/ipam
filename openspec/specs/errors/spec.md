# Error contract

## Purpose

The error contract gives Go library callers stable public error identities and contextual error types so they can classify a failed operation without parsing message text. Sentinel errors identify the category through `errors.Is`, `OpError` adds operation, pool, allocation and reason context, and `UnsupportedPoolsError` reports pools omitted from an otherwise valid listing. Allocation diagnostics name the network facts a caller needs to correct a request while omitting pool and caller metadata.

## Requirements

### Requirement: ERRORS-R001 Public sentinel errors

The library SHALL expose the sentinels `ErrNotFound`, `ErrConflict`, `ErrPoolExhausted`, `ErrInvalidCIDR`, `ErrInvalidArgument` and `ErrUnsupportedSchema` as distinct error identities usable with `errors.Is`, alongside the unverified-backend refusal category defined in `BACKENDS-R012.S1`.

#### Scenario: ERRORS-R001.S1 Six distinct sentinels with fixed messages

- **GIVEN** a caller using the public error contract
- **WHEN** it selects an error category
- **THEN** six distinct sentinels are available: `ErrNotFound` (`ipam: not found`) for a missing pool or allocation, `ErrConflict` (`ipam: conflict`) for a state or identity conflict, `ErrPoolExhausted` (`ipam: pool exhausted`) for no matching free CIDR, `ErrInvalidCIDR` (`ipam: invalid CIDR`) for malformed or inconsistent CIDR data, `ErrInvalidArgument` (`ipam: invalid argument`) for an invalid non-CIDR argument, and `ErrUnsupportedSchema` (`ipam: unsupported schema`) for an unknown stored schema version

### Requirement: ERRORS-R002 OpError rendering

The library SHALL render an `OpError`, which carries string fields `Op`, `Pool`, `ID` and `Reason` and an underlying `Err`, as operation and resource context, an optional parenthesised reason and an optional cause, including caller-supplied values verbatim.

#### Scenario: ERRORS-R002.S1 Pool operation does not repeat the pool label

- **GIVEN** an `OpError` with a pool identifier, an underlying cause and a pool operation such as `create pool` or `get pool`
- **WHEN** the caller renders the error
- **THEN** the message has the form `<operation> <pool-id>: <cause>`, without repeating the word `pool` between the operation and identifier

#### Scenario: ERRORS-R002.S2 Reason appears in parentheses

- **GIVEN** an `OpError` with a non-empty reason such as `pool_not_empty`
- **WHEN** the caller renders the error
- **THEN** the reason appears in parentheses after the operation and resource context and before the underlying cause

#### Scenario: ERRORS-R002.S3 Allocate keeps pool and allocation labels

- **GIVEN** an `OpError` with `Op` equal to `allocate`, non-empty `Pool` and `ID`, a non-nil `Err` and an empty `Reason`
- **WHEN** the caller renders it
- **THEN** the message has the form `allocate pool <pool-id> allocation <allocation-id>: <cause>`

#### Scenario: ERRORS-R002.S4 Empty fields add nothing

- **GIVEN** an `OpError` with a non-empty operation and some empty context fields
- **WHEN** the caller renders it
- **THEN** an empty `Pool` adds no pool label or identifier, an empty `ID` adds no allocation label or identifier, an empty `Reason` adds no parentheses, and a nil `Err` adds no colon or cause text

#### Scenario: ERRORS-R002.S5 Operation named exactly pool

- **GIVEN** an `OpError` whose operation is exactly `pool` and whose pool identifier is non-empty
- **WHEN** the caller renders it
- **THEN** the identifier follows that operation without inserting another `pool` label

#### Scenario: ERRORS-R002.S6 Supplied values are not redacted

- **GIVEN** caller-supplied operation, pool, allocation, reason or underlying-cause text in an `OpError`
- **WHEN** the caller renders it
- **THEN** those supplied values are included verbatim within the error's formatting, without automatic redaction

#### Scenario: ERRORS-R002.S7 Azure credential error is not doubled

- **GIVEN** an `azblob://` URL opened with no Azure credential
- **WHEN** the caller renders the returned error
- **THEN** the message contains exactly one occurrence of `invalid argument`

### Requirement: ERRORS-R003 OpError unwrapping

The library SHALL expose an `OpError`'s `Err` through `Unwrap` so that a wrapped sentinel stays identifiable with `errors.Is`.

#### Scenario: ERRORS-R003.S1 Wrapped sentinel stays identifiable

- **GIVEN** an `OpError` wrapping a sentinel
- **WHEN** the caller checks the error using `errors.Is` for that sentinel
- **THEN** the sentinel remains identifiable despite the added operation, resource or reason context

#### Scenario: ERRORS-R003.S2 Empty OpError

- **GIVEN** a non-nil `OpError` with all fields empty and no underlying cause
- **WHEN** the caller renders or unwraps it
- **THEN** its message is `ipam operation failed` and its underlying cause is nil

### Requirement: ERRORS-R004 Nil error receivers

The library SHALL make `Error` return `<nil>` and `Unwrap` return nil on a nil `*OpError` or nil `*UnsupportedPoolsError` receiver.

#### Scenario: ERRORS-R004.S1 Nil receivers

- **GIVEN** a nil `*OpError` or nil `*UnsupportedPoolsError` receiver
- **WHEN** the caller invokes `Error` or `Unwrap`
- **THEN** `Error` returns `<nil>` and `Unwrap` returns nil

### Requirement: ERRORS-R005 Allocation request diagnostics

The library SHALL report an allocation request incompatible with a pool as `ErrInvalidCIDR` with a diagnostic naming the relevant requested and pool network facts and omitting the pool description and labels.

#### Scenario: ERRORS-R005.S1 Explicit CIDR outside the pool

- **GIVEN** an explicit allocation CIDR outside a pool, including an IPv4 CIDR supplied for an IPv6 pool
- **WHEN** allocation fails
- **THEN** the error matches `ErrInvalidCIDR` and its diagnostic identifies the requested CIDR, names the pool and lists all of that pool's CIDRs

#### Scenario: ERRORS-R005.S2 Prefix shorter than the pool

- **GIVEN** a requested allocation prefix shorter than a pool can supply
- **WHEN** allocation fails
- **THEN** the error matches `ErrInvalidCIDR` and reports the requested prefix length and pool identifier
- **AND** for a single-CIDR pool it names the pool's prefix length, and for a multi-CIDR pool it explicitly names the largest block and its prefix length, for both IPv4 and IPv6

#### Scenario: ERRORS-R005.S3 Prefix longer than the address width

- **GIVEN** an IPv4 pool and a requested allocation prefix length of 33
- **WHEN** allocation fails
- **THEN** the error matches `ErrInvalidCIDR` and reports that the requested length exceeds the pool's `/32` addresses, naming the pool for either a single-CIDR or multi-CIDR pool

#### Scenario: ERRORS-R005.S4 Pool metadata omitted

- **GIVEN** a pool with a description and labels
- **WHEN** allocation fails because an explicit CIDR is outside the pool or the requested prefix length is shorter than the pool or longer than its address width
- **THEN** the error matches `ErrInvalidCIDR` and its text omits the pool description and label keys and values

### Requirement: ERRORS-R006 Unsupported pools error

The library SHALL report pools omitted from a `ListPools` result because of an unsupported schema version as an `UnsupportedPoolsError` whose `PoolIDs` list identifies them and whose category is `ErrUnsupportedSchema`.

#### Scenario: ERRORS-R006.S1 Partial listing with omitted pools

- **GIVEN** a caller receiving `UnsupportedPoolsError` from `ListPools`
- **WHEN** it inspects that error
- **THEN** `PoolIDs` identifies the pools omitted because a document uses an unsupported schema version, and the accompanying listing is a valid partial result

#### Scenario: ERRORS-R006.S2 Sorted rendering

- **GIVEN** a non-nil `UnsupportedPoolsError` with pool identifiers
- **WHEN** the caller renders it
- **THEN** its message is `ipam: unsupported pools: ` followed by the identifiers in ascending string order, separated by `, `, and rendering leaves the caller-visible `PoolIDs` order unchanged

#### Scenario: ERRORS-R006.S3 Unwraps to ErrUnsupportedSchema

- **GIVEN** a non-nil `UnsupportedPoolsError`
- **WHEN** the caller unwraps it or checks it with `errors.Is`
- **THEN** its underlying category is `ErrUnsupportedSchema`

#### Scenario: ERRORS-R006.S4 Empty and repeated identifiers

- **GIVEN** a non-nil `UnsupportedPoolsError` with an empty `PoolIDs` list or repeated identifiers
- **WHEN** the caller renders it
- **THEN** an empty list produces exactly `ipam: unsupported pools: `, including the final space, and repeated identifiers remain repeated in the sorted output

### Requirement: ERRORS-R007 Conflict reasons

The library SHALL report pool and allocation state conflicts as `ErrConflict` with an `OpError.Reason` of `pool_exists`, `pool_not_empty`, `pool_in_use`, `id_reused` or `overlap` according to the conflict.

#### Scenario: ERRORS-R007.S1 Existing pool differs

- **GIVEN** pool creation rejected because the existing pool differs from the requested specification
- **WHEN** the caller inspects the error
- **THEN** `OpError.Reason` is `pool_exists` and `errors.Is` matches `ErrConflict`

#### Scenario: ERRORS-R007.S2 Pool still has allocations

- **GIVEN** pool deletion rejected because allocations remain, including a child-pool carve-out
- **WHEN** the caller inspects the error
- **THEN** `OpError.Reason` is `pool_not_empty` and `errors.Is` matches `ErrConflict`

#### Scenario: ERRORS-R007.S3 Carve-out claimed by a child pool

- **GIVEN** release rejected because the allocation is a carve-out still claimed by its child pool
- **WHEN** the caller inspects the error
- **THEN** `OpError.Reason` is `pool_in_use` and `errors.Is` matches `ErrConflict`

#### Scenario: ERRORS-R007.S4 Identifier reused for a different request

- **GIVEN** allocation rejected because a supplied identifier already belongs to a different request
- **WHEN** the caller inspects the error
- **THEN** `OpError.Reason` is `id_reused` and `errors.Is` matches `ErrConflict`

#### Scenario: ERRORS-R007.S5 Explicit CIDR overlaps a live allocation

- **GIVEN** an explicit allocation rejected because its CIDR overlaps a live allocation
- **WHEN** the caller inspects the error
- **THEN** `OpError.Reason` is `overlap` and `errors.Is` matches `ErrConflict`

### Requirement: ERRORS-R008 Cooldown and child-pool allocation errors

The library SHALL report allocation refused because only cooling space fits as `ErrPoolExhausted` with `OpError.Reason` `cooldown`, and SHALL wrap a parent allocation failure during child-pool creation in a `create pool` `OpError` for the child pool.

#### Scenario: ERRORS-R008.S1 Only cooling space fits

- **GIVEN** allocation rejected because only cooling space fits the requested prefix length
- **WHEN** the caller inspects the error
- **THEN** `OpError.Reason` is `cooldown` and `errors.Is` matches `ErrPoolExhausted`

#### Scenario: ERRORS-R008.S2 Child-pool creation refused by parent cooldown

- **GIVEN** child-pool creation is rejected because only cooling space in its parent fits the requested prefix length
- **WHEN** the caller inspects the error
- **THEN** the outer `OpError` has `Op` equal to `create pool`, `Pool` equal to the child pool identifier, an empty `ID`, and `Reason` equal to `cooldown`, and `errors.Is` matches `ErrPoolExhausted`

#### Scenario: ERRORS-R008.S3 Child-pool creation refused by another parent error

- **GIVEN** child-pool creation is rejected by a parent allocation error whose reason is not `cooldown`
- **WHEN** the caller inspects the error
- **THEN** the outer `OpError` has `Op` equal to `create pool`, `Pool` equal to the child pool identifier, an empty `ID` and an empty `Reason`, and wraps the parent allocation error

### Requirement: ERRORS-R009 Retry exhaustion and incarnation reasons

The library SHALL report an operation that exhausts its bounded attempts, or that detects pool replacement during `UpdatePoolPolicy`, with an `OpError.Reason` of `pool_incomplete`, `pool_create_raced` or `contention` and the matching sentinel.

#### Scenario: ERRORS-R009.S1 Pool creation leaves an incomplete pool

- **GIVEN** pool creation has exhausted its attempts while an incomplete pool remains
- **WHEN** the caller inspects the error
- **THEN** `OpError.Reason` is `pool_incomplete` and `errors.Is` matches `ErrConflict`

#### Scenario: ERRORS-R009.S2 Repeated incarnation mismatch outside pool creation

- **GIVEN** an operation other than pool creation, including `Allocate`, `Release`, `UpdateAllocationMetadata` and `UpdatePoolPolicy`, uses bounded retries and exhausts its attempts after repeatedly encountering different incarnations in the pool document and allocation-state document
- **WHEN** the caller inspects the final error
- **THEN** `OpError.Reason` is `pool_incomplete` and `errors.Is` matches `ErrNotFound`

#### Scenario: ERRORS-R009.S3 Pool creation raced

- **GIVEN** pool creation has exhausted its attempts after a concurrent change interrupted publication
- **WHEN** the caller inspects the final error
- **THEN** `OpError.Reason` is `pool_create_raced` and `errors.Is` matches `ErrConflict`

#### Scenario: ERRORS-R009.S4 Conditional-write contention

- **GIVEN** an operation has exhausted its attempts because of conditional-write contention rather than repeated incarnation mismatches, an incomplete pool during pool creation or a raced pool creation
- **WHEN** the caller inspects the final error
- **THEN** `OpError.Reason` is `contention`, `errors.Is` matches `ErrConflict`, and the last attempt's underlying error remains in the chain

#### Scenario: ERRORS-R009.S5 UpdatePoolPolicy with mismatched or absent allocation state

- **GIVEN** `UpdatePoolPolicy` uses bounded retries and the pool document keeps the incarnation `UpdatePoolPolicy` first read, while the allocation-state document has a different incarnation or stays absent
- **WHEN** the call exhausts its attempts and the caller inspects the error
- **THEN** `OpError.Reason` is `pool_incomplete` and `errors.Is` matches `ErrNotFound`

#### Scenario: ERRORS-R009.S6 Pool replaced during UpdatePoolPolicy

- **GIVEN** a pool is replaced by another incarnation during `UpdatePoolPolicy`
- **WHEN** the call detects the replacement
- **THEN** it returns an error without exhausting its retry budget, with `OpError.Reason` equal to `pool_incomplete` and `errors.Is` matching `ErrNotFound`

### Requirement: ERRORS-R010 Local validation errors

The library SHALL report rejected caller metadata as `ErrInvalidArgument` with reason `invalid_metadata`, SHALL join two or more independent local `Client.Allocate` failures under one outer `OpError` with reason `invalid_request`, and SHALL never render rejected metadata values.

#### Scenario: ERRORS-R010.S1 Invalid metadata

- **GIVEN** a write rejected because caller-supplied pool or allocation metadata violates the metadata limits in `VALIDATION-R006.S1` or `VALIDATION-R006.S2`
- **WHEN** the caller inspects the error
- **THEN** it matches `ErrInvalidArgument`
- **AND** when metadata is the sole failure, `OpError.Reason` is `invalid_metadata`; in an aggregate, the metadata cause carries the `invalid_metadata` reason

#### Scenario: ERRORS-R010.S2 Rejected metadata is not rendered

- **GIVEN** caller-supplied metadata rejected as invalid, alone or within an aggregate
- **WHEN** the error is rendered
- **THEN** no part of its complete rendered text includes the rejected description, label key or label value

#### Scenario: ERRORS-R010.S3 Multiple independent allocation failures

- **GIVEN** an ordinary `Client.Allocate` call with two or more independent local validation failures
- **WHEN** the caller inspects the error
- **THEN** it is one outer `OpError` with the ordinary allocation `Op`, `Pool` and `ID`, `Reason` equal to `invalid_request`, and `Err` equal to `errors.Join` of the causes in the order pool ID, allocation ID or reserved ID, metadata, then request
- **AND** each cause is an `*OpError` keeping its own reason and sentinel, `errors.Is` matches every contained sentinel, and rendering shows the outer context followed by each cause on its own line
