# Clarifications

## Q-236-1

- **Question:** How long should IPAM retain requester identity after an allocation is released, and may a person request its removal?
- **Answer:** Retain until record purge with supported removal.
- **Decision owner:** Personal-data owner.
- **Settled:** 2026-12-28T09:11:33Z.

## Q-236-2

- **Question:** Which identifier should IPAM store for the person who requested an allocation?
- **Answer:** Opaque directory ID.
- **Decision owner:** Personal-data owner.
- **Settled:** 2026-12-28T09:11:37Z.

## Q-236-3

- **Question:** Should requester identity cover existing allocations, only new allocations, or new allocations with a best-effort backfill?
- **Answer:** Only new allocations.
- **Decision owner:** Product owner.
- **Settled:** 2026-12-28T09:11:42Z.

## Q-236-4

- **Question:** Who should be allowed to read a requester's stored identity?
- **Answer:** Only an explicitly authorized operator role.
- **Decision owner:** Security owner.
- **Settled:** 2026-12-28T09:11:47Z.
