# Tasks: Prevent overlapping top-level pools

**Spec**: `specs/REQ-000017-prevent-overlapping-top-level-pools/spec.md`
**Design**: `specs/REQ-000017-prevent-overlapping-top-level-pools/plan.md`
**Requirement risk**: medium

This slice proposes one Feature and six Stories for appvia/ipam#17. The
materialise workflow creates those seven issues only after human merge; this
document does not create issues. Every block uses the registered `ipam` area,
one repository per Story, medium risk and Paired autonomy because the Requirement
changes CAS coordination and a public conflict outcome.

The existing `.github/workflows/test.yml` runs the test workflow on
`pull_request` across Linux, macOS and Windows, including Linux race testing,
lint and emulator integration. No CI Enabler is needed. The Stories are ordered
so registry persistence lands before lifecycle integration, while diagnostics
and documentation can merge only after the behaviour they describe exists.

## Feature: Prevent overlapping top-level pools

Add CAS-serialised root-range coordination, preserve root-pool lifecycle and
legacy-store behaviour, expose read-only diagnosis for overlap and registry
inconsistency, and document the resulting create rule. Each Story is one
implementation PR; none changes backend permissions, storage interfaces,
CIDR canonicalisation or child-pool behaviour.

```yaml
kind: feature
title: Prevent overlapping top-level pools
parent: REQ-000017
repo: appvia/ipam
area: ipam
size: L
autonomy: Paired
risk: medium
spec_path: specs/REQ-000017-prevent-overlapping-top-level-pools/spec.md
what_to_build: Root pools in one store and address family become usable only when their canonical CIDRs do not overlap, concurrent creators are CAS-serialised, lifecycle state is diagnosable, and legacy stores preserve their existing usable roots during bootstrap.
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
constraints:
  - Correctness relies only on storage conditional writes; no lock, lease, wall-clock expiry or backend extension may coordinate roots.
  - Preserve the existing public CreatePool, DeletePool and ListPools signatures, pool and allocation-state document schemas, CIDR canonicalisation, lifecycle conventions and child-pool behaviour.
  - Keep all fixtures synthetic and avoid endpoints, credentials, client identifiers or real data in code, tests, diagnostics and docs.
  - Apply NFR-1 through NFR-4, with deterministic tests and no automatic doctor repair.
test_expectations:
  - "AC-1 through AC-16: the six Story PRs provide the named automated behaviour proof or the document review required by constitution C-II.1."
  - "AC-5 test: at least 1,000 deterministic concurrent overlap trials produce at most one usable proposed root in every trial."
  - "AC-12 test: at least 100 deterministic overlap rejections retain the public overlap conflict category."
  - "AC-9, AC-10, NFR-3, NFR-4: doctor coverage includes at least 10 overlap fixtures and at least 10 disjoint or adjacent fixtures."
hints:
  - specs/REQ-000017-prevent-overlapping-top-level-pools/plan.md
  - specs/REQ-000017-prevent-overlapping-top-level-pools/data-model.md
  - specs/REQ-000017-prevent-overlapping-top-level-pools/contracts/root-pool-overlap.md
  - specs/REQ-000017-prevent-overlapping-top-level-pools/contracts/doctor-root-pools.md
depends_on: []
```

### Story: Persist the versioned root registry

**Size**: M. **Autonomy**: Paired. **Agent**: `implementer-high`. This Story is
the foundation for every root lifecycle change and introduces CAS state with
strict persisted-document validation.

- [ ] T001 Add the root registry model, codec and CAS mutation primitive under
  `pools/.root-registry.json`, with deterministic encoding and validation tests.

```yaml
kind: story
title: Persist the versioned root registry
parent: Prevent overlapping top-level pools
repo: appvia/ipam
area: ipam
executor: implementer-high
size: M
autonomy: Paired
risk: medium
spec_path: specs/REQ-000017-prevent-overlapping-top-level-pools/spec.md
what_to_build: Add the internal root_pool_registry v1 document, strict codec, deterministic root and CIDR ordering, state invariants, and reusable CreateIfAbsent and PutIfMatch transitions. Unknown versions, malformed entries and ambiguous CAS outcomes remain explicit errors and are never overwritten or interpreted as success.
acceptance:
  - "AC-10: Stored overlap-protection state is validated so schema, duplicate-entry, family, CIDR and state inconsistencies are distinguishable from valid state."
  - "AC-15: Registry entries retain incarnation and pending, active or deleting state needed for lifecycle-safe ownership."
constraints:
  - Follow data-model.md, contracts/root-pool-overlap.md and decisions/ADR-0002-root-registry.md.
  - Keep the key below the existing pools/ capability, round-trip opaque storage versions and use only Get, List, CreateIfAbsent and PutIfMatch.
  - Do not change pool or allocation-state wire schemas, add a backend operation, or add automatic state repair.
test_expectations:
  - "AC-10 test: table tests reject unsupported or malformed schema, duplicate IDs, invalid family, CIDR or lifecycle state, and assert the stored bytes are unchanged."
  - "AC-15 test: codec and transition tests round-trip incarnation and every pending, active and deleting state without normalising ambiguous ownership."
  - "AC-10 test: a recording store proves stale versions retry and an unknown conditional-write outcome is reread rather than treated as success or failure by assumption."
hints:
  - document.go
  - internal/document
  - storage/storage.go
  - specs/REQ-000017-prevent-overlapping-top-level-pools/data-model.md
  - specs/REQ-000017-prevent-overlapping-top-level-pools/contracts/root-pool-overlap.md
depends_on: []
```

