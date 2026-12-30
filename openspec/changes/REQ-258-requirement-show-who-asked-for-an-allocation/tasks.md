# Tasks: Show who asked for an allocation

The lane-1 slice separates the immutable allocation field, validation, persistence, named-range migration and CLI surface by capability. The existing `.github/workflows/test.yml` runs tests on `pull_request`, so no CI Enabler is needed.

## Feature: Allocation requester references

```yaml
kind: feature
title: Allocation requester references
parent: REQ-000258
repo: appvia/ipam
area: ipam
size: S
autonomy: Agent-led
risk: low
spec_path: openspec/specs/allocations/spec.md
what_to_build: Record and return an optional immutable non-personal request or ticket reference on allocations.
acceptance:
  - ALLOCATIONS-R010.S1
  - ALLOCATIONS-R010.S2
  - ALLOCATIONS-R010.S3
constraints:
  - The reference is optional and immutable for the allocation's lifetime.
test_expectations: []
hints:
  - openspec/changes/REQ-258-requirement-show-who-asked-for-an-allocation/design.md
depends_on: []
```

### Story: Add immutable requester references to allocations

```yaml
kind: story
title: Add immutable requester references to allocations
parent: Allocation requester references
repo: appvia/ipam
area: ipam
size: S
autonomy: Agent-led
risk: low
spec_path: openspec/specs/allocations/spec.md
what_to_build: Add an optional requester reference to ordinary allocation creation and snapshots, preserve it across retrieval and metadata update, and keep idempotent replay from replacing the stored value.
acceptance:
  - "ALLOCATIONS-R010.S1: Record and retrieve a requester reference"
  - "ALLOCATIONS-R010.S2: Existing allocation without a reference"
  - "ALLOCATIONS-R010.S3: Requester reference is immutable"
constraints:
  - Do not add requester attribution to pool records or child-pool creation.
test_expectations:
  - "ALLOCATIONS-R010.S1 test: allocation creation, get and list return the supplied synthetic requester reference."
  - "ALLOCATIONS-R010.S2 test: records without the field retrieve and list successfully with an empty reference."
  - "ALLOCATIONS-R010.S3 test: metadata update and same-ID replay leave a different proposed reference unable to replace the stored value."
hints:
  - allocation.go
  - types.go
  - client_test.go
depends_on: []
executor: implementer-high
```

## Feature: Requester reference validation

```yaml
kind: feature
title: Requester reference validation
parent: REQ-000258
repo: appvia/ipam
area: ipam
size: S
autonomy: Agent-led
risk: low
spec_path: openspec/specs/validation/spec.md
what_to_build: Reject invalid caller-supplied requester references before allocation state changes.
acceptance:
  - VALIDATION-R012.S1
  - VALIDATION-R012.S2
constraints:
  - Accept omitted references and enforce only the bounded, single-line reference format.
test_expectations: []
hints:
  - openspec/changes/REQ-258-requirement-show-who-asked-for-an-allocation/design.md
depends_on: []
```

### Story: Validate requester references

```yaml
kind: story
title: Validate requester references
parent: Requester reference validation
repo: appvia/ipam
area: ipam
size: S
autonomy: Agent-led
risk: low
spec_path: openspec/specs/validation/spec.md
what_to_build: Validate an optional requester reference on allocation creation, accepting UTF-8 values up to 256 bytes without control characters and returning the existing invalid-argument category otherwise.
acceptance:
  - "VALIDATION-R012.S1: Valid requester reference"
  - "VALIDATION-R012.S2: Invalid requester reference changes nothing"
constraints:
  - Invalid requester references must not change stored state.
  - Apply caller-write limits only to supplied requester references, not historical stored data.
test_expectations:
  - "VALIDATION-R012.S1 test: omitted and synthetic valid UTF-8 requester references are accepted."
  - "VALIDATION-R012.S2 test: invalid UTF-8, control characters and 257-byte references fail with ErrInvalidArgument and leave state unchanged."
hints:
  - validate.go
  - metadata_test.go
depends_on: []
executor: implementer-high
```

## Feature: Requester reference persistence

