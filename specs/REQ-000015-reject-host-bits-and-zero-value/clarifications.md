# Clarifications

## Intake assumptions

The first-draft brief applies the intake stage's assumptions because the existing Requirement and related specifications provide safe implementation defaults. No genuine blocking choice remains open.

### A1 - Explicit allocation mode

**Question**: How should a zero-value allocation request be rejected while preserving an intentional whole-address-space request?

**Answered by**: First-draft informed assumption under the shared classification rules.

**Answer**: Require an explicit allocation mode or explicit CIDR. Make the zero-value specification invalid and preserve a deliberate `/0` or full-width request path.

**Source**: [Requirement 15 intake recommendation](https://github.com/appvia/ipam/issues/15#issuecomment-7374789717).

### A2 - Host-bit CIDRs

**Question**: Should allocation CIDRs with host bits be masked or rejected?

**Answered by**: First-draft informed assumption under the shared classification rules.

**Answer**: Reject host-bit CIDRs before normalization and return `ErrInvalidCIDR` naming the masked network.

**Source**: [Requirement 15 intake recommendation](https://github.com/appvia/ipam/issues/15#issuecomment-7374789717).

### A3 - Library and CLI validation

**Question**: Should the CLI duplicate or reuse library allocation validation?

**Answered by**: First-draft informed assumption under the shared classification rules.

**Answer**: The CLI uses the library validation and reports the same invalid input as a failing command diagnostic.

**Source**: [Requirement 15 intake recommendation](https://github.com/appvia/ipam/issues/15#issuecomment-7374789717).

### A4 - Release migration documentation

**Question**: How should this breaking change be communicated?

**Answered by**: First-draft informed assumption under the shared classification rules.

**Answer**: Document it in `CHANGELOG.md` and release guidance, including caller and provider-compatible migration steps.

**Source**: [Requirement 15 intake recommendation](https://github.com/appvia/ipam/issues/15#issuecomment-7374789717).

### A5 - Stored-document scope

**Question**: Should stored-document normalization change in this Requirement?

**Answered by**: First-draft informed assumption under the shared classification rules.

**Answer**: No. Stored-document behavior, including issue #32, remains outside this change.

**Source**: [Requirement 15 intake recommendation](https://github.com/appvia/ipam/issues/15#issuecomment-7374789717).

## Review decisions

### R1 - Supersede stale allocation baseline semantics

**Question**: How should existing BASE-0003 allocation criteria be reconciled with the new caller-input behavior?

**Answered by**: Brief review on [PR 148, review comment R1](https://github.com/appvia/ipam/pull/148#issuecomment-7480063647).

**Answer**: The baseline must be revised rather than treated as a live contradiction. Host-bit explicit CIDRs are rejected at the caller boundary instead of canonicalized and replayed, and a zero-value `AllocationSpec` is invalid while an explicit CIDR, including an explicit full-width CIDR, remains an intentional `/0` representation.
