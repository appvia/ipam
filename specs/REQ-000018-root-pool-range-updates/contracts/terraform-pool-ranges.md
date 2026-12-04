# Contract: Terraform pool named ranges

**Source**: FR-1, FR-4, FR-16..FR-18, FR-26..FR-29; AC-16, AC-17, AC-19,
AC-23..AC-25, AC-31, AC-32, AC-36, AC-37, AC-44.
**Consumers**: `appvia/terraform-provider-ipam`, its acceptance tests and
generated documentation.

> **Hand-off contract.** Not delivered by REQ-000018 (D1 in
> `clarifications.md`). [appvia/terraform-provider-ipam#31](https://github.com/appvia/terraform-provider-ipam/issues/31) implements it against the
> released library.

## Resource shape

`ipam_pool` adds an authoritative `ranges` map. The map key is the range name;
the value is an object:

```hcl
ranges = {
  primary = { cidr = "192.0.2.0/24" }
  expansion = { cidr = "198.51.100.0/24" }
}
```

Each value has exactly one of `cidr` or `prefix_length`. A root create/update
permits only `cidr`. Child creation may use `prefix_length` or `cidr`; changing
an existing child's `ranges` is rejected with
`unsupported_child_range_update` during planning. The attribute addresses a
pool by its existing `id` and is not named or structured as root-only
(FR-3, FR-4, FR-28, FR-29).

`cidrs` remains a computed flat set for existing consumers. `family` remains
computed. `ranges` is the only configurable range input. Legacy `cidr` and
`prefix_length` attributes become deprecated computed compatibility values;
they remain readable by the state upgrader but produce configuration
diagnostics telling users to migrate to `ranges` (FR-27; AC-32). Child creation
uses the same `ranges` attribute, not a legacy input.

## Planning

- `id`, `parent_pool` and creation-only child identity fields continue to use
  replacement modifiers.
- `ranges` never uses `RequiresReplace` for a root. Its map/object subfields
  are compared by canonical name and CIDR.
- A child `ranges` value whose `prefix_length` equals the stored child's
  explicit CIDR prefix length is semantically equal. The provider's diff and
  the library create re-run use the same `matchesRequest` rule: exact CIDR for
  an explicit request, or equal prefix length for a prefix-length request. A
  config rewrite from legacy `prefix_length = 24` to the named prefix request is
  therefore a no-change plan (AC-37).
- Remove name + add different name for the same canonical CIDR is recognised
  by the library update as rename and plans no replacement (AC-36).
- A child range difference adds an error diagnostic in configuration/plan
  validation: `unsupported_child_range_update`; the plan does not propose
  replacement (AC-25).
- Root invalid, in-use or other overlap failures may be detected only at apply
  if storage state is required, but no replacement is planned and state remains
  unchanged (AC-17, AC-23).

## State upgrade

The provider resource schema version is advanced. Its state upgrader:

1. Reads legacy root `cidrs` or child `cidr`/resolved prefix state.
2. Canonicalises and calls the published library `DefaultRangeName` helper.
3. Writes name-keyed `ranges` for every legacy entry.
4. Preserves `id`, parent, family, policy, metadata and import identity.
5. Populates `cidrs` as computed output from the named set.
6. For a prefix-length child, records the resolved explicit CIDR in state while
   retaining the request semantic needed to compare a configuration value of
   that prefix length as equivalent.

No storage object is created or replaced by Terraform state upgrade. A refresh
of an existing pre-migration pool reads deterministic synthetic names; applying
after migration has the same state and plans no replacement. Users may rewrite
legacy configuration to the default names or to a same-CIDR rename in one plan
(FR-26, AC-31, AC-37, NFR-7).

## Update

`Update` compares the complete prior/current `ranges` map. For a range-only
root change it calls `Client.UpdatePoolRanges` once under the provider's
existing `MutationContext` and never calls Delete/Create. Policy and metadata
continue through their existing in-place APIs. On any range error, the
provider saves no changed range state; no replacement is scheduled
(AC-16, AC-17, AC-23, NFR-3).

Equivalent plans produce no client write. The resource reads the committed
`Pool`, then maps `ranges` and the computed flat `cidrs` back to state; it never
retains a plan-side canonical value that differs from storage.

## Error mapping

Provider `errorDiagnostic` maps the library's sentinels and range reasons using
the same summaries and safe hints as CLI/library callers. Required categories:

| Reason/sentinel | Provider summary |
| --- | --- |
| `invalid_range_name` | invalid range name |
| `invalid_range_request` | invalid range request |
| `address_family_mismatch` | address family mismatch |
| `overlap` | range overlap |
| `range_in_use` | range is in use |
| `unsupported_child_range_update` | child range update unsupported |
| `ErrUnsupportedSchema` | unsupported document schema |

Diagnostics include operation/reason and no raw backend URL, credentials or
stored JSON (FR-17, FR-18; C-I.2; NFR-5).

## Required provider proof

- Unit schema/diff tests: map name identity, rename, add/remove/change, child
  rejection, invalid union and computed `cidrs`.
- State-upgrader fixtures for root multi-CIDR and child explicit/prefix states;
  100 deterministic repetitions produce identical default names and no replace.
  Include the rewrite from legacy `prefix_length = 24` to the named entry
  `ranges = { <default-name> = { prefix_length = 24 } }` against stored CIDR
  `192.0.2.0/24`; it must plan no change and perform no write.
- Acceptance tests against the local backend: in-place addition/removal/change,
  rejected used removal, rename, no-op, child rejection and a child create with
  multiple named entries rejected before a parent carve-out, with allocation
  identity preservation.
- Error mapping tests for all seven categories and old-schema refusal.
- `make docs` regenerates resource/data-source docs and examples; generated
  docs are not hand-edited.
