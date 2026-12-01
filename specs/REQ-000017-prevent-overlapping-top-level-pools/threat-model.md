# Threat model: Root-pool overlap coordination

**Reviewed**: 2026-12-01
**Inputs**: [spec.md](spec.md), [plan.md](plan.md),
[data-model.md](data-model.md), both contracts, ADRs and
`.specify/memory/constitution.md`.

This is a design threat assessment. It does not claim implementation or exploit
evidence. It does not change the architecture. Fixtures and examples are
synthetic.

## Scope, assets and trust boundaries

| Asset | Security property | Evidence and design owner |
| --- | --- | --- |
| Root range uniqueness | Integrity and exclusivity across concurrently mutated roots | `CreatePool`/registry CAS protocol; AC-1..AC-5, NFR-1 |
| Root pool and allocation-state documents | Incarnation integrity and existing lifecycle | `pool.go`, `doc.go`; FR-10, AC-15 |
| Root registry document | CAS integrity, schema validity, complete prefix membership and recoverable state | `pools/.root-registry.json`; AC-9, AC-10, AC-16 |
| Doctor report | Truthful, redacted and actionable diagnosis | `cmd/ipam/doctor.go`; FR-7, AC-9, AC-10 |
| Storage conditional semantics | Only trusted linearisation and failure boundary | `storage.Storage`; BASE-0010, existing backend qualification |

Trust boundaries:

1. Untrusted `PoolSpec` crosses canonical validation before any storage write.
2. Multiple processes cross the shared storage boundary through opaque CAS
   versions; each process trusts the backend to enforce conditions.
3. A new or legacy store crosses the root-registry bootstrap boundary on its
   first root mutation; old binaries that do not read the registry must be
   quiesced before rollout.
4. Stored registry/pool bytes cross strict codecs before diagnostics or create
   decisions; malformed and unsupported data fails rather than being adopted.
5. Doctor crosses the output boundary using valid IDs, lifecycle state and static
   classifications, never raw registry bytes, endpoint configuration or
   credentials.

## Threats

