# Clarifications

## Q-236-1

- **Question:** How long should IPAM retain requester identity after an allocation is released, and may a person request its removal?
- **Answer:** Retain until record purge with supported removal.
- **Decision owner:** Personal-data owner.
- **Settled:** 2026-12-28T09:11:33Z.
- **Decision:** https://github.com/appvia/ipam/issues/236#issuecomment-8145324434

## Q-236-2

- **Question:** Which identifier should IPAM store for the person who requested an allocation?
- **Answer:** Opaque directory ID.
- **Decision owner:** Personal-data owner.
- **Settled:** 2026-12-28T09:11:37Z.
- **Decision:** https://github.com/appvia/ipam/issues/236#issuecomment-8145326581

## Q-236-3

- **Question:** Should requester identity cover existing allocations, only new allocations, or new allocations with a best-effort backfill?
- **Answer:** Only new allocations.
- **Decision owner:** Product owner.
- **Settled:** 2026-12-28T09:11:42Z.
- **Decision:** https://github.com/appvia/ipam/issues/236#issuecomment-8145328737

## Q-236-4

- **Question:** Who should be allowed to read a requester's stored identity?
- **Answer:** Only an explicitly authorized operator role.
- **Decision owner:** Security owner.
- **Settled:** 2026-12-28T09:11:47Z.
- **Decision:** https://github.com/appvia/ipam/issues/236#issuecomment-8145330835

## Q-236-5

- **Question:** Should requester-ID lookup cover one selected pool or all pools in the store?
- **Answer:** All pools in the store.
- **Decision owner:** Product owner.
- **Settled:** 2026-12-28T09:24:59Z.
- **Decision:** https://github.com/appvia/ipam/issues/236#issuecomment-8145669357

## Q-236-6

- **Question:** Should requester attribution exclude system-generated child-pool carve-outs or require a creator-supplied requester ID for them?
- **Answer:** Exclude system-generated carve-outs.
- **Decision owner:** Product owner.
- **Settled:** 2026-12-28T09:24:59Z.
- **Decision:** https://github.com/appvia/ipam/issues/236#issuecomment-8145669357

## Q-236-7

- **Question:** What lawful basis permits storing and using requester IDs for allocation ownership, restricted operator lookup, and supported removal?
- **Answer:** Legitimate interests, documented for the operational-ownership purpose and balanced by restricted access, limited retention and supported removal.
- **Decision owner:** Personal-data owner.
- **Settled:** 2026-12-28T09:24:59Z.
- **Decision:** https://github.com/appvia/ipam/issues/236#issuecomment-8145669357
