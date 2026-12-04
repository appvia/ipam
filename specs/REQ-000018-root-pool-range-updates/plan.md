# Technical Design: Named pool ranges and root range updates

**Spec**: `specs/REQ-000018-root-pool-range-updates/spec.md`
**Created**: 2026-12-03
**Status**: Draft for G3
**Risk rating**: See [threat-model.md](threat-model.md); the threat model is authoritative.

## Summary

Introduce a stable name for every range and make the version-4 authoritative
allocation-state document the single CAS source of truth for a pool's ranges,
allocations and child carve-outs. A range update is one CAS on that document;
root updates first reserve their complete proposed and retained range sets in
the existing root registry, which is extended from v1 to v2 with an `updating`
transaction record and clock-free recovery fencing. A successful
allocation-state CAS therefore cannot race a range removal, and a successful
registry CAS prevents another root from claiming overlapping address space.
Existing pools are converted by one explicit, idempotent migration after all
clients are upgraded; the v3 marker retains non-authoritative frozen source
CIDRs so an interruption before v4 cannot lose the only range evidence.
Pre-migration clients present deterministic synthetic names without writing,
and registry v2 records when the whole store can create only v3/v4 pools. The
library and Cobra CLI expose the same named-set and error contract. This
satisfies every AC in AC-1..AC-52 except the provider-only ones moved to appvia/terraform-provider-ipam#31
(AC-16, AC-17, AC-23, AC-25, AC-31, AC-32, AC-36, AC-37; FR-13, FR-26, FR-27;
NFR-3, NFR-7), including in-place updates, unsupported child updates and
concurrency.

