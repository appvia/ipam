# Tasks: Print only pool IDs from ipam pool list

One Story delivers the ID-only `pool list` mode in `appvia/ipam`; its merge
implements all three scenarios in the CLI delta. The existing
`.github/workflows/test.yml` runs Go tests on pull requests across Linux, macOS
and Windows, so no CI Enabler is required.

## Feature: Scriptable pool ID listing

Add a dedicated, deterministic output mode for scripting over every listed pool
without changing existing table or JSON output.

```yaml
kind: feature
title: Scriptable pool ID listing
parent: REQ-000253
repo: appvia/ipam
area: ipam
size: S
autonomy: Agent-led
risk: low
spec_path: openspec/specs/cli/spec.md
what_to_build: Add an ID-only pool-list mode with exact line-oriented stdout, empty-list success and incompatible output-flag rejection.
acceptance:
  - "CLI-R029.S1: Print only listed pool IDs"
  - "CLI-R029.S2: Print nothing for an empty list"
  - "CLI-R029.S3: Reject an explicit output format"
constraints:
  - Preserve the existing pool ordering and unsupported-schema diagnostics.
  - Treat an explicitly supplied output flag as a malformed invocation before backend access.
test_expectations:
  - "CLI-R029.S1 test: Prove successful stdout is exactly the ascending readable IDs, one per line, with no table header or record fields, while an unsupported-schema pool produces the existing stderr diagnostic."
  - "CLI-R029.S2 test: Prove a successful empty list emits no stdout."
  - "CLI-R029.S3 test: Prove explicit output selection exits 2 without accessing a backend."
hints:
  - cmd/ipam/commands.go
  - cmd/ipam/main_test.go
depends_on: []
```

## Story: Add pool list ID-only output

Implement the command-local flag and rendering behavior in the existing Cobra
CLI module, preserving all other pool-list output paths.

```yaml
kind: story
title: Add pool list ID-only output
parent: Scriptable pool ID listing
repo: appvia/ipam
area: ipam
size: S
autonomy: Agent-led
risk: low
spec_path: openspec/specs/cli/spec.md
what_to_build: Add --ids-only to pool list, emit only ascending readable pool IDs one per line, emit nothing for an empty list, and reject an explicitly supplied --output or -o with usage status 2 before backend access.
acceptance:
  - "CLI-R029.S1: Print only listed pool IDs"
  - "CLI-R029.S2: Print nothing for an empty list"
  - "CLI-R029.S3: Reject an explicit output format"
constraints:
  - Reuse the existing ListPools result order and unsupported-schema warning behavior.
  - Resolve incompatible flags before selecting or opening a backend.
test_expectations:
  - "CLI-R029.S1 test: Prove successful stdout is exactly the ascending readable IDs, one per line, with no table header or record fields, while an unsupported-schema pool produces the existing stderr diagnostic."
  - "CLI-R029.S2 test: Prove a successful empty list emits no stdout."
  - "CLI-R029.S3 test: Prove explicit output selection exits 2 without accessing a backend."
hints:
  - cmd/ipam/commands.go
  - cmd/ipam/output.go
  - cmd/ipam/main_test.go
depends_on: []
executor: implementer-high
```
