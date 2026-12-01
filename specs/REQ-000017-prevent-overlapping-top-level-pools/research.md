# Research: Prevent overlapping top-level pools

**Spec**: [spec.md](spec.md)
**Created**: 2026-12-01

## Codebase evidence

| Evidence | Pattern and consequence | Trace |
| --- | --- | --- |
| `pool.go` `CreatePool`, `createPoolAttempt`, `publishPool`, `createOwnDocument` | Root creation already separates authoritative-state and pool-definition writes, retries CAS failures, and handles ambiguous write outcomes by rereading. Add the registry reservation before this publication sequence and compensate only the reservation owned by the call. | AC-1..AC-5, AC-13, AC-14 |
| `pool.go` `DeletePool`, `deletePoolAttempt`, `deletePoolDocument` | Pool deletion already pins an incarnation, removes state before definition, and retries conditional deletes. Add a registry `deleting` transition before document deletion and remove the claim after both documents are absent. | AC-10, AC-15, AC-16 |
| `pool.go` `ListPools`, `readPoolDocuments`; `doc.go` | Pool usability means matching pool and allocation-state incarnations. The registry must compare only usable roots and carry the same incarnation. | FR-10, AC-15, AC-16 |
| `canonical.go` `canonicalPool`, `canonicalPrefix` and `validate.go` | Preserve canonical masking, mapped-address normalization, same-family validation and disjointness inside one pool. Use `netip.Prefix.Overlaps` only after these validations. | FR-1, FR-10, AC-3, AC-4, AC-8, AC-14 |
| `client.go` `Client`, `waitRetry`, `withoutPoolLocks` | In-process pool locks are optimization only. Every registry transition must retry opaque storage versions and pass the existing lock-disabled model. | FR-5, CAS-only constraint, AC-5, NFR-1 |
| `storage/storage.go` | `Get`, `CreateIfAbsent`, `PutIfMatch`, `DeleteIfMatch` and `List` provide the complete coordination surface; no backend extension is needed. | FR-5, storage-CAS constraint, AC-1..AC-5 |
| `errors.go`, `pool.go` `poolExistsError`; `specs/BASE-0006-error-contract/spec.md` AC-24 | Preserve sentinel identity through `OpError`. Reuse `ErrConflict` plus stable `Reason: "overlap"` for a deterministic root-range conflict. | FR-4, AC-3, AC-4, AC-12 |
| `cmd/ipam/doctor.go` `diagnose`, `checkResult`, `finish`; `specs/BASE-0015-cli-doctor/spec.md` | Add read-only root-overlap/registry rows to the existing table/JSON report without changing status aggregation or exit codes. | FR-7, AC-9, AC-10, NFR-3, NFR-4 |
| `README.md` Concepts and Storage layout | Extend the existing root-pool and storage-layout sections; the current documentation describes only non-overlap within one pool. | FR-8, AC-11 |
| `specs/BASE-0007-document-format/spec.md` and `document.go` | Treat the registry as a separately versioned JSON document, decoded strictly and never silently reinterpreted. Existing pool and allocation-state schemas remain unchanged. | FR-10, AC-15, AC-16 |

## Decisions

### D1 - Reserve ranges in one CAS registry

**Decision**: Store all root reservations in `pools/.root-registry.json`. A create reads the current registry, rejects same-family intersections, adds the proposed pool as `pending`, and writes the registry through `CreateIfAbsent` or `PutIfMatch`. Only then may it publish pool documents. The registry is the serialisation point.

**Rationale**: A list-then-publish check cannot close the two-creator race because roots otherwise have no shared object. One shared versioned object turns concurrent overlapping decisions into one winner and one stale-version loser. Keeping it below `pools/` lets identities that already create root pools use existing object grants without adding an authentication or IAM scheme. (FR-1, FR-2, FR-3, FR-5; CAS-only constraint; AC-1..AC-5, AC-6, AC-7, AC-13, AC-14.)

**Alternatives considered**:

