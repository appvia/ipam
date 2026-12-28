# Tasks

The Feature tracks the requirement and contains one cohesive CLI Story.

```yaml
kind: feature
title: List pools by label
parent: REQ-000243
repo: appvia/ipam
area: ipam
size: M
autonomy: Agent-led
risk: low
spec_path: openspec/specs/cli/spec.md
what_to_build: "Plan and coordinate exact label filtering for ipam pool list."
acceptance: []
constraints:
  - "Keep the work in the appvia/ipam CLI and preserve all existing unfiltered behaviour and output contracts."
test_expectations: []
hints:
  - "The implementation work is contained in the child Story."
depends_on: []
```

The Story covers command parsing, selection, rendering and input handling.

```yaml
kind: story
title: Filter pool listings by exact labels
parent: List pools by label
repo: appvia/ipam
area: ipam
size: S
autonomy: Agent-led
risk: low
spec_path: openspec/specs/cli/spec.md
what_to_build: "Add repeatable --label key=value filters to ipam pool list, parse them before backend access, select pools only when every exact key/value pair matches, and render the resulting slice through the existing table or JSON output path."
acceptance:
  - "CLI-R029.S1: Filter with one exact label in table output"
  - "CLI-R029.S2: Filter with one exact label in JSON output"
  - "CLI-R029.S3: Apply multiple filters conjunctively"
  - "CLI-R029.S4: No matching pools in table output"
  - "CLI-R029.S5: List without filters"
  - "CLI-R029.S6: Invalid filter label"
  - "CLI-R029.S7: No matching pools in JSON output"
constraints:
  - "Filter only the usable pools returned by Client.ListPools in the CLI; do not change the public library listing API, stored data or output schemas."
  - "Use the existing structural label parser, including first-separator splitting, empty values and rejection of empty or repeated keys; apply no metadata-write limits to list selectors."
  - "Parse selectors before opening or listing the backend, and preserve existing ordering, unsupported-schema warnings and unfiltered behaviour."
test_expectations:
  - "CLI-R029.S1 test: prove that table output excludes pools without the exact supplied key/value."
  - "CLI-R029.S2 test: prove that JSON output excludes pools without the exact supplied key/value."
  - "CLI-R029.S3 test: prove that multiple selectors require every key/value pair."
  - "CLI-R029.S4 test: prove that a no-match table result exits successfully with no body rows."
  - "CLI-R029.S5 test: prove that an unfiltered list retains its pools, order, warnings and formats."
  - "CLI-R029.S6 test: prove that missing separators, empty keys and repeated keys exit with status 2 before a pool listing."
  - "CLI-R029.S7 test: prove that a no-match JSON result exits successfully with [] output."
hints:
  - "Start at cmd/ipam/commands.go:349-371 and reuse parseLabels at cmd/ipam/commands.go:1054-1073."
  - "Keep cmd/ipam/output.go:152-187 as the sole table/JSON renderer."
  - "Add CLI behaviour coverage alongside cmd/ipam/main_test.go pool-list and exit-status cases."
depends_on: []
executor: implementer-low
```
