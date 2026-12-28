# REQ-236 Record who requested each allocation

## Who is affected

Platform teams operating shared IPAM stores and the application teams whose address ranges they manage.

## Outcome

Operators authorised to inspect requester identity can see the opaque directory ID of the person who requested a new ordinary allocation and can find that person's ordinary allocations across every pool in the store when they leave or move team.

Each new ordinary allocation records its requester's opaque directory ID with the allocation. System-generated child-pool carve-outs are excluded from requester attribution. Existing allocations remain valid without a requester identity and are not backfilled.

## Success measure

For every new ordinary allocation whose requester identity has not been removed, an authorised operator can retrieve its requester ID and find all matching ordinary allocations across the store. After supported removal, the allocation remains usable and the removed identity is no longer returned or used to find that allocation by requester. The requester identity cannot be read through the allocation interfaces by a reader without that explicit authorisation.

## Constraints

- Requester identity uses an opaque directory ID; names and work email addresses are not stored (Q-236-2).
- Only an explicitly authorised operator role may read requester identity (Q-236-4).
- Requester identity is retained while its allocation record is retained and can be removed on request; removal must not invalidate or release the allocation (Q-236-1).
- Only allocations created after this capability is introduced require requester identity; existing allocations are not migrated (Q-236-3).
- Requester-ID lookup spans every pool in the store (Q-236-5).
- System-generated child-pool carve-outs do not require or store requester identity (Q-236-6).
- The purpose is operational allocation ownership. The lawful basis is legitimate interests, balanced by restricted access, retention only while the allocation record remains, and supported removal (Q-236-7; C-V.3).
- Sign-in and user management remain out of scope.

## Out of scope

- Signing in or managing users.
- Resolving directory IDs to names, teams or email addresses.
- Backfilling or inferring requester identity for existing allocations.
- Attributing system-generated child-pool carve-outs to a person.
- Self-service identity administration or requester profiles.

## Assumptions

- **ASM-1:** The caller supplies the opaque directory ID when creating an ordinary allocation; IPAM records the supplied value without authenticating or resolving it. This preserves the existing caller-owned allocation API convention and keeps sign-in out of scope (`ALLOCATIONS-R005`, issue #236).
- **ASM-2:** Requester lookup uses exact matching on the opaque directory ID. This provides stable grouping without storing or resolving additional personal data.
- **ASM-3:** An authorised operator performs a supported removal request on behalf of a person; no self-service interface is required. This keeps identity administration and sign-in out of scope.

## Open questions

None.
