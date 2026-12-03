# Clarifications

Author answers and accepted review corrections are recorded below. The first-draft assumptions come from the unanswered intake recommendations in the Requirement thread.

## A1 - Validate a proposed range set

**Question**: How should proposed range additions be validated before an existing root pool is updated?

**Answered by**: Requirement intake, recorded as an informed first-draft assumption under the shared classification rules.

**Answer**: Canonicalize additions and check address family, overlap within the proposed set and overlap with other root pools.

**Source**: [Requirement 18 intake comment](https://github.com/appvia/ipam/issues/18#issuecomment-7374648977)

## A2 - Protect ranges that are in use

**Question**: When may an existing range be removed or changed?

**Answered by**: Requirement intake, recorded as an informed first-draft assumption under the shared classification rules.

**Answer**: Reject removal or change when an allocation or child carve-out uses the range or its address space, and make no pool change in that case.

**Source**: [Requirement 18 intake comment](https://github.com/appvia/ipam/issues/18#issuecomment-7374648977)

## A3 - Preserve the existing pool state

**Question**: What state must a range-only update preserve?

**Answered by**: Requirement intake, recorded as an informed first-draft assumption under the shared classification rules.

**Answer**: Preserve pool identity, policy, metadata and unaffected allocations; do not migrate allocations between ranges.

**Source**: [Requirement 18 intake comment](https://github.com/appvia/ipam/issues/18#issuecomment-7374648977)

## A4 - Apply provider update behavior

**Question**: How should the Terraform provider handle range additions, removals and mixed changes?

**Answered by**: Requirement intake, recorded as an informed first-draft assumption under the shared classification rules.

**Answer**: Use an in-place update for addition-only changes. Keep existing provider behavior for removal or mixed changes, but reject safely when allocations are in the affected range.

**Source**: [Requirement 18 intake comment](https://github.com/appvia/ipam/issues/18#issuecomment-7374648977)

## R1 - Keep range updates compatible with child pools

**Question**: Should the public range-update contract be root-only, and what should happen when a child-pool range update is requested before child range updates are in scope?

**Answered by**: Requirement author and specification reviewer matt-FFFFFF (repository member).

**Answer**: The library operation, CLI flags and Terraform range attribute must address a pool by identity, must not be named or shaped as root-only, and must remain compatible with later child-pool support. Child-pool range updates are rejected in this Requirement with an identifiable unsupported failure; the child, its parent carve-out and allocations remain unchanged. A Terraform child-range change must not plan as a replacement. The root-pool range attribute updated in place is the same attribute a child pool will use later, so ASM-4 is corrected accordingly.

**Source**: [Changes-requested review on specification PR 149](https://github.com/appvia/ipam/pull/149#pullrequestreview-6168138166)
