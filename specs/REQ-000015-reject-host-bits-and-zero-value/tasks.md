# Tasks: Reject ambiguous allocation requests

**Spec**: `specs/REQ-000015-reject-host-bits-and-zero-value/spec.md`
**Design**: `specs/REQ-000015-reject-host-bits-and-zero-value/plan.md`
**Requirement risk**: low

The Feature is sliced so strict request validation, compatibility boundaries,
error aggregation, CLI behavior and release migration can each land in one
reviewable pull request. Together they cover AC-1 through AC-20. The target
repository already runs tests and document lint on `pull_request`, so no CI
enabler is required.

## Feature: Reject ambiguous allocation requests

```yaml
kind: feature
title: Reject ambiguous allocation requests
parent: REQ-000015
repo: appvia/ipam
area: ipam
size: L
autonomy: Agent-led
risk: low
spec_path: specs/REQ-000015-reject-host-bits-and-zero-value/spec.md
what_to_build: Reject ambiguous caller allocation requests without mutation and give library and CLI callers an actionable correction while preserving valid allocation, pool and stored-document behavior.
acceptance:
  - AC-1
  - AC-2
  - AC-3
  - AC-4
  - AC-5
  - AC-6
  - AC-7
  - AC-8
  - AC-9
  - AC-10
  - AC-11
  - AC-12
  - AC-13
  - AC-14
  - AC-15
  - AC-16
  - AC-17
  - AC-18
  - AC-19
  - AC-20
constraints:
  - Follow the strict parser dispatch, selector, diagnostic, idempotency and mapped-address contracts in plan.md and contracts/allocation-validation.md.
  - Preserve storage schemas, stored-document reads, pool creation, child-pool semantics, valid request replay and existing placement policy.
  - Use synthetic CIDRs only; do not add credentials, production data or personal data.
test_expectations: []
hints:
  - specs/REQ-000015-reject-host-bits-and-zero-value/plan.md
  - specs/REQ-000015-reject-host-bits-and-zero-value/contracts/allocation-validation.md
depends_on: []
```

### Story: Reject host bits and omitted modes at the library boundary

```yaml
kind: story
title: Reject host bits and omitted modes at the library boundary
parent: Reject ambiguous allocation requests
repo: appvia/ipam
area: ipam
executor: implementer-high
size: M
autonomy: Agent-led
risk: low
spec_path: specs/REQ-000015-reject-host-bits-and-zero-value/spec.md
what_to_build: Add strict ordinary-allocation request parsing that requires exactly one mode, rejects IPv4, IPv6 and mapped-IPv4 host bits with one masked correction, classifies every nonzero prefix as a selected mode, and returns before idempotency or state mutation.
acceptance:
  - "AC-1: Reject explicit IPv4 host bits with ErrInvalidCIDR and one masked-network correction."
  - "AC-2: Reject explicit IPv6 host bits with ErrInvalidCIDR and one masked-network correction."
  - "AC-3: Reject a request with no selected mode with ErrInvalidArgument and a missing-mode diagnosis."
  - "AC-7: Reject invalid input before existing-ID replay or conflict handling."
  - "AC-12: Leave allocation and release state unchanged after host-bit or omitted-mode rejection."
  - "AC-16: Reject each IPv4 and IPv6 host-bit request independently with its own correction."
  - "AC-17: Run selector-shape validation before CIDR validation and produce no correction for an invalid shape."
  - "AC-20: Reject mapped IPv4 host-bit input with an unmapped canonical IPv4 correction."
constraints:
  - Implement strict behavior only for ordinary Client.Allocate requests; dispatch child-pool allocation to the existing canonical parser.
  - Preserve ErrInvalidCIDR and ErrInvalidArgument sentinel identities and existing contextual OpError values.
  - Stop before pool-state reads, identity replay, release processing and allocation-state CAS for local failures.
  - "NFR-1: Rejected requests cause 0 allocation-state changes."
  - "NFR-2: Each host-bit rejection names exactly 1 corresponding masked network."
test_expectations:
  - "AC-1, AC-2, AC-16 test: table-driven direct allocation tests prove IPv4 and IPv6 host-bit rejection, exact masked corrections and errors.Is(ErrInvalidCIDR)."
  - "AC-3, AC-17 test: direct allocation tests prove missing mode and selector-shape precedence match ErrInvalidArgument without a CIDR correction."
  - "AC-7 test: an existing allocation ID with host-bit input is rejected before replay or conflict and the existing allocation remains unchanged."
  - "AC-12 test: recording-store state and write assertions prove rejected requests leave allocations and release records unchanged."
  - "AC-20 test: mapped IPv4 host-bit input matches ErrInvalidCIDR and suggests the exact native IPv4 masked network."
hints:
  - allocation.go
  - canonical.go
  - errors.go
  - client_test.go
  - specs/REQ-000015-reject-host-bits-and-zero-value/decisions/ADR-0002-caller-allocation-boundary.md
depends_on: []
```

