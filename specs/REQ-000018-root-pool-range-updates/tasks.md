# Tasks: Named pool ranges and root range updates

**Spec**: `specs/REQ-000018-root-pool-range-updates/spec.md`
**Design**: `specs/REQ-000018-root-pool-range-updates/plan.md`
**Requirement risk**: medium

This slice proposes one Feature and eight Stories for appvia/ipam#18. The
materialise workflow creates those nine issues only after human merge; this
document does not create issues. Every block uses the registered `ipam` area,
one repository per Story, medium risk and Paired autonomy because the change
extends public APIs and persisted schemas and coordinates CAS transactions.

The existing `.github/workflows/test.yml` runs tests on `pull_request` across
Linux, macOS and Windows, with race, lint, documentation lint and emulator
integration coverage. No CI Enabler is needed. The dependency order first
establishes the range model and wire formats, then migration and transactions,
then concurrency hardening and the CLI. ACs explicitly moved to
appvia/terraform-provider-ipam#31 are intentionally absent.

## Feature: Manage named ranges in root pools

Add stable named ranges, explicit migration, safe in-place root range updates,
strict v3/v4 persisted formats, CAS-serialised overlap prevention and matching
library/CLI outcomes. Each Story is sized for one implementation pull request.

```yaml
kind: feature
title: Manage named ranges in root pools
parent: REQ-000018
repo: appvia/ipam
area: ipam
size: L
autonomy: Paired
risk: medium
spec_path: specs/REQ-000018-root-pool-range-updates/spec.md
what_to_build: Replace the flat range view with stable named ranges, migrate existing pools explicitly, update usable root pools in place with atomic preservation of existing use, coordinate concurrent root overlap and expose equivalent CLI behavior.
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
  - AC-18
  - AC-19
  - AC-20
  - AC-21
  - AC-22
  - AC-24
  - AC-26
  - AC-27
  - AC-28
  - AC-29
  - AC-30
  - AC-33
  - AC-34
  - AC-35
  - AC-38
  - AC-39
  - AC-40
  - AC-41
  - AC-42
  - AC-43
  - AC-44
  - AC-45
  - AC-46
  - AC-47
  - AC-48
  - AC-49
  - AC-50
  - AC-51
  - AC-52
constraints:
  - Use storage conditional writes as the only concurrency primitive; add no lock, lease, clock-based expiry or backend operation.
  - Preserve pool identity, policy, metadata, allocation IDs and assigned ranges, and child carve-out relationships during valid updates and migration.
  - Keep range migration explicit and forward-only; reads never persist conversion, and old clients cannot partially read or rewrite migrated objects.
  - Do not change child range-update support, storage backends, endpoints, credentials, permissions or Terraform provider behavior.
  - Apply NFR-1, NFR-2, NFR-4, NFR-5, NFR-6 and NFR-8 with deterministic tests and synthetic fixtures only.
test_expectations:
  - "AC-1 through AC-52: the Story PRs provide named automated proof for every in-scope acceptance criterion."
  - "AC-39, AC-40, AC-41, AC-42, NFR-8 test: deterministic barrier suites run 100 trials with pool locks disabled and prove allocation, child and root-update safety."
  - "AC-27 through AC-30, NFR-6 test: deterministic migration and repeated-migration suites run 100 root and child trials with zero writes on equivalent reruns."
hints:
  - specs/REQ-000018-root-pool-range-updates/plan.md
  - specs/REQ-000018-root-pool-range-updates/data-model.md
  - specs/REQ-000018-root-pool-range-updates/contracts/named-ranges.md
  - specs/REQ-000018-root-pool-range-updates/decisions
depends_on: []
```

### Story: Define named range models and validation

**Size**: M. **Autonomy**: Paired. **Agent**: `implementer-high`. This Story is
the shared public and internal boundary for every update and migration surface.

