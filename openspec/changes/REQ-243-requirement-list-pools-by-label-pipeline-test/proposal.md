# REQ-243 List pools by label (pipeline test)

## Who is affected

Platform operators using `ipam pool list` against shared IPAM stores.

## Outcome

An operator can restrict pool listing with repeatable `--label key=value` filters. A pool is included only when every supplied key-value pair matches its labels exactly; listing without filters, table and JSON rendering, pool ordering, and supported-schema warnings retain their current behaviour (`CLI-R002.S3`, `CLI-R002.S6`, `CLI-R007`, `CLI-R008`, `POOLS-R009.S2`).

## Success measure

Given multiple pools with synthetic labels, `ipam pool list` returns exactly the pools matching one exact label and, for multiple filters, the pools matching all supplied labels in both table and JSON output. A valid filter with no matches exits successfully and emits an empty table body or `[]`.

## Constraints

- Unfiltered listing behaves exactly as it does today.
- Multiple filters are conjunctive.
- Label keys and values match exactly.
- Filter labels use the existing repeatable `--label key=value` grammar (`CLI-R006.S2`).
- The command retains current output and unsupported-schema handling (`CLI-R002.S6`, `CLI-R007`, `CLI-R008`).
- This Requirement is a throwaway pipeline test and must not produce a production implementation.

## Out of scope

Allocation filtering, wildcard or partial matching, changes to stored data, changes to the public library listing API, and removal or replacement of existing CLI output.

## Assumptions

- **ASM-1**: Apply label filtering in the `pool list` CLI after `ListPools` returns usable pools. This confines the new user capability to the stated command while preserving library ordering and unsupported-schema semantics (`cmd/ipam/commands.go:349-371`, `POOLS-R009`).

## Open questions

None.