### Story: Preserve valid allocation and pool-creation semantics

```yaml
kind: story
title: Preserve valid allocation and pool-creation semantics
parent: Reject ambiguous allocation requests
repo: appvia/ipam
area: ipam
executor: implementer-high
size: M
autonomy: Agent-led
risk: low
spec_path: specs/REQ-000015-reject-host-bits-and-zero-value/spec.md
what_to_build: Pin valid next, canonical explicit, explicit full-width and idempotent requests against the strict parser while retaining stored-document, root pool and child-pool canonicalization behavior.
acceptance:
  - "AC-4: A valid nonzero next-available selector keeps existing placement and policy behavior."
  - "AC-5: A canonical explicit range keeps existing explicit-allocation and recorded-range behavior."
  - "AC-6: A deliberate explicit full-width range remains representable."
  - "AC-13: Historical stored-document read behavior remains unchanged."
  - "AC-14: Root and child pool creation retain existing CIDR masking and replay behavior."
  - "AC-18: An explicit full-width request outside or conflicting with a pool follows existing containment or availability rules."
  - "AC-19: Repeating a caller identity with the same canonical explicit range remains idempotent."
  - "AC-20: A canonical mapped IPv4 request keeps existing conversion to native IPv4."
constraints:
  - Keep canonicalAllocationRequest for child carve-out, child validation, child replay and stored representations; do not widen strict ordinary-allocation semantics into those paths.
  - Preserve existing invalid selected-prefix classification for every nonzero prefix outside the valid range.
  - Do not change pool, allocation or storage document schemas.
test_expectations:
  - "AC-4, AC-5, AC-6, AC-18 test: direct allocation regression tests prove valid nonzero, canonical explicit and explicit /0 requests retain existing placement, containment and availability outcomes."
  - "AC-13 test: existing document-read coverage plus a regression fixture prove historically accepted stored shapes retain current behavior."
  - "AC-14 test: root creation, child carve-out and same-spec child replay tests prove host-bit masking remains on pool-creation paths."
  - "AC-19 test: same-ID canonical replay returns the existing allocation without creating another."
  - "AC-20 test: canonical mapped IPv4 input succeeds and stores the converted native IPv4 CIDR."
hints:
  - allocation.go
  - pool.go
  - document.go
  - client_test.go
  - pool_test.go
  - specs/REQ-000015-reject-host-bits-and-zero-value/decisions/ADR-0002-caller-allocation-boundary.md
depends_on:
  - Reject host bits and omitted modes at the library boundary
```

### Story: Aggregate allocation validation diagnostics before state access

```yaml
kind: story
title: Aggregate allocation validation diagnostics before state access
parent: Reject ambiguous allocation requests
repo: appvia/ipam
area: ipam
executor: implementer-high
size: M
autonomy: Agent-led
risk: low
spec_path: specs/REQ-000015-reject-host-bits-and-zero-value/spec.md
what_to_build: Collect independent pool, allocation-ID, metadata and strict request failures for ordinary allocation, preserving one failure unchanged and joining multiple causes under one invalid_request OpError without consulting state.
acceptance:
  - "AC-1: A joined host-bit diagnosis retains ErrInvalidCIDR discoverability."
  - "AC-2: IPv6 host-bit failures remain discoverable when local validation is aggregated."
  - "AC-3: A joined missing-mode diagnosis retains ErrInvalidArgument discoverability."
  - "AC-7: State-dependent replay and conflict remain outside local aggregation and run only after valid input."
  - "AC-9: Direct callers receive the missing-mode category from the same aggregated boundary used by the CLI."
  - "AC-12: A sole or multiple local validation failure performs no allocation or release-state change."
constraints:
  - Preserve a sole field-specific OpError exactly, including its reason and sentinel.
  - For two or more failures, use outer reason invalid_request and ordered causes in pool, ID, metadata, request order.
  - Keep every cause as an inspectable OpError, preserve errors.Is traversal and omit rejected metadata values from rendering.
  - Exclude state-dependent existing-ID replay and conflict from the aggregate.
test_expectations:
  - "AC-1, AC-2, AC-3, AC-7 test: aggregate tests walk the joined tree and prove every ErrInvalidCIDR and ErrInvalidArgument cause remains discoverable before any state access."
  - "AC-7, AC-9 test: one missing-mode failure retains its existing OpError shape and a multi-cause result keeps invalid_metadata on its inner metadata cause."
  - "AC-12 test: multi-cause tests use a recording store to assert zero pool-state reads, conditional writes and release-record changes."
  - "AC-1, AC-2, AC-3, AC-12 test: rendered diagnostics preserve deterministic cause order and redact rejected metadata."
hints:
  - allocation.go
  - errors.go
  - client_test.go
  - errors_message_test.go
  - specs/REQ-000015-reject-host-bits-and-zero-value/decisions/ADR-0004-validation-diagnostics.md
  - specs/BASE-0006-error-contract/spec.md
depends_on:
  - Reject host bits and omitted modes at the library boundary
```

