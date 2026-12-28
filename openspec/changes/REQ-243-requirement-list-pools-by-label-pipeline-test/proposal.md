# REQ-243 List pools by label (pipeline test)

## Why

Platform operators using a shared IPAM store need to find pools by owner label without scanning every pool. The `ipam pool list` command SHALL let an operator restrict results to pools with exact, supplied labels while preserving today's table and JSON output. This Requirement is a throwaway pipeline test and SHALL not produce a production implementation.

## What changes

- **CLI-R029** ADDED: exact label filtering for `pool list`.

## Out of scope

Allocation filtering, wildcard or partial matching, changes to stored data, changes to the public library listing API, removal or replacement of existing CLI output, and production implementation of this pipeline test.
