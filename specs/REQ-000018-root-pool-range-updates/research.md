# Research: Named pool ranges and root range updates

**Spec**: [spec.md](spec.md)
**Created**: 2026-12-03

## Codebase evidence

| Evidence | Consequence for the design | Trace |
| --- | --- | --- |
| `appvia/ipam/pool.go`, `allocation.go` | Allocation and child carve-out mutations already CAS one authoritative allocation-state document. Co-locating ranges there closes AC-39/AC-40 without locks or a server. | FR-30, AC-39, AC-40 |
| `appvia/ipam/root_registry.go`, `root_reservation.go` | Root creates/deletes already serialize global overlap through `pools/.root-registry.json`; evolve its schema for range updates. | FR-8, FR-31, AC-8, AC-41 |
| `appvia/ipam/document.go`, `internal/document/codec.go` | Every durable format is versioned and unknown versions fail as `ErrUnsupportedSchema`; add v3 pool and v4 allocation-state branches and fixtures rather than reinterpret existing bytes. | FR-23..FR-25, AC-43..AC-45 |
| `appvia/ipam/migration.go` | The established explicit migration report and cutover-before-delete pattern support a resumable named-range migration. | FR-22..FR-25, AC-27..AC-30 |
| `appvia/ipam/canonical.go`, `validate.go` | Existing `canonicalPrefix`, family and containment logic can be reused for named sets and use checks. | FR-5..FR-9, AC-3..AC-7, AC-51 |
| `appvia/ipam/client.go`, storage contract | Opaque versions, unknown-outcome rereads and full-jitter retry are the only cross-process coordination mechanism; in-process locks must not be required. | FR-30, FR-31, NFR-8 |
| `appvia/terraform-provider-ipam/internal/provider/pool_resource.go` and `AGENTS.md` | Current range shape attributes use `RequiresReplace`. A named map removes replacement while retaining the existing mutation context and policy/metadata paths. | FR-16, FR-26, AC-16, AC-23 |
| `appvia/terraform-provider-ipam/internal/provider/errors.go` | Provider diagnostics already preserve sentinel/reason identity; extend its reason map for range failures. | FR-17, FR-18, NFR-5 |
| `appvia/terraform-provider-ipam/internal/provider/pool_data_source.go` | Pool output already maps library state through the resource model; add named ranges and retain flat `cidrs` computed. | FR-27, AC-32 |
| `appvia/terraform-provider-ipam/AGENTS.md`, `go.mod` | The provider consumes the published library and has independent release/build/docs tooling. Provider work is implemented in that repository after the library contract is released. | FR-18, rollout, AC-16..AC-19 |

## Decisions

### D1 - Co-locate ranges with allocations in v4 state

**Decision**: Add `ranges` and `range_revision` to authoritative allocation-state
schema v4. The v3 pool document retains identity, family, parent, policy and
metadata but no CIDR list. Public `Pool` ranges are assembled from the state.

**Rationale**: A removal and an allocation are then mutually exclusive on one
opaque storage version. This proves AC-39/AC-40 without a lease or a second
lock. A duplicated authoritative range list in both documents would recreate
the two-CAS race the requirement prohibits (FR-10, FR-30; NFR-4, NFR-8).

**Alternatives rejected**: range update CAS on `pools/<id>.json` plus allocation
validation cannot close the allocator race; an operational server/lease is
outside the storage-only architecture; trusting in-process pool locks fails
across processes and with `withoutPoolLocks`.

### D2 - Use an operation-stamped root-registry transition

**Decision**: Extend the existing registry to v2. An `updating` entry contains a
random operation ID and the source and destination CIDR sets. Overlap checks
reserve their union. The state CAS stamps the operation ID; exact observation
allows completion or rollback after uncertain responses.

**Rationale**: Same-root state CAS handles allocators and update/update races;
the registry handles different-root overlap. The operation stamp prevents one
updater from completing or rolling back another updater's transition
(FR-8, FR-30, FR-31; AC-41, AC-42, AC-52).