### Story: Reserve root ranges during creation

**Size**: M. **Autonomy**: Paired. **Agent**: `implementer-high`. This Story
activates overlap enforcement, public conflict classification and legacy
bootstrap for the normal root-create path.

- [ ] T002 Integrate registry reservation and bootstrap into root `CreatePool`,
  before pool publication, while retaining child-pool and existing idempotent
  behaviour.

```yaml
kind: story
title: Reserve root ranges during creation
parent: Prevent overlapping top-level pools
repo: appvia/ipam
area: ipam
executor: implementer-high
size: M
autonomy: Paired
risk: medium
spec_path: specs/REQ-000017-prevent-overlapping-top-level-pools/spec.md
what_to_build: Before publishing root pool documents, bootstrap absent state from usable roots, canonicalise the proposal, reject any same-store same-family CIDR intersection with ErrConflict reason overlap, reserve an owned pending entry, publish the existing documents and activate the reservation. Keep disjoint, adjacent, other-family, other-store, child-pool and exact idempotent cases unchanged.
acceptance:
  - "AC-1: The first valid root in an empty store becomes usable and is represented in the registry."
  - "AC-2: A disjoint root in the same store and family becomes usable."
  - "AC-3: Every equal, nested, enclosing or partial IPv4 intersection is rejected and no rejected pool becomes usable."
  - "AC-4: Every equal, nested, enclosing or partial IPv6 intersection is rejected and no rejected pool becomes usable."
  - "AC-6: An overlapping CIDR in a different store remains allowed."
  - "AC-7: IPv4 and IPv6 root pools in the same store remain independent."
  - "AC-8: Adjacent same-family ranges remain allowed."
  - "AC-12: Overlap is caller-distinguishable from invalid CIDR, write contention and an existing pool identifier."
  - "AC-13: A multi-CIDR proposal containing one overlap is rejected atomically."
  - "AC-14: Existing accepted non-canonical input is compared by canonical address range."
  - "AC-16: A legacy store with usable roots is bootstrapped without replacing those pool documents and subsequent decisions include every root."
constraints:
  - Reserve pending state before either root document can make the proposal usable; do not reserve child pools.
  - Reuse canonicalPool, ListPools usability rules and existing bounded retry and publication semantics; child writes and old pool document bytes remain unchanged.
  - A present invalid registry is never rebuilt or overwritten; absence is the only bootstrap case.
  - "NFR-2: at least 100 deterministic overlap-rejection trials preserve the overlap classification."
test_expectations:
  - "AC-1, AC-2, AC-6, AC-7, AC-8 test: focused happy-path tables prove first, disjoint, cross-store, cross-family and adjacent creates become usable with correct registry membership."
  - "AC-3, AC-4, AC-13, AC-14 test: IPv4 and IPv6 equal, containing, contained and partial overlap tables prove canonical comparison and whole-proposal rejection with zero rejected documents."
  - "AC-12 test: at least 100 deterministic trials prove the error matches ErrConflict with reason overlap and does not match ErrInvalidCIDR, pool_exists or contention."
  - "AC-16 test: a recording legacy-store fixture preserves every usable root, creates one active registry entry per root and rejects a later overlap."
hints:
  - pool.go
  - canonical.go
  - errors.go
  - client.go
  - specs/REQ-000017-prevent-overlapping-top-level-pools/contracts/root-pool-overlap.md
  - specs/REQ-000017-prevent-overlapping-top-level-pools/decisions/ADR-0003-lifecycle-migration.md
depends_on:
  - Persist the versioned root registry
```

### Story: Prove concurrent overlapping creates are exclusive

