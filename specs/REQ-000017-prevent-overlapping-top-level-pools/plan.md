# Technical Design: Prevent overlapping top-level pools

**Spec**: `specs/REQ-000017-prevent-overlapping-top-level-pools/spec.md`
**Created**: 2026-12-01
**Status**: Draft for G3
**Risk rating**: See [threat-model.md](threat-model.md); the threat model is authoritative.

## Summary

Add one versioned root-registry document at `pools/.root-registry.json` and make
it the CAS serialisation point for root CIDR membership. `CreatePool` reserves
canonical ranges in `pending`, publishes the existing pool and allocation-state
documents, then marks the entry `active`; failed publication compensates only
its own pending reservation. `DeletePool` transitions a usable empty root to
`deleting` before removing documents, then removes the entry. `ipam doctor`
compares the registry with usable root pools and reports confirmed overlap or
coordination inconsistency without repair. This satisfies AC-1..AC-16 and the
CAS-only constraint while leaving child pools and storage backends unchanged.

## Technical context

**Languages and versions**: Go 1.27.3 and golangci-lint 2.14.0, exact-pinned in
`mise.toml` and locked; Cobra v1.10.2 and all runtime dependencies remain
exact-pinned in `go.mod`/`go.sum`.

**Stack decision**: [ADR-0001-stack.md](decisions/ADR-0001-stack.md). Retain
the existing Go library, Cobra CLI and CAS-capable object-storage abstraction.
The product has an `ac-test-mapping` skill; no separate Go stack skill is
present. Build, test and lint are `make build`, `make test`, and `make lint`.

**Repositories touched**: `appvia/ipam` only.

**Storage**: Existing S3, Azure Blob, local and memory stores. Add one JSON
object below the already permitted `pools/` prefix; no new service, bucket,
region, endpoint, credential or permission model.

**Testing**: Existing Go unit, race, cross-platform, backend-contract and CLI
test suites. Use deterministic synthetic prefixes and recording/fault stores.
Retain emulator integration tests for the unchanged backend behavior.

**Constraints**: NFR-1..NFR-4; storage CAS only; preserve root lifecycle and
canonicalisation; future prefix updates must be representable; doctor remains
read-only; no automatic repair, backend or credential change (spec FR-5, FR-10,
FR-11 and out of scope).

## Constitution check

| Principle | How the design complies | Exception (needs approver sign-off) |
| --- | --- | --- |
| I. Security baseline | The registry is below existing `pools/*` capability, stored input is strictly decoded, overlap input reuses canonical validation, errors include no endpoint or secret, and storage CAS remains the trust boundary. No authentication, authorisation, dependency or external integration change. | None. |
| II. Test standards | The AC map below names proof for every AC. Concurrency proof uses deterministic barriers and at least 1,000 trials; classification uses at least 100 trials; doctor uses at least 10 positive and 10 negative fixtures. Existing suites remain enabled. | None. |
| III. Technology choice | Existing Go/Cobra stack and exact tool pins are retained. `go.mod`/`go.sum`, `mise.toml` and CI require no dependency change. | None. |
| IV. Accessibility | No new graphical interface. CLI/table diagnostics remain textual and machine-readable under the existing JSON contract, without colour-only status. | None. |
| V. Data handling | Registry and diagnostics contain only pool IDs, canonical CIDRs, families, incarnations and state. Tests use synthetic RFC-style address space. No personal data, customer identifiers, credentials or production values. | None. |

## Existing code and patterns

| Evidence | Pattern relied on | Trace |
| --- | --- | --- |
| `pool.go`: `CreatePool`, `createPoolAttempt`, `publishPool` | Preserve per-call incarnation and `CreateIfAbsent` publication; reserve the root range before either pool document can make the pool usable. | AC-1..AC-5, AC-13, AC-14 |
| `pool.go`: `DeletePool`, `deletePoolAttempt` | Pin one incarnation, refuse nonempty residue, delete state before definition, and conditionally finish interrupted work. Add registry `deleting` around this existing sequence. | AC-15, AC-16 |
| `canonical.go`: `canonicalPool`, `canonicalPrefix` | Canonicalize, normalize mapped IPv4 and sort ranges before checking any registry entry. Do not introduce a second CIDR grammar. | FR-1, FR-10, AC-3, AC-4, AC-8, AC-14 |
| `doc.go`, `document.go`, `internal/document/types.go` | Version and strictly decode every persisted object; leave pool and allocation-state wire schemas unchanged. | FR-10, AC-15, AC-16 |
| `client.go`: retry/backoff and `withoutPoolLocks` | Reuse opaque-version CAS retry and prove correctness with in-process locks disabled. | FR-5, AC-5, NFR-1 |
| `storage/storage.go` and `storagetest` | Use only `Get`, `CreateIfAbsent`, `PutIfMatch`, `DeleteIfMatch` and `List`; retain all backend contracts. | CAS-only constraint, AC-5 |
| `errors.go`, `pool.go` `poolExistsError` | Return wrapped sentinels with `OpError.Reason`; use `overlap` as the distinct public subtype. | FR-4, AC-3, AC-4, AC-12 |
| `cmd/ipam/doctor.go`, `output.go` | Reuse global/per-pool checks, table/JSON shapes and FAIL-over-WARN aggregation. | FR-7, AC-9, AC-10, NFR-3, NFR-4 |
| `README.md` Concepts, Storage layout and error list | Add root-overlap behavior next to the existing root-pool definition and stored-object layout. | FR-8, AC-11 |
| Baselines `BASE-0001`, `BASE-0004`, `BASE-0006`, `BASE-0007`, `BASE-0010`, `BASE-0015` | Preserve lifecycle, retry, error, document, storage and doctor contracts. | All ACs |

