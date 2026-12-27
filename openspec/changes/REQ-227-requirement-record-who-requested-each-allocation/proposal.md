# REQ-227 Record who requested each allocation

## Who is affected

Platform teams operating shared IPAM stores and application teams that manage allocated ranges.

## Outcome

Each newly created allocation records a pseudonym chosen by the requester. Authorized operators or designated allocation administrators can view the requester pseudonym with the allocation and find allocations associated with that pseudonym.

Existing allocations are not backfilled. The requester identity is retained while an allocation is live and until its documented removal date after release. The data treatment has a documented lawful basis and a removal process.

## Success measure

- A newly created allocation exposes the requester pseudonym to authorized readers.
- Authorized readers can associate an allocation with the requester pseudonym and find allocations for a given pseudonym.
- Existing allocations remain without requester identity data, and no backfill occurs.
- Released allocation requester identity is removed according to the documented post-release removal date and process.

## Constraints

- The requester identifier must be a pseudonym chosen by the requester; names, work email addresses, directory IDs and other direct identifiers are not required by this Requirement.
- Only operators or designated allocation administrators may read requester identity.
- No backfill of existing allocations.
- Retention and removal follow a documented lawful basis, removal date and removal process.
- Sign-in and user management remain out of scope.
- The change touches personal data and therefore requires `risk:high` and G3 security-manager or product-owner review under `C-I.5`.

## Out of scope

- Sign-in and user management.
- Backfill or migration of requester identity onto existing allocations.
- Collection or storage of a name or work email in place of the pseudonym.
- Unrestricted read access to requester identity.

## Assumptions

- **ASM-1:** Store a pseudonym chosen by the requester on each new allocation. The person's direct identifiers are not stored. This replaces the open identifier choice resolved by `Q-227-3` and follows the allocation record conventions in `ALLOCATIONS-R005.S1`.
- **ASM-2:** Permit requester-identity reads only for operators or designated allocation administrators. This replaces the open access choice resolved by `Q-227-1`.
- **ASM-3:** Do not backfill existing allocations; record requester identity only when a new allocation is created. This replaces the open coverage choice resolved by `Q-227-2`.
- **ASM-4:** Retain requester identity while the allocation is live, then remove it on the documented post-release removal date. The policy must state its lawful basis and removal process. This applies the accepted answer in `Q-227-2` without inventing a duration or process.
- **ASM-5:** Authorized reads may use the existing allocation retrieval and listing surfaces to view or find requester-pseudonym-associated allocations. The exact interface follows existing library and CLI patterns; it is not an additional sign-in or user-management feature.

## Open questions

None.
