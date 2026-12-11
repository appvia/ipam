# Document format

## Purpose

Defines the JSON documents the library persists for pools and their allocation state, so that any client can read back identities, CIDRs, requests, policy fields and metadata written by another. Pool documents use schema versions 1 and 2, legacy reservations documents use versions 1 and 2, and migrated allocations documents use version 3. Reading rejects unsupported versions and malformed contents with recognisable sentinel errors instead of guessing.

| Document | Path | Versions |
| --- | --- | --- |
| pool | `pools/<pool-id>.json` | 1 for `lowest`, without `strategy`; 2 for `best-fit`, with `strategy` |
| legacy reservations | `reservations/<pool-id>.json` | 1 with cooldown disabled and no release records; 2 with `cooldown` and `released` |
| allocations | `allocations/<pool-id>.json` | 3, written only by `ipam migrate allocations` |

## Requirements

### Requirement: Pool document round trip [DOCUMENT-FORMAT-R001]

The library SHALL store each pool at `pools/<pool-id>.json` with `kind: pool` and retain every pool field across a read and re-serialization.

#### Scenario: Version 1 pool fields are retained [DOCUMENT-FORMAT-R001.S1]

- **GIVEN** a valid version 1 pool document
- **WHEN** it is read and serialized again
- **THEN** its `schema_version`, `kind`, `pool_id`, `incarnation`, `family`, `cidrs`, `parent`, `description` and `labels` are retained
- **AND** a parent's `pool_id` and `allocation_id` are retained when present

### Requirement: Allocation state round trip [DOCUMENT-FORMAT-R002]

The library SHALL store a pool's allocations as an object keyed by allocation ID and retain every allocation field across a read and re-serialization.

#### Scenario: Version 1 reservations fields are retained [DOCUMENT-FORMAT-R002.S1]

- **GIVEN** a valid version 1 reservations document containing ordinary allocations and carve-outs
- **WHEN** it is read and serialized again
- **THEN** it retains `schema_version`, `kind`, `pool_id`, `incarnation` and the allocation-ID-keyed `allocations` object, with each entry's `request`, `cidr`, `description`, `labels` and `created_at`
- **AND** each request retains its `kind` and its applicable `prefix_length` or `cidr`

#### Scenario: UUIDv7 allocation IDs are preserved [DOCUMENT-FORMAT-R002.S2]

- **GIVEN** an allocation identified by a valid UUIDv7
- **WHEN** its allocation state document is serialized and read back
- **THEN** the allocation is returned under the same ID and no additional allocation is introduced

#### Scenario: Zero prefix length request omits empty fields [DOCUMENT-FORMAT-R002.S3]

- **GIVEN** a valid `next` request for a prefix length of 0
- **WHEN** its allocation state is serialized and read back
- **THEN** the request omits the zero-valued `prefix_length` and empty `cidr` JSON fields
- **AND** it reads back with prefix length 0

### Requirement: Canonical serialized form [DOCUMENT-FORMAT-R003]

The library SHALL serialize documents as JSON indented with 2 spaces per level and ending with 1 newline, with labels always an object and without backend fields.

#### Scenario: Unchanged documents re-encode byte-identically [DOCUMENT-FORMAT-R003.S1]

- **GIVEN** any checked-in pool or reservations golden document for versions 1 and 2
- **WHEN** it is decoded and re-encoded without changes
- **THEN** the bytes are identical
- **AND** version 1 output does not gain `strategy`, `cooldown` or `released` fields

#### Scenario: Nil labels serialize as an empty object [DOCUMENT-FORMAT-R003.S2]

- **GIVEN** a pool or allocation whose labels are nil
- **WHEN** its document is serialized
- **THEN** its `labels` value is an empty JSON object rather than `null`

#### Scenario: Backend fields are never serialized [DOCUMENT-FORMAT-R003.S3]