**Alternatives rejected**: replacing the registry CIDRs without an operation
record leaves no safe recovery; a second lock document is unnecessary and
introduces expiry/ownership hazards; a global lock would reduce availability
and still not solve the state CAS without the same protocol.

### D3 - Replace the complete named set

**Decision**: `UpdatePoolRanges` accepts the complete desired `RangeSet`, not an
incremental patch. Terraform and CLI calculate that desired set from their
inputs. Rename is diffed as one canonical CIDR moving between names; CIDR change
retains a name only when configured under the same key (FR-1, FR-4, FR-12,
FR-13).

**Rationale**: Complete-set canonicalisation and one authoritative CAS directly
implement FR-5, FR-7 and AC-50; incremental deltas invite stale-key merges that
would silently lose concurrent updates.

**Alternatives rejected**: a sequence of add/remove operations can expose
intermediate invalid state and fails AC-52; stale-map merging can violate
AC-42; unkeyed positional lists cannot represent stable rename semantics.

### D4 - Explicit, resumable schema migration

**Decision**: `MigrateRanges` is an explicit operator action after all clients
are upgraded. It CAS-writes the v3 pool marker first and then establishes the
v4 state, or resumes an equivalent transition. Pre-migration reads and
allocations synthesize deterministic names without persistence (FR-23).

**Rationale**: The pool v3 marker guarantees an old client cannot perform a
metadata-only or policy write that drops names, closing a gap that v4 state
alone would leave. A per-pool report is consistent with the existing
allocation migration and permits a safe rerun (FR-24, FR-25, AC-43..AC-45).

**Alternatives rejected**: migration on read would violate FR-23; retaining
authoritative ranges in both legacy and v4 documents creates divergent state;
an automatic big-bang store rewrite is not resumable and is harder to audit.

### D5 - Implement one provider name-keyed map over the library API

**Decision**: In `appvia/terraform-provider-ipam`, replace the legacy pool
`cidrs` update input with a `ranges` map keyed by range name. Each object has
exactly one `cidr` or future `prefix_length`. The provider keeps `cidrs` as a
computed flat set, supplies a schema state upgrader, and calls the same
library update for all root changes (FR-1, FR-27).

**Rationale**: Map keys are Terraform's stable element identity, so add/remove,
CIDR change and rename remain observable and can update without replacement.
This follows the provider's centralised resource model and library error mapper.

**Alternatives rejected**: a set of objects has unstable element identity for
rename; keeping `cidrs` mutable could not preserve names; provider-side
validation alone would not protect library or CLI callers.

### D6 - Keep child range updates unavailable until a follow-on

**Decision**: The range model and provider schema are child-capable, but every
update of an existing child's named set returns
`unsupported_child_range_update` before storage writes. Child creation and
migration retain one named explicit entry, while the request model permits a
future prefix-length range (FR-3, FR-28).

**Rationale**: This is the approved scope and avoids a later breaking schema or
provider attribute replacement while refusing unsupported behavior safely.

**Alternatives rejected**: a root-only method or attribute would conflict with
FR-4; silently mapping child requests to parent allocation changes would invent
allocation movement and exceed scope.

## Assumptions

- **ASM-1**: A range update requires the explicit named-range migration to be
  complete; it does not silently migrate during update. Reason: migration is an
  operator-gated rollout event, while reads/allocations remain compatible
  before it (FR-23..FR-25; AC-30). A rejected update returns the existing
  conflict category with reason `range_migration_required`.
- **ASM-2**: Range names use the existing pool-ID character grammar, 1..63
  lowercase letters, digits and hyphens, starting and ending alphanumeric.
  Reason: it is the repository's established public identifier convention and
  is stable/safe in CLI, JSON and Terraform keys (FR-2; AC-33).
- **ASM-3**: `range_revision` is an opaque 128-bit random identifier encoded as
  32 lowercase hexadecimal characters and generated by the same client entropy
  source as pool incarnations. Reason: it identifies one CAS update without
  depending on clocks (FR-30, FR-31; AC-39..AC-42).
- **ASM-4**: A no-change range replacement returns the current `Pool` and performs
  zero storage writes. Reason: this matches create/allocation idempotency and
  satisfies AC-15/AC-49 without a new outcome type.
