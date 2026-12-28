# Design

## Decisions

- Keep the existing Go/Cobra stack and its organisation `go` skill; the change adds CLI-only selection logic and needs no new dependency (`openspec/changes/REQ-243-requirement-list-pools-by-label-pipeline-test/specs/cli/spec.md:5-47`, `mise.toml:8-10`).
- Parse list selectors with the existing `parseLabels` boundary before opening the backend; malformed selectors then fail as usage errors without listing pools (`CLI-R029.S6`, `cmd/ipam/commands.go:1054-1073`).
- Filter the usable `[]ipam.Pool` returned by `ListPools` in the `pool list` command, using exact key/value equality for every selector; this preserves library sorting, partial unsupported-schema results and warning behaviour (`CLI-R029.S1-S5`, `cmd/ipam/commands.go:349-371`, `pool.go:949-972`).
- Send the filtered slice through the existing pool renderer for both output formats; this preserves its stable table columns and JSON schema (`CLI-R029.S1-S2`, `CLI-R029.S4`, `CLI-R029.S7`, `cmd/ipam/output.go:152-187`).
- Apply only the existing structural label parser to selectors; do not apply metadata-write size validation or change readable legacy labels (`CLI-R006.S2-S4`, `CLI-R029.S6`).

## Interfaces and contracts

- `ipam pool list` gains repeatable `--label key=value`; this is a CLI command contract owned by `cmd/ipam/commands.go`.
- `Client.ListPools` and the public `ipam.Pool` type remain unchanged; the new selector is derived from a pool's existing `Labels` map (`types.go:82-95`).
- Empty and non-empty results continue through `printPools`; table and JSON output remain governed by `CLI-R007` and `CLI-R008` (`cmd/ipam/output.go:152-187`).

## Data model

None needed; selectors and the filtered slice are process-local values, and no stored document or public API model changes.

## Constitution exceptions

None.

## Risks / Trade-offs

- [filtering a materialised list costs the full pool read] → retain this for the small read-only scope and to preserve `ListPools` ordering, warnings and partial-result semantics without a backend-specific query contract.
- [an operator may mistake a filtered result for the complete inventory] → identify the filter in CLI help and keep unfiltered invocation behaviour unchanged.
- [selector validation drifts from metadata flags] → use the existing structural parser for both paths and test exact, empty-value, malformed and duplicate-key cases.

## Assumptions

None.

## Open questions

None.
