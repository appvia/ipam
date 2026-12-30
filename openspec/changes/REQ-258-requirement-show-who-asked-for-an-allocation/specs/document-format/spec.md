## MODIFIED Requirements

### Requirement: Cooldown state and reservations version selection [DOCUMENT-FORMAT-R006]

The library SHALL write legacy reservations as version 1 exactly when cooldown is disabled, there are no release records and the document has never been requester-aware, as version 2 with `cooldown` and `released` when requester-unaware state needs policy fields, and as requester-aware version 3 when it contains a requester reference or was already requester-aware, independently of the pool document's version.

#### Scenario: Cooldown state selects the reservations version [DOCUMENT-FORMAT-R006.S1]

- **GIVEN** requester-unaware reservations with cooldown enabled or disabled and with or without release records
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

#### Scenario: Attributed reservations select version 3 [DOCUMENT-FORMAT-R006.S7]

- **GIVEN** reservations containing an ordinary allocation with a nonempty requester reference, or reservations already using requester-aware version 3
- **WHEN** the reservations are written
- **THEN** the document uses schema version 3 with `cooldown`, `released` and requester references
- **AND** later writes never downgrade it, including after the last attributed allocation is released

### Requirement: Schema version and envelope validation [DOCUMENT-FORMAT-R008]

The library SHALL read only the schema versions defined for each document kind, never interpret one kind as another, and reject malformed envelopes.

#### Scenario: Unsupported pool schema version [DOCUMENT-FORMAT-R008.S1]

- **GIVEN** a pool document declaring an integer schema version other than 1 or 2, and not the version 3 named-range form of a migrated pool (`POOLS-R022`, `POOLS-R023`)
- **WHEN** a caller reads that pool document
- **THEN** reading fails with an error identifiable as `ipam.ErrUnsupportedSchema` rather than treating the document as version 1

#### Scenario: Unsupported reservations schema version [DOCUMENT-FORMAT-R008.S2]

- **GIVEN** a reservations document declaring an integer schema version other than 1, 2 or the requester-aware version 3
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

- **GIVEN** a version 1 reservations document with absent or null `allocations`, or a version 2 or 3 reservations document with absent `allocations`
- **WHEN** a caller reads it
- **THEN** reading fails with an error identifiable as `ipam.ErrInvalidArgument`

### Requirement: Allocations storage migration [DOCUMENT-FORMAT-R011]

The CLI SHALL migrate legacy `reservations/<pool-id>.json` documents to `allocations/<pool-id>.json` documents only through the explicit, idempotent `ipam migrate allocations` command, using storage conditional writes as the only correctness mechanism, preserving requester references and selecting schema version 3 for unattributed legacy state and version 5 for attributed state.

#### Scenario: Migration preserves allocation state [DOCUMENT-FORMAT-R011.S1]

- **GIVEN** a previous-release store containing a valid pool at `pools/tenant-a.json` and unattributed allocation state at `reservations/tenant-a.json`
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
- **THEN** it creates the version 3 or attributed version 5 target document with `CreateIfAbsent` and removes the legacy document last with `DeleteIfMatch`, carrying each observed storage version forward unchanged
- **AND** a stale condition, a differing object or an uncertain result fails closed without relying on a process-local lock, object-storage rename, unversioned put or out-of-band lease

#### Scenario: Attributed reservations migrate without loss [DOCUMENT-FORMAT-R011.S4]

- **GIVEN** a valid schema version 3 reservations document containing a requester reference
- **WHEN** the operator migrates allocation storage
- **THEN** the resulting allocations document uses schema version 5
- **AND** every allocation field, including the requester reference, is preserved

## ADDED Requirements

### Requirement: Requester reference persistence [DOCUMENT-FORMAT-R012]

Allocation-state documents SHALL persist an ordinary allocation's optional `requester_ref` in requester-aware schema versions, leave legacy unattributed formats byte-compatible, reject the field in versions that do not define it and preserve the simple or named-range allocation-state shape when upgrading.

#### Scenario: Unattributed formats remain compatible [DOCUMENT-FORMAT-R012.S1]

- **GIVEN** a valid version 1 or 2 reservations document, or a version 3 or 4 allocations document, whose ordinary allocations have no `requester_ref`
- **WHEN** the document is decoded and serialized again
- **THEN** the document retains its original schema version and bytes
- **AND** those allocations read with an empty requester reference

#### Scenario: First requester reference upgrades the source format [DOCUMENT-FORMAT-R012.S2]

- **GIVEN** an ordinary allocation with a valid nonempty requester reference is added to a reservations version 1 or 2, allocations version 3 or allocations version 4 document
- **WHEN** that allocation write succeeds
- **THEN** reservations state is written as version 3 and allocations state is written as version 5
- **AND** the resulting version 5 document remains without named ranges when its source was version 3, while a version 4 named-range source retains its `ranges` and `range_revision`
- **AND** all pre-existing allocation state and the new `requester_ref` are retained

#### Scenario: Attributed documents remain requester-aware [DOCUMENT-FORMAT-R012.S3]

- **GIVEN** a valid attributed reservations version 3 or allocations version 5 document
- **WHEN** it is decoded, serialized and later changed by a supported allocation operation
- **THEN** the requester references and all other allocation state survive
- **AND** the document does not downgrade to a version that cannot represent requester references

#### Scenario: Older formats and clients fail closed [DOCUMENT-FORMAT-R012.S4]

- **GIVEN** `requester_ref` appears in a reservations version 1 or 2, or allocations version 3 or 4 document, or an attributed version 3 reservations or version 5 allocations document is read by an older client
- **WHEN** the document is read or written
- **THEN** the operation fails as invalid or unsupported schema respectively
- **AND** it does not silently drop requester attribution or change stored state