- **ASM-5**: The CLI replaces the complete set with repeatable
  `--range NAME=CIDR`; removing a name is represented by omitting it. The
  command refuses no ranges and reads back the updated pool for its output.
  Reason: one full desired-set shape aligns CLI, library and provider (FR-1,
  FR-4, FR-16; AC-1, AC-10, AC-15).
- **ASM-6**: Provider legacy `cidrs`, `cidr` and `prefix_length` are retained only
  as compatibility/computed state inputs needed by the state upgrader and child
  creation; `ranges` is the authoritative pool update input. Reason: this meets
  FR-27 without deleting consumers' computed flat output (AC-31, AC-32, AC-37).
- **ASM-7**: A committed state CAS may return success even if the later registry
  activation CAS cannot complete. The still-`updating` registry conservatively
  reserves its union and is finished by retry/recovery. Reason: returning
  failure after the authoritative commit would incorrectly report that no
  change occurred (FR-10; AC-52).
- **ASM-8**: Provider work is delivered in `appvia/terraform-provider-ipam` after
  the library module version carrying the new API/schema is available, while
  the CLI and library share the `appvia/ipam` release. Reason: `go.mod` in the
  provider pins the published library and the registry declares it as a
  separate product (FR-18, FR-26; AC-19, AC-31).
- **ASM-9**: The named-range migration composes with either the legacy
  reservations form or migrated allocations form. A pool already using v3
  allocation state is upgraded in place; a legacy pool follows the existing
  create-new-state/delete-old-state sequence under the v3 marker. Reason: the
  codebase still contains the bridge for both forms (FR-22, FR-23; AC-27..AC-30).

## Adapted `speckit-analyze` findings (passes A-D and F)

This read-only analysis covered `spec.md`, the drafted `plan.md`, `data-model.md`
and this file. Pass E was omitted by the pipeline rules.

| Pass | Finding | Resolution |
| --- | --- | --- |
| A - Duplication | FR-12/FR-13 and AC-35/AC-36 cover the same rename property across different surfaces; this is intentional cross-surface proof, not conflicting requirements. | D3/D5 preserve one library algorithm and shared contract. |
| B - Ambiguity | “Public range-name rules” are not concrete in the approved spec. | ASM-2 selects the existing safe identifier grammar; no spec scope change. |
| C - Underspecification | The spec does not say whether ordinary `UpdatePoolRanges` may perform the explicit migration. | ASM-1 keeps migration operator-gated and makes the conflict reason observable. |
| C - Underspecification | A two-object transaction lacks a failure category for interrupted root-registry housekeeping. | D2/ASM-7 define operation-stamped completion/recovery as internal state, not a new user failure. |
| C - Underspecification | The range union does not name the public state after child creation with a prefix-length request. | The child state stores the resolved explicit CIDR under the default/operator name; the prefix request remains accepted only at creation and reserved for future child updates (D6). |
| D - Constitution | No conflict. No auth/data boundary changes; exact stack pins remain; all behavior has deterministic proof. | Plan Constitution Check. |
| F - Inconsistency | NFR-1 requires every update "failure" to preserve the previous state, while AC-52 permits a request that may have committed before an unknown response to resolve to the complete new state. | Propose a minimal NFR-1 edit distinguishing definite pre-commit failure from unknown-outcome reread; preserve AC-52 and all numbered identifiers. |
| F - Inconsistency | Existing terms `CIDRs`, `ranges` and `range requests` can describe the same address. | `data-model.md` defines `Ranges` as authoritative named entries and `CIDRs` as a derived flat view only. No AC is renamed. |
| F - Inconsistency | Provider is named by the spec but is not listed under the `ipam` product's code repos. | The separate registered `terraform-provider-ipam` repo is made explicit in the plan and ADR-0001; no outcome change. |

One `(proposed)` edit narrows NFR-1 to definite pre-commit failures and states
the existing AC-52 unknown-outcome rule explicitly. All other unresolved details
are implementation choices inside the approved outcome.

## Open blockers

None. The separate provider repository and its existing integration pattern
provide a safe, evidence-backed default.
