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

## R2 - Introduce a migratable named range set

**Question**: What public range shape and migration behaviour are required before child-pool range updates are introduced later?

**Answered by**: Requirement author and specification reviewer matt-FFFFFF (repository member).

**Answer**: Every pool exposes a set of stable, unique named entries. Each entry is an explicit CIDR or a prefix-length request reserved for future child-pool use, and root pools accept only explicit CIDRs. Existing root and child pools gain deterministic default names without changing addresses, allocations or carve-outs. Existing data remains usable and repeated migration is idempotent. Existing Terraform state upgrades without replacement and derives the same names as the library. Root add, remove and unused-entry CIDR changes are in place and keyed by name. Child named-range changes remain unsupported and are rejected without replacement or state change. Concrete operation, flag and provider names remain open to design within this shape.

**Source**: [Changes-requested review on specification PR 149](https://github.com/appvia/ipam/pull/149#pullrequestreview-6168642628)

## R3 - Complete the named-range migration and update contract

**Question**: How must migration naming, Terraform rewrites, safe CIDR changes, concurrent updates and old-client compatibility behave before named ranges can be specified as ready?

**Answered by**: Requirement author and specification reviewer matt-FFFFFF (repository member).

**Answer**: Default names depend only on the canonical CIDR and are derivable without store access. Retaining the same CIDR under a different name is an in-place rename, including the matching Terraform remove-and-add shape. Widening a used entry is valid when it removes no address in use. Allocation, carve-out and overlapping-update races must never expose use outside the final range set or silently lose an update. Named ranges introduce a new schema that unsupported older clients reject. The spec must state migration timing and the behaviour of a new client before migration. Child range changes are rejected by Terraform during planning, and a root prefix-length entry is an invalid range request.

**Source**: [Changes-requested review on specification PR 149](https://github.com/appvia/ipam/pull/149#pullrequestreview-6168996138)

The same review asked for migration timing to be made explicit. ASM-5 applies the recommended reading that migration is an explicit idempotent operator action after client rollout; it is not a read side effect. Pre-migration pools remain usable until that action.

## D1 - Deliver the Terraform provider separately

**Question**: The ipam product's only code repository is `appvia/ipam`, but the approved design also changes `appvia/terraform-provider-ipam`, a separate registered product. Slicing cannot create Stories outside the product's code repositories. How should the provider work be delivered?

**Answered by**: Requirement author matt-FFFFFF (repository member).

**Answer**: This Requirement delivers the library and CLI only. The provider work moves to [appvia/terraform-provider-ipam#31](https://github.com/appvia/terraform-provider-ipam/issues/31) in `appvia/terraform-provider-ipam`, built against the released library, with `contracts/terraform-pool-ranges.md` as its hand-off. Provider-only requirements and acceptance criteria move to that issue; their ids stay in `spec.md` as stubs that link to it; requirements that named all three surfaces now name the library and CLI.

**Source**: [Story-slicing failure on Requirement 18](https://github.com/appvia/ipam/issues/18#issuecomment-7391000755)
