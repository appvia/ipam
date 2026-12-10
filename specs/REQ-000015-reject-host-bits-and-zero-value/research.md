# Research: Reject ambiguous allocation requests

**Spec**: [spec.md](spec.md)
**Created**: 2026-12-09

## Codebase evidence

| Evidence | Pattern and consequence | Trace |
| --- | --- | --- |
| `allocation.go:25-104` `Client.Allocate`, `allocateWithStatus` | Validate identity, metadata and request before pool locking and `allocateAttempt`. `Client.Allocate` passes `allowChildID=false`; the shared function must dispatch that branch to strict validation while preserving true/child canonicalization. | FR-1..FR-7, AC-1..AC-3, AC-7, AC-12, AC-14, NFR-1 |
| `allocation.go:109-219` `allocateAttempt` | Existing-ID replay, request selection and the successful storage write occur after the caller request parser. The strict check can reject before idempotency, policy or mutation. | FR-5, FR-6, AC-7, AC-12, AC-19 |
| `allocation.go:723-741` `canonicalAllocationRequest` | Current code treats zero as a next `/0`, masks explicit CIDRs and is also used by child-pool validation/replay. Changing it globally would violate pool-creation scope. | FR-1, FR-3, FR-7, AC-3, AC-6, AC-13, AC-14 |
| `canonical.go:23-51` `canonicalNetPrefix` | One canonicalization owner handles mapped IPv4, zones, malformed prefixes and masking. Strict allocation validation must reuse it without masking caller error away. | FR-1, FR-2, AC-1, AC-2, AC-20, NFR-2 |
| `pool.go:219-228`, `pool.go:775-814`, `pool.go:842-856` | Child carve-out calls `allocateWithStatus(..., true)`; child request validation and replay also depend on the old canonical helper. All three remain outside the strict ordinary-allocation policy. | FR-7, AC-14 |
| `cmd/ipam/commands.go:668-731` `allocCreateCommand` | Exactly-one flag is already enforced from Cobra's `Changed` state. A syntactically valid CIDR can flow unchanged to the library, so no duplicate host-bit validator is needed. | FR-5, AC-8..AC-11, AC-17 |
| `cmd/ipam/main.go:111-133` `exitCode` | Both required sentinel categories already map to exit `2`; the public category can remain stable. | NFR-3, AC-8, AC-9 |
| `pool.go:125`, `client.go:296-323` and migration flows | The repository uses `errors.Join` to carry independent causes while preserving `errors.Is`. Reuse that standard-library pattern for local allocation validation rather than add a public multi-error type. | FR-2, FR-5, FR-6, AC-1..AC-3, AC-7, AC-8..AC-12 |
| `client_test.go:206-251`, `cmd/ipam/main_test.go:1083-1160` | Existing tests establish canonical replay and direct/CLI error mapping. Add focused table cases there and preserve unrelated scenarios. | AC-1..AC-12, AC-19, AC-20 |
| `specs/BASE-0003-allocations/spec.md:61-68` | Baseline AC-15 and the masked/unmasked equivalence were explicitly deprecated by REQ-000015. Other allocation placement and replay contracts remain applicable. | AC-4..AC-7, AC-18, AC-19 |
| `specs/BASE-0005-input-validation/spec.md:23-58` | Pool creation intentionally masks and sorts caller CIDRs, including mapped input. This allocation change must not reinterpret that baseline. | FR-7, AC-14 |
| `CHANGELOG.md` `[Unreleased]` | Breaking behavior already uses explicit `**Breaking change:**` notes with migration and coordinated release text. | FR-8, AC-15, NFR-4 |

## Decisions

### D1 - Strict validation belongs to the ordinary allocation boundary

**Decision**: `Client.Allocate` uses a strict caller request parser. In the
shared `allocateWithStatus` seam, `allowChildID=false` selects that parser and
`allowChildID=true` selects `canonicalAllocationRequest`. Child-pool creation,
validation and replay therefore continue to use the existing canonical parser,
as do stored request decoders and validators.

**Rationale**: The two input contracts are intentionally different. The spec
rejects ambiguous caller allocation requests but requires existing pool creation
and stored-document behavior. A global change to `canonicalAllocationRequest`
would silently expand scope (FR-7; AC-13, AC-14).

**Alternatives considered**:

- Change `canonicalAllocationRequest` globally, or put strict parsing
  unconditionally in `allocateWithStatus`: rejected because
  `createPoolAttempt` uses the shared seam for its actual child carve-out and
  would start rejecting host bits despite AC-14.
- Duplicate full parsing in the library and CLI: rejected because the same
  input could receive different correction or error categories; the CLI already
  delegates valid syntax to the library (FR-5; AC-8, AC-9).
