## ADDED Requirements

### Requirement: Requester reference validation [VALIDATION-R012]

The library SHALL accept an omitted or valid requester reference on allocation creation and SHALL reject an invalid reference with an error matching `ErrInvalidArgument` before changing stored state.

#### Scenario: Valid requester reference [VALIDATION-R012.S1]

- **GIVEN** a requester reference that is omitted or contains valid UTF-8, no Unicode control characters, and at most 256 bytes
- **WHEN** the caller creates an allocation
- **THEN** the requester reference is accepted

#### Scenario: Invalid requester reference changes nothing [VALIDATION-R012.S2]

- **GIVEN** a requester reference that is invalid UTF-8, contains a Unicode control character or exceeds 256 bytes
- **WHEN** the caller creates an allocation
- **THEN** allocation fails with an error matching `ErrInvalidArgument`
- **AND** no allocation state changes
