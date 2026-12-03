# ipam

Go client library and CLI for an IP address manager that keeps its state as
JSON documents in object storage (Amazon S3, Azure Blob Storage, or a local
directory). There's no server and no database. Every change is a conditional
write (ETag compare-and-swap), so many processes can allocate from the same
pool at once without overlapping.

The Terraform provider `appvia/ipam` is built on this library. The Terraform
modules `terraform-aws-ipam` and `terraform-azurerm-ipam` provision the bucket
or storage account and the identities described in [Access model](#access-model).

## Concepts

**Pool.** A named, single-family (IPv4 or IPv6) set of disjoint CIDRs that
allocations are taken from. Pool IDs are lowercase letters, digits and
hyphens, 1 to 63 characters, starting and ending with a letter or digit.

**Root pool.** A pool created with explicit CIDRs, for example `10.0.0.0/8`.
A root pool is rejected when any of its canonical CIDRs intersects a root pool
of the same address family in the same store. See [Pool CIDR
rules](docs/resources/pool.md) for the scope of that check, the internal
registry and the read-only diagnostics provided by `ipam doctor`.

**Parent pool and child pool.** A child pool is carved out of a parent pool,
either as the next free block of a prefix length or as one explicit CIDR. The
carve-out is an ordinary allocation in the parent with the ID
`pool:<child>:<incarnation>`, so the parent never hands that space out again.
Deleting the child releases the carve-out.

**Allocation.** One CIDR assigned from a pool. You ask for either the next free
block of a prefix length (`next`) or an exact CIDR (`explicit`). Each pool has
its own strategy for `next`: `best-fit` takes the smallest free block that
fits, and `lowest` takes the lowest free address. New pools default to
`best-fit`. Pools created before strategies existed are `lowest`. See
[Allocation strategy and fragmentation](#allocation-strategy-and-fragmentation).

**Explicit CIDR as reservation.** An explicit allocation reserves exactly that
range. Use it to record space that's already in use (an existing VPC, a peered
network), so `next` allocations never land on it. It fails with an `overlap`
conflict if any part of the range is already allocated.

**Generated allocation IDs and idempotency by ID.** Every allocation has a
UUID. If you don't pass one, the client generates a UUIDv7 once, before its
first attempt, and reuses it on every retry. Repeating a request with the same
ID and the same request returns the existing allocation without a second
write, which makes retries after a lost response safe. Reusing an ID with a
different request is a conflict with reason `id_reused`.

**Incarnation.** Every `CreatePool` call generates a random incarnation and
writes it into both of the pool's documents. A pool is usable only while both
documents exist with the same incarnation. This stops a slow or interrupted
creator from reviving a deleted pool.

## Storage layout

A backend holds one pool document and one authoritative allocation-state
document per pool, below an optional prefix:

| Key | Contents | Written by |
| --- | --- | --- |
| `pools/<id>.json` | the pool definition | `CreatePool`, `UpdatePoolMetadata`, `DeletePool` |
| `reservations/<id>.json` | legacy allocation state before migration | bridge writes before cutover |
| `allocations/<id>.json` | allocation state after migration | `Allocate`, `Release`, `UpdateAllocationMetadata`, and pool create/delete after cutover |
| `pools/.root-registry.json` | internal root-range coordination state | root pool create and delete |

The root registry reserves root ranges while they are pending, active or being
deleted. It is an internal document, is excluded from ordinary pool listing and
must not be edited directly. See [Pool CIDR rules](docs/resources/pool.md) for
the root overlap boundary.

Splitting them means that allocating never touches the pool definition, so an
identity that may only allocate needs no write access to `pools/*`.

`pools/prod-main.json`:

```json
{
  "schema_version": 1,
  "kind": "pool",
  "pool_id": "prod-main",
  "incarnation": "0123456789abcdef0123456789abcdef",
  "family": 4,
  "cidrs": [
    "10.0.0.0/16",
    "10.2.0.0/16"
  ],
  "parent": {
    "pool_id": "global",
    "allocation_id": "pool:prod-main:0123456789abcdef0123456789abcdef"
  },
  "description": "production",
  "labels": {
    "region": "eu-west-1",
    "team": "platform"
  }
}
```

`parent` is present only on child pools. The authoritative
`allocations/prod-main.json` is version 3 with kind `allocations`:

```json
{
  "schema_version": 3,
  "kind": "allocations",
  "pool_id": "prod-main",
  "incarnation": "0123456789abcdef0123456789abcdef",
  "allocations": {
    "018f22e2-1865-7be8-9f45-35d90607d0f7": {
      "request": {
        "kind": "next",
        "prefix_length": 24
      },
      "cidr": "10.0.0.0/24",
      "description": "application",
      "labels": {
        "environment": "prod"
      },
      "created_at": "2026-10-29T12:30:00Z"
    },
    "pool:child-1:fedcba9876543210fedcba9876543210": {
      "request": {
        "kind": "explicit",
        "cidr": "10.2.0.0/24"
      },
      "cidr": "10.2.0.0/24",
      "description": "",
      "labels": {},
      "created_at": "2026-10-29T12:31:00Z"
    }
  },
  "cooldown": null,
  "released": {}
}
```

Each document picks its schema version on its own, every time it's written:

- The pool document is v1 when the strategy is `lowest`, and v2 otherwise. A
  v2 pool document adds `strategy`.
- The allocations document is always v3 and always contains
  `cooldown` (possibly `null`) and `released` (possibly `{}`).

Before the explicit migration, the bridge also reads and writes the legacy
`reservations/<id>.json` schema versions 1 and 2 described under
[Allocations storage migration](#allocations-storage-migration).

So a pool created with the default `best-fit` strategy has a v2 pool document,
and a `lowest` pool uses the v1 pool document. The v2 pool form is:

```json
{
  "schema_version": 2,
  "kind": "pool",
  "pool_id": "prod-main",
  "incarnation": "0123456789abcdef0123456789abcdef",
  "family": 4,
  "cidrs": [
    "10.0.0.0/16",
    "10.2.0.0/16"
  ],
  "parent": {
    "pool_id": "global",
    "allocation_id": "pool:prod-main:0123456789abcdef0123456789abcdef"
  },
  "description": "production",
  "labels": {
    "region": "eu-west-1",
    "team": "platform"
  },
  "strategy": "best-fit"
}
```

A document with an unknown `schema_version` is refused with
`ErrUnsupportedSchema`. Clients older than strategy support only know v1 pool
documents, and clients older than the bridge do not know v3 allocation-state
documents; see [Upgrading](#upgrading). Unknown fields are ignored when reading.

Don't edit these documents by hand. Use the CLI or the library, which keep the
incarnations and the non-overlap invariant intact.

## Backend URLs and credentials

The CLI (`--backend` or `IPAM_BACKEND`) and `ipam.Open`/`ipam.OpenStorage`
take the same URLs:

See [Supported backends](https://github.com/appvia/ipam#supported-backends) for
the support boundary and consent required for unverified endpoints.

| URL | Backend |
| --- | --- |
| `s3://<bucket>/<prefix>?region=..&endpoint=..&path_style=true` | Amazon S3 or an S3-compatible server. All query parameters are optional. |
| `azblob://<account>.blob.core.windows.net/<container>/<prefix>` | Azure Blob Storage with Entra ID credentials from `ARM_*` variables. |
| `azblob://<container>/<prefix>` | Azure Blob through `AZURE_STORAGE_CONNECTION_STRING`. Loopback endpoints (Azurite) only. |
| `file:///absolute/path` | A directory on a local disk. Created if missing. |
| `mem://` | In-memory, for tests. Every `Open` gets an empty store. |

Credentials never go in the URL. A URL with user info, an Azure query (SAS
token), an unknown scheme or query parameter, or a malformed value is
rejected with `ErrInvalidArgument`, and the error text never echoes the URL.

**AWS** uses the AWS SDK default credential chain: environment variables,
shared config and credentials files (`AWS_PROFILE`), web identity, ECS and EC2
instance roles. The region comes from `?region=`, or else from `AWS_REGION` or
the shared config. It's never looked up through instance metadata, and a
missing region is an error.

**Azure** authenticates exactly like the `azurerm` and `azapi` Terraform
providers, through [aztfauth](https://github.com/Azure/entrauth). Set the usual
`ARM_*` variables: `ARM_TENANT_ID`, `ARM_CLIENT_ID`, `ARM_CLIENT_SECRET`,
`ARM_CLIENT_CERTIFICATE_PATH`, `ARM_USE_OIDC` (GitHub Actions and Azure DevOps
token variables are picked up), `ARM_USE_MSI`, `ARM_USE_AKS_WORKLOAD_IDENTITY`,
and `ARM_USE_CLI` (on by default, so a local `az login` works). Shared keys and
SAS tokens aren't supported. The container must already exist; the backend
never creates or deletes it.

```text
export IPAM_BACKEND='s3://acme-ipam/prod?region=eu-west-2'
export IPAM_BACKEND='azblob://acmeipam.blob.core.windows.net/ipam'
```

## Supported backends

This is the support-policy classification for URL-based opening, not an
attestation that an endpoint is reachable, authorised, authentic or enforces
conditional writes. The classification is based on the selected backend and
endpoint host; opting in never changes it. A successful classification or
explicit consent does not prove an endpoint is safe.

| URL selection | Classification |
| --- | --- |
| `s3://<bucket>/<prefix>` with no `endpoint=` override | **Verified**; the AWS SDK resolves its standard S3 endpoint. |
| S3 with an endpoint hostname matching `*.amazonaws.com` or `*.amazonaws.com.cn` | **Verified** by hostname policy. |
| `azblob://<account>.blob.core.windows.net/<container>/<prefix>` | **Verified** account-form Azure Blob. |
| `file://` or `mem://` | **Verified**. |
| S3 with any other endpoint hostname | **Unverified**. |
| `azblob://<container>/<prefix>` | **Unverified** test-only container form for emulators. |

The container-form Azure URL remains test-only: its connection-string and
loopback-endpoint restrictions are unchanged. The account-form URL is the
verified Azure form. Amazon S3 is the reference target and the only verified S3
service; a matching AWS hostname is only a policy classification, not proof of
endpoint authenticity, connectivity, authorization or conditional-write
enforcement. When an S3 endpoint is omitted, normal AWS SDK endpoint resolution
applies; this does not attest to its result.

An unverified URL is refused for ordinary use unless the operator explicitly
accepts the risk with `--allow-unverified-backend` or
`IPAM_ALLOW_UNVERIFIED_BACKEND=true`. An explicitly supplied
`--allow-unverified-backend=false` takes precedence over the environment and
does not grant consent. Library callers can use `ClassifyBackend(rawURL)` to
obtain the classification before opening. If their application has obtained
informed consent, they can pass `WithAllowUnverifiedBackend` in a narrowly
scoped context to either `Open` or `OpenStorage`. Choose one of these opening
forms for the intended URL:

```go
store, err := ipam.OpenStorage(ipam.WithAllowUnverifiedBackend(ctx), rawURL)
if err != nil {
	return err
}
```

```go
client, err := ipam.Open(ipam.WithAllowUnverifiedBackend(ctx), rawURL)
if err != nil {
	return err
}
```

Use the consent context only for the intended open. `Open` and `OpenStorage`
retain the unverified classification after consent. Direct backend constructors
and `New(store, ...)` are caller-managed and do not provide this URL-policy
classification.

Conditional creation must reject an existing object. Conditional replacement
and deletion must reject a version mismatch. If a backend ignores these
conditions, concurrent writers can corrupt pool and reservation documents.
Operators are responsible for evaluating the endpoint before accepting this
risk. Before accepting another service, run the full storage contract suite
against it, including conditional deletion; an emulator run that skips
conditional deletion does not qualify the service for verified support.

Doctor cannot prove conditional deletion because doing so would delete data.
Its existing write probe tests conditional replacement only and can change data
on a non-enforcing backend, so a successful probe is not proof of the full
storage contract.

## CLI

Build it with `make build` (or `go build ./cmd/ipam`). Every command takes two
global flags:

- `--backend URL`: the backend; defaults to `IPAM_BACKEND`.
- `-o, --output json|table`: output format; defaults to `table`.

Commands:

| Command | What it does |
| --- | --- |
| `ipam pool create <id> --cidr CIDR...` | Create a root pool. Repeat `--cidr` for more ranges. |
| `ipam pool create <id> --parent ID --prefix-length N` | Carve the next free `/N` from a parent as a child pool. |
| `ipam pool create <id> --parent ID --cidr CIDR` | Carve an explicit CIDR from a parent. |
| `ipam pool get <id>` | Show a pool. |
| `ipam pool list` | List pools. Pools with an unsupported schema are skipped with a warning on stderr; the command still exits 0. |
| `ipam pool update <id> [--description TEXT] [--label k=v...]` | Change metadata. `--label` replaces the whole label set. |
| `ipam pool update <id> [--strategy S] [--cooldown D --cooldown-mode M \| --no-cooldown]` | Change the allocation policy. |
| `ipam pool delete <id>` | Delete an empty pool, releasing its parent carve-out. |
| `ipam alloc create <pool> --prefix-length N [--id UUID]` | Allocate the next free `/N`. Prints the generated ID. |
| `ipam alloc create <pool> --cidr CIDR [--id UUID]` | Reserve an explicit CIDR. |
| `ipam alloc get <pool> <id>` | Show an allocation. |
| `ipam alloc list <pool>` | List allocations, including child-pool carve-outs. |
| `ipam alloc update <pool> <id> [--description TEXT] [--label k=v...]` | Change metadata. |
| `ipam alloc release <pool> <id>` | Release an allocation. Releasing an absent ID succeeds. |
| `ipam doctor [--expect-write POOL...] [--expect-no-write POOL...]` | Diagnose backend support, access and data protection (see probe risks below). |
| `ipam version` | Print the CLI version. |
| `ipam completion bash\|zsh\|fish\|powershell` | Print a shell completion script. |

`pool create` and `alloc create` also take `--description TEXT` and
`--label key=value` (repeatable).

Caller-supplied pool and allocation metadata has these limits: descriptions
must be valid UTF-8, at most 1024 bytes, with no Unicode control characters
except tab and newline; at most 64 labels are allowed; label keys must be
nonempty, at most 63 ASCII characters, and match
`^[A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9])?$`; label values may contain at most
63 Unicode runes. Invalid metadata returns `ErrInvalidArgument` with reason
`invalid_metadata`, and the CLI exits 2. Existing documents with over-limit
metadata stay readable, but any metadata update must meet these limits. CLI
`pool update --description` re-sends the current labels, so those labels must
also meet the limits.

`pool create` also takes the policy flags:

- `--strategy best-fit|lowest`: the `next` strategy. Defaults to `best-fit`.
- `--cooldown D` with `--cooldown-mode strict|fit-aware`: hold released CIDRs
  back for `D`, a Go duration such as `1h` or `30m`. The two flags go
  together. `D` must be whole seconds, from `1s` to `8760h`.

`pool update` takes the same flags, plus `--no-cooldown` to turn the cooldown
off. Flags you don't pass keep their current value. When you pass both policy
and metadata flags, the policy is written first and the metadata second. If
the metadata write fails, the policy change stays applied; run the same
command again to finish.

Table output for pools has `STRATEGY` and `COOLDOWN` columns. JSON output
always has `"strategy"`, and has `"cooldown": {"mode": ..., "duration": ...}`
only when the pool has a cooldown. `alloc` has the alias `allocation`.
`ipam help <command>` and `--help` show help for any command.

A walk-through against a local directory:

```sh
export IPAM_BACKEND="file://$PWD/ipam-data"

ipam pool create global --cidr 10.0.0.0/8 --description 'all private space'
ipam pool create prod --parent global --prefix-length 16 --label env=prod
ipam alloc create prod --prefix-length 24 --description app
ipam alloc create prod --cidr 10.0.200.0/24
ipam alloc list prod
ipam alloc list global
ipam pool list -o json
```

`ipam alloc list prod` prints something like:

```text
ID                                    CIDR           CREATED_AT                   DESCRIPTION  LABELS
01a18ac9-7e3f-7d23-b9bf-922f047b361e  10.0.0.0/24    2026-10-30T03:10:23.297999Z  app          -
01a18ac9-7e53-76f5-a51b-52c349b78d52  10.0.200.0/24  2026-10-30T03:10:23.317368Z  -            -
```

and `ipam alloc list global` shows the child pool's carve-out:

```text
ID                                          CIDR         CREATED_AT                   DESCRIPTION  LABELS
pool:prod:f645550f4061e0b075ad1aab5ac620b8  10.0.0.0/16  2026-10-30T03:10:23.260011Z  -            env=prod
```

Idempotent creates with a caller-chosen ID, metadata updates and teardown:

```sh
ipam alloc create prod --prefix-length 24 --id 018f22e2-1865-7be8-9f45-35d90607d0f7
ipam alloc create prod --prefix-length 24 --id 018f22e2-1865-7be8-9f45-35d90607d0f7
ipam alloc update prod 018f22e2-1865-7be8-9f45-35d90607d0f7 --label team=web
ipam alloc get prod 018f22e2-1865-7be8-9f45-35d90607d0f7 -o json
ipam pool update prod --description 'production'
ipam pool get prod
```

The second `alloc create` returns the same CIDR as the first and writes
nothing. [Cleaning up](#cleaning-up) shows how to tear the example down.

### Exit codes

| Code | Meaning |
| --- | --- |
| 0 | Success. |
| 1 | Any other error (storage, network, access denied). |
| 2 | Usage errors (unknown command or flag), invalid arguments and CIDRs, and backend setup that fails validation at construction, such as a missing credential, a missing region or a malformed backend URL. |
| 3 | Not found (`ErrNotFound`). |
| 4 | Conflict (`ErrConflict`): overlap, ID reuse, pool not empty, pool exists, contention. |
| 5 | Pool exhausted (`ErrPoolExhausted`). |
| 6 | `ipam doctor` found at least one failed check. |

Credential or permission failures that happen at run time, after the backend
was constructed (for example a wrong secret or an access-denied answer from
the store), are not usage errors: they exit 1 as access denied.

Errors go to stderr as `ipam: <message>`. The message carries the reason, for
example `delete pool prod (pool_not_empty): ipam: conflict`.

### ipam doctor

`ipam doctor` reports support policy and available backend diagnostics. It never
creates or deletes data, but its write probe can change data on a backend that
ignores conditional writes. Classification is not evidence of connectivity,
permission or conditional-write enforcement.

| Check | PASS | WARN | FAIL |
| --- | --- | --- | --- |
| `backend-classification` (first row) | verified support policy | unverified with explicit operator consent | unverified without consent |
| `backend` | `pools/` is listable and a pool document readable | | listing or reading fails |
| `data-protection` | versioning or soft delete is on | state unknown (no permission to read it, Azurite), or a `file://` backend | both are known to be off |
| `hierarchical-namespace` | flat namespace | unknown | Azure hierarchical namespace (Data Lake Gen2) is on |
| `root-overlap` (per pair) | no same-store, same-family usable roots intersect | never | usable root pools have an intersecting canonical CIDR; both affected IDs are reported |
| `root-registry` | usable roots and stored coordination state are consistent | a pending or deleting transition may still be in progress | registry state is absent, invalid or inconsistent with usable roots |
| `write-probe` (per pool) | conditional writes honoured, or write denied | probe skipped: no consent for an unverified backend, or allocation-state document missing or unreadable | the backend ignored a conditional write, or an `--expect-write`/`--expect-no-write` assertion failed |
| `fragmentation` (per pool) | statistics read, index below the WARN threshold | fragmentation index >= 0.5 with capacity >= 4, or statistics unavailable (not found, unsupported schema, read error) | never |

Both table and JSON output start with the textual `backend-classification` row.
Any FAIL makes the overall result `fail` and exits 6; warnings alone yield
`warn` and exit 0. Unverified backends remain unverified even with consent.
The root-overlap and root-registry checks are read-only: they report legacy
overlap and coordination inconsistencies but never create, replace, delete or
repair stored data. They inspect the current snapshot, so an interrupted or
in-progress transition can be reported for operator review rather than repaired
automatically.

Without operator consent for an unverified backend, doctor continues available
read-only backend, protection and fragmentation checks but never attempts a write
probe, even with either permission expectation flag. Each pool in the sorted union
of discovered and expectation-named pools gets a WARN skip row explaining the
missing opt-in; when no pool is available, one global skip row is reported.
The classification remains FAIL. An unverified backend's construction failure
produces a redacted backend FAIL rather than a usable diagnostic handle.

To enable existing probes on an unverified backend, explicitly accept the risk
with `--allow-unverified-backend` or `IPAM_ALLOW_UNVERIFIED_BACKEND=true`.
An explicit false flag overrides the environment. Diagnostic construction alone
does not grant consent for probes or ordinary commands. See
[Supported backends](https://github.com/appvia/ipam#supported-backends).

The enabled write probe sends a pool's own allocation-state bytes back with a
version that can't match. It uses `allocations/<pool>.json` after migration and
the legacy key only for compatibility before migration. A precondition failure
proves you can write and that conditions are enforced; access denied proves
you can't write. If the write succeeds, the backend ignores conditions, which
is a FAIL. Although it sends the same bytes it read, it can overwrite
concurrent changes on a non-enforcing backend.

`--expect-write POOL` and `--expect-no-write POOL` (both repeatable) turn a
pool's probe into an assertion. Run doctor as each identity to prove its
access. Against the local walk-through backend, where you can write
everything:

```sh
ipam doctor --expect-write prod
```

This exits 0 with `RESULT: warn`, because a `file://` backend has no
versioning. Run as an environment's deploy identity against cloud storage, the
assertion that matters is that it can write its own pool and nothing else:

```text
ipam doctor --expect-write prod --expect-no-write global
```

The same command run with the platform identity's full access FAILs on
`global` (`write allowed, but --expect-no-write was given`) and exits 6.

The `fragmentation` check only reads. It's described in
[Monitoring](#monitoring). A fragmentation WARN makes the overall result
`warn`, which still exits 0. Free-space metrics ignore cooling ranges;
strict cooldown can refuse a request even when allocatable > 0. The active
cooling range count is reported separately.

**Limit:** doctor cannot prove conditional deletion or detect a backend that
ignores conditional DELETE, because probing that would delete data. Its existing
probe only tests conditional replacement, not the full storage contract.

## Upgrading

### Allocations storage migration

The bridge release moves allocation state from the legacy
`reservations/<pool-id>.json` documents to version-3
`allocations/<pool-id>.json` documents. Deploy the matching library, CLI and
Terraform provider together. Independent or lazy provider upgrades are not a
safe migration strategy.

1. Deploy the bridge release everywhere and verify existing workloads remain
   on the legacy key. Give the migration identity the conditional create and
   conditional delete permissions required for both allocation-state prefixes.
2. Stop every workload that can contain a client from before the bridge
   release. No storage marker can prove process quiescence; the flag below is
   the operator acknowledgement that it has happened.
3. Run `ipam migrate allocations --confirm-no-legacy-writers`. The command is
   idempotent. Inspect `migrated`, `unchanged`, `conflicted` and `unresolved`
   in its JSON or table report, and rerun it after resolving a listed conflict.
4. Resume workloads only with the coordinated provider release. A migrated
   pool no longer has a readable legacy object, and bridge clients write to
   its allocations object.

The command creates the complete v3 object before conditionally deleting the
exact legacy version it read. A differing target, invalid document, stale
condition or uncertain result is a conflict or unresolved state; the command
does not choose a winner or overwrite either object. Ordinary reads and writes
also fail closed while both keys exist and perform no mutation.

Rollback is a coordinated operation, not a flag on the migration command.
Stop every writer first, then restore the previous store state from verified
object versions or backup and start only the previous matching release. Never
rollback one workload at a time or run old clients while both key forms exist.

### Policy format upgrade

Upgrade every client that reads the bucket (library users, the CLI, the
Terraform provider) before you create a pool with a strategy other than
`lowest` or with a cooldown, and before you switch an existing pool to one
with `pool update` (or `UpdatePoolPolicy`): setting `--strategy best-fit` or a
cooldown rewrites that pool's document as v2 on the same write. Until then,
create and keep pools on `--strategy lowest` with no cooldown: their documents
stay v1, and older clients keep working with them.

This matters because the default `best-fit` strategy writes a v2 pool
document, and older clients refuse v2:

- v0.2.0 `ipam pool list` fails on a bucket that holds a v2 pool. New clients
  skip such a pool and warn instead (see [CLI](#cli)).
- A v0.2.0 client that deletes a child of a v2 parent leaks the child's
  carve-out in the parent. The space stays reserved and nothing overlaps.
  Reclaim it with a new client:

  ```text
  ipam alloc release <parent> pool:<child>:<incarnation>
  ```

  Read [Recovering a leaked allocation](#recovering-a-leaked-allocation) first.

## Allocation strategy and fragmentation

Fragmentation is free space broken into pieces too small for the requests you
make. A pool can have plenty of free addresses in total and still fail a
`/24` request because no single aligned `/24` is free.

`lowest` puts each allocation at the lowest free address that fits. It's
predictable, but releases leave holes that later requests of other sizes
split up. `best-fit` puts each allocation in the smallest free block that
fits (lowest address on a tie), which keeps large blocks whole for large
requests. In the committed simulation test
(`TestSimulationBestFitNotWorseThanLowest`, 16 mixed-size churn scenarios)
`lowest` had 20 failed requests caused by fragmentation and `best-fit` had 6,
and at the end `best-fit` left room for 21568 `/24`s against 21441 for
`lowest`. Those are totals over the scenarios. They don't promise that
`best-fit` wins on every workload.

Either strategy works best when you shape the requests:

- Segregate sizes into child pools. For example, carve a `/20` child pool
  that only ever hands out `/28`s.
- Standardise request sizes, so freed space fits the next request.
- Put explicit reservations for legacy space at the edges of a range, not in
  the middle.
- Prefer one large CIDR per pool over many small ones.
- For IPv6, use uniform `/64` or `/56` sizes.

Change the strategy of an existing pool with
`ipam pool update <id> --strategy best-fit`. Only later allocations are
affected.

### Cooldown

A cooldown holds a released CIDR back for a while, so that a stale reference
(a DNS record, a firewall rule) doesn't hit a new owner straight away. There
are two modes:

- `strict` never hands out space that's still cooling for `next` requests.
  That guarantee means a `next` allocation can be refused while the pool has
  free space.
  The refusal is `ErrPoolExhausted` (exit 5) with reason `cooldown`, and the
  message names the time when cooling space becomes usable.
- `fit-aware` avoids cooling space only when an equally tight free block
  exists. It costs nothing in fragmentation, but the delay is weak: when the
  only good fit is cooling, it's reused.

Explicit CIDR requests bypass cooldown in both modes, including `strict`.
They still require containment in the pool and no overlap with live
allocations; they can intentionally reserve a range that is still cooling.

A strict refusal from the CLI:

```sh
ipam pool create edge --cidr 10.9.0.0/24 --cooldown 1h --cooldown-mode strict
ipam alloc create edge --prefix-length 24 --id 018f22e2-1865-7be8-9f45-35d90607d0f7
ipam alloc release edge 018f22e2-1865-7be8-9f45-35d90607d0f7
ipam alloc create edge --prefix-length 24
```

The last command exits 5:

```text
ipam: allocate pool edge allocation 01a18ed5-9aeb-7d6d-ba04-b409d54946f3 (cooldown): only cooling space fits until 2026-10-30T23:02:06Z: ipam: pool exhausted
```

Switching to `fit-aware` lets the same request reuse the cooling `/24`:

```sh
ipam pool update edge --cooldown 24h --cooldown-mode fit-aware
ipam alloc create edge --prefix-length 24
```

Pick a duration that covers how long stale references to an address live in
your environment, such as DNS TTLs and the time to clean up rules that point
at it. Durations are whole seconds, at most `8760h` (one year). Keep them
short where you can, for two reasons:

- Every release adds a record to the pool's allocation-state document, and the
  record stays until its cooldown ends. A long cooldown on a busy pool makes
  that document bigger, and every write to the pool rewrites it.
- Release and expiry times come from the clock of the client that writes the
  document. Clock skew between clients shifts when cooling space becomes
  usable, and the release record's expiry is computed before the release is
  written, so a slow write uses up part of the cooldown.

`ipam pool update <id> --no-cooldown` turns the cooldown off and drops every
release record.

`UpdatePoolPolicy` (and so `pool update` with policy flags) makes up to two
writes, the strategy in the pool document and then the cooldown in the
allocation-state document. They aren't atomic. If the second fails, the error says
so and the pool keeps the new strategy with the old cooldown; repeating the
same update completes it.

### Monitoring

`ipam doctor` reports a `fragmentation` row per pool, for example:

```text
fragmentation           net     PASS    util 0.0%, free 65536 of 65536, largest /16, blocks /16:1
```

The detail lists utilisation, free addresses, the largest free block and the
free blocks by prefix length. When the pool has allocations, it adds the
pool's most requested prefix length, how many of those are allocatable
against how many would fit if the free space were packed (capacity), and the
fragmentation index. With `-o json` the same numbers are in `stats`:
`utilization`, `total`, `free`, `allocatable`, `capacity`,
`fragmentation_index`, `largest_free`, `free_blocks`, `reference_length`,
`strategy` and `cooldown`. `fragmentation_index` is rounded to two decimals;
the row's `status` is computed from the exact value, so use `status` rather
than re-applying the 0.5 threshold to the rounded index.

Free space, allocatable, capacity and the fragmentation index ignore cooling
ranges: they measure fragmentation, not immediate availability under cooldown.
Strict cooldown may refuse a request even when allocatable > 0. The detail
appends `cooling N` when N > 0, counting active cooling ranges separately.

The check WARNs when the fragmentation index is 0.5 or more and the capacity
is at least 4, or when the statistics can't be read. It never FAILs, and a
WARN-only run exits 0, so alert on the `warn` result rather than the exit
code.

## Library usage

```go
package main

import (
	"context"
	"fmt"
	"log"
	"net/netip"
	"time"

	"github.com/appvia/ipam"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	// Use your backend URL here, for example s3://acme-ipam/prod?region=eu-west-2.
	client, err := ipam.Open(ctx, "mem://", ipam.WithMaxAttempts(0))
	if err != nil {
		log.Fatal(err)
	}

	if _, err := client.CreatePool(ctx, ipam.PoolSpec{
		ID:    "prod",
		CIDRs: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/16")},
	}); err != nil {
		log.Fatal(err)
	}

	a, err := client.Allocate(ctx, "prod", ipam.AllocationSpec{PrefixLength: 24, Description: "app"})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(a.CIDR)
}
```

This prints `10.0.0.0/24`.

Runnable versions of this and more live in [example_test.go](example_test.go)
(`ExampleOpen`, `ExampleClient_Allocate`, `ExampleClient_CreatePool_child`,
`ExampleClient_Release`, `ExampleWithMaxAttempts`); `go test -run Example .`
runs them.

The client API:

- `ipam.Open(ctx, url, opts...)` and `ipam.OpenStorage(ctx, url)` build a
  backend from a URL. `ipam.New(store, opts...)` wraps a backend you built
  yourself.
- Pools: `CreatePool`, `GetPool`, `ListPools`, `UpdatePoolMetadata`,
  `UpdatePoolPolicy`, `PoolStats`, `DeletePool`. `ListPools` skips pools with
  an unsupported schema: it returns the readable pools together with an
  `*ipam.UnsupportedPoolsError` that names the skipped ones.
- Allocations: `Allocate`, `GetAllocation`, `ListAllocations`,
  `UpdateAllocationMetadata`, `Release`.
- `ipam.NewAllocationID()` returns a fresh UUIDv7, for callers that want to
  record the ID before they call `Allocate`.
- Options: `WithMaxAttempts`, `WithBackoff`, `WithClock`, `WithRand`,
  `WithSleeper`, `WithIDGenerator`.

Errors wrap the sentinels `ErrNotFound`, `ErrConflict`, `ErrPoolExhausted`,
`ErrInvalidCIDR`, `ErrInvalidArgument` and `ErrUnsupportedSchema`; test them
with `errors.Is`. Most come as an `*ipam.OpError` whose `Reason` names the
cause: `pool_exists`, `pool_incomplete`, `pool_create_raced`,
`pool_not_empty`, `pool_in_use`, `id_reused`, `overlap`,
`incarnation_mismatch` or `contention`.

### Storage backends

Each backend has a typed constructor, for callers that don't want URLs:

- `s3.New(ctx, s3.Config{Bucket, Prefix, Region, Endpoint, UsePathStyle})`
  from `github.com/appvia/ipam/storage/s3`. Makes no network calls.
- `azblob.New(ctx, azblob.Config{AccountURL, Container, Prefix, Credential})`
  from `github.com/appvia/ipam/storage/azblob`. Build the credential with
  `azblob.AuthConfigFromEnv()` (the `ARM_*` variables), optionally
  `.Merge(override)`, then `.Credential(logger)`. Makes no network calls;
  tokens are fetched on first use.
- `local.New(dir)` from `github.com/appvia/ipam/storage/local`. Uses a lock
  file and atomic renames; the directory must be on a local disk, not a
  network file system. Symbolic links inside the directory are not supported:
  don't create them. Links that lead outside the directory are refused, and
  any other link is skipped by `List`.
- `memory.New()` from `github.com/appvia/ipam/storage/memory`, for tests.

All of them implement `storage.Storage` (`Get`, `CreateIfAbsent`,
`PutIfMatch`, `DeleteIfMatch`, `List`). `storagetest.Run` is the contract
suite a new backend must pass.

`storage.WithAccessPropagationRetry(ctx)` marks a context so that the S3 and
Azure backends retry access-denied responses for a while, to ride out a role
assignment that hasn't propagated yet. Use it for writes right after granting
access; never use it for reads, which should fail fast.

## Concurrency model

Every write is conditional. A new document is written only if absent
(`If-None-Match: *`); an update or delete is sent with the ETag that was read
(`If-Match`). When another writer got there first, the client re-reads and
tries again with full-jitter exponential backoff (10ms base, 250ms cap by
default, `WithBackoff` to change it). Locks and leases aren't used. A
`storage.ErrUnknownOutcome` (a timeout or reset after the request may have
been applied) is treated like a conflict: the client re-reads, and the
idempotent allocation ID turns a write that did land into a success.

By default the client tries 8 times and then returns `ErrConflict` with
reason `contention`. `WithMaxAttempts(0)` retries until the context ends.

> **Warning: long-lived callers must use `WithMaxAttempts(0)` with a context
> deadline.** Two callers creating the same pool with the same spec at the same
> time converge (the loser returns the winner's pool) only if the winner
> finishes within the loser's retry budget. With the default 8 attempts a slow
> backend can make the loser return a temporary `pool_incomplete` conflict;
> retrying succeeds. The Terraform provider, and any service that must not fail
> on contention, should pass `WithMaxAttempts(0)` and bound the call with
> `context.WithTimeout`.

All allocations of a pool live in one document, so every writer to a pool
contends on one ETag, and every conflict costs a re-read and a backoff. If a
pool is hot (many pipelines allocating at once), split
it into child pools, for example one per region or environment, so writers
spread across documents. Within one process the client also serialises writes
to the same pool, which removes self-contention.

Child-pool creation writes three documents in order: the carve-out in the
parent's authoritative allocation state, the child's allocation-state
document, then the child's pool document. On a returned creation failure, the
library attempts to release
that call's carve-out with a context detached from caller cancellation and
bounded to **five seconds**. It releases only when neither child document of
that incarnation remains. The original error remains identifiable with
`errors.Is`; unexpected cleanup errors are joined to it. This is not
crash-proof creation: process death can prevent compensation. A carve-out left
before child publication, with no child documents, still needs manual recovery.

If child documents remain, `CreatePool` for that ID returns `ErrConflict` with
reason `pool_incomplete`, and `DeletePool` clears removable document residue.
Child deletion now removes the empty allocation-state document first, releases
the parent's carve-out, then conditionally deletes the child pool document. That final
document retains the parent reference until release is confirmed. After a
release or final-delete failure, retry `DeletePool` with a fresh context and
client; no client-local recovery state is required. While only the pool
document remains, `GetPool` returns `ErrNotFound` and `CreatePool` reports
`pool_incomplete`.

The private deletion path validates the child ID, incarnation, parent
association and CIDR, and rechecks that no allocation-state document of that
incarnation exists on each parent CAS attempt. Only this path permits release while the
retained pool document exists. Public `Release` is unchanged: either matching
child document blocks release with `pool_in_use`. A retry does not remove a
replacement incarnation or extend cooldown for an already released carve-out.
Recovery uses the existing documents, keys and schemas, without lifecycle
markers or orphan scans. Residue keeps space reserved rather than overlapping.

## Access model

Two kinds of identity use the store:

- The **platform identity** owns the pool hierarchy. It writes and deletes
  `pools/*` and `allocations/*`, and lists the bucket.
- Each **environment's deploy identity** allocates. It reads `pools/*` and
  `allocations/*`, and may only overwrite the allocation state for its own
  environment's pools. It never deletes: releasing an allocation is an
  overwrite. An environment with no pools of its own is read-only.

Required permissions:

| Role | Needs |
| --- | --- |
| Platform | read, write and delete on `pools/*` and `allocations/*`; migration access on the legacy prefix; list the bucket or container |
| Environment | read on all document prefixes; overwrite (no delete) its own `allocations/*` and legacy compatibility documents; unconditional `s3:ListBucket` on AWS |
| Reader | read on all document prefixes; list |

During the bridge compatibility window, these policies include the
corresponding `reservations/*` paths described in
[Allocations storage migration](#allocations-storage-migration). They are
required for the bridge to distinguish a migrated store from incomplete
cutover, and remain until a coordinated allocation-only provider release.

On S3 the environment identity needs `s3:ListBucket` without a prefix
condition. S3 answers a request for a missing key with 404 only to callers
that can list the bucket, and with 403 otherwise; the client relies on 404 to
tell a deleted pool from a denied one. `s3:GetBucketVersioning` lets
`ipam doctor` confirm versioning.

### AWS IAM policy for an environment

This is the policy `terraform-aws-ipam` attaches to an environment's roles,
for bucket `acme-ipam` and pools `uks-prod` and `ukw-prod`. Add
`kms:Decrypt` and `kms:GenerateDataKey` on the key if the bucket uses SSE-KMS.

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Sid": "ReadDocuments",
      "Effect": "Allow",
      "Action": ["s3:GetObject"],
      "Resource": [
        "arn:aws:s3:::acme-ipam/pools/*",
        "arn:aws:s3:::acme-ipam/reservations/*",
        "arn:aws:s3:::acme-ipam/allocations/*"
      ]
    },
    {
      "Sid": "WriteOwnAllocationState",
      "Effect": "Allow",
      "Action": ["s3:PutObject"],
      "Resource": [
        "arn:aws:s3:::acme-ipam/reservations/uks-prod.json",
        "arn:aws:s3:::acme-ipam/reservations/ukw-prod.json",
        "arn:aws:s3:::acme-ipam/allocations/uks-prod.json",
        "arn:aws:s3:::acme-ipam/allocations/ukw-prod.json"
      ]
    },
    {
      "Sid": "BucketRead",
      "Effect": "Allow",
      "Action": ["s3:ListBucket", "s3:GetBucketVersioning"],
      "Resource": ["arn:aws:s3:::acme-ipam"]
    }
  ]
}
```

The bridge-era platform policy grants `s3:GetObject`, `s3:PutObject` and
`s3:DeleteObject` on `pools/*`, `allocations/*` and the legacy
`reservations/*` migration path, plus the same `BucketRead` statement.

### Azure role assignment for an environment

Environment identities get two assignments at container scope. One is
`Storage Blob Data Reader`. The other carries a version 2.0 condition that
allows `blobs/write` only on the environment's own allocation-state
documents.
`terraform-azurerm-ipam` offers two ways to grant it, chosen by
`environment_role`:

- `builtin` (the default): the built-in `Storage Blob Data Contributor` role.
  The condition below is extended with clauses that deny `blobs/delete`,
  `blobs/add/action` and `blobs/move/action`. That role also includes
  management-plane actions such as deleting or modifying the container, which
  conditions can't restrict. The module puts a `CanNotDelete` lock on the
  storage account, which blocks container deletion through ARM, and soft delete
  covers the rest.
- `custom`: a data-actions-only custom role holding just
  `Microsoft.Storage/storageAccounts/blobServices/containers/blobs/read` and
  `.../blobs/write` (no delete, no add, no management-plane actions).

This is the condition the module renders in `custom` mode for an environment
that owns `uks-prod` and `ukw-prod`:

```text
(
 (
  !(ActionMatches{'Microsoft.Storage/storageAccounts/blobServices/containers/blobs/write'})
 )
 OR
 (
  @Resource[Microsoft.Storage/storageAccounts/blobServices/containers/blobs:path] StringEquals 'allocations/uks-prod.json'
  OR
  @Resource[Microsoft.Storage/storageAccounts/blobServices/containers/blobs:path] StringEquals 'allocations/ukw-prod.json'
  OR
  @Resource[Microsoft.Storage/storageAccounts/blobServices/containers/blobs:path] StringEquals 'reservations/uks-prod.json'
  OR
  @Resource[Microsoft.Storage/storageAccounts/blobServices/containers/blobs:path] StringEquals 'reservations/ukw-prod.json'
 )
)
```

Don't give environment identities the built-in `Contributor` role. It
includes management-plane actions such as deleting the container. The
platform identity gets `Storage Blob Data Contributor` at container scope
without a condition.

The storage account must **not** have hierarchical namespace (Data Lake Gen2)
enabled. A rename there can move a blob past the path conditions above.
`ipam doctor` fails on such an account.

### Recovery

Turn on bucket versioning (S3) or blob versioning plus blob and container soft
delete (Azure). The documents are the only record of what's allocated; with
versioning, an overwritten or deleted document can be restored. Both
Terraform modules enable this by default, and `ipam doctor` reports it.

## Recovering a leaked allocation

An allocation can leak if a caller crashes after the write lands but before it
records the ID, for example Terraform killed between the write and saving
state. Find it, then either adopt it or release it:

```sh
ipam alloc list prod
```

Adopt it into Terraform state with the pool and ID:

```text
terraform import ipam_allocation.app prod/018f22e2-1865-7be8-9f45-35d90607d0f7
```

or release it:

```sh
ipam alloc release prod 018f22e2-1865-7be8-9f45-35d90607d0f7
```

A child-pool carve-out `pool:<child>:<incarnation>` can still leak if creation
stops before publication, or from an older interrupted deletion. If the child
pool document retains its parent reference, retry `DeletePool` to finish
deletion first. Without a surviving parent reference, recovery remains manual:
`DeletePool` never scans parents or reclaims unknown old orphans, and returns
`ErrNotFound` if both child documents are absent. A later create does not adopt
the old incarnation or reclaim its carve-out. It's safe to leave that space
reserved. To reclaim it, release it by its full ID with
`ipam alloc release <parent> pool:<child>:<incarnation>`.
The release is refused with `pool_in_use` while that child incarnation still
has a pool or allocation-state document.

> **Warning: releasing a `pool:<child>:<incarnation>` carve-out is unsafe while
> a `CreatePool` for that child may still be running anywhere.** A creator that
> has committed the carve-out but not yet written the child's allocation-state
> document can't be detected. It would publish the child pool on the released
> space, which the parent can then hand out again, giving overlapping
> networks. Release a leaked carve-out only once you're sure no create for that
> child is in flight.

## Testing and verification status

Install the exact development and CI toolchain with `mise install --locked`
from the repository root. `mise.toml` is the only tool-version source;
`mise.lock` records verified downloads for Linux, macOS (Intel and Apple
Silicon), and Windows. The npm Azurite tool also needs its committed dependency
graph under `.mise/locks/`; MinIO is built from its exact Go module version
through mise's checksum-verifying Go backend. Emulator launchers use these
installed binaries and never download tools themselves.

After changing a tool pin, run
`mise lock --platform linux-x64,macos-arm64,macos-x64,windows-x64`, then
`mise install --locked`, and commit the manifest, lockfile, and any updated
`.mise/locks/` files together. Keep `go.mod`'s language version aligned with
the Go pin; CI disables automatic Go toolchain downloads. The
`TestConstitutionCIII4Toolchain` regression check enforces the locked toolchain
and mise-only installation in test and release CI.

`make test` runs the unit suite with the race detector. `make lint` runs
golangci-lint. The backends also have integration tests against emulators
(Azurite and an S3-compatible server; see `scripts/emulators`). They're behind
the `integration` build tag (`make test-integration`) and skip themselves
unless their `IPAM_TEST_*` variables are set; each integration test file lists
the ones it reads.

> **Warning: conditional DELETE on real S3 is unproven by the test suite.** The
> emulators don't reliably enforce `If-Match` on `DeleteObject`, so the S3
> integration tests skip that case there
> (`IPAM_TEST_S3_SKIP_CONDITIONAL_DELETE=1`). It's exercised only against real
> AWS with `IPAM_TEST_S3_BUCKET` set. `ipam doctor` can't check it either.

> **Warning: real-cloud access control and Azure credentials are unverified.**
> The IAM policy and Azure role assignments in [Access model](#access-model)
> were tested only under MinIO's IAM engine and as rendered text (the Terraform
> modules' plan-mode `terraform test` runs). Enforcement by real AWS IAM and by
> real Azure RBAC and ABAC conditions hasn't been tested. Neither has the Azure
> credential path (aztfauth with `ARM_*`) against a real storage account,
> because Azurite uses a connection string. Grant enforcement is checked only
> by applying the module and running `ipam doctor --expect-write <own pool>
> --expect-no-write <other pool>` as each identity. The provider repository's
> `scripts/e2e.sh` real-cloud legs (`IPAM_TEST_S3_BUCKET` or
> `AZURE_STORAGE_ACCOUNT_URL`) use the caller's own credentials. They prove
> the real credential path and real conditional PUTs, not the module grants.
> Conditional DELETE on real S3 is covered by the integration run above.

## Cleaning up

A pool can only be deleted once it's empty, and a parent only once its child
pools are gone. To tear down the walk-through above:

```sh
for id in $(ipam alloc list prod -o json | jq -r '.[].id'); do
  ipam alloc release prod "$id"
done
ipam pool delete prod
ipam pool delete global
```

## License

Apache 2.0. See [LICENSE](LICENSE).
