# Clarifications

## Settled decisions

- **Q-232-1:** A stable caller-supplied directory ID identifies the person who
  requested an allocation. Settled by `matt-FFFFFF` on 2026-12-27 at 18:59:40Z
  in the role authorized for personal-data decisions:
  [issue comment](https://github.com/appvia/ipam/issues/232#issuecomment-8128031564).
  - This replaces the recommended value as the accepted decision.
- **Q-232-2:** Only designated platform operators may read a requester's
  identifier from an allocation. Settled by `matt-FFFFFF` on 2026-12-27 at
  18:59:44Z in the role authorized for trust-boundary decisions:
  [issue comment](https://github.com/appvia/ipam/issues/232#issuecomment-8128033035).
  - This replaces the recommendation that anyone able to read the store could
    read the identifier.
- **Q-232-3:** The requirement applies only to allocations created after the
  change; existing allocations are not backfilled. Settled by `matt-FFFFFF` on
  2026-12-27 at 18:59:48Z in the role authorized for scope decisions:
  [issue comment](https://github.com/appvia/ipam/issues/232#issuecomment-8128034448).
  - This confirms the recommended scope.
- **Q-232-4:** Delete the requester's identifier immediately when the
  allocation is released, with no identity history retained. Settled by
  `matt-FFFFFF` on 2026-12-27 at 18:59:52Z in the role authorized for
  personal-data decisions:
  [issue comment](https://github.com/appvia/ipam/issues/232#issuecomment-8128035909).
  - This confirms the recommended retention and deletion rule.