- **GIVEN** pool and allocation state data to persist
- **WHEN** their documents are serialized
- **THEN** neither document includes backend `etag`, `owner` or `key` fields
- **AND** the pool document does not contain an `allocations` field

### Requirement: Tolerant reading of stored metadata and unknown fields [DOCUMENT-FORMAT-R004]

The library SHALL read null or absent labels as an empty map, accept stored metadata beyond caller-write limits and ignore unrecognised fields on read, and SHALL NOT retain unrecognised fields on write.

#### Scenario: Null or absent labels read as an empty map [DOCUMENT-FORMAT-R004.S1]

- **GIVEN** a stored pool with `"labels": null` or a stored allocation with no `labels` field
- **WHEN** the document is read
- **THEN** the corresponding labels are a non-nil empty map

#### Scenario: Unrecognised fields are ignored and dropped [DOCUMENT-FORMAT-R004.S2]

- **GIVEN** an otherwise valid document containing an unrecognised JSON field other than the version-forbidden `strategy`, `cooldown` and `released` fields
- **WHEN** it is decoded and re-encoded
- **THEN** that field does not cause rejection and is not retained in the output

#### Scenario: Metadata beyond write limits is still readable [DOCUMENT-FORMAT-R004.S3]

- **GIVEN** a stored pool or allocation with valid JSON description and labels outside the caller-write metadata limits
- **WHEN** the corresponding record is read with `GetPool`, `ListPools`, `GetAllocation` or `ListAllocations`
- **THEN** the description and label entries are retained and are not rejected for exceeding those write limits

### Requirement: Pool strategy and version selection [DOCUMENT-FORMAT-R005]

The library SHALL write a `lowest` pool as version 1 without `strategy` and a `best-fit` pool as version 2 with `strategy`, and SHALL reject pool documents whose strategy does not match their version.

#### Scenario: Strategy selects the pool version [DOCUMENT-FORMAT-R005.S1]

- **GIVEN** a pool using `lowest` or `best-fit`
- **WHEN** its pool document is serialized
- **THEN** `lowest` uses version 1 without a `strategy` field and `best-fit` uses version 2 with `"strategy": "best-fit"`
- **AND** reading a version 1 pool supplies `lowest` as its strategy

#### Scenario: Version 2 lowest is rewritten as version 1 [DOCUMENT-FORMAT-R005.S2]

- **GIVEN** a valid version 2 pool document with `"strategy": "lowest"`
- **WHEN** a caller reads it and the pool document is next serialized
- **THEN** its strategy reads as `lowest`
- **AND** the next write uses version 1 without a `strategy` field, even without a policy change

#### Scenario: Strategy and version mismatch is rejected [DOCUMENT-FORMAT-R005.S3]

- **GIVEN** a version 1 pool document containing `strategy`, or a version 2 pool document with an absent or empty `strategy`
- **WHEN** a caller reads it
- **THEN** reading fails with an error identifiable as `ipam.ErrInvalidArgument` rather than ignoring the mismatch or supplying a strategy

#### Scenario: Unknown strategy is rejected [DOCUMENT-FORMAT-R005.S4]

- **GIVEN** a version 2 pool whose non-empty `strategy` is neither `lowest` nor `best-fit`
- **WHEN** a caller reads it, or such a strategy is serialized
- **THEN** the operation fails with an error identifiable as `ipam.ErrInvalidArgument`

### Requirement: Cooldown state and reservations version selection [DOCUMENT-FORMAT-R006]

The library SHALL write a legacy reservations document as version 1 exactly when cooldown is disabled and there are no release records, and otherwise as version 2 with `cooldown` and `released`, independently of the pool document's version.

#### Scenario: Cooldown state selects the reservations version [DOCUMENT-FORMAT-R006.S1]

- **GIVEN** reservations with cooldown enabled or disabled and with or without release records
- **WHEN** they are serialized
- **THEN** the document uses version 1 exactly when cooldown is disabled and there are no release records, and otherwise uses version 2 with `cooldown` and `released`
- **AND** a version 2 document with disabled cooldown writes `"cooldown": null`
- **AND** this choice is independent of the pool document's version

