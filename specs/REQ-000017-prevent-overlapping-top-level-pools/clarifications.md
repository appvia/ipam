# Clarifications

No author answers or accepted review corrections were supplied for Requirement 17 before this draft. The first-draft review therefore applies the shared classification rules and records the remaining implementation detail as an assumption.

## B1 - Root-pool overlap coordination

**Question**: Should same-store root-pool overlap prevention serialize overlap decisions through a shared registry document using conditional writes, or use a best-effort read-and-write check that leaves concurrent races for `ipam doctor`?

**Answered by**: Applied as an informed first-draft assumption under the shared classification rules.

**Answer**: Use a shared registry document with conditional writes. This keeps overlap decisions correct under concurrency without locks or leases and preserves the Requirement's CAS-only constraint.

**Source**: [Requirement 17](https://github.com/appvia/ipam/issues/17)

## R1 - Store with no root-pool document

**Question**: What should happen when a store has no root-pool coordination document?

**Answered by**: Pull request reviewer, accepted review correction.

**Answer**: Create the root-pool coordination document when the first root pool is created.

**Source**: [Pull request 127 review comment](https://github.com/appvia/ipam/pull/127#pullrequestreview-6136571252)

## R2 - Future prefix updates

**Question**: How should future support for adding or removing prefixes from pools affect the coordination design?

**Answered by**: Pull request reviewer, accepted review correction.

**Answer**: Bear prefix additions and removals in mind so the coordination design can support updating prefix membership later without introducing a throwaway structure.

**Source**: [Pull request 127 review comment](https://github.com/appvia/ipam/pull/127#pullrequestreview-6136571252)