- List all root documents then create both pool documents: rejected; concurrent creators can both observe the same empty snapshot and become usable. (AC-5, NFR-1.)
- One object per root or prefix: rejected; no single conditional operation can prove absence across every overlapping prefix, especially variable IPv4/IPv6 prefix lengths. (FR-5; future prefix-update constraint.)
- Locks or leases: rejected; the approved constraint permits storage conditional writes only. (FR-5.)

### D2 - Keep a lifecycle state machine, not a lock

**Decision**: Each registry entry has `pending`, `active`, or `deleting` state and the full current prefix set. A creator writes `pending`, publishes its two documents, verifies their incarnation, and CAS-updates to `active`. A deleter CAS-transitions a usable, empty pool to `deleting`, removes pool documents, and removes the entry. `pending` and `deleting` ranges remain reserved.

**Rationale**: The state exposes interrupted work without allowing another creator to use the same address range. A repeated compatible create can finish `pending -> active`; a repeated delete can finish `deleting -> absent`. Full per-pool prefix membership can later be replaced by one CAS for prefix additions/removals, rather than requiring a new coordination model. (FR-10, FR-11; brief future-prefix constraint; AC-10, AC-15, AC-16.)

**Alternatives considered**:

- Registry insertion after pool publication: rejected because both creators can publish before either updates the registry. (AC-5.)
- An active-only registry with no pending/deleting state: rejected because interrupted creation or deletion becomes indistinguishable from valid data during recovery and diagnostics. (AC-10, AC-15, AC-16.)
- Per-prefix lock objects: rejected because overlapping arbitrary CIDRs need a cross-prefix intersection check and the model is harder to evolve for prefix updates. (FR-1, FR-11; future-prefix constraint.)

### D3 - Bootstrap legacy stores at the first root mutation

**Decision**: If the registry key is absent, construct it from all currently usable roots. A first or later root mutation atomically creates the key while adding the proposed `pending` claim; an exact repeat may create a registry containing the already usable pool. No read-only operation creates the registry.

**Rationale**: This preserves pre-existing roots and makes the migration lazy, without an external migration command or a new public write side effect. Missing registry plus zero roots and missing registry plus existing roots are distinct from a present malformed registry; only the absent case is bootstrapped. (FR-9, FR-11; AC-1, AC-16.)

**Alternatives considered**:

- Fail all legacy stores: rejected because FR-11 requires preserving and indexing existing roots. (AC-16.)
- Rewrite or adopt the registry during `ListPools`: rejected because reads should not mutate a store and doctor must remain read-only. (FR-7, AC-9, AC-10.)
- Rebuild a malformed present registry: rejected because overwriting it could erase reservations and undermine create safety. (FR-7, AC-10.)

### D4 - Diagnose, do not repair, persisted uncertainty

**Decision**: `ipam doctor` independently derives usable roots and compares them with registry entries. It emits `FAIL` for confirmed same-family overlap, unsupported/corrupt registry, usable roots absent from an existing registry, or `active` entry mismatch. It emits `WARN` for an expected transient `pending` or `deleting` entry that is not fully reconciled; the detail identifies it as either in progress or interrupted, without deleting it.

**Rationale**: Doctor cannot prove whether a cross-process creator is still running after taking a single read snapshot. A conservative warning reports interruption while a false-success repair could let two overlapping creators publish. Stable active/deleted fixtures have an exact consistency result. (FR-7, AC-9, AC-10, NFR-3, NFR-4; out-of-scope automatic repair.)

**Alternatives considered**:

- Automatically clear orphaned entries: rejected because it can race an active creator and violates the central overlap invariant. (FR-5, AC-5.)
- A time-based expiry: rejected because wall-clock timestamps are not a CAS correctness mechanism and can be skewed between processes. (FR-5, CAS-only constraint.)
- Report only usable-root overlap: rejected because an active-entry mismatch must be visible under FR-7 and AC-10.

### D5 - Keep the existing public conflict shape

**Decision**: Root overlap returns `*OpError{Op: "create pool", Pool: proposed.ID, Reason: "overlap", Err: ErrConflict}`. CAS contention remains a contention outcome; malformed or unsupported registry data remains a separately classified read error. The exact public reason is not overloaded with unrelated failures.

