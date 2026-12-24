# REQ-212 Record who requested each allocation

## Who is affected

Platform teams operating shared IPAM stores and application teams managing allocated ranges.

## Outcome

Operators can see which person or person proxy requested an allocation and find allocations associated with that requester.

## Success measure

An allocation exposes the requester through existing get and list surfaces, and callers can locate allocations associated with a requester identifier.

## Constraints

- The stored identifier must avoid real personal data unless an answer changes the policy.
- The implementation must preserve existing allocation lifecycle, idempotency and metadata behavior.
- Access, retention and existing-allocation coverage remain subject to the open questions.

## Out of scope

Sign-in and user management.

## Assumptions

- **ASM-1**: Existing allocation get/list surfaces expose the requester and permit person-level filtering by callers.
- **ASM-2**: The requester field is written at allocation creation and does not change allocation metadata or idempotency.

## Open questions

- **Q-REQ-212-1**: Should the stored requester identifier be pseudonymous rather than a name, work email or directory ID?
  - **Why it matters:** It decides whether pool documents contain personal data and whether C-V.3 evidence and high-risk review are required.
  - **Recommended:** Pseudonymous identifier - it supports person-level lookup without storing a direct personal identifier.
- **Q-REQ-212-2**: Who may read the requester identity?
  - **Why it matters:** It changes the trust boundary for allocation records and the authorization work required for shipping.
  - **Recommended:** Existing store readers - retain the current access model while C-I.1 and C-I.5 review requirements are applied.
- **Q-REQ-212-3**: Should requester identity apply to existing allocations and remain after release, and may it be removed on request?
  - **Why it matters:** It changes allocation migration scope, retained personal data, retention obligations and deletion behavior.
  - **Recommended:** New allocations; live-allocation retention - it limits migration and avoids post-release retention or deletion behavior.