#### Scenario: Version 2 fields are read [DOCUMENT-FORMAT-R006.S2]

- **GIVEN** valid version 2 pool and reservations documents
- **WHEN** they are read
- **THEN** the pool's stored `strategy`, the reservations' cooldown `mode` and integer `seconds`, and the `released` CIDR-to-expiry entries are available without being discarded

#### Scenario: Empty version 2 reservations downgrade on write [DOCUMENT-FORMAT-R006.S3]

- **GIVEN** stored version 2 reservations containing `"allocations": {}`, `"cooldown": null` and `"released": {}`
- **WHEN** a caller reads them and the reservations document is next written
- **THEN** reading succeeds with cooldown disabled and no release records
- **AND** the next write is version 1 without `cooldown` or `released`

#### Scenario: Absent cooldown reads as disabled [DOCUMENT-FORMAT-R006.S4]

- **GIVEN** otherwise valid version 2 reservations with a `released` object but no `cooldown` field
- **WHEN** a caller reads them
- **THEN** cooldown is disabled, as it is for an explicit JSON `null`

#### Scenario: Version 1 reservations reject policy fields [DOCUMENT-FORMAT-R006.S5]

- **GIVEN** a version 1 reservations document containing `cooldown` or `released`, even with `null` cooldown or `{}` released
- **WHEN** a caller reads it
- **THEN** reading fails with an error identifiable as `ipam.ErrInvalidArgument`

#### Scenario: Version 2 collections must be objects [DOCUMENT-FORMAT-R006.S6]

- **GIVEN** version 2 reservations with `"allocations": null`, or with `released` absent or `null`
- **WHEN** a caller reads them
- **THEN** reading fails with an error identifiable as `ipam.ErrInvalidArgument`

### Requirement: Cooldown and release record validation [DOCUMENT-FORMAT-R007]

The library SHALL persist cooldown as a nullable object with a `mode` and an integer number of `seconds` at 1-second resolution, and release records as canonical CIDRs mapped to UTC RFC3339Nano expiry strings, rejecting invalid values.

#### Scenario: Invalid release records are rejected [DOCUMENT-FORMAT-R007.S1]

- **GIVEN** version 2 reservations with a malformed or non-canonical release-record CIDR, or an expiry that cannot be parsed as an RFC3339Nano timestamp
- **WHEN** a caller reads them
- **THEN** reading fails with an error identifiable as `ipam.ErrInvalidArgument`
- **AND** serialization rejects invalid or non-canonical release CIDRs and zero-valued expiry times

#### Scenario: Expiry times are normalised to UTC [DOCUMENT-FORMAT-R007.S2]

- **GIVEN** valid release-record expiry times
- **WHEN** reservations are read or serialized
- **THEN** those expiry times are normalised to UTC
- **AND** serialized expiry strings use RFC3339Nano formatting

#### Scenario: Invalid stored cooldown is rejected [DOCUMENT-FORMAT-R007.S3]

- **GIVEN** a non-null stored cooldown with an empty mode, a mode other than `strict` or `fit-aware`, or seconds outside the range defined in `ALLOCATION-POLICY-R003.S1`
- **WHEN** a caller reads it
- **THEN** reading fails with an error identifiable as `ipam.ErrInvalidArgument`

### Requirement: Schema version and envelope validation [DOCUMENT-FORMAT-R008]

The library SHALL read only the schema versions defined for each document kind, never interpret one kind as another, and reject malformed envelopes.

#### Scenario: Unsupported pool schema version [DOCUMENT-FORMAT-R008.S1]

- **GIVEN** a pool document declaring an integer schema version other than 1 or 2, and not the version 3 named-range form of a migrated pool (`POOLS-R022`, `POOLS-R023`)
- **WHEN** a caller reads that pool document
- **THEN** reading fails with an error identifiable as `ipam.ErrUnsupportedSchema` rather than treating the document as version 1

