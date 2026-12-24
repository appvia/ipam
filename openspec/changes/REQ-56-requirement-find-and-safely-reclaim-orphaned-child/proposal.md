# REQ-56 Find and safely reclaim orphaned child-pool carve-outs

## Who is affected

Operators of shared IPAM stores and the tooling they use to diagnose and recover child-pool residue.

## Outcome

Operators can discover orphaned child-pool carve-outs across the store and deliberately release a selected carve-out.

## Success measure

The result identifies every carve-out that has no matching child pool or allocation-state document for its incarnation; a confirmed release removes the selected carve-out and restores the parent capacity while leaving live child carve-outs unchanged.

## Constraints

- `ipam doctor` SHALL preserve its existing read-only diagnostics and add an orphaned-carve-out report without reclaiming anything.
- The reclamation command SHALL require an explicit full carve-out ID and SHALL run only after the operator confirms no creation for that child can still be running.
- The library SHALL refuse release while the matching child pool or allocation-state document exists.
- Release SHALL never run automatically.

## Out of scope

- Library fixes in #6.
- Storing the carve-out ID in the Terraform provider's private state.

## Assumptions

- ASM-1: Discovery SHALL cover all parent pools in the selected store, rather than requiring a named parent pool.
- ASM-2: Discovery SHALL include carve-outs only when neither the matching child pool document nor matching allocation-state document exists for that incarnation.
- ASM-3: Each listed carve-out SHALL include the full carve-out ID, parent pool ID, child pool ID, incarnation and CIDR.
- ASM-4: A successful reclaim SHALL be confirmed by removal of the carve-out from discovery and restored availability of its CIDR in the parent.
- ASM-5: Reclamation SHALL use `ipam alloc release <parent> <full carve-out ID>`; the no-creation-in-flight confirmation remains a human-only guard unless an explicit confirmation flag is introduced later.

## Open questions

No open blockers.