```yaml
kind: story
title: Define named range models and validation
parent: Manage named ranges in root pools
repo: appvia/ipam
area: ipam
executor: implementer-high
size: M
autonomy: Paired
risk: medium
spec_path: specs/REQ-000018-root-pool-range-updates/spec.md
what_to_build: Add the named range and range-request public types, deterministic default naming, canonical complete-set validation, final-set diffing and stable range error categories. Preserve the existing flat CIDR compatibility view as derived state and reject invalid names, requests, family combinations, empty sets and internal CIDR overlap before storage access.
acceptance:
  - "AC-3: Accepted non-canonical CIDR input is canonicalised once and equivalent duplicates are not retained."
  - "AC-4, AC-5: IPv4 and IPv6 root updates reject cross-family additions without changing state."
  - "AC-6, AC-7: Duplicate, equal, containing, contained and partially overlapping final-set CIDRs are rejected."
  - "AC-18: Invalid name, invalid request and family failures have distinct caller-visible categories."
  - "AC-33: Missing, invalid and duplicate range names return the identifiable range-name failure."
  - "AC-34: Default names depend only on canonical CIDR bytes and prefix length."
  - "AC-46, AC-47: Root prefix requests and empty resulting sets return an invalid-range-request failure."
  - "AC-48, AC-49: Adjacent ranges remain valid and equivalent spelling or order has no semantic diff."
  - "AC-50: Mixed add and remove requests are validated only after resolving the complete final set."
constraints:
  - Follow FR-1 through FR-7, FR-19 and FR-20 and the named-ranges contract; exported exact spellings may follow repository conventions.
  - Never derive names from entry order, pool identity, store identity or migration attempt, and never accept root prefix-length requests.
  - Do not perform storage reads or writes in the pure validation and naming layer.
test_expectations:
  - "AC-3, AC-4, AC-5, AC-6, AC-7 test: table-driven validation covers canonical aliases, mapped or zoned inputs, family mismatches, duplicate and all overlap shapes."
  - "AC-33, AC-46, AC-47 test: invalid and duplicate names, invalid union shapes, root prefix requests and zero-range sets return the named categories before any storage call."
  - "AC-34 test: IPv4 and IPv6 default-name vectors prove deterministic byte and prefix encoding, including reordered input."
  - "AC-48, AC-49, AC-50 test: adjacency is accepted, semantic no-ops normalise to no change, and add/remove mixtures are classified from the final set."
hints:
  - types.go
  - canonical.go
  - validate.go
  - errors.go
  - specs/REQ-000018-root-pool-range-updates/data-model.md
  - specs/REQ-000018-root-pool-range-updates/contracts/named-ranges.md
depends_on: []
```

### Story: Persist and read named range schemas

**Size**: M. **Autonomy**: Paired. **Agent**: `implementer-high`. This Story
introduces strict v3/v4 wire formats while retaining lossless legacy reads.

```yaml
kind: story
title: Persist and read named range schemas
parent: Manage named ranges in root pools
repo: appvia/ipam
area: ipam
executor: implementer-high
size: M
autonomy: Paired
risk: medium
spec_path: specs/REQ-000018-root-pool-range-updates/spec.md
what_to_build: Add strict pool-definition v3 and allocation-state v4 codecs, authoritative named ranges and range revisions, frozen migration CIDRs and deterministic fixture coverage. Assemble a migrated public Pool only from a matching v3/v4 pair, while upgraded clients synthesize the deterministic named view from legacy documents without persisting conversion.
acceptance:
  - "AC-14: A complete migrated read preserves pool identity, family, parent, policy, metadata and allocation identities outside the intended range difference."
  - "AC-30: Pre-migration reads and allocations present synthetic deterministic names without persisting migration."
  - "AC-43: Older decoders reject v3/v4 migrated state as unsupported schema rather than partial data."
  - "AC-44: Migrated CLI read and update paths fail with the existing unsupported-schema category."
  - "AC-45: An older client performs no write that could omit named ranges from a migrated pool."
constraints:
  - Follow data-model.md and ADR-0002-authoritative-range-state.md; a v3 marker paired with pre-v4 state is unresolved and never publishes empty or partial ranges.
  - Preserve unchanged legacy v1/v2 bytes and existing v3 allocation behavior; read-only bridges do not create, replace or delete objects.
  - Validate schema version, kind, pool ID, incarnation, map shape and matching authoritative ranges fail closed.
test_expectations:
  - "AC-14 test: codec round trips and assembled-pool tests preserve every field and allocation identity from one exact v3/v4 incarnation pair."
  - "AC-30 test: recording stores prove legacy read and allocation-compatible paths expose names while making zero migration writes."
  - "AC-43, AC-44, AC-45 test: old-codec fixtures reject migrated pool and state versions on read, allocation and update paths and recording stores observe zero writes."
hints:
  - document.go
  - types.go
  - internal/document
  - migration.go
  - pool.go
  - specs/REQ-000018-root-pool-range-updates/data-model.md
depends_on:
  - Define named range models and validation
```

