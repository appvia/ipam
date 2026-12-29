## ADDED Requirements

### Requirement: Immutable requester reference [ALLOCATIONS-R010]

The library SHALL record an optional non-personal requester reference when an allocation is created, return that reference with the allocation and keep it unchanged for the allocation's lifetime, while treating an omitted reference as empty.

#### Scenario: Record and retrieve a requester reference [ALLOCATIONS-R010.S1]

- **GIVEN** a caller creates an ordinary allocation with a valid non-personal requester reference
- **WHEN** the caller retrieves or lists the allocation
- **THEN** the returned allocation contains the supplied requester reference unchanged

#### Scenario: Existing allocation without a reference [ALLOCATIONS-R010.S2]

- **GIVEN** an existing allocation whose record has no requester reference
- **WHEN** the caller retrieves or lists the allocation
- **THEN** the operation succeeds and the allocation's requester reference is empty

#### Scenario: Requester reference is immutable [ALLOCATIONS-R010.S3]

- **GIVEN** an ordinary allocation with a stored requester reference
- **WHEN** the caller updates its description and labels or repeats its ID and canonical network request with a different requester reference
- **THEN** the stored requester reference remains unchanged