- Normalize then compare the string text: rejected because `netip.Prefix`
  canonicalization and mapped-IPv4 conversion are semantic, and a strict string
  policy would be brittle (AC-20).

### D2 - Compare semantic network addresses before accepting canonicalization

**Decision**: Derive the normal canonical result with `canonicalNetPrefix`, but
for native addresses compare the submitted address with its masked address, and
for mapped IPv4 compare the unmapped address and adjusted prefix length with
their masked form. Reject when masking changed the network address; otherwise
accept the canonical representation, including the established unmapped IPv4
result for mapped input.

**Rationale**: A canonical mapped prefix differs in representation from native
IPv4 even when it has no host bits, so a whole-value comparison would conflate
format conversion with loss of intent. Comparing network addresses after moving
to the effective family detects exactly the forbidden ambiguity and yields the
required unmapped IPv4 correction (AC-2, AC-20; BASE-0005 AC-4).

**Alternatives considered**:

- Compare the original and canonical `netip.Prefix` directly: rejected because
  it rejects every mapped address, even a canonical mapped one (AC-20).
- Reject every mapped input: rejected because the approved spec preserves
  valid mapped canonicalization except for host bits and asks for a specific
  mapped host-bit correction (AC-20).
- Mask and continue for values with host bits: rejected because it is the
  behavior the requirement changes (AC-1, AC-2).

### D3 - Make selector presence explicit with the existing fields

**Decision**: A valid `CIDR` selects explicit mode. Every nonzero
`PrefixLength`, including a negative or out-of-range value, selects
next-available mode. Both or neither selects `ErrInvalidArgument`; zero does not
select a next `/0`. Once a nonzero next selector has passed shape validation,
an invalid value fails as `ErrInvalidCIDR` under the existing length rules.
Deliberate `/0` requests use `0.0.0.0/0` or `::/0` as an explicit CIDR.

**Rationale**: `AllocationSpec` already has two selector fields and the spec
requires a deliberate full-width mode without adding a wire or public type
change. This interpretation fills the ordinary representation detail inside
the approved outcome (FR-3, FR-4; AC-3, AC-6, AC-18).

**Alternatives considered**:

- Add a public mode field or pointer to distinguish flag presence: rejected
  because it expands every caller and persisted model unnecessarily, while an
  explicit `/0` CIDR already represents the intent (FR-4; AC-6).
- Interpret `0` as `/0` only for direct callers but not CLI: rejected because
  FR-5 requires observable agreement and the CLI parses to the same struct
  (AC-8, AC-9).

### D4 - Preserve sentinels and delegate CLI classification

**Decision**: Strict boundary failures wrap `ErrInvalidCIDR` or
`ErrInvalidArgument` and retain `OpError` context. The CLI does not remap the
message or add another validation category; existing `exitCode` converts both
sentinels to status `2`.

**Rationale**: Existing direct and CLI contracts already provide the required
classification. Reusing one error message produces the exact same correction
and avoids drift in usage/exit behavior (FR-2, FR-5; AC-8..AC-11, NFR-3).

**Alternatives considered**:

- New sentinels for host bits or missing mode: rejected because callers already
  branch on the approved categories and no new category is required
  (AC-1..AC-3).
- CLI pre-validation for actionable text: rejected because it duplicates library
  behavior and creates another correction path (AC-8, AC-9).

### D5 - Aggregate independent local validation diagnostics

**Decision**: For ordinary allocation, evaluate the local pool, allocation ID
and reserved-ID, metadata and request-parser checks independently. Return a
single failure as its original field-specific `*OpError`. For two or more
failures, return one outer `OpError` with the ordinary operation/pool/ID
context, `Reason == "invalid_request"`, and an `errors.Join` of the causes in
deterministic field order. Each cause keeps its own reason and sentinel. Return
before any pool-state read, ID replay or CAS. The request parser still applies
selector-shape precedence before CIDR validation, so a combined selector shape
is one request-parser diagnostic rather than two contradictory ones.
State-dependent existing-ID replay/conflict runs only after local validation is
empty.

**Rationale**: Aggregating causes avoids forcing a caller to retry once for
every independent local mistake, while preserving AC-7's requirement that an
invalid request is rejected before idempotency and preserving NFR-1's no-write
guarantee. `errors.Join` is already used by the repository and keeps every
wrapped sentinel available to `errors.Is` (FR-2, FR-5, FR-6; AC-1..AC-3, AC-7,
AC-8, AC-9, AC-12).

**Alternatives considered**:

- Keep fail-fast local validation: rejected because it hides independently
  discoverable corrections and forces avoidable retry cycles.