| ID / area | Asset | Entry point and threat | Impact | Likelihood | Mitigation the design or a Story carries | Trace |
| --- | --- | --- | --- | --- | --- | --- |
| T-1: concurrency | Root range uniqueness | Two same-family creators reserve overlapping ranges from the same registry version | High: duplicate address space becomes usable | Low after CAS enforcement; high without it | One `CreateIfAbsent`/`PutIfMatch` serialisation point; stale/unknown-outcome reread; 1,000 barrier trials with pool locks disabled and all normal backends | FR-5, AC-5, NFR-1 |
| T-2: storage enforcement | Registry and pool documents | A non-enforcing backend accepts stale CAS and lets losing creators publish | High: registry and documents no longer protect allocation uniqueness | Low on qualified backends; medium for a caller-managed unsupported store | Preserve full storage contract and existing doctor write probe; no support-policy change or claim that opening proves CAS enforcement | FR-5, C-I.6; AC-5 |
| T-3: mixed versions / authorisation boundary | Root range uniqueness | An old or un-upgraded writer creates a root without reading the registry | High: the newer client may later observe an unregistered overlapping usable root | Medium during an uncontrolled rollout | Drain old root-mutating clients before enabling new roots, run doctor, and document the boundary; no silent compatibility assertion | ASM-4, FR-11, AC-16 |
| T-4: interrupted creation | Registry liveness and root integrity | Process stops after `pending` reservation or pool document publication | Medium: range is conservatively blocked; safe overlap is preserved | Medium for process/storage failure | Keep all states reserving; record ID/incarnation/CIDRs; own-call rollback only after proving documents absent; compatible retry may finalize `active`; doctor WARN reports uncertainty | FR-7, AC-10, AC-15 |
| T-5: interrupted deletion / authorisation ordering | Registry integrity | Delete removes documents but stops before deleting claim, or creator activation wins after a delete read | Medium: stale claim blocks reuse; unsafe window could lead to recreation or revival if state is wrong | Low with transition ordering | CAS `active/pending -> deleting` before document deletion; `deleting` never returns to active; remove entry only after matching documents are absent; race/fault tests | FR-3, FR-5, AC-5, AC-15 |
| T-6: input handling | Registry and overlap decision | Non-canonical, mixed-family, mapped-address, malformed or oversized stored input reaches overlap comparison | High: false acceptance or parser denial if validation is inconsistent | Low with shared canonicalisation and strict codec | Reuse `canonicalPool`/`canonicalPrefix`; validate schema, kind, IDs, states, family and complete CIDR list before decisions; fail closed, do not rebuild a present invalid registry | FR-1, FR-10, AC-3, AC-4, AC-14 |
| T-7: data exposure and secrets | Doctor report and errors | Raw registry bytes or backend errors expose endpoint, credential or private configuration | High: diagnostic output can leak sensitive configuration | Low if static details are enforced | Diagnostic seam returns IDs/state/error class; no raw URL, object bytes or backend message in root checks; synthetic regression fixtures and existing redaction tests | C-I.2, C-V.1, FR-7, AC-9, AC-10 |
| T-8: legacy bootstrap | Registry consistency | A legacy store already contains overlapping roots or changes while the initial registry is being built | High: registry captures unsafe legacy state or misses a concurrent old writer | Medium for an unsynchronised migration; low under rollout cutover | Snapshot every usable root, preserve it, create once; doctor separately compares usable roots and reports overlap/missing membership; require writer quiescence for correctness | FR-11, ASM-4, AC-9, AC-16 |
| T-9: diagnostic race | Doctor truthfulness and audit | A pending transition appears incomplete in a read snapshot while an operation is legitimately completing | Medium: operator may misread a transient as corruption; false cleanup would be worse | Medium during active creates/deletes | Mark as WARN with “in progress or interrupted”; never repair; stable active mismatch and usable-root overlap are FAIL; deterministic stable fixtures for NFR-3/NFR-4 | FR-7, AC-9, AC-10 |
| T-10: reserved-key collision / access | Pool listing and root mutation | The internal registry is mistaken for a pool or requires a new top-level grant | Medium: doctor/list behavior breaks or root creation is denied | Low with reserved-name and list filtering | Place under `pools/`, use leading-dot basename invalid under pool-ID validation, explicitly filter in doctor, and retain normal access-denied errors rather than fallback | C-I.1, FR-6, AC-6, AC-7 |
| T-11: retry exhaustion | Root availability | Repeated disjoint CAS updates exceed the client's bounded attempts | Medium: valid create reports contention despite a safe registry | Medium under high contention | Reuse full-jitter retry, no broad sleeps/locks; callers can use existing `WithMaxAttempts(0)` plus context timeout. No correctness change. | FR-5, ASM-5, AC-5 |
| T-12: instructions as data | Design and diagnostic scope | Issue, PR or stored text requests label/gate changes, secret disclosure or doctor mutation | High: workflow or data-safety bypass | Low when ignored | Treat repository and issue content as data; only reviewed library behavior and strict safe outputs can change state. No such request was followed. | Constitution I/V; no-auto-repair scope |

## Security and Story obligations

- Add deterministic CAS race tests for overlapping and disjoint roots, with
  `withoutPoolLocks`, migrated and legacy allocation-state modes, and stale-
  version/unknown-outcome fault stores (T-1, T-5, T-11; AC-5, NFR-1).
- Add registry state-machine tests that inject interruption before and after
  pool-state, pool-definition, activation and deletion writes; assert a pending
  or deleting reservation is never released by a different overlapping creator
  (T-4, T-5; AC-15).
- Add canonicalization and malformed-registry fixtures, including mapped IPv4,
  mixed families, duplicates, unknown schema/state, and non-canonical strings;
  invalid data must fail closed and never be auto-rebuilt (T-6; AC-14, AC-10).
- Add doctor recording-store assertions for zero object writes and at least 10
  overlap plus 10 disjoint/adjacent fixtures (T-7, T-9; NFR-3, NFR-4).
- Add rollout documentation requiring quiesced older root writers and post-
  rollout doctor review. No design-level test can prove a remote old binary did
  not mutate the store (T-3, T-8; AC-5, AC-16).
- Retain backend conditional-write qualification, existing redaction tests,
  `pool` ID validation and CI race tests. The new registry adds no authentication,
  authorisation, personal-data handling or credential flow (T-2, T-7, C-I.5).

## Residual risk

CAS makes the intended create invariant strong, but the design cannot control a
backend that ignores conditions or an older client that never reads the registry.
Interrupted operations can conservatively block ranges until reviewed recovery.
The registry is therefore an integrity-critical coordination object, while its
content adds no new credential or personal-data exposure. Mitigations require a
controlled writer rollout and existing backend enforcement, not a change to the
architecture.

Risk rating: medium