### Story: Migrate existing pools to named ranges

**Size**: M. **Autonomy**: Paired. **Agent**: `implementer-high`. This Story
delivers the resumable explicit root/child migration protocol.

```yaml
kind: story
title: Migrate existing pools to named ranges
parent: Manage named ranges in root pools
repo: appvia/ipam
area: ipam
executor: implementer-high
size: M
autonomy: Paired
risk: medium
spec_path: specs/REQ-000018-root-pool-range-updates/spec.md
what_to_build: Add the MigrateRanges library operation and report for explicit store cutover, per-pool v3 marker publication, equivalent v4 state creation and legacy-key cleanup. Preserve root and child identities, addresses, allocations and parent carve-outs; resume marker-only interruptions from frozen evidence; classify conflicts and unresolved pools; and make equivalent reruns write nothing.
acceptance:
  - "AC-27: Root migration gives every legacy CIDR its FR-20 default name while preserving all existing identity, policy, metadata and allocation state."
  - "AC-28: Child migration gives the existing carve-out one named entry without changing the child, parent or allocation relationship."
  - "AC-29: A second migration reports no change and alters no stored value, name, identity, allocation or carve-out."
  - "AC-30: Pre-migration operations remain usable without triggering persisted conversion."
  - "AC-34: Root and child migration surfaces derive the same deterministic name for the same CIDR."
constraints:
  - Follow ADR-0004-explicit-named-range-migration.md and the explicit-migration contract; migration starts only after caller confirmation and client upgrade.
  - Write the v3 marker before v4, resume only matching evidence and incarnation, and fail closed on marker/pre-v4 or ambiguous state.
  - New creates fail while registry migration is in progress and use v3/v4 directly after completion.
  - A rerun deletes a legacy key only after the exact target value is verified; unknown outcomes are reread and never treated as success by assumption.
test_expectations:
  - "AC-27, AC-28, AC-34 test: root and child fixtures prove exact named output, preserved identities, addresses, allocations and carve-outs."
  - "AC-29, AC-30, NFR-6 test: 100 deterministic root/child migration and repeat trials produce 100 percent preserved state and zero writes on every equivalent second run."
  - "AC-27, AC-28 test: fault-store trials at registry transition, marker, target creation, old-key deletion and unknown outcomes resume without adopting or deleting different state."
hints:
  - migration.go
  - pool.go
  - root_registry.go
  - internal/document
  - specs/REQ-000018-root-pool-range-updates/decisions/ADR-0004-explicit-named-range-migration.md
depends_on:
  - Persist and read named range schemas
```

### Story: Add root range update registry transactions

**Size**: M. **Autonomy**: Paired. **Agent**: `implementer-high`. This Story
establishes the conservative root reservation and v2 registry migration marker.