```yaml
kind: feature
title: Requester reference persistence
parent: REQ-000258
repo: appvia/ipam
area: ipam
size: M
autonomy: Agent-led
risk: low
spec_path: openspec/specs/document-format/spec.md
what_to_build: Preserve requester references across legacy, migrated and named-range allocation-state formats without weakening schema fail-closed behavior.
acceptance:
  - DOCUMENT-FORMAT-R006.S1
  - DOCUMENT-FORMAT-R006.S2
  - DOCUMENT-FORMAT-R006.S3
  - DOCUMENT-FORMAT-R006.S4
  - DOCUMENT-FORMAT-R006.S5
  - DOCUMENT-FORMAT-R006.S6
  - DOCUMENT-FORMAT-R006.S7
  - DOCUMENT-FORMAT-R008.S1
  - DOCUMENT-FORMAT-R008.S2
  - DOCUMENT-FORMAT-R008.S3
  - DOCUMENT-FORMAT-R008.S4
  - DOCUMENT-FORMAT-R008.S5
  - DOCUMENT-FORMAT-R008.S6
  - DOCUMENT-FORMAT-R011.S1
  - DOCUMENT-FORMAT-R011.S2
  - DOCUMENT-FORMAT-R011.S3
  - DOCUMENT-FORMAT-R011.S4
  - DOCUMENT-FORMAT-R012.S1
  - DOCUMENT-FORMAT-R012.S2
  - DOCUMENT-FORMAT-R012.S3
  - DOCUMENT-FORMAT-R012.S4
constraints:
  - The approved schema transition preserves the source document's simple or named-range shape.
  - Existing unattributed documents remain byte-compatible.
test_expectations: []
hints:
  - openspec/changes/REQ-258-requirement-show-who-asked-for-an-allocation/design.md
depends_on: []
```

### Story: Persist allocation requester references

```yaml
kind: story
title: Persist allocation requester references
parent: Requester reference persistence
repo: appvia/ipam
area: ipam
size: M
autonomy: Agent-led
risk: low
spec_path: openspec/specs/document-format/spec.md
what_to_build: Round-trip requester references in legacy and migrated formats, upgrade each source to its fail-closed requester-aware version on first attribution, and preserve that behavior through explicit allocation-storage migration.
acceptance:
  - "DOCUMENT-FORMAT-R006.S1: Cooldown state selects the reservations version"
  - "DOCUMENT-FORMAT-R006.S2: Version 2 fields are read"
  - "DOCUMENT-FORMAT-R006.S3: Empty version 2 reservations downgrade on write"
  - "DOCUMENT-FORMAT-R006.S4: Absent cooldown reads as disabled"
  - "DOCUMENT-FORMAT-R006.S5: Version 1 reservations reject policy fields"
  - "DOCUMENT-FORMAT-R006.S6: Version 2 collections must be objects"
  - "DOCUMENT-FORMAT-R006.S7: Attributed reservations select version 3"
  - "DOCUMENT-FORMAT-R008.S1: Unsupported pool schema version"
  - "DOCUMENT-FORMAT-R008.S2: Unsupported reservations schema version"
  - "DOCUMENT-FORMAT-R008.S3: Truncated, wrong kind or mismatched pool ID"
  - "DOCUMENT-FORMAT-R008.S4: Missing schema version"
  - "DOCUMENT-FORMAT-R008.S5: Malformed JSON values"
  - "DOCUMENT-FORMAT-R008.S6: Missing allocations collection"
  - "DOCUMENT-FORMAT-R011.S1: Migration preserves allocation state"
  - "DOCUMENT-FORMAT-R011.S2: Migrated store remains usable and refuses both keys"
  - "DOCUMENT-FORMAT-R011.S3: Conditional cutover fails closed"
  - "DOCUMENT-FORMAT-R011.S4: Attributed reservations migrate without loss"
  - "DOCUMENT-FORMAT-R012.S1: Unattributed formats remain compatible"
  - "DOCUMENT-FORMAT-R012.S2: First requester reference upgrades the source format"
  - "DOCUMENT-FORMAT-R012.S3: Attributed documents remain requester-aware"
  - "DOCUMENT-FORMAT-R012.S4: Older formats and clients fail closed"
constraints:
  - Reservations and allocations that have never been requester-aware remain in their existing versions 1 or 2 and 3 or 4 respectively.
  - Attributed reservations use version 3 and attributed allocations use version 5, retaining any named-range fields from their source.
  - No operator migration is required solely to add a requester reference.
test_expectations:
  - "DOCUMENT-FORMAT-R006.S1 test: unattributed cooldown and release state selects reservations version 1 or 2."
  - "DOCUMENT-FORMAT-R006.S2 test: version 2 strategy, cooldown and release fields remain readable."
  - "DOCUMENT-FORMAT-R006.S3 test: empty version 2 reservations downgrade to version 1 on the next write."
  - "DOCUMENT-FORMAT-R006.S4 test: absent version 2 cooldown reads as disabled."
  - "DOCUMENT-FORMAT-R006.S5 test: version 1 reservations reject cooldown and release fields."
  - "DOCUMENT-FORMAT-R006.S6 test: invalid version 2 collections fail as invalid input."
  - "DOCUMENT-FORMAT-R006.S7 test: attributed reservations use version 3 and never downgrade."
  - "DOCUMENT-FORMAT-R008.S1 test: unsupported pool versions fail with unsupported schema."
  - "DOCUMENT-FORMAT-R008.S2 test: reservations versions outside 1, 2 and requester-aware 3 fail with unsupported schema."
  - "DOCUMENT-FORMAT-R008.S3 test: malformed envelopes fail without mutation."
  - "DOCUMENT-FORMAT-R008.S4 test: missing schema versions fail as invalid input."
  - "DOCUMENT-FORMAT-R008.S5 test: malformed JSON values fail as invalid input."
  - "DOCUMENT-FORMAT-R008.S6 test: missing allocation collections fail as invalid input."
  - "DOCUMENT-FORMAT-R011.S1 test: migration of an unattributed legacy store preserves state in a version 3 allocations document."
  - "DOCUMENT-FORMAT-R011.S2 test: a migrated store remains readable and writable and dual-key state is refused."
  - "DOCUMENT-FORMAT-R011.S3 test: stale conditions, differing objects and uncertain results leave migration failed closed."
  - "DOCUMENT-FORMAT-R011.S4 test: migration of attributed reservations version 3 produces allocations version 5 with every field intact."
  - "DOCUMENT-FORMAT-R012.S1 test: supported unattributed formats round-trip byte-identically and read with an empty requester reference."
  - "DOCUMENT-FORMAT-R012.S2 test: the first reference upgrades each legacy, migrated and named-range source to the specified version and shape."
  - "DOCUMENT-FORMAT-R012.S3 test: attributed state and requester references survive supported reads, re-encoding and later changes without downgrade."
  - "DOCUMENT-FORMAT-R012.S4 test: requester_ref in an old schema and a requester-aware schema read by an old decoder fail without mutation."
hints:
  - document.go
  - document_named_ranges.go
  - internal/document
  - migration_test.go
depends_on:
  - Add immutable requester references to allocations
executor: implementer-high
```

