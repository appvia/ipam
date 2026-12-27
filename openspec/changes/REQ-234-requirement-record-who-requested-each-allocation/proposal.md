# REQ-234 Record who requested each allocation

## Who is affected

Platform teams operating shared IPAM stores need an accountable owner when an address range is unexpectedly in use. Application teams benefit when operators can identify and contact the requester without searching chat or pipeline logs.

## Outcome

For each newly created allocation, operators can see the stable directory ID of the person who requested it and can find that person's allocations across the IPAM store. Existing allocations do not require historical requester data. The allocation remains usable when its requester identity is removed after an erasure request.

Requester identity is stored for allocation ownership lookup under legitimate interests, subject to the organisation's assessment. Identities with the existing store read permission can read the requester identity. After release, the identity is retained for 30 days from release and then removed. A person may request removal of their requester identity while an allocation is active.

## Success measure

Operators can identify the requester of every allocation created after this change takes effect and can retrieve all such live allocations associated with a supplied directory ID. Requester identity remains queryable for 30 days after release, is unavailable after that period, and can be removed on request without changing the allocation.

## Constraints

- Record a stable directory ID, not a name, work email address or pseudonym.
- Apply the current store read boundary: every identity that can read allocation data can read requester identity.
- Retain requester identity for 30 days after release, measured from the release time.
- Support removal of requester identity without releasing the active allocation.
- Base the personal-data processing on legitimate interests, subject to the organisation's assessment.
- Preserve synthetic, non-personal fixtures in specifications and tests (`C-V.1`, `C-V.2`).
- Sign-in and user management remain out of scope.

## Out of scope

- Backfilling requester identity onto allocations that predate this change.
- Sign-in, authentication, directory administration and user lifecycle management.
- A separate requester-identity access model or role.
- Storing names or work email addresses as allocation requester identity.

## Assumptions

None.

## Open questions

None.