```yaml
kind: story
title: Add root range update registry transactions
parent: Manage named ranges in root pools
repo: appvia/ipam
area: ipam
executor: implementer-high
size: M
autonomy: Paired
risk: medium
spec_path: specs/REQ-000018-root-pool-range-updates/spec.md
what_to_build: Extend the root registry to v2 with range-migration status and operation-stamped updating records containing source and destination sets. Implement exact-owner reservation, overlap comparison, rollback, activation and clock-free state-fencing recovery so source-union-destination is reserved until commit or recovery.
acceptance:
  - "AC-8: A proposed root addition overlapping another root in the same store and family is rejected with both roots unchanged."
  - "AC-9: Different-store or different-family overlap does not suppress an otherwise valid update."
  - "AC-41: Concurrent overlapping additions to different roots allow at most one update to succeed."
  - "AC-42: Concurrent same-root transactions apply only to current state or return conflict without stale merging."
  - "AC-52: Interrupted registry and state processing resolves to a complete committed or complete previous range set."
constraints:
  - Follow ADR-0003-range-update-transaction.md and the root update transaction contract; one update ID permits exactly one state CAS attempt.
  - Reserve source union destination while updating; recovery verifies exact state, fences with a fresh revision and CASes only the observed update ID.
  - No local clock, wall-clock expiry, lease or in-process lock owns or recovers a registry transaction.
  - Registry errors, malformed responses, unknown outcomes and incomplete recovery remain explicit failures and never cause a blind overwrite.
test_expectations:
  - "AC-8, AC-9, AC-41 test: registry unit and barrier tests cover same-family, cross-family, cross-store, adjacent and 100 concurrent overlapping additions with at most one winner."
  - "AC-42 test: same-root stale-version trials prove no lost update or stale merge and require a fresh update ID for any retry."
  - "AC-52 test: fault trials before state commit, after state commit and during activation prove exact-source rollback or exact-destination completion."
hints:
  - root_registry.go
  - internal/document/root_registry.go
  - root_reservation.go
  - storage/storage.go
  - specs/REQ-000018-root-pool-range-updates/decisions/ADR-0003-range-update-transaction.md
depends_on:
  - Persist and read named range schemas
```

### Story: Update root ranges in place

**Size**: M. **Autonomy**: Paired. **Agent**: `implementer-high`. This Story
delivers the public whole-set update for normal and safely rejected operations.

```yaml
kind: story
title: Update root ranges in place
parent: Manage named ranges in root pools
repo: appvia/ipam
area: ipam
executor: implementer-high
size: M
autonomy: Paired
risk: medium
spec_path: specs/REQ-000018-root-pool-range-updates/spec.md
what_to_build: Add UpdatePoolRanges as a complete-set, name-addressed operation for migrated roots. Validate final ranges and all allocations and child carve-outs, reserve the root transaction, change only authoritative v4 ranges with one state CAS, support add/remove/change/rename/widen and equivalent no-ops, and return a canonical public pool on success.
acceptance:
  - "AC-1, AC-2: IPv4 and IPv6 root additions succeed without changing existing allocation identities or address assignments."
  - "AC-10, AC-20: Unused names are removed in place while retained ranges and allocations stay usable."
  - "AC-11, AC-12, AC-22: Removal or narrowing that excludes an allocation or child carve-out is rejected atomically."
  - "AC-13: A mixed update that would invalidate use rejects the whole final proposal."
  - "AC-14, AC-21, AC-35, AC-38: Range-only changes preserve identity and use; safe CIDR changes, renames and widening apply in place."
  - "AC-15, AC-49: Equivalent desired sets report no change and perform no mutation."
  - "AC-24, AC-26: Existing child updates return the unsupported-child category without any change."
  - "AC-50, AC-51: Final-set semantics permit safe intermediate substitutions and reject alternative space that does not contain existing use."
constraints:
  - Validate all names and ranges and the whole use set before the first write; validation and unsupported-child failures perform zero mutations.
  - A successful state CAS is the commit point and changes only ranges and the range revision; policy, cooldown, released entries and allocations remain exact.
  - On known CAS failure rollback the exact registry owner and never retry state under the same operation ID; unknown outcomes are resolved by exact reread.
  - Range migration must be complete; pre-migration updates return range_migration_required without conversion.
test_expectations:
  - "AC-1, AC-2, AC-10, AC-20, AC-21, AC-35, AC-38 test: focused library tables prove every safe addition, removal, change, rename and widen operation preserves identity and use."
  - "AC-11, AC-12, AC-13, AC-22, AC-24, AC-26, AC-51 test: rejected use and child cases assert stable error categories, zero or owned-rollback writes and byte-equivalent pool state."
  - "AC-14, AC-15, AC-49, AC-50 test: state comparisons prove range-only diffs and semantic no-ops preserve all unrelated values while evaluating the final set once."
hints:
  - pool.go
  - allocation.go
  - root_reservation.go
  - errors.go
  - pool_test.go
  - specs/REQ-000018-root-pool-range-updates/contracts/named-ranges.md
depends_on:
  - Migrate existing pools to named ranges
  - Add root range update registry transactions
```