## Feature: Requester-aware named-range migration

```yaml
kind: feature
title: Requester-aware named-range migration
parent: REQ-000258
repo: appvia/ipam
area: ipam
size: M
autonomy: Agent-led
risk: low
spec_path: openspec/specs/pools/spec.md
what_to_build: Preserve requester references when attributed simple allocation state is migrated to named ranges and later updated.
acceptance:
  - POOLS-R022.S1
  - POOLS-R022.S2
  - POOLS-R022.S3
  - POOLS-R022.S4
  - POOLS-R022.S5
  - POOLS-R022.S6
constraints:
  - Attributed migration targets requester-aware allocations version 5 and remains idempotent.
test_expectations: []
hints:
  - openspec/changes/REQ-258-requirement-show-who-asked-for-an-allocation/design.md
depends_on: []
```

### Story: Preserve requester references during named-range migration

```yaml
kind: story
title: Preserve requester references during named-range migration
parent: Requester-aware named-range migration
repo: appvia/ipam
area: ipam
size: M
autonomy: Agent-led
risk: low
spec_path: openspec/specs/pools/spec.md
what_to_build: Migrate attributed reservations or simple allocations to requester-aware named-range state, preserve every reference through explicit migration reruns and later range updates, and retain existing migration behavior.
acceptance:
  - "POOLS-R022.S1: Migrate a root pool"
  - "POOLS-R022.S2: Migrate a child pool"
  - "POOLS-R022.S3: Migration rerun"
  - "POOLS-R022.S4: Deterministic default names"
  - "POOLS-R022.S5: Unmigrated pools stay usable"
  - "POOLS-R022.S6: Attributed state survives named-range migration and updates"
constraints:
  - Preserve the source's attributed allocation state while changing only the requested storage and range shape.
  - Do not introduce a migration that silently drops or downgrades requester references.
test_expectations:
  - "POOLS-R022.S1 test: root migration retains addresses, identities, policy, metadata and allocations."
  - "POOLS-R022.S2 test: child migration retains the carve-out identity and child and parent state."
  - "POOLS-R022.S3 test: repeating named-range migration is a no-op."
  - "POOLS-R022.S4 test: supported migration surfaces derive the same default names."
  - "POOLS-R022.S5 test: unmigrated pools remain readable and allocatable without persisting migration during reads."
  - "POOLS-R022.S6 test: attributed simple state becomes requester-aware named-range state, reruns change nothing and later range updates retain every requester reference."
hints:
  - range_migration.go
  - pool_range_update.go
  - range_migration_test.go
depends_on:
  - Persist allocation requester references
executor: implementer-high
```