**Rationale**: This follows existing allocation overlap and error-contract patterns and lets callers distinguish overlap from `pool_exists`, invalid CIDR and retryable contention. (FR-4, AC-3, AC-4, AC-12.)

**Alternatives considered**:

- A new sentinel: rejected as unnecessary; `ErrConflict` already classifies the category and `OpError.Reason` supplies the stable subtype. (FR-4, AC-12.)
- One generic registry conflict: rejected because it makes AC-12 unobservable to callers. (AC-12.)

## Assumptions

- **ASM-1**: “Update a store” in FR-11 means the first successful root `CreatePool` or root `DeletePool` operation that changes state; read-only operations and `ipam doctor` never create the registry. Reason: the product has no store-level update command, so a mutating pool lifecycle operation is the smallest safe migration point. Trace: FR-9, FR-11, AC-1, AC-16.
- **ASM-2**: A current registry entry's full `cidrs` list is the coordination snapshot for a root; pool definition and registry CIDRs must match when the entry is `active`. Reason: this directly supports diagnostics and future prefix membership replacement. Trace: FR-1, FR-10, AC-10, brief future-prefix constraint.
- **ASM-3**: A root registry entry remains a reservation from `pending` through `deleting`; only removal of the CAS-owned entry releases its ranges for a later create. Reason: liveness failures are safer than allowing a second overlapping root. Trace: FR-3, FR-5, AC-5, AC-10.
- **ASM-4**: Normal correctness assumes every concurrent root-mutating writer uses this client version during cutover; older binaries cannot be made to honour a document they do not read. Reason: the storage interface cannot stop an unaware writer, and rollout quiescence is the safe operational default. Trace: FR-5, CAS-only constraint, AC-5, NFR-1.
- **ASM-5**: CAS contention from registry transitions uses the client's existing bounded retry/backoff outcome. A normal conflict with an overlapping range is returned as `overlap`; exhausting version races remains `contention`. Reason: this preserves established `client.go` retry semantics and AC-5's allowed outcomes. Trace: FR-4, FR-5, AC-5, AC-12.
- **ASM-6**: A `pending` or `deleting` snapshot is diagnostic uncertainty, not proof of corruption; confirmed stale `active` state, missing registry membership and root overlap are deterministic failures. Reason: doctor cannot atomically prove absence of an in-flight writer with the available read API. Trace: FR-7, AC-9, AC-10, NFR-3, NFR-4.
- **ASM-7**: The key `pools/.root-registry.json` is reserved internal storage even though it shares the root-pool object prefix. Reason: its leading dot cannot match the pool-ID grammar and existing root writers retain the same `pools/*` capability. Trace: FR-6, AC-6, AC-7, C-I.1 and no-auth-change scope.

## Adapted `speckit-analyze` findings (passes A-D and F)

The analysis was read-only across `spec.md`, the drafted `plan.md`, `data-model.md` and this file. Pass E (task coverage) was omitted by the pipeline rules.

| Pass | Finding | Resolution |
| --- | --- | --- |
| A - Duplication | No contradictory or near-duplicate design requirements were found. | None. |
| B - Ambiguity | The spec does not name the operation that updates a legacy store and does not define which registry mismatches count as inconsistent. | ASM-1 and ASM-6 make both details explicit; no scope edit is needed. |
| C - Underspecification | The concurrency guarantee does not state behavior for an older client that predates registry reads. | ASM-4 records the rollout prerequisite; no spec scope is changed. |
| C - Underspecification | The accepted `pending` and `deleting` windows are not visible in the spec's overlap-state entity. | D2 and ASM-3 define them as reservation-preserving states. |
| D - Constitution | No conflict. The key stays under the existing `pools/*` capability, tests are named for every AC, no secrets/data are added, and stack choices remain exact-pinned. | Recorded in plan Constitution Check. |
| F - Inconsistency | The spec uses the generic term “overlap-protection state”; the design introduces “root registry”. | Plan and artifacts define them as the same concept; no terminology change in an approved AC. |

No `(proposed)` spec edits are required.

## Open blockers

None. All choices above fit the approved outcome and existing product conventions, and have safe defaults recorded as assumptions.
