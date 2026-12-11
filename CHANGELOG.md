# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

### Changed

- **Breaking change:** allocation requests with host bits or an omitted
  allocation mode now fail instead of being silently normalized or interpreted
  as a whole-address-space request. Resubmit host-bit ranges as their canonical
  network, for example `192.0.2.1/24` as `192.0.2.0/24`, and select an explicit
  mode for every allocation request, such as `--prefix-length 24` or
  `--cidr 198.51.100.0/24`. Deliberately request a whole address family with
  the explicit canonical range `0.0.0.0/0` or `::/0`. Before deploying this
  release, audit callers and the dependent Terraform provider; both library
  and CLI behavior are breaking, and the provider-compatible release must be
  coordinated with library and CLI upgrades so migrated callers and the
  provider do not disagree about accepted allocation inputs.

- Allocation state is migrating from `reservations/<pool-id>.json` to
  version-3 `allocations/<pool-id>.json` through the explicit, idempotent
  `ipam migrate allocations --confirm-no-legacy-writers` command. The bridge
  release reads either form, writes the authoritative form, and refuses a pool
  while both keys exist. Deploy the matching library, CLI and Terraform
  provider together; independent or lazy provider upgrades are unsafe. The
  release order is: deploy the bridge release everywhere, stop every
  pre-bridge writer, run and verify the migration report, then deploy the
  coordinated provider release and resume workloads. The bridge-era policies
  retain legacy-read access until a later allocation-only provider release.
  Stop all writers and restore verified object versions before any rollback;
  never run old clients against a migrated store or while both keys exist.

- **Breaking change:** URL-based opening now refuses unverified custom endpoints
  by default. Restore access with `--allow-unverified-backend`,
  `IPAM_ALLOW_UNVERIFIED_BACKEND=true`, or library consent through
  `WithAllowUnverifiedBackend` for `Open`/`OpenStorage`. These opt-ins express
  consent only; they do not make an endpoint safe or verified. See
  [Supported backends](https://github.com/appvia/ipam#supported-backends).
- Caller-supplied pool and allocation metadata now has limits: descriptions
  must be valid UTF-8, at most 1024 bytes, with no Unicode control characters
  except tab and newline; at most 64 labels are allowed; label keys must be
  nonempty, at most 63 ASCII characters, and match
  `^[A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9])?$`; label values may contain at most
  63 Unicode runes. Invalid metadata returns `ErrInvalidArgument` with reason
  `invalid_metadata`; the CLI exits 2.
- Existing documents with over-limit metadata stay readable, but any metadata
  update must meet these limits. CLI `pool update --description` re-sends the
  current labels, so those labels must also meet the limits.

## [0.3.0] - 2026-10-31

### Added

- Per-pool allocation strategy: `best-fit` (smallest free block that fits) or
  `lowest` (lowest free address). CLI: `--strategy` on `pool create` and
  `pool update`.
- Per-pool cooldown for released CIDRs, in `strict` or `fit-aware` mode, up to
  `8760h` in whole seconds. A strict refusal is `ErrPoolExhausted` with reason
  `cooldown` and names the time cooling space becomes usable. CLI:
  `--cooldown` with `--cooldown-mode`, and `--no-cooldown` on `pool update`.
- `Client.UpdatePoolPolicy` and `Client.PoolStats`.
- `ipam doctor` reports a read-only `fragmentation` check per pool, with
  statistics in the JSON output. It WARNs when the fragmentation index is at
  least 0.5 and the capacity at least 4, and never FAILs.
- Pool output has `STRATEGY` and `COOLDOWN` columns; JSON always has
  `strategy` and has `cooldown` only when one is set.
- README sections on upgrading and on allocation strategy and fragmentation.

### Changed

- New pools default to `best-fit`, which writes a v2 pool document. A cooldown
  or release records make the reservations document v2. Pools with `lowest` and
  no cooldown, including all existing pools, keep their v1 documents.
- Upgrade every client (library, CLI, Terraform provider) before creating a
  pool with a non-`lowest` strategy or a cooldown: older clients refuse v2
  documents.
- `ListPools` skips pools with an unsupported schema and returns the readable
  pools together with an `*UnsupportedPoolsError`. `ipam pool list` prints a
  warning on stderr and exits 0.
- `ipam doctor`'s overall result can now be WARN because of fragmentation; it
  still exits 0.

## [0.2.0] - 2026-10-30

### Changed

- The release workflow publishes the GitHub release when a `v*` tag is pushed,
  instead of creating a draft.
- Update all dependencies to their latest versions.
- Require Go 1.27.3.

## [0.1.0] - 2026-10-30

### Added

- Client library: pools, child pools carved from a parent, next-free and
  explicit CIDR allocations, idempotent allocation by UUIDv7 ID, metadata
  updates, release and delete, all through conditional (ETag) writes.
- Storage backends: Amazon S3 (`storage/s3`), Azure Blob Storage with
  `ARM_*` authentication through aztfauth (`storage/azblob`), local directory
  (`storage/local`) and in-memory (`storage/memory`), plus the
  `storagetest` contract suite.
- `ipam.Open` and `ipam.OpenStorage` to build a backend from a URL.
- `ipam` CLI with `pool`, `alloc`, `doctor` and `version` commands.
- README covering concepts, document formats, access model, CLI, recovery and
  the concurrency model; runnable examples in `example_test.go`.
- `ipam doctor` reports Azure blob versioning as unknown, not off, when no
  reservations document carries a version id, because documents written before
  versioning was enabled have none until they are overwritten.
- `Client.Close` releases the directory handle a local store holds open, and the
  CLI closes what it opens. Windows cannot delete a directory that is still open.
- Windows support: `file:///C:/dir` URLs name a Windows drive path, and the
  test suite runs on Linux, macOS and Windows in CI.
- Release workflow: a `v*` tag builds the CLI with goreleaser and creates a
  draft GitHub release.
- `scripts/license-headers.sh` and the `license-headers` make targets add and
  check the Apache-2.0 header on non-Go files.

[Unreleased]: https://github.com/appvia/ipam/compare/v0.3.0...HEAD
[0.3.0]: https://github.com/appvia/ipam/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/appvia/ipam/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/appvia/ipam/releases/tag/v0.1.0
