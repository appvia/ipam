# REQ-230 Clarifications

## Settled decisions

### Q-230-1: Requester identifier

**Question:** What identifier should identify the person who requested an allocation?

**Answer:** Directory object ID.

**Role:** Personal-data decision owner.

**Settled by:** matt-FFFFFF at 2026-12-27T18:23:18Z in [comment 8127318362](https://github.com/appvia/ipam/issues/230#issuecomment-8127318362).

### Q-230-2: Requester reader policy

**Question:** Who may read or search requester identity on allocation records?

**Answer:** Only designated platform operators or allocation administrators.

**Role:** Trust-boundary decision owner.

**Settled by:** matt-FFFFFF at 2026-12-27T18:23:24Z in [comment 8127320115](https://github.com/appvia/ipam/issues/230#issuecomment-8127320115).

### Q-230-3: Coverage and identity lifecycle

**Question:** Which policy should govern existing allocations and the retention, removal, and lawful basis of requester identity?

**Answer:** Apply the policy to new allocations only. Retain requester identity while the allocation is live and for 30 days after release, then delete it. Delete it sooner on an accepted removal request. Use legitimate interests after a documented assessment.

**Role:** Personal-data decision owner.

**Settled by:** matt-FFFFFF at 2026-12-27T18:23:29Z in [comment 8127321887](https://github.com/appvia/ipam/issues/230#issuecomment-8127321887).