#### Scenario: Unsupported reservations schema version [DOCUMENT-FORMAT-R008.S2]

- **GIVEN** a reservations document declaring an integer schema version other than 1 or 2
- **WHEN** a caller reads those reservations
- **THEN** reading fails with an error identifiable as `ipam.ErrUnsupportedSchema`

#### Scenario: Truncated, wrong kind or mismatched pool ID [DOCUMENT-FORMAT-R008.S3]

- **GIVEN** either document with truncated JSON, the wrong `kind`, or a `pool_id` that differs from the requested pool
- **WHEN** a caller reads it
- **THEN** reading fails with an error identifiable as `ipam.ErrInvalidArgument`

#### Scenario: Missing schema version [DOCUMENT-FORMAT-R008.S4]

- **GIVEN** a pool document with no `schema_version`
- **WHEN** a caller reads it
- **THEN** reading fails with an error identifiable as `ipam.ErrInvalidArgument` instead of assigning a default version

#### Scenario: Malformed JSON values [DOCUMENT-FORMAT-R008.S5]

- **GIVEN** a stored document with `"schema_version": null`, a string or fractional `schema_version`, a numeric `labels` value, or an allocation's invalid `created_at` timestamp string
- **WHEN** a caller reads that document
- **THEN** reading fails with an error identifiable as `ipam.ErrInvalidArgument` rather than treating the value as an unsupported integer version

#### Scenario: Missing allocations collection [DOCUMENT-FORMAT-R008.S6]

- **GIVEN** a version 1 reservations document with absent or null `allocations`, or a version 2 reservations document with absent `allocations`
- **WHEN** a caller reads it
- **THEN** reading fails with an error identifiable as `ipam.ErrInvalidArgument`

### Requirement: Identity validation at the document boundary [DOCUMENT-FORMAT-R009]

The library SHALL validate incarnations, allocation IDs, carve-out IDs and parent references when reading and serializing documents.

#### Scenario: Invalid incarnation is rejected [DOCUMENT-FORMAT-R009.S1]

- **GIVEN** a pool or allocation state document with an absent or invalid incarnation rather than a 32-character lowercase hexadecimal value
- **WHEN** a caller reads it, or such an incarnation is serialized
- **THEN** the operation fails with an error identifiable as `ipam.ErrInvalidArgument`

#### Scenario: Carve-out ID format [DOCUMENT-FORMAT-R009.S2]

- **GIVEN** a carve-out ID of the form `pool:<child-id>:<incarnation>`
- **WHEN** it is serialized and read
- **THEN** a valid ID is accepted
- **AND** serialization rejects a missing incarnation, a 16-character incarnation, uppercase hexadecimal, or a non-hexadecimal character with `ipam.ErrInvalidArgument`

#### Scenario: Allocation keys must be valid IDs [DOCUMENT-FORMAT-R009.S3]

- **GIVEN** an allocation whose map key differs from its ID, or a stored allocation key that is neither a canonical UUID nor a valid `pool:<child-id>:<incarnation>` ID
- **WHEN** the reservations are serialized or read respectively
- **THEN** the operation fails with an error identifiable as `ipam.ErrInvalidArgument`

#### Scenario: Invalid parent reference [DOCUMENT-FORMAT-R009.S4]

- **GIVEN** a stored pool document with an invalid parent `pool_id`, or a parent `allocation_id` that does not have the form `pool:<this-pool-id>:<valid-incarnation>`
- **WHEN** a caller reads it
- **THEN** reading fails with an error identifiable as `ipam.ErrInvalidArgument`

### Requirement: CIDR and request validation at the document boundary [DOCUMENT-FORMAT-R010]

The library SHALL validate stored pool CIDRs, assigned CIDRs and allocation requests when reading and serializing documents.

#### Scenario: Invalid assigned CIDR [DOCUMENT-FORMAT-R010.S1]

