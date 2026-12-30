---
name: ac-test-mapping
description: Use when proving a PR meets its acceptance criteria. Maps each cited scenario ID to its proof (a named test, a CI check, inspection or review) and its CI result.
---

# AC to proof mapping

## Choose the proof

Read C-II.1, C-II.2, C-II.6 and C-II.7 in the constitution before choosing a proof or writing a test: `/tmp/agentic/constitution.md` when it exists (the control plane's copy), else `openspec/constitution.md`. The Story's Test expectations name the proof kind of each acceptance criterion (C-II.7); a Bug has none, so take it from C-II.1. C-II.6 says which tests prove nothing. This skill does not restate those rules.

pr-verify fails a diff that adds a test C-II.6 rules out, and judges its AC by the proof it should have had.

## Tag the tests

Put the scenario ID in the test name (`it("TENANT-R002.S1 rejects invites from non-admins")`) or a tag comment (`// @spec TENANT-R002.S1`), so a search for the ID finds them.

## Map each criterion

The PR description maps every acceptance criterion in scope, under F4 of its Final verification section. In a pipeline build, code writes the table from `publish_build`. In a PR you open by hand, write it yourself:

| AC | Proof | Test, check or document | CI check |
| --- | --- | --- | --- |
| TENANT-R002.S1 | test | `TENANT-R002.S1 rejects invites from non-admins` (test/tenants/invite.test.ts) | `test` |
| TENANT-R003.S1 | review | `docs/runbook.md` | `pr-verify` |

- For `test` and `check`, the CI check is the status check that runs it, by the name GitHub shows on the PR.
- For `review` and `inspection`, name the document or file. The CI check is `pr-verify`, which reads it against the AC, or for an `inspection` the lint or policy check that enforces it.
- An AC with no proof is `unmapped`. Say so; don't hide it.

## Data rule

Constitution C-V.1 and C-V.2 apply to every issue, spec, plan, test fixture, commit and log. Use made-up names (`tenant-a`, `user@example.com`) and obviously fake secrets (`dummy-token`).