**Size**: M. **Autonomy**: Paired. **Agent**: `implementer-high`. This Story
hardens the registry reservation path against concurrent callers and injected
failure windows.

- [ ] T003 Add deterministic barriers, CAS fault fixtures and cross-model
  concurrency coverage for overlapping root creates, with in-process locks
  disabled.

```yaml
kind: story
title: Prove concurrent overlapping creates are exclusive
parent: Prevent overlapping top-level pools
repo: appvia/ipam
area: ipam
executor: implementer-high
size: M
autonomy: Paired
risk: medium
spec_path: specs/REQ-000017-prevent-overlapping-top-level-pools/spec.md
what_to_build: Complete the unknown-outcome and stale-version handling of root reservations, including own-claim compensation after proven publication failure, and prove that overlapping same-store same-family create pairs cannot make two proposed pools usable. The losing request returns overlap or the existing retryable contention outcome, never success.
acceptance:
  - "AC-5: Two concurrent overlapping proposals starting without a usable proposed pool produce at most one usable root and do not both succeed."
constraints:
  - Use the registry as the sole serialisation point; correctness must pass with withoutPoolLocks().
  - No fixed sleeps, wall-clock expiry or real backend access; deterministic barriers and recording stores own the concurrency schedule.
  - Cleanup may remove only this call's pending claim after both own documents are proven absent, and cleanup errors are joined to the original error.
  - "NFR-1: 1,000 deterministic concurrent trials per applicable mode yield at most one usable proposed root in 100 percent of trials."
test_expectations:
  - "AC-5 test: at least 1,000 deterministic lock-disabled overlapping create pairs prove exactly one reservation winner, no more than one usable proposal and a non-success overlap or contention outcome for the loser."
  - "AC-5 test: fault-store cases at registry create, registry update, pool-state publication, pool-definition publication and activation prove unknown outcomes are reread and no owned-claim cleanup crosses incarnation boundaries."
hints:
  - client.go
  - pool.go
  - client_attempt_test.go
  - storage/storagetest
  - specs/REQ-000017-prevent-overlapping-top-level-pools/research.md
depends_on:
  - Reserve root ranges during creation
```

### Story: Coordinate root deletion and interrupted lifecycle state

**Size**: M. **Autonomy**: Paired. **Agent**: `implementer-high`. This Story
keeps a root range reserved through deletion and preserves the existing
incarnation and nonempty-pool rules.

- [ ] T004 Add `active` or `pending` to `deleting` transitions around root
  document removal, then remove only the matching owned registry entry.

```yaml
kind: story
title: Coordinate root deletion and interrupted lifecycle state
parent: Prevent overlapping top-level pools
repo: appvia/ipam
area: ipam
executor: implementer-high
size: M
autonomy: Paired
risk: medium
spec_path: specs/REQ-000017-prevent-overlapping-top-level-pools/spec.md
what_to_build: Extend root DeletePool to validate the existing empty and incarnation rules, transition the matching registry entry to deleting before deleting documents, and remove only that entry after both own documents are absent. Repeated deletes may finish a matching interrupted deletion, while pending and deleting ranges remain reserved throughout.
acceptance:
  - "AC-15: Existing lifecycle state and incarnation conventions determine whether a root participates, and an unusable incarnation is not independently adopted as a usable root."
constraints:
  - Follow contracts/root-pool-overlap.md and decisions/ADR-0003-lifecycle-migration.md.
  - Preserve nonempty refusal, state-before-definition deletion, own-incarnation conditional deletion and child lifecycle; no transition from deleting back to active exists.
  - Never remove another incarnation's registry entry or pool document, and never release a range while a deleting entry remains.
test_expectations:
  - "AC-15 test: success and interrupted-delete tables prove a matching active or pending entry becomes deleting, both documents are removed in the established order, and only the matching registry entry is removed."
  - "AC-15 test: nonempty, mismatched-incarnation and ambiguous-outcome cases preserve every unrelated document and reservation, while an exact repeated delete completes only its own deleting transition."
hints:
  - pool.go
  - pool_test.go
  - document.go
  - specs/REQ-000017-prevent-overlapping-top-level-pools/contracts/root-pool-overlap.md
  - specs/REQ-000017-prevent-overlapping-top-level-pools/decisions/ADR-0003-lifecycle-migration.md
depends_on:
  - Persist the versioned root registry
  - Reserve root ranges during creation
```

### Story: Diagnose root overlap and registry inconsistency

**Size**: M. **Autonomy**: Paired. **Agent**: `implementer-high`. This Story adds
a public read-only diagnostic seam and renders it through the existing doctor
formats.

