## MODIFIED Requirements

### Requirement: Named-range migration [POOLS-R022]

The library and CLI SHALL migrate existing pools to named ranges only through an explicit, idempotent operator action that preserves every address, identity, allocation, carve-out and allocation requester reference.

#### Scenario: Migrate a root pool [POOLS-R022.S1]

- **GIVEN** a pre-migration root pool with one or more CIDRs and existing state
- **WHEN** migration completes
- **THEN** every CIDR has a default name and addresses, identities, policy, metadata and allocations are unchanged
- **AND** the default name for IPv4 is `cidr-v4-` followed by the address bytes as 8 lowercase hexadecimal digits, a hyphen and the prefix length as 2 lowercase hexadecimal digits, and for IPv6 is `cidr-v6-` followed by 32 lowercase hexadecimal digits, a hyphen and 2 lowercase hexadecimal prefix digits, so `192.0.2.0/24` maps to `cidr-v4-c0000200-18`

#### Scenario: Migrate a child pool [POOLS-R022.S2]

- **GIVEN** a pre-migration child pool with a parent carve-out
- **WHEN** migration completes
- **THEN** the child has one named entry, the existing carve-out identity remains valid and the child, parent and all allocations are unchanged

#### Scenario: Migration rerun [POOLS-R022.S3]

- **GIVEN** a migrated pool
- **WHEN** the migration action is run again
- **THEN** it reports no change and alters no stored value, name, identity, allocation or carve-out relationship

#### Scenario: Deterministic default names [POOLS-R022.S4]

- **GIVEN** a root or child pool with one canonical CIDR
- **WHEN** each supported migration surface derives its default name
- **THEN** the same CIDR always produces the same name regardless of entry order, pool identity, store or migration attempt

#### Scenario: Unmigrated pools stay usable [POOLS-R022.S5]

- **GIVEN** an unmigrated pool
- **WHEN** a new client opens, reads or allocates from it before the explicit migration action
- **THEN** the operation succeeds, presents the deterministic default names and no read-only operation persists migration

#### Scenario: Attributed state survives named-range migration and updates [POOLS-R022.S6]

- **GIVEN** an unmigrated pool whose simple allocation state contains requester references in reservations version 3 or allocations version 5
- **WHEN** the operator runs named-range migration, reruns it and later updates the migrated pool's ranges
- **THEN** the first migration writes requester-aware allocations version 5 with named ranges, all requester references and other allocation state intact
- **AND** the rerun changes no stored value and later range updates retain the requester references in requester-aware named-range state