### Story: Expose strict allocation validation through the CLI

```yaml
kind: story
title: Expose strict allocation validation through the CLI
parent: Reject ambiguous allocation requests
repo: appvia/ipam
area: ipam
executor: implementer-high
size: M
autonomy: Agent-led
risk: low
spec_path: specs/REQ-000015-reject-host-bits-and-zero-value/spec.md
what_to_build: Make the allocation command delegate strict and aggregate validation to the library, preserve selector shape and mapped-address outcomes, render joined causes deterministically, exit 2 and emit no success result on rejection.
acceptance:
  - "AC-8: Direct and command-line host-bit rejection agree on ErrInvalidCIDR semantics, one correction and exit status 2."
  - "AC-9: Direct and command-line omitted-mode rejection agree on ErrInvalidArgument semantics and exit status 2."
  - "AC-10: A host-bit CLI request exits 2, names the masked network and emits no successful allocation."
  - "AC-11: A CLI request with no mode exits 2, identifies the missing mode and emits no successful allocation."
  - "AC-17: CLI and library selector-shape failures retain usage status 2 without speculative CIDR correction."
  - "AC-20: CLI mapped host-bit and canonical mapped requests match the direct library classification and native IPv4 correction or conversion."
constraints:
  - Keep exactly-one-changed-flag validation in Cobra; do not duplicate CIDR canonicality logic in the CLI.
  - Cover no flags and an explicitly supplied --prefix-length 0 as distinct paths, both with no successful output and no state access.
  - Render one ipam outer line followed by deterministic joined causes for aggregate errors, retain redaction and exit 2.
  - "NFR-3: 100% of host-bit errors map to ErrInvalidCIDR or CLI status 2, and 100% of omitted-mode errors map to ErrInvalidArgument or CLI status 2."
test_expectations:
  - "AC-8, AC-10 test: CLI host-bit table cases compare the exact library correction, status 2 and absence of successful output."
  - "AC-9, AC-11 test: separate no-flag and explicit --prefix-length 0 harness cases prove missing-mode diagnosis, status 2, no success output and no state access."
  - "AC-17 test: CLI selector-shape cases prove usage status 2 and no CIDR correction."
  - "AC-20 test: CLI mapped host-bit input emits the native IPv4 correction while canonical mapped input allocates and reports the converted native IPv4 range."
  - "AC-8, AC-9 test: CLI aggregate cases prove newline ordering, full metadata redaction, status 2 and no state access when either or both sentinels are present."
hints:
  - cmd/ipam/commands.go
  - cmd/ipam/main.go
  - cmd/ipam/main_test.go
  - specs/BASE-0014-cli/spec.md
  - specs/REQ-000015-reject-host-bits-and-zero-value/contracts/allocation-validation.md
depends_on:
  - Aggregate allocation validation diagnostics before state access
  - Preserve valid allocation and pool-creation semantics
```

### Story: Document the breaking allocation input migration

```yaml
kind: story
title: Document the breaking allocation input migration
parent: Reject ambiguous allocation requests
repo: appvia/ipam
area: ipam
executor: implementer-low
size: S
autonomy: Agent-led
risk: low
spec_path: specs/REQ-000015-reject-host-bits-and-zero-value/spec.md
what_to_build: Add one Unreleased breaking-change note that explains host-bit and omitted-mode rejection, canonical and explicit-mode migration, and the provider-compatible release requirement.
acceptance:
  - "AC-15: The release guidance states both rejected patterns, canonical resubmission, explicit mode selection and the dependent provider-compatible breaking-release warning."
constraints:
  - Keep the note in the existing Unreleased release structure and use synthetic ranges only.
  - Do not add prose-derived unit tests; use document review and the repository's existing Markdown lint and path checks.
  - "NFR-4: Include 1 release migration note before the provider-compatible release is declared ready."
test_expectations:
  - "AC-15 review: a release reviewer confirms the note covers host bits, omitted modes, canonical resubmission, explicit selection and provider-compatible release coordination."
  - "AC-15 check: make lint-docs passes with the CHANGELOG entry and all referenced paths remain valid."
hints:
  - CHANGELOG.md
  - specs/REQ-000015-reject-host-bits-and-zero-value/decisions/ADR-0003-selector-and-migration.md
depends_on:
  - Expose strict allocation validation through the CLI
```