- **GIVEN** an allocation whose stored assigned CIDR is malformed or not in canonical form
- **WHEN** its reservations are read
- **THEN** reading fails with an error identifiable as `ipam.ErrInvalidCIDR`
- **AND** serialization rejects an invalid or non-canonical assigned CIDR

#### Scenario: Next request prefix length bounds [DOCUMENT-FORMAT-R010.S2]

- **GIVEN** a stored `next` allocation request
- **WHEN** its reservations are read
- **THEN** prefix lengths from 0 through 128 inclusive are accepted at the document boundary when no request CIDR is supplied, independent of family-specific allocation validity
- **AND** a negative prefix length, a prefix length greater than 128, or a non-empty request CIDR fails with `ipam.ErrInvalidArgument`

#### Scenario: Invalid explicit request [DOCUMENT-FORMAT-R010.S3]

- **GIVEN** a stored `explicit` allocation request with a malformed or non-canonical request CIDR, or a non-zero `prefix_length`
- **WHEN** its reservations are read
- **THEN** reading fails with an error identifiable as `ipam.ErrInvalidCIDR`, including the non-zero `prefix_length` case
- **AND** serialization rejects such a request

#### Scenario: Unknown request kind [DOCUMENT-FORMAT-R010.S4]

- **GIVEN** an allocation request whose `kind` is neither `next` nor `explicit`
- **WHEN** its reservations are read
- **THEN** reading fails with an error identifiable as `ipam.ErrInvalidArgument`
- **AND** serialization rejects an unknown request kind

#### Scenario: Invalid stored pool CIDRs [DOCUMENT-FORMAT-R010.S5]

- **GIVEN** a stored pool document with an empty CIDR list, an unparseable or zoned CIDR, mixed address families, overlapping CIDRs, or a non-zero `family` that does not match its CIDRs
- **WHEN** a caller reads it
- **THEN** reading fails with an error identifiable as `ipam.ErrInvalidCIDR`

### Requirement: Allocations storage migration [DOCUMENT-FORMAT-R011]

The CLI SHALL migrate legacy `reservations/<pool-id>.json` documents to `allocations/<pool-id>.json` documents with `schema_version: 3` and `kind: allocations` only through the explicit, idempotent `ipam migrate allocations` command, using storage conditional writes as the only correctness mechanism.

#### Scenario: Migration preserves allocation state [DOCUMENT-FORMAT-R011.S1]

- **GIVEN** a previous-release store containing a valid pool at `pools/tenant-a.json` and allocation state at `reservations/tenant-a.json`
- **WHEN** the operator runs `ipam migrate allocations` and the migration completes
- **THEN** the pool document is unchanged
- **AND** the allocation state is semantically preserved in an `allocations/tenant-a.json` document with `schema_version: 3` and `kind: allocations`, with absent version 1 cooldown and release-record state written as `null` and `{}`
- **AND** the legacy document is removed

#### Scenario: Migrated store remains usable and refuses both keys [DOCUMENT-FORMAT-R011.S2]

- **GIVEN** a store written by the previous release
- **WHEN** the operator runs `ipam migrate allocations`
- **THEN** every pool and its allocation state remain readable and writable
- **AND** new allocation-state writes use `allocations/<pool-id>.json`
- **AND** a store holding both `reservations/<pool-id>.json` and `allocations/<pool-id>.json` for a pool is refused as an incomplete migration without any write

#### Scenario: Conditional cutover fails closed [DOCUMENT-FORMAT-R011.S3]

- **GIVEN** the operator has acknowledged that legacy writers are stopped
- **WHEN** `ipam migrate allocations` migrates a pool
- **THEN** it creates the version 3 document with `CreateIfAbsent` and removes the legacy document last with `DeleteIfMatch`, carrying each observed storage version forward unchanged
- **AND** a stale condition, a differing object or an uncertain result fails closed without relying on a process-local lock, object-storage rename, unversioned put or out-of-band lease