- Validate all local fields, then read pool state to include an existing-ID
  conflict: rejected because AC-7 requires invalid input to stop before
  idempotency and the design guarantees deterministic rejection without state
  access.
- Add a new public multi-error type: rejected because `errors.Join` already
  preserves causes and the existing `OpError` context boundary.

## Assumptions

- **ASM-1**: `AllocationSpec{PrefixLength: 0}` and a zero-value `CIDR` mean no
  selected mode; an explicit `/0` CIDR remains the deliberate full-width form.
  At the CLI, an omitted flag fails the changed-flag check, while explicitly
  supplying `--prefix-length 0` passes that check and is rejected as omitted
  mode by the strict library boundary before storage is accessed. Reason: the
  two existing selector fields express the library contract by value, and Cobra
  exposes flag presence separately from the resulting `int`. Trace: FR-3,
  FR-4, FR-5, AC-3, AC-6, AC-9, AC-11, AC-18; `cmd/ipam/commands.go:695-710`.
- **ASM-2**: A canonical mapped IPv4 prefix is accepted and follows existing
  conversion to native IPv4; only loss of network-address bits is rejected.
  Direct-library and CLI proof use a canonical mapped selector contained in
  the pool and assert successful allocation using the converted native IPv4
  CIDR, separately from the mapped host-bit rejection case. Reason: AC-20
  distinguishes host bits after conversion and BASE-0005 AC-4 requires the
  existing mapped representation rule. Trace: FR-2, AC-5, AC-20.
- **ASM-3**: Pool, allocation ID/reserved-ID, metadata and request validation
  are independent local inputs and all run before allocation idempotency lookup
  or storage reads. Their failures are collected rather than short-circuited:
  a sole failure remains unchanged, while multiple failures join under outer
  reason `invalid_request` and retain their field reasons. Reason: a caller can
  correct every local error in one retry, while preserving the explicit “before
  idempotency” guarantee requires no state-dependent replay or conflict lookup
  before the aggregate is empty. Trace: `allocation.go:43-104`, AC-7, AC-12,
  NFR-1; proposed BASE-0006 overlay.
- **ASM-4**: The host-bit error uses `allocation CIDR <input> has host bits; use
  <masked>: ipam: invalid CIDR`-style wording. The exact prose is an
  implementation detail, but it contains exactly one masked correction and
  wraps `ErrInvalidCIDR`. Trace: FR-2, AC-1, AC-2, AC-20, NFR-2.
- **ASM-5**: Selector-shape failures are independent of the CIDR's host-bit
  status and run first. Reason: the CLI already reports its exactly-one-selector
  error before parsing `--cidr`, and AC-17 explicitly requires that ordering.
  Trace: `cmd/ipam/commands.go:695-710`, AC-17.
- **ASM-6**: Child-pool creation, validation and replay remain on existing
  canonicalization semantics, including mapped conversion and masking. The
  shared lower-level seam dispatches `allowChildID=true` to
  `canonicalAllocationRequest`, while ordinary `Client.Allocate` uses false and
  strict validation. Reason: FR-7 and AC-14 leave pool creation unchanged even
  though the child carve-out uses the shared function. Trace:
  `allocation.go:44`, `pool.go:219-228`, `pool.go:775-814`,
  `pool.go:842-856`.
- **ASM-7**: One `CHANGELOG.md` `[Unreleased]` entry is sufficient release
  migration documentation; README examples remain valid because they already
  use canonical explicit CIDRs and nonzero lengths. Reason: the spec's
  deliverable is release guidance rather than a new user workflow. Trace: FR-8,
  AC-15, NFR-4.
- **ASM-8**: A negative or otherwise out-of-range prefix length still counts as
  the next-available selector being present. It therefore reaches existing
  `ErrInvalidCIDR` length validation rather than the new omitted-mode check.
  Reason: only zero represents omission, and BASE-0003 AC-17 already assigns
  invalid lengths to `ErrInvalidCIDR`. Trace: FR-3, AC-3, AC-17, BASE-0003
  allocations AC-17, `allocation.go:736-739`.
- **ASM-9**: “Comprehensive validation” applies to independent, deterministic
  local fields only. It preserves one sole cause exactly; multiple applicable
  pool/ID/metadata/request causes become an `invalid_request` outer `OpError`
  whose joined causes keep field reasons. It does not read an existing
  allocation to add a state-dependent replay/conflict cause. Reason: AC-7 puts
  request rejection before idempotency, and this requirement is intended to
  reject bad caller input without allocation-state access. Trace: FR-6, AC-7,
  AC-12, NFR-1;
  review discussion
  `https://github.com/appvia/ipam/pull/171#discussion_r4858675478`.

