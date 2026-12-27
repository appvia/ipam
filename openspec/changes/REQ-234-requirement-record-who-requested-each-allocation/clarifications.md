# REQ-234 Clarifications

## Q-234-1

- **Class:** scope
- **Question:** Does the requester-recording outcome cover existing allocations as well as newly created allocations?
- **Answer:** New allocations only.
- **Settled by:** product owner
- **Settled at:** 2026-12-27T19:55:07Z
- **Source:** https://github.com/appvia/ipam/issues/234#issuecomment-8129102739

## Q-234-2

- **Class:** regulated-data
- **Question:** How long should requester identity remain stored after its allocation is released?
- **Answer:** Retain it for 30 days.
- **Note:** Count the 30 days from release, not from request.
- **Settled by:** security manager / product owner
- **Settled at:** 2026-12-27T19:55:09Z
- **Source:** https://github.com/appvia/ipam/issues/234#issuecomment-8129103541

## Q-234-3

- **Class:** personal-data
- **Question:** Which stable value should identify the person who requested an allocation: a directory ID, a pseudonym, or a directly identifying value such as a name or work email?
- **Answer:** A stable directory ID.
- **Settled by:** security manager / product owner
- **Settled at:** 2026-12-27T19:55:12Z
- **Source:** https://github.com/appvia/ipam/issues/234#issuecomment-8129104426

## Q-234-4

- **Class:** trust-boundary
- **Question:** Who may read the requester identity stored on an allocation?
- **Answer:** Existing identities with store read access.
- **Settled by:** security manager / product owner
- **Settled at:** 2026-12-27T19:55:15Z
- **Source:** https://github.com/appvia/ipam/issues/234#issuecomment-8129105338

## Q-234-5

- **Class:** regulated-data
- **Question:** May a person ask for their requester identity to be removed while the allocation remains active?
- **Answer:** Yes.
- **Settled by:** security manager / product owner
- **Settled at:** 2026-12-27T20:03:39Z
- **Source:** https://github.com/appvia/ipam/issues/234#issuecomment-8129265956

## Q-234-6

- **Class:** regulated-data
- **Question:** What lawful basis authorizes storing the requester directory ID for allocation ownership lookup and 30-day post-release retention?
- **Answer:** Legitimate interests, subject to the organisation's assessment.
- **Settled by:** security manager / product owner
- **Settled at:** 2026-12-27T20:12:31Z
- **Source:** https://github.com/appvia/ipam/issues/234#issuecomment-8129438471
