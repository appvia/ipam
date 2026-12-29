## MODIFIED Requirements

### Requirement: JSON output [CLI-R007]

The CLI SHALL, with `-o json`, write individual records as JSON objects and collections as JSON arrays on stdout using fixed key sets for pools, allocations and acknowledgements.

#### Scenario: Record schemas [CLI-R007.S1]

- **GIVEN** successful create, get, update or list commands with `-o json`
- **WHEN** the command displays records
- **THEN** individual records are JSON objects and lists are JSON arrays
- **AND** pool objects without a cooldown have the keys `id`, `family`, `ranges`, `cidrs`, `description`, `labels` and `strategy`, with `parent` added for child pools, and `family` is the JSON number `4` or `6`
- **AND** allocation objects have the keys `id`, `pool_id`, `cidr`, `request`, `description`, `labels`, `created_at` and `requester_ref`
- **AND** an unlabelled pool or allocation has `labels: {}`, and `created_at` is an RFC3339-compatible timestamp

#### Scenario: Empty collections [CLI-R007.S2]

- **GIVEN** no pools, or an existing pool with no allocations
- **WHEN** the operator lists the corresponding collection with JSON output
- **THEN** stdout contains `[]`, not `null`

#### Scenario: Allocation request and timestamp [CLI-R007.S3]

- **GIVEN** allocation JSON output
- **WHEN** the allocation is displayed
- **THEN** a `next` request contains `kind` and `prefix_length` without `cidr`, and an `explicit` request contains `kind` and `cidr` without `prefix_length`
- **AND** `created_at` is formatted in UTC using RFC3339Nano

#### Scenario: Delete and release acknowledgements [CLI-R007.S4]

- **GIVEN** a successful pool deletion or allocation release
- **WHEN** acknowledgement output is emitted
- **THEN** JSON contains the supplied identifying arguments and `deleted: true` or `released: true`, respectively
- **AND** table mode prints `deleted pool <id>` or `released allocation <id> from pool <pool>`
- **AND** the release acknowledgement echoes the supplied arguments and is also emitted when the supplied ID was not in the pool

#### Scenario: Named ranges in pool JSON [CLI-R007.S5]

- **GIVEN** a pool displayed with `-o json`
- **WHEN** the pool object is written
- **THEN** its `ranges` value is an object mapping each range name to its CIDR
- **AND** a pool that has not been migrated shows the default names defined in `POOLS-R022.S5`

### Requirement: Table output [CLI-R008]

The CLI SHALL default to table output on stdout, with fixed pool and allocation columns.

#### Scenario: Default table output [CLI-R008.S1]

- **GIVEN** successful pool or allocation commands without an output flag
- **WHEN** records are displayed
- **THEN** the output is a table: pool output includes comma-separated CIDRs and `key=value` labels, and allocation output exposes ID, CIDR, requester reference, creation time, description and labels columns

#### Scenario: Table columns and formatting [CLI-R008.S2]

- **GIVEN** table output
- **WHEN** pools or allocations are displayed
- **THEN** pool columns are `ID`, `FAMILY`, `RANGES`, `CIDRS`, `PARENT`, `STRATEGY`, `COOLDOWN`, `DESCRIPTION` and `LABELS`, in that order, and allocation columns are `ID`, `CIDR`, `REQUESTER_REF`, `CREATED_AT`, `DESCRIPTION` and `LABELS`
- **AND** pool family is displayed as `IPv4` or `IPv6`; absent parents, cooldowns, descriptions, requester references and label sets display as `-`; labels are displayed in ascending key order, separated by commas

#### Scenario: Named ranges in pool tables [CLI-R008.S3]

- **GIVEN** a pool displayed in table output
- **WHEN** its `RANGES` column is written
- **THEN** each range appears as `name=CIDR`, with entries separated by commas

## ADDED Requirements

### Requirement: Display allocation requester references [CLI-R029]

The CLI SHALL accept `--requester-ref` on `alloc create`, pass the non-personal value through during creation and display `requester_ref` for allocation create, get, list and update output in JSON and table formats, while existing allocations without a reference remain visible.

#### Scenario: Create and retrieve with a requester reference [CLI-R029.S1]

- **GIVEN** an existing pool and a valid non-personal request or ticket reference
- **WHEN** the operator runs `alloc create` with `--requester-ref` and then runs `alloc get`
- **THEN** create and get output show the same requester reference in JSON and table formats

#### Scenario: List shows requester references [CLI-R029.S2]

- **GIVEN** allocations with and without requester references
- **WHEN** the operator runs `alloc list`
- **THEN** table output includes a requester-reference column and JSON output includes `requester_ref` for every allocation

#### Scenario: Requester reference remains unchanged on update [CLI-R029.S3]

- **GIVEN** an allocation with a requester reference
- **WHEN** the operator updates its description or labels
- **THEN** the displayed allocation retains the same requester reference

#### Scenario: Legacy allocation output remains usable [CLI-R029.S4]

- **GIVEN** an existing allocation whose record has no requester reference
- **WHEN** the operator retrieves or lists it
- **THEN** the command succeeds and displays an empty reference
