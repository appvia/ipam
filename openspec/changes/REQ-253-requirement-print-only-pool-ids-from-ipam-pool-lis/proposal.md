# REQ-253 Print only pool IDs from ipam pool list

## Who is affected

Operators who write shell scripts around the `ipam` CLI need a stable way to consume every listed pool ID without parsing table or JSON output.

## Outcome

`ipam pool list --ids-only` prints one pool ID per line to stdout, in the existing ascending pool-ID order, and nothing else. An empty list prints no stdout and exits with status `0`. Combining `--ids-only` with `--output` is a usage error with status `2`.

Existing `pool list` table and JSON output remains unchanged. Existing stderr diagnostics, including the unsupported-schema warning defined by `CLI-R002.S6` in `openspec/specs/cli/spec.md`, remain applicable.

## Success measure

For each successful `pool list --ids-only` invocation, stdout is exactly the ascending IDs returned by the list operation, one ID per line, with no header or other output. Scripts can therefore iterate over every ID directly.

## Constraints

- Preserve the existing pool ordering defined by `POOLS-R009.S2` in `openspec/specs/pools/spec.md`.
- Keep the existing table and JSON formats and their behavior unchanged.
- Classify the incompatible `--ids-only` and `--output` combination as a malformed invocation under `CLI-R009.S2` in `openspec/specs/cli/spec.md`.
- Follow the existing CLI usage-error and backend-selection contracts.

## Out of scope

- Adding an equivalent option to `ipam alloc list` or any other command.
- Changing the table or JSON output.

## Assumptions

- None. The Requirement and existing canonical CLI and pool specifications settle the brief.

## Open questions

- None.