### Story: Integrate range updates with allocation and child CAS

**Size**: M. **Autonomy**: Paired. **Agent**: `implementer-high`. This Story
makes range changes race safely with every creator that consumes authoritative state.

```yaml
kind: story
title: Integrate range updates with allocation and child CAS
parent: Manage named ranges in root pools
repo: appvia/ipam
area: ipam
executor: implementer-high
size: M
autonomy: Paired
risk: medium
spec_path: specs/REQ-000018-root-pool-range-updates/spec.md
what_to_build: Make allocation and child carve-out creation derive usable address space from the authoritative v4 range set and lose or recompute cleanly when a range update wins the state CAS. Ensure a range update that sees new use refuses only an update that excludes that use, with correctness independent of pool locks.
acceptance:
  - "AC-39: Concurrent removal and allocation finish with either rejected removal or valid retained allocation space, never an allocation outside final ranges."
  - "AC-40: Concurrent narrowing and child carve-out finish with either rejected update or child creation based on retained space, never an orphaned address."
  - "AC-42: A same-pool range update loses or applies without silently overwriting an allocation or child state mutation."
  - "AC-51: Update validation rejects use outside every retained range rather than treating alternative equivalent space as sufficient."
constraints:
  - Preserve v4 allocations and child carve-outs in the same authoritative state CAS; correctness must pass with withoutPoolLocks().
  - Stale allocation or child creators may reread and retry through existing bounded retry rules; a range updater has no second state CAS under its old update ID.
  - No fixed sleeps or wall-clock scheduling; deterministic barriers and injected CAS outcomes control every race.
  - "NFR-8: concurrent overlap and same-pool trials do not permit a silently lost successful update."
test_expectations:
  - "AC-39 test: 100 barrier-controlled removal-versus-allocation trials with locks disabled preserve a complete state and reject the losing invalid operation."
  - "AC-40 test: 100 barrier-controlled removal-or-narrowing-versus-child trials preserve the complete parent carve-out and child association."
  - "AC-42, AC-51, NFR-8 test: same-state mutation trials prove stale CAS losers cannot overwrite ranges, allocations or carve-outs and every stored use remains contained by a retained entry."
hints:
  - allocation.go
  - pool.go
  - client_attempt_test.go
  - storage/storagetest
  - specs/REQ-000018-root-pool-range-updates/research.md
depends_on:
  - Update root ranges in place
```

### Story: Harden range transaction recovery and unknown outcomes

**Size**: M. **Autonomy**: Paired. **Agent**: `implementer-high`. This Story
proves the fail-closed transaction paths at every interrupted write boundary.

```yaml
kind: story
title: Harden range transaction recovery and unknown outcomes
parent: Manage named ranges in root pools
repo: appvia/ipam
area: ipam
executor: implementer-high
size: M
autonomy: Paired
risk: medium
spec_path: specs/REQ-000018-root-pool-range-updates/spec.md
what_to_build: Complete deterministic fault handling for registry reservation, state commit, unknown state outcomes, activation and abandoned-transaction recovery. Invoke recovery from later update, overlap check, root create and doctor encounters; prove fencing stops a stale updater and that reports never invent a second CAS or partially committed result.
acceptance:
  - "AC-15: Unknown or retried operations preserve exact prior state or exact no-op success without duplicate mutation."
  - "AC-41: Recovery cannot allow two overlapping root reservations to become active."
  - "AC-42: A fenced stale updater cannot commit or retry under its old operation ID and a later retry uses a fresh transaction."
  - "AC-52: Every failure boundary exposes the complete destination state or complete source state, never a partially applied named set."
constraints:
  - Use exact operation ID, state range revision and observed versions for every recovery CAS; never infer transaction ownership from CIDR coincidence.
  - Unknown outcomes are reread only for the original state attempt; a failed fence never proceeds as recovery success.
  - Recovery is clock-free and changes no ranges, allocation, child carve-out, policy or metadata value.
  - "NFR-1: 100 deterministic definite and unknown-outcome trials preserve the complete prior or complete committed state. NFR-4: zero partial sets become visible."
test_expectations:
  - "AC-15, AC-52, NFR-1, NFR-4 test: 100 deterministic fault-seeded trials at reservation, state CAS and activation cover definite failure, landed unknown outcome and dropped unknown outcome with exact-state assertions."
  - "AC-42, AC-52 test: interleaving recovery-fence, stale state-CAS loss and registry rollback asserts the stale operation performs no second state CAS and cannot reactivate the old record."
  - "AC-41 test: recovery and stale activation cannot release a source or destination range in a way that lets an overlapping root update commit."
hints:
  - root_registry.go
  - root_reservation.go
  - pool.go
  - cmd/ipam/doctor.go
  - client_attempt_test.go
  - specs/REQ-000018-root-pool-range-updates/threat-model.md
depends_on:
  - Integrate range updates with allocation and child CAS
```

