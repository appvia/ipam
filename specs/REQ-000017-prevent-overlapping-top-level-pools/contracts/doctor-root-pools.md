# Contract: Doctor root-pool diagnostics

**Source**: [spec.md](../spec.md), FR-7 and AC-9, AC-10, NFR-3, NFR-4.
**Existing surfaces**: `cmd/ipam/doctor.go`, `cmd/ipam/output.go`, root `Client`.

## Read-only public diagnostic seam

Add a root-library diagnostic method rather than duplicating private document
codecs in the CLI:

```go
type RootPoolDiagnostic struct {
    Check    string
    PoolIDs  []string
    Severity RootPoolDiagnosticSeverity
    Detail   string
}

type RootPoolDiagnosticSeverity string

const (
    RootPoolDiagnosticSeverityFail RootPoolDiagnosticSeverity = "fail"
    RootPoolDiagnosticSeverityWarn RootPoolDiagnosticSeverity = "warn"
)

func (c *Client) DiagnoseRootPools(ctx context.Context) ([]RootPoolDiagnostic, error)
```

`Check` is `root-overlap` or `root-registry`; `PoolIDs` are sorted known valid
pool IDs, `Severity` explicitly selects FAIL or WARN without inferring it from
`Detail`, and `Detail` is static, operator-safe wording. The method performs no
create, put or delete. Storage/decoding failures return no partial-success
claim; doctor renders an explicit `root-registry` FAIL with an error class, not
raw registry bytes (FR-7, C-I.2, C-V.1; AC-9, AC-10).

## Checks and severity

| Input snapshot | Check | Status | Trace |
| --- | --- | --- | --- |
| Two usable same-family roots have an intersecting canonical CIDR | `root-overlap` | FAIL | FR-7, AC-9, NFR-3 |
| Usable roots are all same-family disjoint and registry membership matches | no negative row; one global PASS may summarize consistency | PASS | NFR-4 |
| Registry absent with one or more usable roots | `root-registry` | FAIL | FR-7, FR-11, AC-10 |
| Registry absent with no usable roots | `root-registry` | PASS (`not initialized; no roots`) | FR-9, AC-1 |
| Invalid/unsupported registry, duplicate entry, invalid state/family/CIDR | `root-registry` | FAIL | FR-7, AC-10 |
| Usable root absent from a present registry, or active entry does not match usable incarnation/family/CIDRs | `root-registry` | FAIL | FR-7, AC-10 |
| `pending` or `deleting` entry cannot yet be matched to the final usable/deleted shape | `root-registry` | WARN | FR-7, AC-10; no-auto-repair scope |

Every confirmed overlap pair produces one row with both sorted IDs. WARN does
not mean the range is released: pending and deleting claims continue to reserve
it. Existing doctor aggregation remains any FAIL -> `fail`/exit 6, otherwise any
WARN -> `warn`/exit 0, otherwise `pass`/exit 0.

## Example JSON subset

Only fictional identifiers and ranges are allowed in examples. The following is
an illustrative subset, not a claim about the current store:

```json
{
  "result": "fail",
  "checks": [
    {
      "check": "root-overlap",
      "pool": "example-a,example-b",
      "status": "FAIL",
      "detail": "usable root pools example-a and example-b overlap in address family 4"
    }
  ]
}
```

Table mode uses the existing `CHECK POOL STATUS DETAIL` columns and `RESULT:`
footer. Check details identify affected pool IDs, state and schema/error class;
they do not contain raw keys, URL, endpoint, credential, backend message, or
untrusted document contents.

## Snapshot rules

1. List every direct usable root through existing pool-document consistency
   rules. Child pools do not participate (FR-1, FR-6; AC-15).
2. Compare canonical ranges independently from registry entries so legacy
   overlap is found even if the registry is missing or wrong (FR-7, AC-9).
3. Compare the same snapshot with registry membership, state, family,
   incarnation and full CIDR list (AC-10).
4. Do not create, replace, delete or “repair” any object, including the registry
   and pool documents. Do not retry a diagnostic by publishing (FR-7,
   no-auto-repair scope).
5. A single read sequence cannot distinguish a legitimate in-flight `pending`
   transition from interruption, so report it as WARN with explicit wording,
   never FAIL-to-WARN default fallback and never automatic cleanup (ASM-6).

## Verification

- At least 10 deterministic overlap fixtures cover equal, contained, enclosing
  and partial intersections for both families where useful; each reports all
  affected pools (NFR-3).
- At least 10 deterministic disjoint or adjacent root sets produce no false
  overlap row (NFR-4).
- Recording stores assert zero `CreateIfAbsent`, `PutIfMatch` and `DeleteIfMatch`
  calls in root diagnostics (FR-7 and doctor read-only convention).
- Keep doctor permission, output, write-probe and fragmentation behavior under
  the existing BASE-0015 and REQ-000070 tests; root diagnostics run only as
  additional read-only rows (AC-10).
