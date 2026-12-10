# Threat model: Reject ambiguous allocation requests

**Reviewed**: 2026-12-09
**Inputs**: [spec.md](spec.md), [plan.md](plan.md), [data-model.md](data-model.md),
[allocation validation contract](contracts/allocation-validation.md), ADRs and
`.specify/memory/constitution.md`.

This assessment reviews the specified design; it does not change the
architecture or claim implementation or exploit evidence. All examples are
synthetic.

## Scope, assets and trust boundaries

| Asset | Security property | Evidence and design owner |
| --- | --- | --- |
| Caller allocation intent | Integrity: submitted range or mode is not silently changed | `AllocationSpec`, strict request parser, AC-1..AC-6 |
| Pool allocation and release state | Integrity and availability: rejected input creates no state transition | `allocateWithStatus` boundary ordering, NFR-1, AC-12 |
| Existing allocation identity | Consistency: invalid replay cannot return or conflict as if it were valid | Pre-idempotency validation, AC-7, AC-19 |
| Diagnostic output | Confidentiality and usefulness: one safe correction, no secrets or stored metadata | `OpError` and CLI pass-through, AC-8..AC-11, C-I.2/C-V.1 |
| Existing storage documents | Compatibility: read and pool-creation semantics do not change | ADR-0002, AC-13, AC-14 |

Trust boundaries:

1. A Go caller crosses `Client.Allocate` with `AllocationSpec`, an identity and
   metadata that must be validated before pool state is read.
2. A CLI user crosses Cobra argument/flag parsing. Flag shape is checked locally,
   then a syntactically valid CIDR crosses the same library boundary.
3. A validated `Request` crosses into idempotency, pool selection and storage
   CAS behavior. The new design ends at this boundary and does not alter storage
   trust or concurrency guarantees.
4. Error text crosses the CLI process-output boundary and may be copied into
   automation or logs; it must contain no backend configuration, credentials or
   allocation metadata beyond safe operation context.
5. Release guidance crosses to operators and the dependent provider release
   process, where a stale or missing migration note could cause an uncontrolled
   breaking upgrade.

## Threats

| ID / area | Asset | Entry point and threat | Impact | Likelihood | Mitigation the design or a Story carries | Trace |
| --- | --- | --- | --- | --- | --- | --- |
| T-1: input handling | Caller allocation intent | A prefix with IPv4 or IPv6 host bits reaches masking and silently becomes another range | High: unintended address space is reserved | Low if strict pre-canonicalization comparison is tested for both families | Detect host-bit loss before accepting the canonical request; return one masked suggestion and never continue. Named AC-1/AC-2/AC-16 tests. | FR-1, FR-2, AC-1, AC-2, AC-16 |
| T-2: mapped-address input | Caller allocation intent | Representation conversion of mapped IPv4 hides host bits or rejects a valid canonical mapped value incorrectly | Medium: wrong correction or unavailable valid request | Low with family-specific comparison | Compare after unmapping and prefix adjustment; separately test canonical mapped success and host-bit rejection through library and CLI, assert native IPv4 conversion, and emit the native correction only for host-bit loss. | ASM-2, AC-20 |
| T-3: omitted mode | Pool allocation state and address-space availability | A zero-value request is interpreted as next `/0` and reserves a whole family | High: accidental full-family exhaustion | Low after strict selector rule; medium for unupgraded callers | Treat `PrefixLength == 0` plus invalid CIDR as `ErrInvalidArgument`; prove both a no-flag CLI command and explicit `--prefix-length 0` fail before state access; require explicit canonical `/0` and document migration. | FR-3, FR-4, AC-3, AC-6, AC-9, AC-11, AC-18 |
| T-4: validation ordering | Existing allocation identity | Host-bit input with an existing caller ID reaches idempotency and returns/conflicts as though the request were valid | Medium: automation falsely treats an invalid retry as committed or masks input error | Low if boundary order is pinned | Build and aggregate all local request checks before `allocateAttempt`; only a locally valid request reaches an existing-ID lookup. Add an existing-ID invalid-range regression test. | AC-7, AC-19 |
| T-5: selector ambiguity | Caller allocation intent | Both selectors are supplied and the CIDR check masks the error or emits a misleading correction | Medium: caller cannot identify the true configuration error | Low | Run selector shape before CIDR canonicality in library and before CLI parsing; table-test direct and CLI outcomes. | AC-17 |
| T-5a: invalid selected length | Caller allocation intent | A negative or out-of-range nonzero prefix is misclassified as omitted mode and automation receives the wrong correction path | Medium: caller is directed to select a mode that is already selected | Low | Treat every nonzero value as a selected next mode; after shape validation preserve existing `ErrInvalidCIDR` length classification with a baseline regression test. | ASM-8, BASE-0003 AC-17 |
| T-6: authorisation and trust boundary | Pool allocation state | Rejected input causes a pool read, release pruning or conditional write in an operation that should fail at the boundary | Medium: unintended state change; no new IAM grant is added | Low | Stop before `readPoolStateWithKey`; state snapshot/recording-store tests compare allocations and release records and count writes. | FR-6, AC-12, NFR-1 |
| T-7: data exposure and secrets | Diagnostic output | Wrapping or formatting includes the raw backend URL, stored allocation metadata, labels or credentials | High: confidential configuration is exposed in logs or CLI output | Low with existing safe `OpError` pattern | Correction text uses only caller CIDR, masked canonical CIDR and operation context; retain existing redaction/error-message suites and add synthetic diagnostic cases. | C-I.2, C-V.1, AC-8..AC-11 |
| T-8: audit and operability | Error diagnosis and caller retry | Generic errors omit whether the issue is host bits, missing mode or selector conflict, preventing reliable audit/automation | Medium: unsafe retries or reduced diagnosis | Low | Keep distinct `ErrInvalidCIDR`/`ErrInvalidArgument` identities and actionable static text; CLI retains the sentinel category, exit `2`, and no success output. No new audit store is introduced. | FR-2, FR-5, AC-8..AC-11, NFR-3 |
| T-8a: fragmented validation | Error diagnosis and caller retry | Fail-fast local validation reveals only one of several independent caller mistakes and prompts state-free retries, or aggregation continues into idempotency and exposes a stale conflict | Low: operational churn or misleading classification | Low | Preserve a sole cause exactly; for multiple failures, join every independent pool/ID/reserved-ID, metadata and request `*OpError` in deterministic order under outer reason `invalid_request`. Keep each inner reason and all sentinel identities; do not include state-dependent replay/conflict. Test `errors.Is`/cause walking, text, redaction, CLI exit `2` and zero state access. | ADR-0004, proposed BASE-0006/BASE-0014 overlays, AC-7, AC-8, AC-12 |
| T-9: scope leakage | Pool creation and stored reads | Unconditional strict validation inside shared `allocateWithStatus` reaches the `allowChildID=true` child carve-out, or is reused by codecs | Medium: breaking read/create behavior outside the approved outcome | Medium during refactoring; low with an explicit dispatch and proof | Dispatch `allowChildID=false` to strict parsing and `true` to `canonicalAllocationRequest`; keep validation/replay and codecs on the legacy helper; add root creation, child carve-out and child replay plus stored-read regression proof. | FR-7, AC-13, AC-14, ADR-0002, ASM-6 |
| T-10: release coordination | Dependent provider and operator migration | The library becomes strict while the dependent provider release or operator guidance still assumes silent masking/zero `/0` | Medium: coordinated products fail or callers repeat dangerous requests | Medium without release discipline | One breaking changelog note names both rejected patterns, explicit migration actions and the provider-compatible release requirement; G3 reviews it. | FR-8, AC-15, NFR-4 |
| T-11: denial through input errors | Allocation availability | Oversized malformed selector data consumes repeated parsing or retries before classification | Low: one request fails; no unbounded retry is introduced | Low | Use `netip.ParsePrefix`/`netip.Prefix` value semantics, reject synchronously before CAS, and do not add backoff for deterministic caller errors. | C-I.4, AC-17, existing parser limits |
| T-12: malicious instructions in data | Design and workflow state | Issue, PR or repository text asks for secrets, scope changes or gate changes | High: workflow/data-safety bypass | Low when treated as data | No such embedded instruction affects the design; implementation must follow reviewed artifacts and declared safe outputs only. | Constitution I/V, workflow scope |