- [ ] T005 Implement `DiagnoseRootPools` and root doctor rows, with deterministic
  overlap and registry-consistency fixtures plus read-only recording-store proof.

```yaml
kind: story
title: Diagnose root overlap and registry inconsistency
parent: Prevent overlapping top-level pools
repo: appvia/ipam
area: ipam
executor: implementer-high
size: M
autonomy: Paired
risk: medium
spec_path: specs/REQ-000017-prevent-overlapping-top-level-pools/spec.md
what_to_build: Add a read-only root diagnostic seam that independently compares usable roots and the registry, identifies same-family overlap and stored-state mismatches with safe static details, and renders root-overlap and root-registry rows through table and JSON doctor output with existing severity and exit-code aggregation.
acceptance:
  - "AC-9: Doctor reports a pre-existing same-store same-family overlap with both affected pool identifiers."
  - "AC-10: Doctor reports registry absence with roots, malformed or unsupported state, missing membership and active-entry mismatch, while pending or deleting uncertainty is a warning."
constraints:
  - Follow contracts/doctor-root-pools.md; doctor must perform zero CreateIfAbsent, PutIfMatch or DeleteIfMatch operations and must not automatically repair state.
  - "Keep details static and redacted: no raw registry bytes, endpoint, credential, connection string or backend-private error text."
  - Preserve existing doctor JSON, table columns, FAIL-before-WARN aggregation, zero and exit-6 behaviour, and child-pool exclusion.
  - "NFR-3: report 100 percent of at least 10 deterministic overlap fixtures. NFR-4: produce zero false overlap rows across at least 10 disjoint or adjacent fixture sets."
test_expectations:
  - "AC-9 test: at least 10 equal, nested, enclosing and partial same-family overlap fixtures report one row per affected pair with both synthetic pool IDs."
  - "AC-10 test: absent-with-roots, unsupported or corrupt schema, duplicate entry, missing member, active mismatch and pending or deleting fixtures produce the required FAIL or WARN state without writes."
  - "AC-9, AC-10 test: table and JSON doctor tests preserve aggregation and exit behaviour while the recording store reports zero mutation calls."
  - "AC-9, AC-10 test: at least 10 disjoint or adjacent same-family fixtures produce no root-overlap row or registry false failure, including valid empty and cross-family sets."
hints:
  - pool.go
  - cmd/ipam/doctor.go
  - cmd/ipam/doctor_test.go
  - cmd/ipam/output.go
  - specs/REQ-000017-prevent-overlapping-top-level-pools/contracts/doctor-root-pools.md
depends_on:
  - Coordinate root deletion and interrupted lifecycle state
```

### Story: Document root overlap prevention and diagnosis

**Size**: S. **Autonomy**: Paired. **Agent**: `implementer-high`. This
documentation Story spans the public pool and storage-layout guidance and must
stay aligned with the implemented diagnostic contract.

- [ ] T006 Update the pool CIDR and storage documentation with the same-store,
  same-family create rule, reserved registry location and read-only doctor role.

```yaml
kind: story
title: Document root overlap prevention and diagnosis
parent: Prevent overlapping top-level pools
repo: appvia/ipam
area: ipam
executor: implementer-high
size: S
autonomy: Paired
risk: medium
spec_path: specs/REQ-000017-prevent-overlapping-top-level-pools/spec.md
what_to_build: Update the pool CIDR and stored-object documentation to state that a root create is rejected for a canonical same-store same-family intersection, adjacent and cross-family ranges are independent, child pools retain existing rules, the internal registry reserves root ranges, and doctor reports legacy overlap and consistency problems without repair.
acceptance:
  - "AC-11: Pool CIDR documentation states the root rejection rule and the read-only diagnostic role of ipam doctor."
constraints:
  - Follow the vocabulary and scope in contracts/root-pool-overlap.md; do not promise cross-store, cross-family or child-pool coordination.
  - Use only fictional identifiers and documentation-test ranges, and do not add a test that asserts the wording of prose.
test_expectations:
  - "AC-11 check: repository documentation links and Markdown structure remain valid in CI."
  - "AC-11 review: a reviewer confirms the pool documentation states the same-store and same-family rejection rule, registry layout and doctor diagnostic role without expanding scope."
hints:
  - README.md
  - docs/resources/pool.md
  - specs/REQ-000017-prevent-overlapping-top-level-pools/contracts/root-pool-overlap.md
  - specs/REQ-000017-prevent-overlapping-top-level-pools/contracts/doctor-root-pools.md
depends_on:
  - Diagnose root overlap and registry inconsistency
```