## Feature: Allocation requester reference CLI

```yaml
kind: feature
title: Allocation requester reference CLI
parent: REQ-000258
repo: appvia/ipam
area: ipam
size: M
autonomy: Agent-led
risk: low
spec_path: openspec/specs/cli/spec.md
what_to_build: Let operators supply a requester reference at allocation creation and see it in every allocation output.
acceptance:
  - CLI-R007.S1
  - CLI-R007.S2
  - CLI-R007.S3
  - CLI-R007.S4
  - CLI-R007.S5
  - CLI-R008.S1
  - CLI-R008.S2
  - CLI-R008.S3
  - CLI-R029.S1
  - CLI-R029.S2
  - CLI-R029.S3
  - CLI-R029.S4
constraints:
  - Preserve existing command behavior and exit statuses.
test_expectations: []
hints:
  - openspec/changes/REQ-258-requirement-show-who-asked-for-an-allocation/design.md
depends_on: []
```

### Story: Show requester references in allocation CLI output

```yaml
kind: story
title: Show requester references in allocation CLI output
parent: Allocation requester reference CLI
repo: appvia/ipam
area: ipam
size: M
autonomy: Agent-led
risk: low
spec_path: openspec/specs/cli/spec.md
what_to_build: Add the allocation-create requester-reference flag and expose the immutable reference in the fixed JSON and table schemas for create, get, list and metadata update while showing an empty marker for legacy allocations.
acceptance:
  - "CLI-R007.S1: Record schemas"
  - "CLI-R007.S2: Empty collections"
  - "CLI-R007.S3: Allocation request and timestamp"
  - "CLI-R007.S4: Delete and release acknowledgements"
  - "CLI-R007.S5: Named ranges in pool JSON"
  - "CLI-R008.S1: Default table output"
  - "CLI-R008.S2: Table columns and formatting"
  - "CLI-R008.S3: Named ranges in pool tables"
  - "CLI-R029.S1: Create and retrieve with a requester reference"
  - "CLI-R029.S2: List shows requester references"
  - "CLI-R029.S3: Requester reference remains unchanged on update"
  - "CLI-R029.S4: Legacy allocation output remains usable"
constraints:
  - Requester attribution is supplied only by allocation creation; update exposes no replacement or removal flag.
  - Preserve existing allocation JSON fields, pool output, acknowledgements and exit statuses.
test_expectations:
  - "CLI-R007.S1 test: JSON record keys include requester_ref on every allocation operation that displays a record."
  - "CLI-R007.S2 test: empty pool and allocation lists remain JSON arrays."
  - "CLI-R007.S3 test: allocation request discriminants and UTC RFC3339Nano timestamps remain correct."
  - "CLI-R007.S4 test: delete and release JSON and table acknowledgements remain unchanged."
  - "CLI-R007.S5 test: pool JSON retains the established named-range representation."
  - "CLI-R008.S1 test: default allocation table output includes the requester-reference column."
  - "CLI-R008.S2 test: pool and allocation columns, order and missing-value markers match the fixed schemas."
  - "CLI-R008.S3 test: named ranges retain their established table formatting."
  - "CLI-R029.S1 test: create and get show --requester-ref in JSON and table output."
  - "CLI-R029.S2 test: list includes every reference and an empty value for legacy records."
  - "CLI-R029.S3 test: description and label updates retain the stored requester reference."
  - "CLI-R029.S4 test: legacy allocations without a field display an empty reference without command failure."
hints:
  - cmd/ipam/commands.go
  - cmd/ipam/output.go
  - cmd/ipam/main_test.go
depends_on:
  - Add immutable requester references to allocations
  - Validate requester references
  - Persist allocation requester references
executor: implementer-high
```