## Adapted `speckit-analyze` findings (passes A-D and F)

The analysis was read-only across `spec.md`, the drafted `plan.md`,
`data-model.md` and this file. Pass E (task coverage) was omitted by the pipeline
rules.

| Pass | Finding | Resolution |
| --- | --- | --- |
| A - Duplication | No near-duplicate or contradictory requirements remain. Repeated design description is traceability, not a second behavior contract. | None. |
| B - Ambiguity | The spec says a next size is required but does not explicitly classify negative or greater-than-128 values as selected versus omitted. | ASM-8 preserves the baseline: they are selected and fail existing `ErrInvalidCIDR` length validation. No spec edit is needed. |
| C - Underspecification | The public `int` cannot retain whether a CLI `--prefix-length 0` flag was syntactically present, but the approved outcome rejects an omitted zero-value mode. | ASM-1 uses field values as the public contract: zero is omitted, and deliberate `/0` uses explicit CIDR. No scope edit is needed. |
| C - Underspecification | The artifacts did not initially state what happens when a mapped prefix converts to valid native IPv4 with no host bits. | ASM-2 accepts that established canonical conversion and rejects only host-bit loss. |
| D - Constitution | No conflict. Input is checked at the boundary, all behavior has named proof, the existing exact-pinned stack remains, CLI accessibility is unchanged and no real data or secret path is added. | Recorded in the plan Constitution Check with no exceptions. |
| F - Inconsistency | `canonicalAllocationRequest` serves ordinary allocation and child-pool paths, so a global design change would contradict FR-7 and AC-14. | D1/ADR-0002 scopes strict behavior to `Client.Allocate`; ASM-6 preserves pool creation. No `(proposed)` spec edit is needed. |
| F - Inconsistency (redraft review R1) | The first draft named `allocateWithStatus` as the strict boundary without resolving that `createPoolAttempt` also uses it for the real child carve-out. | ASM-6 and ADR-0002 now define the `allowChildID` parser dispatch; plan, data model, contract, threat model and AC-14 proof pin both sides. |
| B - Ambiguity (redraft review R2) | “Positive nonzero” in `data-model.md` could classify a negative prefix as an omitted mode instead of a selected invalid range. | ASM-8 defines every nonzero integer as selected; only zero is omission, and selected invalid values retain `ErrInvalidCIDR`. |
| C - Underspecification (redraft review R1) | The artifacts asserted canonical mapped acceptance but named only mapped host-bit rejection, so the preserved success path was not executable as proof. | ASM-2 now names separate direct-library and CLI canonical mapped success tests, each asserting conversion to the native IPv4 CIDR, while retaining the noncanonical rejection test. |
| C - Underspecification (redraft review R2) | The CLI contract distinguished no flags from a zero-valued direct request but did not name the explicitly supplied `--prefix-length 0` path. | ASM-1 now defines that Cobra's changed flag produces a zero-valued library selector; the CLI test requires status `2`, missing-mode text, no success output and no state access. |
| F - Inconsistency (human review) | Fail-fast local validation hides independently actionable ID, metadata and request errors, and the desired comprehensive behavior was not stated. | ASM-3, ASM-9 and D5 now join every independent local cause before state access. Selector-shape precedence remains inside the request parser, and state-dependent existing-ID conflict remains outside the aggregate to satisfy AC-7. The plan, contract, data model, ADR-0004, threat model and named proof cover the behavior. |
| C - Underspecification (human review, aggregate contract) | The aggregate retained all causes but did not state the outer `OpError.Reason` or explicitly preserve the baseline metadata reason and rendering semantics. | Proposed BASE-0006 and BASE-0014 overlays define the result shape: sole failures remain unchanged; multiple failures use outer `invalid_request`, inner field `OpError` reasons, ordered newline rendering, metadata redaction and exit `2`. ASM-3/ASM-9, the contract, ADR-0004, plan, data model, threat model and proof map now carry the same rule. |

The post-redraft adapted A-D/F pass found no further duplication, unresolved
ambiguity, underspecification, constitution conflict or cross-artifact
inconsistency. The review finding is resolved through ASM-3 and ASM-9 plus the
proposed BASE-0006 and BASE-0014 overlays. No change to the approved REQ-000015
`spec.md` is required.

The `(proposed)` edits are limited to the related baseline specs:
`specs/BASE-0006-error-contract/spec.md` and
`specs/BASE-0014-cli/spec.md`. They define aggregate public errors and CLI
rendering without renumbering existing acceptance criteria.

## Open blockers

None. All open details are implementation choices inside the approved outcome
with safe defaults in `ASM-1` through `ASM-9`.
