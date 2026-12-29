## ADDED Requirements

### Requirement: Pool list ID-only output [CLI-R029]

The CLI SHALL let `pool list --ids-only` print exactly the readable pool IDs in ascending ID order, one per line on stdout, without a header or other stdout content.

#### Scenario: Print only listed pool IDs [CLI-R029.S1]

- **GIVEN** readable pools in a backend whose IDs are not necessarily returned by storage in ascending order
- **WHEN** the operator runs `ipam pool list --ids-only`
- **THEN** the command exits with status `0`
- **AND** stdout contains exactly the listed pool IDs in ascending order, one ID per line, with no header or other output
- **AND** existing stderr diagnostics, including unsupported-schema warnings, remain applicable

#### Scenario: Print nothing for an empty list [CLI-R029.S2]

- **GIVEN** a backend with no readable pools
- **WHEN** the operator runs `ipam pool list --ids-only`
- **THEN** the command exits with status `0`
- **AND** stdout is empty

#### Scenario: Reject an explicit output format [CLI-R029.S3]

- **GIVEN** a `pool list --ids-only` invocation
- **WHEN** the operator also supplies `--output` or `-o`
- **THEN** the CLI rejects the invocation as malformed with status `2`
- **AND** the command does not access the backend