## Components

| Component | Repo | Responsibility | Acceptance criteria / constraint |
| --- | --- | --- | --- |
| Root registry codec | appvia/ipam | Strictly encode/decode the `root_pool_registry` v1 document under `pools/`; sort entries and CIDRs deterministically. | FR-1, FR-10, AC-10, AC-14, AC-15 |
| Root registry mutation | appvia/ipam | Bootstrap, read, overlap-check, reserve, activate and remove registry entries with CAS and unknown-outcome rereads. | FR-2..FR-6, FR-9, FR-11, AC-1..AC-8, AC-13..AC-16 |
| Root pool lifecycle integration | appvia/ipam | Reserve before `publishPool`; compensate only an owned pending claim; coordinate registry `deleting` with existing nonempty and incarnation rules. | FR-3, FR-5, FR-10, AC-3..AC-5, AC-15, AC-16 |
| Root diagnostics API | appvia/ipam | Read usable roots and registry, classify overlap/mismatch and return structured, redacted diagnostics. | FR-7, AC-9, AC-10, NFR-3, NFR-4 |
| Doctor reporting | appvia/ipam | Render root overlap/registry diagnostics through current table and JSON formats with no writes. | FR-7, AC-9, AC-10 |
| Pool documentation | appvia/ipam | Document the same-store/same-family create rule, registry layout and doctor role. | FR-8, AC-11 |

## Root create protocol

1. Validate and canonicalize the root spec using existing `validatePoolSpec` and
   `canonicalPool` behavior. Child creates skip the registry (FR-1, FR-6;
   AC-3, AC-4, AC-6, AC-7, AC-13, AC-14).
2. Read the target pool documents and, for a repeated usable exact root, retain
   existing idempotent behavior only after confirming or bootstrapping matching
   registry membership (FR-10; AC-15, AC-16).
3. Load the registry. If absent, list usable roots and seed `active` entries,
   including their incarnations, families and canonical CIDRs. A proposed root
   is added to this initial document as `pending` (FR-9, FR-11; AC-1, AC-16).
4. Reject if any entry other than the exact own incarnation has a CIDR with the
   same family that overlaps the proposal. Return `Reason: "overlap"`,
   `ErrConflict`; adjacency and another family do not match (FR-2, FR-4,
   FR-6; AC-2..AC-4, AC-6..AC-8, AC-12).
5. CAS-write the new pending entry. On stale version or ambiguous outcome,
   reread. Accept only an entry exactly matching this ID/incarnation and range
   as this call's claim, otherwise retry through the existing backoff
   (`FR-5`; AC-5; NFR-1).
6. Publish the existing authoritative-state document then pool definition.
   The pool becomes usable only under the existing matching-incarnation rule
   (FR-10; AC-1, AC-2, AC-14, AC-15).
7. Verify the own documents and CAS-transition the entry `pending -> active`.
   If publication returns an ordinary error and both own documents are absent,
   CAS-remove the owned pending entry. A crashed process may leave a pending
   reservation; doctor reports it but never repairs it (FR-7; AC-9, AC-10).

## Root delete protocol

1. Perform the existing empty-pool and incarnation checks (FR-10; AC-15).
2. CAS-transition the matching `active` entry to `deleting`. If a matching
   `pending` entry already backs usable documents, a delete may transition it
   to `deleting`; creator activation then loses its CAS and cannot revert the
   deletion (FR-5, FR-10; AC-5, AC-15).
3. Delete the authoritative state and pool definition with the existing
   incarnation/version protections (FR-10; AC-15).
4. CAS-remove only the matching `deleting` entry. A crash keeps the range
   reserved and a subsequent deletion can finish it; it never makes the pool
   usable again (FR-3, FR-7; AC-10, AC-15).

`pending` and `deleting` entries continue to participate in overlap decisions;
only their CAS removal releases a root range (FR-3, FR-5; AC-5, AC-10).

## Doctor contract

Doctor remains read-only. It reads the registry and usable roots, then emits:

- `root-overlap` FAIL for each same-family pair of usable roots; detail names
  both pool IDs (FR-7; AC-9; NFR-3, NFR-4).
- `root-registry` FAIL for missing registry with usable roots, invalid schema,
  duplicate entry, usable root missing from an existing registry, or active
  entry mismatch (FR-7; AC-10).
