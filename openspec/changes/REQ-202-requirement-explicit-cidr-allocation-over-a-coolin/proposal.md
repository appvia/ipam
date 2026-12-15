# REQ-202 Explicit CIDR allocation over a cooling range: clear its release record and enforce strict cooldown

## Who is affected

Platform teams using strict cooldown and library callers that allocate explicit CIDRs or read pool capacity through `PoolStats`.

## Outcome

Explicit allocations adopt a cooling range consistently: successful explicit allocations clear its release record in the same conditional write in every cooldown mode, and strict mode rejects cooling-range reuse unless the caller opts into the reuse.

## Success measure

An explicit allocation in any cooldown mode leaves `PoolStats` reporting the adopted range as allocated, not cooling. A strict explicit request overlapping cooling space fails with the cooldown error contract and identifies the range, expiry and override; `IgnoreCooldown` succeeds and clears the release record.

## Constraints

- The change modifies `ALLOCATION-POLICY-R007.S2` and follows the existing `ERRORS-*` error contract.
- Prefix-length allocation and replay behaviour remains unchanged.
- Strict-mode callers that explicitly request cooling ranges receive a breaking behaviour change and need `IgnoreCooldown`.
- Changelog documentation describes the strict-mode behaviour change.

## Out of scope

Cooldown behaviour for prefix-length requests (`ALLOCATION-POLICY-R007.S1`) and replays (`ALLOCATION-POLICY-R007.S3`).

## Assumptions

- **ASM-1**: `AllocationSpec` uses `IgnoreCooldown` as the per-request override field. This keeps the override explicit and follows the existing Go API style.
- **ASM-2**: Strict rejection remains an `ErrPoolExhausted` cooldown error in the existing error contract, including the overlapping range, cooldown expiry and `IgnoreCooldown` override.
- **ASM-3**: Every successful explicit allocation or override clears the matching release record in the same conditional write in every cooldown mode, keeping `PoolStats` from counting the range as both allocated and cooling.

## Open questions

No blocking questions
