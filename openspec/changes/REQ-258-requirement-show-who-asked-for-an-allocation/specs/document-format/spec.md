## MODIFIED Requirements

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
