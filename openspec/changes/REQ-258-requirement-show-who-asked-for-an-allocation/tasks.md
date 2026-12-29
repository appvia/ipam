# Tasks: Show who asked for an allocation

This lane-1 slice separates the immutable allocation field, input validation, persistence and CLI surface by capability into reviewable Stories. The existing `.github/workflows/test.yml` runs tests on `pull_request`, so no CI Enabler is needed.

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
  - Keep the reference optional and immutable while preserving idempotent replay, metadata updates and allocation-state CAS behavior.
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
what_to_build: Add an optional requester reference to allocation creation and snapshots, preserve it across retrieval and metadata update, and keep idempotent replay from replacing the stored value.
acceptance:
  - "ALLOCATIONS-R010.S1: Record and retrieve a requester reference"
  - "ALLOCATIONS-R010.S2: Existing allocation without a reference"
  - "ALLOCATIONS-R010.S3: Requester reference is immutable"
constraints:
  - Add the field only to ordinary allocation inputs and records; do not add requester attribution to pool records.
  - Use the existing allocation-state CAS path and return independent snapshots.
test_expectations:
  - "ALLOCATIONS-R010.S1 test: allocation creation, get and list return the supplied synthetic requester reference."
  - "ALLOCATIONS-R010.S2 test: records without the field retrieve and list successfully with an empty reference."
  - "ALLOCATIONS-R010.S3 test: metadata update and same-ID replay cannot replace the stored requester reference."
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
what_to_build: Validate an optional requester reference before allocation state is read or changed, accepting UTF-8 values up to 256 bytes without control characters and returning the existing invalid-argument category otherwise.
acceptance:
  - "VALIDATION-R012.S1: Valid requester reference"
  - "VALIDATION-R012.S2: Invalid requester reference changes nothing"
constraints:
  - Keep the existing deterministic validation-error shape and join requester errors with other independent local allocation-validation failures.
  - Apply write limits only to caller-supplied requester references, not historical stored data read by earlier versions.
test_expectations:
  - "VALIDATION-R012.S1 test: omitted and synthetic valid UTF-8 requester references are accepted at the boundary."
  - "VALIDATION-R012.S2 test: invalid UTF-8, control characters and 257-byte references fail with ErrInvalidArgument before allocation-state access."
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
size: S
autonomy: Agent-led
risk: low
spec_path: openspec/specs/document-format/spec.md
what_to_build: Preserve requester references in version 4 allocation-state documents while retaining version 3 records when the field is absent.
acceptance:
  - DOCUMENT-FORMAT-R012.S1
  - DOCUMENT-FORMAT-R012.S2
  - DOCUMENT-FORMAT-R012.S3
constraints:
  - Keep version 3 records without requester_ref byte-compatible on serialization and reject version 4 in older clients by schema version.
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
size: S
autonomy: Agent-led
risk: low
spec_path: openspec/specs/document-format/spec.md
what_to_build: Round-trip nonempty requester references through version 4 allocation-state documents, upgrade version 3 atomically on the first attributed allocation, and preserve byte-compatible behavior for entries whose field is absent.
acceptance:
  - "DOCUMENT-FORMAT-R012.S1: Requester reference round trip"
  - "DOCUMENT-FORMAT-R012.S2: Allocations without requester references remain compatible"
  - "DOCUMENT-FORMAT-R012.S3: First requester reference upgrades the document"
constraints:
  - Do not require operator-run migration of existing allocation-state documents; upgrade within the same conditional allocation write.
  - Keep absent requester references omitted on serialization and never reinterpret unknown unrelated fields.
  - Reject a requester reference in a version 3 document rather than allowing a version 3 write to contain it.
test_expectations:
  - "DOCUMENT-FORMAT-R012.S1 test: codec and document fixtures prove nonempty requester_ref values survive decode and encode."
  - "DOCUMENT-FORMAT-R012.S2 test: existing version 3 fixtures remain byte-identical and decode with an empty requester reference."
  - "DOCUMENT-FORMAT-R012.S3 test: adding the first requester reference upgrades a version 3 document to version 4 while preserving existing state."
hints:
  - document.go
  - internal/document/types.go
  - internal/document/codec.go
  - document_test.go
depends_on:
  - Add immutable requester references to allocations
executor: implementer-high
```

## Feature: Allocation requester reference CLI

```yaml
kind: feature
title: Allocation requester reference CLI
parent: REQ-000258
repo: appvia/ipam
area: ipam
size: S
autonomy: Agent-led
risk: low
spec_path: openspec/specs/cli/spec.md
what_to_build: Let operators supply a requester reference at allocation creation and see it in create, get and list output.
acceptance:
  - CLI-R029.S1
  - CLI-R029.S2
  - CLI-R029.S3
  - CLI-R029.S4
constraints:
  - Preserve existing output fields, command behavior and exit statuses.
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
size: S
autonomy: Agent-led
risk: low
spec_path: openspec/specs/cli/spec.md
what_to_build: Add the alloc create requester-reference flag and expose the immutable reference in JSON and table output for create, get, list and metadata update while displaying legacy allocations with an empty value.
acceptance:
  - "CLI-R029.S1: Create and retrieve with a requester reference"
  - "CLI-R029.S2: List shows requester references"
  - "CLI-R029.S3: Requester reference remains unchanged on update"
  - "CLI-R029.S4: Legacy allocation output remains usable"
constraints:
  - Keep requester attribution on create only; alloc update does not expose a replacement or removal flag.
  - Preserve existing allocation JSON fields and exit statuses.
test_expectations:
  - "CLI-R029.S1 test: create and get commands prove --requester-ref reaches the library and appears in JSON and table output."
  - "CLI-R029.S2 test: list output proves every JSON object has requester_ref and table output has a requester-reference column."
  - "CLI-R029.S3 test: description and label updates retain the stored requester reference."
  - "CLI-R029.S4 test: allocations lacking the field display an empty reference without command failure."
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
