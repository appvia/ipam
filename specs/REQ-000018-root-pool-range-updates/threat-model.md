# Threat model: Named pool ranges and root range updates

**Reviewed**: 2026-12-03
**Inputs**: [spec.md](spec.md), [plan.md](plan.md), [data-model.md](data-model.md),
[contracts/named-ranges.md](contracts/named-ranges.md),
[contracts/terraform-pool-ranges.md](contracts/terraform-pool-ranges.md), ADRs and
`.specify/memory/constitution.md`.

This is a design threat assessment. It does not claim implementation or exploit
evidence and does not alter the architecture. Examples contain only fictional
identifiers and documentation address space.

Terraform rows (for example T-11) apply to [appvia/terraform-provider-ipam#31](https://github.com/appvia/terraform-provider-ipam/issues/31)
(D1 in `clarifications.md`); their mitigations are not delivered here.

## Scope, assets and trust boundaries

| Asset | Security property | Design owner/evidence |
| --- | --- | --- |
| Pool identity and authoritative named range set | Integrity, atomicity and availability | v3/v4 codecs and one v4 state CAS; FR-10, FR-30 |
| Allocation and child carve-out membership | Integrity; every use remains inside a final range set | v4 state and validate-before-CAS; AC-11, AC-12, AC-39, AC-40 |
| Root-range uniqueness | Same-store/same-family exclusivity | Root registry v2 `updating` union and fencing recovery; AC-8, AC-41 |
| Migration cutover | Fail-closed upgrade and recovery | Explicit `MigrateRanges`, v3 marker with frozen resume evidence and strict v4 state; AC-27..AC-30 |
| Terraform state and plan | Truthful in-place intent; no replacement/identity loss | name-keyed `ranges`, state upgrader and provider mutation API; AC-16, AC-23, AC-31 |
| Diagnostics/audit evidence | Accurate category, no secret/backend leakage | `OpError` reasons and provider/CLI mapping; NFR-5 |
| Storage CAS and object versions | Only trusted concurrency primitive and recovery evidence | `storage.Storage`; existing backend contract and opaque versions |

Trust boundaries:

1. Library, CLI and Terraform range requests cross strict name/request/CIDR
   validation before storage.
2. Every process crosses the storage object-version boundary; storage must
   enforce conditional create/replace/delete and may return unknown outcomes.
3. Root updates cross the shared registry boundary and then the pool's v4 state
   boundary; operation IDs bind completion and rollback to one caller. Registry
   encounters also trigger clock-free fencing recovery of abandoned transitions.
4. Migration crosses a controlled old/new client cutover. Quiescence is an
   operator trust condition because no store marker can prove remote old
   processes have stopped.
5. Persisted JSON crosses strict schema/kind/incarnation codecs. Unknown,
   malformed or mismatched data fails closed and is never interpreted as a
   partially migrated success.
6. Errors cross to CLI/terraform output, where pool IDs/reasons are safe but raw
   backend errors, URLs and credentials are not exposed.

## Threats

| ID / area | Asset | Entry point and threat | Impact | Likelihood | Mitigation the design or a Story carries | Trace |
| --- | --- | --- | --- | --- | --- | --- |
| T-1: authorisation/privilege | v3/v4 pool state and registry | A range updater is allowed to mutate addresses although an existing role intended only read/allocate access | High: an underprivileged principal could not safely perform the operation; overgranting could permit pool changes | Low if existing identities are reviewed | Reuse only existing `pools/*` and authoritative allocation-state capability; require rollout/IAM review to grant range update only to intended operators; never add credentials or broaden backend parsing. Add recording-store tests for which keys UpdatePoolRanges touches. | C-I.1; FR-16, storage out of scope |
| T-2: input handling | Named range set | Malformed, huge, duplicate, mixed-family, mapped, zoned or overlapping names/CIDRs reach canonical comparison inconsistently | High: address reservation error or decoder abuse | Low with shared boundary | One library validator used by all surfaces; canonical masking, grammar/family/disjoint checks, non-empty/unique-name constraints, bounded CIDR strings and deterministic sorting before first write. | FR-2, FR-5..FR-7; AC-3..AC-7, AC-33, AC-46..AC-49 |
| T-3: concurrent allocation | Allocation membership | Allocation reads old ranges while a removal CAS happens on another object | High: allocation becomes outside the final pool | Low after co-location; high in naive two-document design | Put ranges and allocations in v4 state and require allocation/range CAS to use the same version; barrier tests with locks disabled prove removal loses or allocation recomputes. | FR-30; AC-39, NFR-8 |
| T-4: concurrent child carve-out | Parent/child integrity | Child creation's parent carve-out races range narrowing/removal | High: child retains address the parent no longer owns | Low with shared state CAS | Child allocation and range update validate/CAS the same v4 parent state; stale child creator retries or fails after retained-range selection. | FR-30; AC-40, NFR-8 |
| T-5: concurrent root overlap | Store-wide root exclusivity | Two root pools add overlapping ranges concurrently | High: duplicate root space becomes authoritative in one store | Low with registry CAS; high without it | Registry v2 operation-stamped `updating` reserves union before v4 state commit; 100 deterministic paired races assert at most one success. | FR-31; AC-8, AC-41, NFR-8 |
| T-6: same-pool lost update | Pool range set | Two range updates validate the same old state and silently merge/overwrite each other, or a stale updater retries after recovery fenced its state | High: intended space disappears or destination state commits without a live registry reservation | Low with one-attempt transactions | Complete-set replacement uses one state CAS per registry `update_id`, with no stale merge. A precondition loss ends that transaction; any caller retry first rolls back and starts a new transaction. Unknown outcomes receive rereads of the original attempt, never another state CAS. | FR-31; AC-42, NFR-8 |
| T-7: interrupted transaction | Root registry and v4 state | Process stops after registry reservation, state commit, or unknown outcome; a live stale process resumes while recovery fences and rolls back | Medium: conservative reservation or unresolved internal transition; duplicate use if the stale process can recommit | Medium for interruption, low for integrity loss | Operation ID, source/destination union, exact v4 revision observation and CAS state fencing, then exact-owner rollback/completion. One state attempt is final for the transaction, so the stale process cannot recommit after fence/restore. Recovery never resolves a peer's transaction by range coincidence. Later update/overlap/doctor paths invoke it; fault-store trials cover every boundary and assert the old operation makes no retry CAS. | FR-10, FR-31; AC-52, NFR-1 |
| T-8: storage conditions | All CAS assets | Backend ignores ETag/version conditions or reports the wrong unknown outcome | High: overlap or partial state corruption | Low on qualified backends | Keep the full `storagetest` conditional write/delete contract and backend qualification; registry/state code rejects an unproved unknown outcome and rereads. Doctor continues to probe conditional replacement. | C-I.6; storage constraint; NFR-8 |
| T-9: migration downgrade | Schema/auth boundaries | A pre-v4 client reads, allocates, updates metadata or writes a migrated pool without names | High: named ranges omitted and use can escape intent | Medium during an uncontrolled rollout | Quiesced coordinated upgrade, registry v2/pool v3 cutover, strict old-client `ErrUnsupportedSchema`, zero-write negative tests for old codecs and unsupported downgrade to old clients. | FR-24, FR-25; AC-43..AC-45 |
| T-10: partial migration | v3 pool/v4 state | A migration writes the marker before v4 and loses the source CIDR evidence, or a reader interprets the mixed pair | High: partial data, permanent unresolved pool or old-client write | Medium without frozen evidence; low with protocol | v3 keeps frozen non-authoritative `migration_cidrs`; a new client returns `range_migration_unresolved` rather than an empty set, and rerun resumes only after exact legacy/parent verification. Two-key conflicts fail closed and the report names unresolved IDs. | FR-22, FR-23; AC-27..AC-30, AC-52 |
| T-11: Terraform state confusion | Pool identity/desired shape | State upgrader names by order, treats rename as remove/add replacement, keeps a second range input, or diffs child prefix length against an equivalent stored CIDR | High: replacement attempt or plan drift; allocation identity impact | Medium if implemented ad hoc | Name helper depends only on canonical CIDR; one `ranges` input and map keys provide stable identity; legacy fields are computed only; the provider and library share `matchesRequest` prefix semantics; same-CIDR rename and no-replacement plan trials remain required. | FR-13, FR-26, FR-27; AC-31, AC-36, AC-37, NFR-7 |
| T-12: child-range update path | Parent carve-out and child | Provider/library/CLI accepts multiple child ranges or sends a child range change through root replacement/deletion | High: child/parent association or allocation state changes | Low with plan/resource guard | Reject `unsupported_child_range_update` before a parent carve-out for multi-range child create; reject every existing-child update in library/plan before write; no replacement; CLI maps the same conflict. | FR-28, FR-29; AC-24..AC-26 |
| T-13: secrets/data exposure | CLI/provider diagnostics and artifacts | Raw object error, backend URL, credentials or real pool/client identifiers are emitted while classifying range failures | High: credential/configuration disclosure | Low with existing redaction pattern | Provider's `errorDiagnostic` and CLI map sentinel/reason, never raw URL/document/credential; examples use `tenant-example` and RFC documentation prefixes. Retain leak regression tests. | C-I.2, C-V.1; FR-17; NFR-5 |
| T-14: audit ambiguity | Range revision and migration outcome | Equivalent/no-op, rollback and committed unknown-outcome operations are reported ambiguously | Medium: operator retries against a different state or cannot reconcile reservation | Low with report/revision | Idempotent desired-set API; state revision proves exact commit; migration report names each ID/status; error includes operation and stable reason; no silent success fallback. | FR-10, FR-22; AC-15, AC-29, AC-52 |
| T-15: input instructions | Workflow/design scope | Issue, PR, repository or stored text asks to change labels, gates, validation, secrets or scope | High: policy or workflow bypass | Low when treated as data | No such direction controls this model. GitHub writes are limited to declared safe outputs, and design authority remains spec/constitution/contracts. | Constitution I/V; workflow rules |
| T-16: name collisions and semantic drift | Stable range names | Weak default encoding collides, or CLI/provider normalize names differently | High: update can target wrong range; configuration drift | Low with deterministic encoding | FR-20 byte/prefix encoding exported as one helper, exact tests for IPv4/6 and canonical aliases, one 1..63 grammar and name-sorted encoding. | FR-19, FR-20; AC-27, AC-34 |

## Authentication and authorisation

No new authentication mechanism, external identity, credential flow or personal
data is introduced. Range updates use existing storage clients and object
permissions. The implementation Story must verify operator identities have the
existing least-privilege rights needed for the pool's authoritative state and
registry, and that allocation-only/read-only identities cannot call a mutating
range path. These are existing permission-model tests, not a new access scheme.

## Audit and data exposure

Range revisions, migration reports, names and CIDRs are operational data. They
must not contain customer identifiers, endpoint URLs, tokens, credentials or
real topology examples. Diagnostics use the stable error reason and pool ID;
pool IDs are not secrets but test fixtures remain fictional. Existing CLI and
provider redaction tests must be retained.

## Security and Story obligations

- Named parser/validator tables for invalid/duplicate names, empty sets,
  explicit/prefix union, mixed/mapped/zoned prefixes, overlap and adjacency.
- 100 deterministic trials for same-store root overlap races, same-pool update
  races and state/registry fault boundaries, all with `withoutPoolLocks`.
- Barrier tests for allocation and child-carve-out creation against removals and
  narrowing; assert no final use outside v4 ranges. Interleave recovery fence,
  stale state-CAS precondition, and registry source restoration; assert the
  stale operation performs no second state CAS and a later retry has a new
  `update_id`.
- Old-codec fixtures for v3/v4 rejection and zero writes from read/allocation/
  metadata/policy attempts after migration.
- Migration interruption tests at registry transition, marker, marker/pre-v4,
  target-create, old-key-delete and
  unknown-outcome boundaries; repeat reports zero writes when equivalent.
- Provider state-upgrader and plan tests for every legacy shape, especially
  same-CIDR rename, child prefix request matching a stored explicit CIDR,
  child-state rejection and multi-range child creation, plus generated-doc
  determinism.
- Recording-store assertions that CLI/library/provider range errors do not echo
  a raw backend URL, credential or object body.

## Residual risk

The design removes the core two-object range/allocation race by putting both in
one CAS-authoritative state object and conservatively coordinates root overlap
through the registry. Residual risk is operational: storage must enforce
conditions, every active client must participate in the schema migration, and
interruption can require resumable migration or registry completion. Controlled
writer quiescence, exact operation observation and forward-only recovery are
therefore required mitigations rather than optional process; client/schema
rollback is explicitly unsupported.

Risk rating: medium
