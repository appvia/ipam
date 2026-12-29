# REQ-253 Print only pool IDs from ipam pool list

## Why

Operators who write shell scripts around the `ipam` CLI need to consume pool IDs without parsing table or JSON output. `ipam pool list --ids-only` will print one ascending pool ID per line and nothing else on stdout, while an empty list produces no output and incompatible output selection remains a usage error.

## What changes

- `CLI-R029` Pool list ID-only output: ADDED

<!-- openspec:what-changes -->

## Out of scope

- Adding an equivalent option to `ipam alloc list` or any other command.
- Changing the existing table or JSON output.

## Assumptions

- None. The Requirement and existing canonical CLI and pool specifications settle the brief.