### Story: Expose range updates and migration through the CLI

**Size**: M. **Autonomy**: Paired. **Agent**: `implementer-high`. This Story
makes the public command-line contract match the completed library semantics.

```yaml
kind: story
title: Expose range updates and migration through the CLI
parent: Manage named ranges in root pools
repo: appvia/ipam
area: ipam
executor: implementer-high
size: M
autonomy: Paired
risk: medium
spec_path: specs/REQ-000018-root-pool-range-updates/spec.md
what_to_build: Add explicit pool range update mutators and opt-in whole-set replacement to Cobra, add named ranges to get/list JSON and table output, expose confirmed range migration with table and JSON reports, and map library success and all stable failure categories to existing output and exit codes without leaking backend configuration.
acceptance:
  - "AC-1, AC-2, AC-3, AC-10, AC-20, AC-21, AC-35, AC-38: CLI additions, removals, changes, renames and safe widening produce the same in-place outcomes as the library."
  - "AC-18, AC-19: Equivalent valid, invalid and rejected updates distinguish all categories and match the library's observable state."
  - "AC-24, AC-26: CLI child updates use the unsupported-child category and retain child, parent and allocations."
  - "AC-27, AC-28, AC-29, AC-34: The confirmed CLI migration reports exact per-ID outcomes and repeat no-ops using deterministic names."
  - "AC-44: A migrated object rejected by an old CLI returns unsupported schema without mutation."
  - "AC-46, AC-47: CLI root prefix requests and removal of the final range fail as invalid range requests."
constraints:
  - "Follow the CLI contract: mutators resolve to one complete destination call, while replace intent is explicit and cannot coexist with individual mutators."
  - Range flags are mutually exclusive with policy and metadata flags; usage errors retain exit 2, not found 3 and conflict 4.
  - "Keep diagnostics static and redacted: no raw URL, connection string, token, object bytes or backend-private error."
  - Migration requires --confirm-all-clients-upgraded and is idempotent; no command persists legacy conversion on read.
test_expectations:
  - "AC-1, AC-2, AC-3, AC-10, AC-20, AC-21, AC-35, AC-38 test: Cobra command tables assert command parsing, one library update call, canonical output and preserved state for each safe mutation."
  - "AC-18, AC-19, AC-24, AC-26, AC-46, AC-47, NFR-2, NFR-5 test: 100 equivalent library and CLI submissions agree on outcome and seven distinguishable failure classes, with unchanged state on rejection."
  - "AC-27, AC-28, AC-29, AC-34 test: confirmed migration JSON and table tests render deterministic per-ID migrated, unchanged, conflicted and unresolved outcomes and a zero-change repeat."
  - "AC-44 test: old-CLI compatibility fixtures prove unsupported-schema output and recording stores observe zero writes; diagnostic tests reject secret and URL leakage."
hints:
  - cmd/ipam/commands.go
  - cmd/ipam/output.go
  - cmd/ipam/main_test.go
  - specs/REQ-000018-root-pool-range-updates/contracts/named-ranges.md
depends_on:
  - Migrate existing pools to named ranges
  - Update root ranges in place
  - Harden range transaction recovery and unknown outcomes
```