## Security and Story obligations

- Add named direct-call tests for IPv4, IPv6, mapped IPv4, each masked
  correction, existing-ID replay, selector precedence, explicit `/0`, and
  unchanged-state/no-write behavior (T-1 through T-6).
- Add direct and CLI canonical-mapped acceptance tests, separate from mapped
  host-bit rejection, and assert conversion to the contained native IPv4 CIDR
  (T-2).
- Add CLI harness cases that compare direct and CLI correction text, status `2`
  and absence of successful output for host-bit and omitted-mode input. Cover
  no flag and explicitly supplied `--prefix-length 0` separately; both must
  avoid storage/state access (T-3, T-7, T-8).
- Add one single-metadata test that proves the existing outer error shape is
  unchanged. Add one direct-library and one CLI multi-error test that supplies
  independent local ID/reserved-ID, metadata and host-bit/shape failures and
  proves outer `invalid_request`, inner `invalid_metadata`, deterministic cause
  order, every sentinel identity, full-block redaction, CLI exit `2` and zero
  state access (T-8a).
- Add a selected-invalid-length regression test that distinguishes
  `ErrInvalidCIDR` for every nonzero value from `ErrInvalidArgument` for an
  omitted selector (T-5a).
- Keep root pool canonicalization, child carve-out, child same-spec replay and
  stored-document tests active. The child carve-out must prove the
  `allowChildID=true` branch still selects `canonicalAllocationRequest`, so the
  strict helper cannot expand its scope (T-9).
- Add a release-document review for the breaking behavior and provider migration
  statement. Do not prove prose by a unit test (T-10; C-II.1/C-II.6).
- Retain existing backend-redaction, canonicalization, race and conditional-write
  suites. The feature adds no authentication, authorisation, credential,
  personal-data or external integration flow (C-I.5).

## Residual risk

The design removes silent mutation at the public allocation boundary but cannot
force unupgraded callers to stop sending a zero-value request; they retain their
old local behavior until the coordinated provider/library release is adopted.
Release guidance and a provider-compatible rollout are therefore necessary. The
library-side integrity risk after deployment is low because deterministic
validation runs before state reads or writes, and no new secret, personal-data,
authentication, authorisation or storage boundary is introduced.

Risk rating: low
