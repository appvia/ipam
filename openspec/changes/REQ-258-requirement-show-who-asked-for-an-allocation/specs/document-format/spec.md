## ADDED Requirements

### Requirement: Requester reference persistence [DOCUMENT-FORMAT-R012]

The allocation-state document SHALL preserve an ordinary allocation's optional `requester_ref` in schema version 4, and SHALL continue to read and serialize schema version 3 documents in which that field is absent without adding the field or changing their version.

#### Scenario: Requester reference round trip [DOCUMENT-FORMAT-R012.S1]

- **GIVEN** a valid version 4 allocation-state document containing an ordinary allocation with `requester_ref`
- **WHEN** the document is decoded and serialized again
- **THEN** the same requester reference is retained on that allocation

#### Scenario: Allocations without requester references remain compatible [DOCUMENT-FORMAT-R012.S2]

- **GIVEN** an existing valid version 3 allocation-state document whose ordinary allocation has no `requester_ref`
- **WHEN** the document is decoded and serialized again
- **THEN** the allocation remains usable with an empty requester reference and gains no `requester_ref` field
- **AND** the document remains schema version 3

#### Scenario: First requester reference upgrades the document [DOCUMENT-FORMAT-R012.S3]

- **GIVEN** a valid version 3 allocation-state document and a new ordinary allocation with a nonempty requester reference
- **WHEN** the allocation write succeeds
- **THEN** the document is schema version 4 and preserves all pre-existing allocation state
- **AND** the new allocation's `requester_ref` is retained
