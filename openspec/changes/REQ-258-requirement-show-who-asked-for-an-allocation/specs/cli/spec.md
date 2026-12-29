## ADDED Requirements

### Requirement: Display allocation requester references [CLI-R029]

The CLI SHALL accept `--requester-ref` on `alloc create`, pass the value through as allocation metadata and display `requester_ref` for allocation create, get and list output in JSON and table formats, while existing allocations without a reference remain visible.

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
