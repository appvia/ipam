## ADDED Requirements

### Requirement: Pool list label filters [CLI-R029]

The CLI SHALL accept repeatable `--label key=value` filters on `pool list` using the label parsing defined by `CLI-R006.S2-S4` and return only usable pools whose labels contain every supplied key-value pair exactly.

#### Scenario: Filter with one exact label in table output [CLI-R029.S1]

- **GIVEN** multiple usable pools with synthetic labels
- **WHEN** an operator runs `pool list --label key=value` in table output mode
- **THEN** the table displays only pools whose value for `key` exactly equals `value`

#### Scenario: Filter with one exact label in JSON output [CLI-R029.S2]

- **GIVEN** multiple usable pools with synthetic labels
- **WHEN** an operator runs `pool list --label key=value` in JSON output mode
- **THEN** the JSON output contains only pools whose value for `key` exactly equals `value`

#### Scenario: Apply multiple filters conjunctively [CLI-R029.S3]

- **GIVEN** usable pools with different combinations of synthetic labels
- **WHEN** an operator supplies more than one distinct `--label key=value` filter to `pool list`
- **THEN** the command displays only pools whose labels contain every supplied key-value pair

#### Scenario: No matching pools in table output [CLI-R029.S4]

- **GIVEN** no usable pool contains every supplied label filter
- **WHEN** an operator runs `pool list` with those filters in table output mode
- **THEN** the command exits successfully and displays an empty table body

#### Scenario: List without filters [CLI-R029.S5]

- **GIVEN** multiple usable pools in ascending ID order
- **WHEN** an operator runs `pool list` without a label filter
- **THEN** the command displays the same pools, order, warnings and output formats as before filtering was supported

#### Scenario: Invalid filter label [CLI-R029.S6]

- **GIVEN** an operator invokes `pool list`
- **WHEN** a label filter lacks a separator, has an empty key or repeats a key
- **THEN** the command exits with status `2` and emits a label diagnostic without listing pools

#### Scenario: No matching pools in JSON output [CLI-R029.S7]

- **GIVEN** no usable pool contains every supplied label filter
- **WHEN** an operator runs `pool list` with those filters in JSON output mode
- **THEN** the command exits successfully and displays `[]`