- `root-registry` WARN for a non-reconciled `pending` or `deleting` transition,
  describing it as potentially in-progress or interrupted; ranges remain
  reserved (FR-7; AC-10 and no-auto-repair scope).

No raw document bytes, endpoint, credential or underlying error that can carry
private backend configuration enters a root diagnostic detail (C-I.2, C-V.1).
Existing doctor FAIL/WARN precedence and zero/exit-6 behavior remain.

## Contracts

- [contracts/root-pool-overlap.md](contracts/root-pool-overlap.md): registry
  wire format, CAS protocol, conflict behavior and lifecycle integration.
- [contracts/doctor-root-pools.md](contracts/doctor-root-pools.md): read-only
  diagnostics, row identities, statuses and report examples.

## Data model

See [data-model.md](data-model.md). The new persisted entity is only the root
registry; existing pool, allocation-state and storage versions are unchanged.

## Decisions

- [ADR-0001-stack.md](decisions/ADR-0001-stack.md): retain the exact-pinned Go/Cobra stack.
- [ADR-0002-root-registry.md](decisions/ADR-0002-root-registry.md): one CAS registry is the overlap serialisation point.
- [ADR-0003-lifecycle-migration.md](decisions/ADR-0003-lifecycle-migration.md): use explicit states, lazy legacy bootstrap and diagnostic-only recovery.

Design assumptions and analysis findings are in [research.md](research.md).

## Rollout

1. Release the client/CLI with registry codec, create/delete integration,
   doctor checks and documentation (FR-8; AC-1..AC-16).
2. Quiesce or upgrade every writer to a version that participates in the
   registry before concurrent root mutation begins (ASM-4; FR-5; AC-5, NFR-1).
3. On first root mutation, bootstrap from all currently usable roots; no pool
   document is rewritten or adopted. Existing overlapping legacy roots remain,
   and doctor reports them (FR-11; AC-9, AC-16).
4. Run doctor after rollout and before enabling wider root creation. Review
   failures manually; the design performs no automatic repair (FR-7, AC-10).
5. Rollback requires stopping new root mutations, then removing the code under
   normal product release procedures. Do not delete or edit the registry while
   any new client can create roots; it still protects addresses (FR-5, AC-5).

## Validation and AC-to-test map

These are proposed names for implementation; this design does not claim they
have run.

| Acceptance criteria | Named proof and measurable assertion |
| --- | --- |
| AC-1, AC-2 | `TestCreateRootRegistryHappyPaths`: first create and a disjoint create become usable and registry entries are `active`. |
| AC-3, AC-4 | `TestCreateRootOverlapConflict`: table of equal, enclosing, contained and partial intersections for IPv4 and IPv6; `errors.Is(ErrConflict)`, reason `overlap`, zero rejected documents. |
| AC-5, NFR-1 | `TestConcurrentOverlappingRootCreates`: barrier-based pairs across 1,000 deterministic seeds, with `withoutPoolLocks`; exactly one success and no more than one usable pool in every trial. Run for migrated and legacy allocation-state modes. |
| AC-6, AC-7 | `TestRootOverlapScope`: separate stores and other address families remain successful. |
| AC-8 | `TestAdjacentRootsAllowed`: table of adjacent IPv4/IPv6 ranges succeeds. |
| AC-9, NFR-3 | `TestDoctorReportsRootOverlap`: at least 10 equal/nested/enclosing/partial fixtures, each reports both pool IDs. |
| AC-10 | `TestDoctorReportsRootRegistryInconsistency`: missing key with roots, corrupt/unsupported schema, duplicate, absent member and active mismatch. |
| AC-11 | G3 reviewer checks README content against the required root rule, registry location and doctor role. CI may check links/structure, but an automated test must not assert the documentation's wording. |
| AC-12, NFR-2 | `TestRootOverlapPublicClassification`: 100 deterministic rejections all match `ErrConflict` with reason `overlap` and not invalid-CIDR, `pool_exists` or contention. |
| AC-13 | `TestCreateRootMultiCIDROverlapIsAtomic`: one overlapping and otherwise disjoint list leaves no proposed documents or registry member. |
| AC-14 | `TestCreateRootOverlapCanonicalization`: accepted mapped/non-masked input is compared after canonicalization and rejected when it aliases an existing range. |
| AC-15 | `TestRootRegistryLifecycleIncarnations`: pending, active, deleting and mismatched incarnations cannot create an independently usable or adopted root. |
| AC-16 | `TestBootstrapLegacyRootRegistry`: usable legacy roots are preserved, all become active entries, and later overlap checks apply. |
| NFR-4 | `TestDoctorRootOverlapNoFalsePositives`: at least 10 disjoint/adjacent valid root sets produce zero `root-overlap` rows and no registry failure. |

Additional regression proof: fault stores inject failures at registry create/put,
pool-state create, pool-definition create and activation; unknown outcomes are
reread before rollback. Keep all existing pool lifecycle, migration, child
allocation, delete, storage-contract and doctor suites.