**Scope change (D1 in clarifications.md)**: only `appvia/ipam` is in this
Requirement. The provider rows below record the hand-off for the follow-up
Requirement [appvia/terraform-provider-ipam#31](https://github.com/appvia/terraform-provider-ipam/issues/31); they are not sliced or built
here, and every Story uses repo `appvia/ipam` and area `ipam`.

## Technical context

**Languages and versions**: Go 1.27.3 in `appvia/ipam`; Go 1.27.3 and
terraform-plugin-framework 1.19.0 in `appvia/terraform-provider-ipam`.
`golangci-lint` remains the product lint tool. Exact versions and locks remain
in each repository's existing `mise.toml`, `mise.lock`, `go.mod` and `go.sum`.

**Stack decision**: [ADR-0001-stack.md](decisions/ADR-0001-stack.md). Retain
the Go library/Cobra CLI, the existing framework provider and storage CAS
abstraction. The product has `ac-test-mapping`; no separate Go stack skill is
present. Use `make build`, `make test` and `make lint` in the library, plus
`make testacc` and `make docs` in the provider.

**Repositories touched**: `appvia/ipam` only, for library, codec, migration,
CLI and storage protocol. Resource schema, state upgrade, plan/update behavior
and provider diagnostics in `appvia/terraform-provider-ipam` follow in
[appvia/terraform-provider-ipam#31](https://github.com/appvia/terraform-provider-ipam/issues/31) (D1).

**Storage**: Existing S3, Azure Blob, local and memory stores only. Pool ranges
move into schema-v4 `allocations/<id>.json`; the pool definition becomes schema
v3 with identity, parent, policy and metadata but no authoritative ranges. It
retains frozen, explicitly non-authoritative `migration_cidrs` as resume
evidence. The existing `pools/.root-registry.json` remains the global root
coordination object and gains v2 migration/fencing fields. No backend, endpoint,
credential or permission category is added.

**Testing**: Existing Go/race/cross-platform/storage-contract and CLI suites;
provider unit and Terraform acceptance suites, generated-doc validation and
cross-repository E2E. Add barrier-controlled CAS race tests and deterministic
failure trials with pool locks disabled.

**Constraints**: FR-1..FR-31 and NFR-1..NFR-8; no range migration or change on
read, no child range update in this Requirement, no allocation movement, no
new service or non-CAS coordination.

## Constitution check

| Principle | How the design complies | Exception |
| --- | --- | --- |
| I. Security baseline | Public requests are validated before storage; strict versioned codecs reject unknown data; operation errors use sentinels/reasons without backend secrets. IAM/authentication and dependencies are unchanged. CAS remains the only trust boundary. | None. |
| II. Test standards | Every AC is mapped below to named automated proof or a review-only contract check. Deterministic race and failure suites cover the stated 100-trial NFRs; existing suites remain enabled. | None. |
| III. Technology choice | Both repositories retain their existing exact-pinned Go stacks and locks. No runtime dependency or tool is added. | None. |
| IV. Accessibility | The user interfaces are CLI and Terraform diagnostics. Named/table/JSON output is textual and does not rely on colour. | None. |
| V. Data handling | Documents contain synthetic-operable pool/range metadata, not personal data. Examples use fictional IDs and RFC documentation prefixes. | None. |

## Existing code and patterns

| Evidence | Pattern relied on | Trace |
| --- | --- | --- |
| `appvia/ipam: pool.go` `readPoolDocuments`, `publicPool`, `publishPool` | Pool usability is currently the matching incarnation across two documents; public state is assembled from them. Preserve that assembly but take ranges from authoritative allocation state. | FR-11, FR-22, AC-14, AC-27, AC-28 |
| `appvia/ipam: pool.go` `allocationStateMode` | New children currently inherit legacy versus v3 state from an existing allocation key. Replace this local guess after cutover with the registry v2 store marker, while retaining legacy pre-migration behavior. | FR-23..FR-25, AC-27..AC-30, AC-43..AC-45 |
| `appvia/ipam: allocation.go` `allocateAttempt` | The successful allocation-state `PutIfMatch` is already the linearisation point. Put ranges in this same document so an allocator and remover cannot both win from stale state. | FR-30, AC-39, AC-40, NFR-8 |
| `appvia/ipam: root_registry.go`, `root_reservation.go` | One CAS registry already serialises same-store/same-family roots. Extend the transition record rather than add a second coordination primitive. | FR-8, FR-31, AC-8, AC-41 |
| `appvia/ipam: canonical.go`, `validate.go` | Reuse masking, mapped-IPv4 normalisation, family checks, disjointness and allocation-containment checks. | FR-5..FR-9, AC-3..AC-7, AC-11, AC-38, AC-51 |
| `appvia/ipam: migration.go` | Preserve explicit migration, per-pool reports, unknown-outcome rereads and fail-closed treatment of two state keys. | FR-19..FR-25, AC-27..AC-30, AC-43..AC-45 |
| `appvia/ipam: errors.go` and CLI `output.go` | Preserve sentinel identity, `OpError.Reason`, stable JSON shape and existing exit-code mapping. | FR-17, FR-18, AC-18, AC-19, NFR-5 |
| `appvia/ipam: cmd/ipam/commands.go` | Extend `pool update`, `pool` JSON/table output and explicit `migrate` subcommands using existing Cobra/open/error patterns. | Journeys 1..4, AC-1, AC-15, AC-18 |
| `appvia/terraform-provider-ipam: internal/provider/pool_resource.go`, `pool_data_source.go` | Current `cidrs` is `RequiresReplace`; create/update/read and state conversion are centralised. Replace only the range-shape decision, leaving policy and metadata update paths intact. | FR-1, FR-16, FR-26, AC-16, AC-23, AC-31, AC-36 |
| `appvia/terraform-provider-ipam: internal/provider/errors.go` | Map library sentinels and `OpError.Reason` to one diagnostic; add reasons without echoing backend configuration. | FR-17, FR-18, AC-18, AC-19, NFR-5 |
| `appvia/terraform-provider-ipam: AGENTS.md` and `go.mod` | Provider is Go, protocol 6, framework-based, built on the published `github.com/appvia/ipam` module; generated docs come from templates/schema. | C-III.2, C-III.6, provider ACs |

## Components

| Component | Repo | Responsibility | Acceptance criteria |
| --- | --- | --- | --- |
| Range model/validation | appvia/ipam | Named range union, deterministic names, canonicalisation, name and complete-set validation. | AC-3..AC-7, AC-21..AC-23, AC-33..AC-38, AC-46..AC-51 |
| v3 pool/v4 state codecs | appvia/ipam | Strict schema selection; v3 pool metadata blocks old clients; v4 state atomically contains ranges, use and cooldown. | AC-14, AC-27, AC-28, AC-43..AC-45 |
| Range migration | appvia/ipam | Explicit, per-pool, idempotent bridge from flat ranges to named state, including resumable child migration from frozen marker evidence and a store-level registry cutover. | AC-27..AC-31, AC-34, NFR-6, NFR-7 |
| Range update protocol | appvia/ipam | Child refusal, use validation, same-state CAS and unknown-outcome reread. | AC-1, AC-2, AC-10..AC-15, AC-20..AC-26, AC-35, AC-38..AC-40 |
| Root registry v2 | appvia/ipam | Reserve the union of old/proposed root ranges in an `updating` record; complete, roll back or fence/recover that exact record; identify store migration format. | AC-8, AC-41, AC-42, NFR-8 |
| CLI ranges and migration | appvia/ipam | Resolve explicit add/remove/rename mutators, or opt-in whole-set replacement, to one desired set and run explicit range migration with machine-readable report. | AC-1..AC-3, AC-10, AC-15, AC-18..AC-21, AC-27..AC-30, AC-35 |
| Provider range resource/state (moved to appvia/terraform-provider-ipam#31) | appvia/terraform-provider-ipam | One name-keyed `ranges` input, deprecated computed legacy state, semantic prefix-length equality, state upgrader and in-place range update. | AC-16, AC-17, AC-19, AC-23, AC-25, AC-31, AC-32, AC-36, AC-37, AC-44 |
| Cross-surface diagnostics | appvia/ipam | Map every required category to the same library reason and CLI output; appvia/terraform-provider-ipam#31 maps the same reasons. | AC-18, AC-19, AC-24, AC-26, AC-43..AC-46, NFR-2, NFR-5 |

## Contracts

- [contracts/named-ranges.md](contracts/named-ranges.md): public range model,
  validation, migration, update ordering and errors.
- [contracts/terraform-pool-ranges.md](contracts/terraform-pool-ranges.md):
  Terraform input, state upgrade, planning and update semantics.

## Data model

See [data-model.md](data-model.md). The named range set is authoritative in
allocation-state v4; the v3 pool document deliberately contains no duplicate
authoritative range list. `migration_cidrs` is frozen resume evidence, not a
second authoritative list. The public `Pool` value is assembled from v4 and v3.

## Decisions

- [ADR-0001-stack.md](decisions/ADR-0001-stack.md): retain Go/Cobra/framework
  and existing CAS stack.
- [ADR-0002-authoritative-range-state.md](decisions/ADR-0002-authoritative-range-state.md):
  co-locate named ranges and use in allocation-state v4.
- [ADR-0003-range-update-transaction.md](decisions/ADR-0003-range-update-transaction.md):
  reserve root overlap in v2 registry, then CAS pool state.
- [ADR-0004-explicit-named-range-migration.md](decisions/ADR-0004-explicit-named-range-migration.md):
  migrate explicitly with a safe bridge and deterministic defaults.

## Update protocol

1. Decode and canonicalize the complete desired range set; reject duplicate or
   invalid names, empty sets, invalid requests/CIDRs, mixed family and internal
   overlap before any write (FR-2, FR-3, FR-5..FR-7; AC-3..AC-7, AC-33,
   AC-46, AC-47).
2. Read the usable pool and authoritative v4 state. Child-pool updates return
   `unsupported_child_range_update` without a write. A pre-migration pool
   returns a migration-required conflict until the explicit migration runs
   (FR-23, FR-28; AC-24..AC-30).
3. Validate each allocation and child carve-out remains wholly contained in
   the resulting explicit range set. A rename is normalised by matching the same
   canonical CIDR to an existing CIDR, while name stability attaches to the
   changed CIDR entry only (FR-9, FR-12, FR-13; AC-11, AC-12, AC-21, AC-22,
   AC-35, AC-36, AC-38, AC-51).
4. For a root pool, CAS root registry v2 from `active` to `updating`, recording
   a generated operation ID, source set and destination set. Overlap checks use
   the union of source and destination for this record. This guarantees at most
   one pool reserves any address (FR-8, FR-31; AC-8, AC-41).
5. CAS the v4 allocation-state document once, changing only the named range set
   and stamping the operation ID. One registry `updating` transaction permits at
   most one state `PutIfMatch` attempt. If allocation, carve-out creation or
   another state mutation wins first, the range update CAS loses and cannot be
   retried under that operation ID. If the update wins, a stale
   allocator/carve-out creator loses and retries against the new ranges
   (FR-30, FR-31; AC-39, AC-40, AC-42, NFR-8).
6. On a known state precondition failure, CAS the exact updating record back to
   the old active set, or accept that recovery already removed it. A caller may
   revalidate and start a new registry transaction with a fresh operation ID;
   it must not issue a second state CAS for the old transaction. On unknown
   outcome, reread the result of that same attempt: if state carries the
   operation ID and desired ranges, the update is committed and is treated as
   success; otherwise roll the reservation back (FR-10, FR-17; AC-13, AC-15,
   AC-18, AC-52, NFR-1, NFR-4).
7. After state commit, CAS the registry record to `active` with the new set.
   Failure of this housekeeping step cannot expose stale pool ranges: the
   authoritative state is already committed and the registry still reserves a
   conservative union. A later same-root update, root overlap check or doctor
   fences the state with a fresh revision before either finishing a proved
   destination commit or restoring the exact source. The stale operation's CAS
   cannot win after the fence (AC-15, AC-52).

## Rollout

1. Release the library/CLI bridge. appvia/terraform-provider-ipam#31 picks it up later. The bridge
   reads v1/v2 pool + v1/v2/v3 allocation forms, derives the exact FR-20 names
   and writes only the existing form (FR-23, FR-25; AC-30, AC-43..AC-45).
2. Upgrade every library and CLI process that can share a store. Do not
   migrate a store that a Terraform provider writes to until the provider
   Requirement appvia/terraform-provider-ipam#31 has shipped (ASM-7).
   Quiesce writers, then run `ipam migrate ranges --confirm-all-clients-upgraded`.
   This selects registry v2 with `range_migration: in_progress`, which is the
   store-level cutover fact. The operator examines migrated/unchanged/conflicted/
   unresolved IDs and reruns after resolving conflicts (FR-22..FR-24;
   AC-27..AC-29, NFR-6).
3. Migration writes each v3 pool marker with frozen non-authoritative
   `migration_cidrs` first so old clients fail closed, then creates/CAS-writes
   authoritative v4 state and removes any legacy reservation object. A marker
   paired with pre-v4 state is unresolved and fail-closed; a rerun resumes from
   the frozen source. After all pools are complete, registry v2 becomes
   `range_migration: complete`, after which all new roots and children are
   created as v3/v4. Repeats finish interrupted transitions or report unchanged;
   no read writes conversion (ADR-0004; FR-23, AC-29, AC-30, AC-45).
4. Resume workloads on the matching release. In appvia/terraform-provider-ipam#31, state
   upgrades derive the same names through the library helper and plan zero
   replacements (moved FR-26, FR-27; AC-31, AC-32, AC-37, NFR-7).
5. Migration is one-way; rollback to old clients is unsupported. Recover every
   interruption forward with rerun/fencing and retain normal object-store backup
   only for disaster recovery, not as an approved downgrade procedure. Never run
   an old client against registry v2 or v3/v4 objects and never manually strip
   schema markers (FR-24, FR-25; AC-43..AC-45).

## Validation and AC-to-test map

The following names are design-time proposals, not executed claims.

| Acceptance criteria | Named proof |
| --- | --- |
| AC-1..AC-9, AC-48, AC-49 | `TestUpdatePoolRangesValidationMatrix`: IPv4/IPv6 additions, mapped/canonical input, address-family and overlap/finality, adjacent ranges, idempotent equivalent order/spelling. |
| AC-10..AC-14, AC-20..AC-22, AC-38, AC-50, AC-51 | `TestUpdatePoolRangesInUseAndAtomicity`: unused remove, add/remove mixture, contained use, safe widen, unused CIDR change, alternative-range rejection and complete-state CAS. |
| AC-15, AC-49, AC-52, NFR-1, NFR-4 | 100 fault-seeded `TestUpdatePoolRangesFailureAtomicity` trials. Definite pre-commit failures assert the exact previous state; unknown-landed/unknown-dropped and compensation outcomes are reread and assert either exact complete old or exact complete committed state. |
| AC-16, AC-17, AC-23, AC-25, AC-36, AC-37, NFR-3, NFR-7 (moved to appvia/terraform-provider-ipam#31) | Provider acceptance tests and 100 state plans/updates assert no replacement and preserve allocation IDs for add/remove/change/rename; child and in-use changes fail at plan/apply. Include the legacy child `prefix_length = 24` rewrite against an equal stored explicit CIDR and a multi-range child create rejected before any carve-out. |
| AC-18, AC-19, AC-24, AC-26, AC-33, AC-46, NFR-2, NFR-5 | `TestRangeFailureCategories` and CLI error-output tests submit each equivalent case through library and CLI and assert the one stable reason among the seven classes. |
| AC-27..AC-30, AC-34, NFR-6 | `TestMigrateRangesPreservesState`: 100 root/child migration and repeat trials, including death between v3 marker and v4 state. Frozen source recovery, fail-closed marker/pre-v4 reads and exact resume are asserted; IDs, carve-outs and CIDRs remain equal and second run has zero writes. |
| AC-31, AC-32, AC-37, NFR-7 (moved to appvia/terraform-provider-ipam#31) | Provider `StateUpgraders` fixtures for flat root and child state; computed flat CIDRs equal named CIDRs and 100 plans contain zero replacements. |
| AC-35 | `TestRenameRangePreservesUse`: matching CIDR under a different name succeeds in library and CLI and no pool/allocation identity changes. |
| AC-39, AC-40, AC-41, AC-42, NFR-8 | Barrier `TestRangeUpdateAllocationRace`, `TestRangeUpdateChildRace`, `TestRangeUpdateRootOverlapRace`, `TestSamePoolRangeUpdateRace` and `TestRangeUpdateFencesAbandonedTransaction` across 100 trials each with `withoutPoolLocks`; fault cases cover death before state commit, after commit and during registry activation, plus the interleaving where recovery fences, the stale updater loses, and registry activation restores the source. The final case asserts that no stale state CAS retry occurs under the old operation ID. |
| AC-43..AC-45 | Codec regression tests prove old decoders reject v3/v4; migrated operations perform zero writes that omit names. |
| AC-47 | Empty-set table case fails `range_request` and leaves storage bytes unchanged. |

Proof in this Requirement retains `make test`, `make lint`, race tests and
storage contracts. `make testacc`, `make docs` and the provider-to-library E2E
script belong to appvia/terraform-provider-ipam#31.

## Risks

| Risk | Likelihood | Impact | Mitigation |
| --- | --- | --- | --- |
| Two-object migration is interrupted | Medium | Medium: old/new schema transition remains incomplete | v3 pool marker fails old clients and retains frozen resume source; rerun and explicit report provide forward recovery. |
| Root registry and state update stop between CAS writes | Low with recovery | High: conservative reservation or committed state must be reconciled | Operation-stamped v2 `updating` record; CAS state fencing, reread/rollback/finish protocol and fault-store tests. |
| Older or uncoordinated provider writes migrated pool | Low after controlled rollout; high otherwise | High: could attempt unnamed write | Schema v3/v4 rejection plus quiesced coordinated library/CLI/provider deployment. |
| Provider state upgrade misinterprets a rename | Medium | Medium: unwanted replacement or configuration drift | Name-keyed map, framework state upgrader, canonical-CIDR rename diff and plan acceptance tests. |
