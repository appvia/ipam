# Command-line interface

## Purpose

The `ipam` command-line interface exposes pool, named-range, allocation, policy, migration and version operations to operators and automation without writing a Go program. It selects a storage backend from a flag or environment variable, prints records as a table or JSON, and maps failures to stable exit statuses. It refuses an unverified backend unless the operator consents. The `doctor` command diagnoses a backend's support classification, reachability, data protection, namespace compatibility, root-pool overlap, per-pool write access and fragmentation without changing stored data.

| Exit status | Meaning |
| --- | --- |
| `0` | success |
| `1` | any other failure, including an unsupported schema and an interrupted operation |
| `2` | usage error or invalid input |
| `3` | not found |
| `4` | conflict, including retry contention |
| `5` | pool exhausted, including strict cooldown |
| `6` | a failed `doctor` check |

## Requirements

### Requirement: Backend selection [CLI-R001]

The CLI SHALL take the backend for every pool and allocation command from a nonempty `--backend` flag, falling back to `IPAM_BACKEND`, and SHALL reject a missing, unsupported or invalid selection with status `2` without echoing credentials.

#### Scenario: Flag takes precedence over the environment [CLI-R001.S1]

- **GIVEN** a command that accesses pool or allocation data
- **WHEN** the operator selects a backend
- **THEN** a nonempty `--backend` value takes precedence over `IPAM_BACKEND`, and otherwise `IPAM_BACKEND` supplies the backend
- **AND** the selection is subject to the unverified-backend consent gate defined in `CLI-R022.S1`

#### Scenario: Missing or unsupported backend [CLI-R001.S2]

- **GIVEN** a command that needs a backend
- **WHEN** neither a nonempty `--backend` nor `IPAM_BACKEND` is available, or the backend scheme is unsupported
- **THEN** the command exits with status `2`, and the missing-backend diagnostic mentions `IPAM_BACKEND`

#### Scenario: Credentials in an invalid backend URL are never echoed [CLI-R001.S3]

- **GIVEN** an invalid backend URL containing credentials or credential-bearing query parameters
- **WHEN** the operator supplies it through either `--backend` or `IPAM_BACKEND` to a pool or allocation command
- **THEN** the command exits with status `2` and emits a diagnostic
- **AND** the embedded credentials do not appear on stdout or stderr

### Requirement: Pool commands [CLI-R002]

The CLI SHALL provide `pool create`, `pool get`, `pool list`, `pool update` and `pool delete` commands that perform the corresponding library operation and display the resulting records.

#### Scenario: Create a root pool [CLI-R002.S1]

- **GIVEN** a valid backend and an unused pool ID
- **WHEN** the operator runs `pool create <id>` with one or more repeatable `--cidr` flags and optional `--description` and `--label key=value` flags
- **THEN** the command creates a root pool and displays its CIDRs and metadata

#### Scenario: Create a child pool [CLI-R002.S2]

- **GIVEN** an existing parent pool with suitable free space
- **WHEN** the operator runs `pool create <id> --parent <pool>` with either `--prefix-length N` or one explicit `--cidr`
- **THEN** the command displays the created child's CIDR
- **AND** JSON output contains a `parent` object with `pool_id` and `allocation_id`

#### Scenario: Get and list pools [CLI-R002.S3]

- **GIVEN** existing pools
- **WHEN** the operator runs `pool get <id>` or `pool list`
- **THEN** the command displays the selected pool or the available pool collection, respectively

#### Scenario: Update a pool description [CLI-R002.S4]

- **GIVEN** a pool with labels
- **WHEN** the operator runs `pool update <id> --description <text>` without a label flag
- **THEN** the command displays the updated description and preserves the existing labels

#### Scenario: Delete an empty pool [CLI-R002.S5]

- **GIVEN** an empty pool that the library allows to be deleted
- **WHEN** the operator runs `pool delete <id>`
- **THEN** the command succeeds and the pool no longer appears in `pool list`
- **AND** JSON acknowledgement output has the keys `id` and `deleted`

#### Scenario: List skips pools with unsupported schemas [CLI-R002.S6]

- **GIVEN** a backend containing readable pools and pools with unsupported schemas
- **WHEN** the operator runs `pool list` in JSON or table mode
- **THEN** the command displays the pools `ListPools` returns as defined in `POOLS-R009.S5` and exits with status `0`
- **AND** stderr carries a warning identifying the skipped pool IDs and advising an upgrade

### Requirement: Pool and allocation create argument shapes [CLI-R003]

The CLI SHALL reject, with status `2`, any `pool create` or `alloc create` invocation whose combination of `--cidr`, `--parent` and `--prefix-length` does not select exactly one supported request shape or whose CIDR cannot be parsed.

#### Scenario: Invalid pool-create shapes [CLI-R003.S1]

- **GIVEN** a `pool create` invocation
- **WHEN** a root pool has no CIDR or is given `--prefix-length`, or a child request combines a prefix length with a CIDR or supplies multiple CIDRs
- **THEN** the CLI rejects the invocation with status `2`

#### Scenario: Child pool without a size or CIDR [CLI-R003.S2]

- **GIVEN** a child-pool creation request with `--parent`
- **WHEN** neither `--prefix-length` nor `--cidr` is supplied
- **THEN** the CLI rejects the invocation with status `2`

#### Scenario: Unparsable pool CIDR [CLI-R003.S3]

- **GIVEN** a root-pool creation request, or a child-pool creation request with one `--cidr`
- **WHEN** the supplied CIDR cannot be parsed
- **THEN** the CLI exits with status `2` and an `invalid --cidr` diagnostic before accessing the backend

#### Scenario: Invalid allocation-create shapes [CLI-R003.S4]

- **GIVEN** an `alloc create` invocation
- **WHEN** both or neither of `--prefix-length` and `--cidr` are supplied, or the CIDR cannot be parsed
- **THEN** the CLI rejects the invocation with status `2`
- **AND** when neither is supplied, the diagnostic identifies the missing allocation mode and no allocation is created

### Requirement: Pool policy flags [CLI-R004]

The CLI SHALL let operators set a pool's strategy with `--strategy best-fit|lowest` and its cooldown with paired `--cooldown D --cooldown-mode strict|fit-aware` on create and update, and remove it with update-only `--no-cooldown`.

#### Scenario: Default policy [CLI-R004.S1]

- **GIVEN** valid pool creation arguments without policy flags
- **WHEN** the operator creates a pool with JSON output
- **THEN** its `strategy` is `best-fit` and its output omits `cooldown`

#### Scenario: Create with a policy [CLI-R004.S2]

- **GIVEN** valid pool creation arguments
- **WHEN** the operator also supplies `--strategy lowest --cooldown 1h --cooldown-mode strict`
- **THEN** create and get JSON output show `strategy: lowest` and a cooldown with `mode: strict` and `duration: 1h0m0s`
- **AND** table output exposes the strategy and cooldown columns and the cooldown's mode and duration

#### Scenario: Update a policy [CLI-R004.S3]

- **GIVEN** an existing pool with a cooldown
- **WHEN** the operator updates only its strategy, replaces its cooldown alongside a description, or passes `--no-cooldown`
- **THEN** a strategy-only update retains the cooldown mode, a cooldown update retains the strategy, and `--no-cooldown` removes the cooldown from JSON output

#### Scenario: Invalid policy flags [CLI-R004.S4]

- **GIVEN** a pool creation or policy-update invocation
- **WHEN** the operator supplies an unknown or empty strategy, only one of `--cooldown` and `--cooldown-mode`, an invalid cooldown mode, an unparsable, zero, fractional-second, negative or excessive cooldown duration, or `--no-cooldown` together with cooldown-setting flags
- **THEN** the CLI rejects the request with status `2` and a diagnostic
- **AND** a rejected create does not create the pool, and a rejected update leaves the existing pool's strategy unchanged

#### Scenario: Metadata failure in a combined update [CLI-R004.S5]

- **GIVEN** a `pool update` request containing both policy and metadata changes
- **WHEN** the metadata update fails
- **THEN** the command reports the failure

#### Scenario: Cooldown help text [CLI-R004.S6]

- **GIVEN** the `--cooldown` flag
- **WHEN** the operator reads its help text
- **THEN** it states that durations are whole seconds within the range defined in `ALLOCATION-POLICY-R003.S1`

### Requirement: Allocation commands [CLI-R005]

The CLI SHALL provide `alloc create`, `alloc get`, `alloc list`, `alloc update` and `alloc release` commands, also reachable through the `allocation` alias, that perform the corresponding library operation and display the result.

#### Scenario: Create an allocation [CLI-R005.S1]

- **GIVEN** an existing pool
- **WHEN** the operator runs `alloc create <pool>` with either `--prefix-length N` or `--cidr CIDR`
- **THEN** the command displays the allocation, and its JSON `request.kind` is `next` or `explicit`, respectively
- **AND** when `--id` is omitted, the displayed allocation ID is a canonical UUIDv7

#### Scenario: Supplied ID is idempotent [CLI-R005.S2]

- **GIVEN** an allocation created using `alloc create --id <UUID>`
- **WHEN** the operator repeats the same ID and request
- **THEN** the command returns the same ID and CIDR
- **AND** reusing that ID with a different request exits with status `4` and an `id_reused` diagnostic

#### Scenario: Get and list allocations [CLI-R005.S3]

- **GIVEN** existing allocations in a pool
- **WHEN** the operator runs `alloc get <pool> <id>` or `alloc list <pool>`
- **THEN** the command displays the selected allocation or the pool's allocation collection, respectively

#### Scenario: Update allocation metadata [CLI-R005.S4]

- **GIVEN** an existing allocation
- **WHEN** the operator runs `alloc update <pool> <id>` with description and label flags
- **THEN** the displayed allocation contains the updated metadata without changing its CIDR
- **AND** a subsequent labels-only update preserves its description

#### Scenario: Release an allocation [CLI-R005.S5]

- **GIVEN** an existing ordinary allocation
- **WHEN** the operator runs `alloc release <pool> <id>`
- **THEN** the command succeeds and JSON acknowledgement output has the keys `pool_id`, `id` and `released`
- **AND** a subsequent `alloc get` exits with status `3`

#### Scenario: Allocation alias [CLI-R005.S6]

- **GIVEN** an allocation command
- **WHEN** the operator uses `allocation` in place of `alloc`
- **THEN** the same allocation subcommands and flags are available

### Requirement: Metadata flags [CLI-R006]

The CLI SHALL accept `--description` and repeatable `--label key=value` flags on create and update commands, preserve omitted metadata on update, and reject malformed labels or empty updates with status `2`.

#### Scenario: Update semantics [CLI-R006.S1]

- **GIVEN** an existing pool or allocation with metadata
- **WHEN** the operator updates it
- **THEN** the CLI reads the current values, fills omitted metadata flags from them and passes the result to the library update defined in `POOLS-R010.S2` or `ALLOCATIONS-R007.S2`
- **AND** supplied `--label` flags form the complete new label set, and an explicitly empty `--description` clears the description

#### Scenario: Label parsing [CLI-R006.S2]

- **GIVEN** a create or metadata-update command
- **WHEN** the operator supplies repeatable `--label key=value` flags with distinct nonempty keys
- **THEN** each label is split at the first `=`, and empty values and further `=` characters in a value are accepted

#### Scenario: Label without separator or with a repeated key [CLI-R006.S3]

- **GIVEN** a command accepting labels
- **WHEN** a label lacks `=` or a key is repeated
- **THEN** the CLI exits with status `2` and a label diagnostic

#### Scenario: Empty label key [CLI-R006.S4]

- **GIVEN** a command accepting labels
- **WHEN** a label has an empty key
- **THEN** the CLI rejects it with status `2`

#### Scenario: Update with no changes [CLI-R006.S5]

- **GIVEN** a pool or allocation update invocation
- **WHEN** the operator supplies no change flags
- **THEN** the CLI rejects the invocation with status `2` and a diagnostic

### Requirement: JSON output [CLI-R007]

The CLI SHALL, with `-o json`, write individual records as JSON objects and collections as JSON arrays on stdout using fixed key sets for pools, allocations and acknowledgements.

#### Scenario: Record schemas [CLI-R007.S1]

- **GIVEN** successful create, get, update or list commands with `-o json`
- **WHEN** the command displays records
- **THEN** individual records are JSON objects and lists are JSON arrays
- **AND** pool objects without a cooldown have the keys `id`, `family`, `ranges`, `cidrs`, `description`, `labels` and `strategy`, with `parent` added for child pools, and `family` is the JSON number `4` or `6`
- **AND** allocation objects have the keys `id`, `pool_id`, `cidr`, `request`, `description`, `labels` and `created_at`
- **AND** an unlabelled pool or allocation has `labels: {}`, and `created_at` is an RFC3339-compatible timestamp

#### Scenario: Empty collections [CLI-R007.S2]

- **GIVEN** no pools, or an existing pool with no allocations
- **WHEN** the operator lists the corresponding collection with JSON output
- **THEN** stdout contains `[]`, not `null`

#### Scenario: Allocation request and timestamp [CLI-R007.S3]

- **GIVEN** allocation JSON output
- **WHEN** the allocation is displayed
- **THEN** a `next` request contains `kind` and `prefix_length` without `cidr`, and an `explicit` request contains `kind` and `cidr` without `prefix_length`
- **AND** `created_at` is formatted in UTC using RFC3339Nano

#### Scenario: Delete and release acknowledgements [CLI-R007.S4]

- **GIVEN** a successful pool deletion or allocation release
- **WHEN** acknowledgement output is emitted
- **THEN** JSON contains the supplied identifying arguments and `deleted: true` or `released: true`, respectively
- **AND** table mode prints `deleted pool <id>` or `released allocation <id> from pool <pool>`
- **AND** the release acknowledgement echoes the supplied arguments and is also emitted when the supplied ID was not in the pool

#### Scenario: Named ranges in pool JSON [CLI-R007.S5]

- **GIVEN** a pool displayed with `-o json`
- **WHEN** the pool object is written
- **THEN** its `ranges` value is an object mapping each range name to its CIDR
- **AND** a pool that has not been migrated shows the default names defined in `POOLS-R022.S5`

### Requirement: Table output [CLI-R008]

The CLI SHALL default to table output on stdout, with fixed pool and allocation columns.

#### Scenario: Default table output [CLI-R008.S1]

- **GIVEN** successful pool or allocation commands without an output flag
- **WHEN** records are displayed
- **THEN** the output is a table: pool output includes comma-separated CIDRs and `key=value` labels, and allocation output exposes the ID, CIDR, creation time, description and labels columns

#### Scenario: Table columns and formatting [CLI-R008.S2]

- **GIVEN** table output
- **WHEN** pools or allocations are displayed
- **THEN** pool columns are `ID`, `FAMILY`, `RANGES`, `CIDRS`, `PARENT`, `STRATEGY`, `COOLDOWN`, `DESCRIPTION` and `LABELS`, in that order, and allocation columns are `ID`, `CIDR`, `CREATED_AT`, `DESCRIPTION` and `LABELS`
- **AND** pool family is displayed as `IPv4` or `IPv6`; absent parents, cooldowns, descriptions and label sets display as `-`; labels are displayed in ascending key order, separated by commas

#### Scenario: Named ranges in pool tables [CLI-R008.S3]

- **GIVEN** a pool displayed in table output
- **WHEN** its `RANGES` column is written
- **THEN** each range appears as `name=CIDR`, with entries separated by commas

### Requirement: Command parsing, output selection and help [CLI-R009]

The CLI SHALL accept only `json` or `table` for the global `--output` / `-o` flag, reject malformed invocations with status `2`, and print help with status `0` for explicit help and bare root or group invocations without needing a backend.

#### Scenario: Invalid output format [CLI-R009.S1]

- **GIVEN** an executable command
- **WHEN** the operator selects an output format other than `json` or `table` through `--output` or `-o`
- **THEN** the command exits with status `2` and an output-format diagnostic
- **AND** explicit help, bare root and bare command-group invocations ignore the output flag, print help and exit with status `0`

#### Scenario: Malformed invocation [CLI-R009.S2]

- **GIVEN** an unknown command, unknown subcommand, unknown flag, missing required positional argument or extra positional argument
- **WHEN** the invocation is parsed
- **THEN** the CLI writes a diagnostic to stderr and exits with status `2`

#### Scenario: Explicit help without a backend [CLI-R009.S3]

- **GIVEN** no backend configuration
- **WHEN** the user runs `--help`, the bare `pool` command or `alloc release --help`
- **THEN** the command prints help to stdout and exits with status `0`

#### Scenario: Bare root and alloc group [CLI-R009.S4]

- **GIVEN** no backend configuration
- **WHEN** the user invokes the bare root command or the bare `alloc` group
- **THEN** the CLI prints help and exits with status `0`

### Requirement: Version command [CLI-R010]

The CLI SHALL report its build version through `version` without needing a backend.

#### Scenario: Version without a backend [CLI-R010.S1]

- **GIVEN** no backend configuration
- **WHEN** the user runs `version`
- **THEN** the command succeeds and prints the CLI version
- **AND** `version -o json` succeeds and emits an object whose sole key is `version`

#### Scenario: Build-time version [CLI-R010.S2]

- **GIVEN** a build without an injected version
- **WHEN** the user runs `version`
- **THEN** it reports `dev`
- **AND** a version supplied at build time through `-ldflags "-X main.version=..."` is reported instead

### Requirement: Validation failures and diagnostics [CLI-R011]

The CLI SHALL report library validation failures with status `2`, write diagnostics to stderr with a single `ipam: ` prefix, and append the usage hint to every status `2` failure.

#### Scenario: Library validation errors exit 2 [CLI-R011.S1]

- **GIVEN** input rejected by the library as `ErrInvalidArgument` or `ErrInvalidCIDR`, including malformed pool IDs, invalid allocation IDs, an explicit CIDR outside a pool and a prefix length beyond the address family
- **WHEN** the CLI executes the operation
- **THEN** it exits with status `2` and prints an error
- **AND** when the library returns one joined local-validation error for an `alloc create` request, the CLI prints the outer `invalid_request` line prefixed with `ipam: ` and every joined cause in deterministic newline-separated order on stderr, as one failure block with no allocation output
- **AND** when the joined causes match `ErrInvalidArgument`, `ErrInvalidCIDR` or both, the aggregate exits with status `2`

#### Scenario: Prefix is not doubled [CLI-R011.S2]

- **GIVEN** a library error already prefixed with `ipam: `
- **WHEN** the CLI reports it to stderr
- **THEN** the prefix is not duplicated as `ipam: ipam: `

#### Scenario: Out-of-pool request diagnostic [CLI-R011.S3]

- **GIVEN** an explicit allocation outside its pool or a prefix length shorter than its pool
- **WHEN** the CLI rejects the request
- **THEN** it exits with status `2` and prints the library diagnostic defined in `ERRORS-R005.S1` or `ERRORS-R005.S2`

#### Scenario: Usage hint [CLI-R011.S4]

- **GIVEN** a failed command
- **WHEN** its exit status is `2`, including library validation failures
- **THEN** stderr also includes `Run 'ipam --help' for usage.`
- **AND** failures with other exit statuses do not receive that hint

#### Scenario: Host bits in an allocation CIDR [CLI-R011.S5]

- **GIVEN** an otherwise valid `alloc create` command with one `--cidr` whose range contains host bits
- **WHEN** the operator runs the command
- **THEN** it exits with status `2` and writes a diagnostic naming the same masked-network correction as the library error defined in `VALIDATION-R008`
- **AND** the range is neither accepted nor normalized and no successful allocation result is emitted

### Requirement: Exit statuses for operation failures [CLI-R012]

The CLI SHALL exit with `0` on success, `3` for not found, `4` for conflict, `5` for pool exhaustion and `1` for any other failure, reserving `6` for a failed doctor check.

#### Scenario: Not found [CLI-R012.S1]

- **GIVEN** a pool or allocation that does not exist
- **WHEN** the operator requests it
- **THEN** the CLI exits with status `3` and a not-found diagnostic

#### Scenario: Conflicts [CLI-R012.S2]

- **GIVEN** an operation refused because a pool is not empty, a different pool already occupies the requested ID, or an allocation overlaps an existing reservation
- **WHEN** the CLI executes the operation
- **THEN** it exits with status `4` and exposes the corresponding `pool_not_empty`, `pool_exists` or `overlap` reason

#### Scenario: Exhaustion and cooldown [CLI-R012.S3]

- **GIVEN** a pool that cannot satisfy an allocation
- **WHEN** the operator attempts to allocate
- **THEN** the CLI exits with status `5`
- **AND** when strict cooldown prevents reuse, the diagnostic includes `(cooldown)` and indicates when reuse becomes possible

#### Scenario: Other failures [CLI-R012.S4]

- **GIVEN** an operation failing for a reason outside the usage, not-found, conflict, exhaustion or doctor-failure categories
- **WHEN** the CLI reports the error
- **THEN** it exits with status `1`, and fetching a pool with an unsupported schema is one such failure

#### Scenario: Retry contention [CLI-R012.S5]

- **GIVEN** an operation using the library's default retry budget, which the CLI has no flag to change
- **WHEN** the operation exhausts its retries under contention
- **THEN** the CLI exits with status `4` and a `contention` diagnostic

#### Scenario: Persistently incomplete pool outside create [CLI-R012.S6]

- **GIVEN** a persistently incomplete pool
- **WHEN** an operation other than `pool create` exhausts its retries with the `pool_incomplete` / `ErrNotFound` variant defined in `CONCURRENCY-R004.S2`
- **THEN** the CLI exits with status `3` and a `pool_incomplete` diagnostic

#### Scenario: Persistently incomplete pool on create [CLI-R012.S7]

- **GIVEN** a persistently incomplete pool
- **WHEN** `pool create` exhausts its retries with the `pool_incomplete` / `ErrConflict` variant defined in `ERRORS-R009.S1`
- **THEN** the CLI exits with status `4` and a `pool_incomplete` diagnostic

#### Scenario: Interrupted operation [CLI-R012.S8]

- **GIVEN** an in-flight operation
- **WHEN** an interrupt (`SIGINT`) or `SIGTERM` cancels it
- **THEN** the CLI stops the operation and exits with status `1`

### Requirement: Doctor invocation [CLI-R013]

The `doctor` command SHALL accept no positional arguments and repeatable `--expect-write POOL` and `--expect-no-write POOL` expectations, rejecting invalid invocations with status `2` before probing the backend.

#### Scenario: Positional argument [CLI-R013.S1]

- **GIVEN** an operator supplies a positional argument to `doctor`
- **WHEN** the command validates its arguments
- **THEN** it exits with usage code `2` without performing a write probe

#### Scenario: Conflicting expectations [CLI-R013.S2]

- **GIVEN** the same pool is named in both `--expect-write` and `--expect-no-write`
- **WHEN** doctor validates expectations
- **THEN** it rejects the conflicting expectations with usage code `2` and performs no writes

#### Scenario: Invalid expectation pool name [CLI-R013.S3]

- **GIVEN** an expectation names an empty pool ID, `.`, `..`, or an ID containing a forward slash or backslash
- **WHEN** doctor validates expectations
- **THEN** it rejects the name with usage code `2` before opening or probing the backend

### Requirement: Doctor backend check [CLI-R014]

Doctor SHALL check backend reachability by listing pools and reading one sampled pool document, and SHALL stop the diagnosis after a failed backend check.

#### Scenario: Empty backend [CLI-R014.S1]

- **GIVEN** the backend's pool listing contains no recognized pool documents and no pools are named in expectations
- **WHEN** doctor checks the backend
- **THEN** the backend check is `PASS` without requiring a pool-document read, protection and namespace checks still run, and there are no write-probe or fragmentation rows

#### Scenario: Pool discovery and sampling [CLI-R014.S2]

- **GIVEN** a pool listing containing direct `pools/<id>.json` documents alongside nested keys, empty IDs or non-JSON keys
- **WHEN** doctor checks backend reachability
- **THEN** only direct, non-empty pool document names count as discovered pools
- **AND** readability is sampled from the first discovered document rather than verified for every discovered pool

#### Scenario: Listing fails [CLI-R014.S3]

- **GIVEN** listing pools fails through a connectivity error or access denial
- **WHEN** doctor runs
- **THEN** the backend check is `FAIL`, the command exits `6` and no writes are attempted

#### Scenario: Sampled pool unreadable [CLI-R014.S4]

- **GIVEN** the pool listing succeeds but the sampled pool document cannot be read
- **WHEN** doctor checks the backend
- **THEN** the backend check is `FAIL` and the command exits `6`

#### Scenario: Failed backend check ends the diagnosis [CLI-R014.S5]

- **GIVEN** the backend check fails while listing pools or reading the sampled pool document
- **WHEN** doctor finishes the diagnosis
- **THEN** the report contains only the `backend-classification` check and the `backend` check with status `FAIL`, and result `fail`
- **AND** no data-protection, hierarchical-namespace, write-probe or fragmentation rows are emitted, backend inspection is skipped and no writes are attempted

### Requirement: Doctor data-protection check [CLI-R015]

Doctor SHALL report `data-protection` as `PASS` when versioning or soft delete is enabled, `FAIL` when both are disabled or inspection errors, and `WARN` when protection cannot be confirmed.

#### Scenario: Protection enabled [CLI-R015.S1]

- **GIVEN** backend inspection reports either versioning or soft delete enabled
- **WHEN** doctor checks data protection
- **THEN** the data-protection check is `PASS`

#### Scenario: Protection disabled [CLI-R015.S2]

- **GIVEN** backend inspection reports both versioning and soft delete disabled
- **WHEN** doctor checks data protection
- **THEN** the data-protection check is `FAIL` and the command exits `6`

#### Scenario: Protection unknown [CLI-R015.S3]

- **GIVEN** no protection feature is confirmed enabled, at least one protection property is unknown, and no other check fails
- **WHEN** doctor checks data protection
- **THEN** the data-protection check is `WARN` and the command exits `0`

#### Scenario: File backend [CLI-R015.S4]

- **GIVEN** a healthy `file://` backend with a readable pool
- **WHEN** an operator runs doctor expecting that pool to be writable
- **THEN** data protection is a `WARN` described as not applicable to file backends, the pool write probe is `PASS` and the command exits `0`

#### Scenario: Inspection error [CLI-R015.S5]

- **GIVEN** backend inspection returns an error
- **WHEN** doctor checks protection
- **THEN** the data-protection check is `FAIL` and the command exits `6`

### Requirement: Doctor hierarchical-namespace check [CLI-R016]

Doctor SHALL report `hierarchical-namespace` as `FAIL` when enabled, `PASS` when disabled and `WARN` when unknown or not inspectable, without letting missing inspection stop later checks.

#### Scenario: Namespace states [CLI-R016.S1]

- **GIVEN** otherwise non-failing checks and a backend namespace property reported as enabled, disabled or unknown
- **WHEN** doctor checks hierarchical namespace
- **THEN** that check is respectively `FAIL`, `PASS` or `WARN`
- **AND** the enabled case exits `6` and the other cases exit `0`

#### Scenario: No inspection interface [CLI-R016.S2]

- **GIVEN** an otherwise healthy backend that provides no inspection interface
- **WHEN** doctor runs
- **THEN** both data-protection and hierarchical-namespace checks are `WARN` and the command exits `0`

#### Scenario: Inspection fails after reachability [CLI-R016.S3]

- **GIVEN** backend reachability succeeds but inspection fails
- **WHEN** doctor continues its diagnosis
- **THEN** hierarchical namespace is `WARN` because it could not be determined
- **AND** pool write probes and fragmentation checks still run despite the failed data-protection check

### Requirement: Doctor write probes [CLI-R017]

Doctor SHALL probe each selected pool's write access with at most one deliberately non-matching conditional write to its authoritative allocation-state document, without changing stored data or creating or deleting objects, and SHALL skip every write probe for an unverified backend without consent.

#### Scenario: Healthy backend passes without changing data [CLI-R017.S1]

- **GIVEN** an otherwise healthy backend, a readable and writable pool whose fragmentation statistics do not trigger a warning, and conditional writes that are honoured
- **WHEN** an operator runs `doctor --expect-write POOL -o json`
- **THEN** the report has result `pass`, the backend, data-protection, hierarchical-namespace and pool write-probe checks are `PASS`, and the exit code is `0`
- **AND** the authoritative allocation-state bytes and version remain unchanged

#### Scenario: Expectation matches [CLI-R017.S2]

- **GIVEN** otherwise non-failing checks and a readable pool whose actual write permission matches `--expect-write POOL` or `--expect-no-write POOL`
- **WHEN** doctor probes that pool
- **THEN** its write-probe check is `PASS` with detail `write allowed; conditional writes honoured` for expected write access or `write denied` for expected write denial, and the command exits `0`

#### Scenario: Expectation contradicted [CLI-R017.S3]

- **GIVEN** a readable pool whose actual write permission contradicts `--expect-write POOL` or `--expect-no-write POOL`
- **WHEN** doctor probes that pool
- **THEN** its write-probe check is `FAIL` with detail `write denied, but --expect-write was given` or `write allowed, but --expect-no-write was given`, respectively, and the command exits `6`

#### Scenario: Write denied without expectation [CLI-R017.S4]

- **GIVEN** otherwise non-failing checks, a readable authoritative allocation-state document, and an identity denied write access to a pool with no explicit expectation
- **WHEN** doctor probes that pool
- **THEN** the write-probe check is `PASS` with detail `write denied` and the command exits `0`

#### Scenario: Allocation state absent or unreadable [CLI-R017.S5]

- **GIVEN** a selected pool's authoritative allocation-state document is absent or unreadable, including a pool named by `--expect-write`
- **WHEN** doctor attempts its write probe
- **THEN** that probe is skipped with `WARN` and no write is made to that pool
- **AND** with no failed checks, the report result is `warn` and the exit code is `0`

#### Scenario: Conditional write ignored [CLI-R017.S6]

- **GIVEN** a backend accepts the probe's deliberately non-matching conditional write
- **WHEN** doctor probes a readable allocation-state document
- **THEN** the write-probe check is `FAIL`, its detail identifies ignored conditional writes, the command exits `6`, and stderr reports the failed-check count

#### Scenario: Unexpected probe error [CLI-R017.S7]

- **GIVEN** a conditional-write probe returns an error other than a version-precondition failure or access denial
- **WHEN** doctor classifies that probe
- **THEN** the write-probe check is `FAIL` and the command exits `6`

#### Scenario: Probe bounds [CLI-R017.S8]

- **GIVEN** a diagnosis of selected pools
- **WHEN** doctor runs its write probes
- **THEN** it issues at most `1` conditional-write probe per selected pool, sent only to the legacy `reservations/<pool>.json` document before the allocation-state migration or to `allocations/<pool>.json` after it, and never to the pool document or any other key
- **AND** it issues `0` probes for a pool whose authoritative allocation state cannot be read, `0` object-creation operations, `0` object-deletion operations and `0` access-propagation retry opt-ins

#### Scenario: Write probes skipped without consent [CLI-R017.S9]

- **GIVEN** an unverified backend without consent and readable pools, including pools named in write-permission expectations
- **WHEN** doctor runs in table or JSON output mode
- **THEN** it performs zero write-probe operations, reports that those checks were skipped because the backend is unverified and no opt-in was supplied, and continues the available read-only checks
- **AND** the `backend-classification` check stays `FAIL` rather than a skipped probe counting as a successful test

### Requirement: Doctor pool selection and ordering [CLI-R018]

Doctor SHALL diagnose the union of discovered pools and pools named in expectations once each, in a fixed check order.

#### Scenario: Selection, deduplication and order [CLI-R018.S1]

- **GIVEN** a successful backend check, discovered pools and repeatable permission expectations
- **WHEN** doctor selects and reports pools
- **THEN** it includes the union of discovered and explicitly named pools, diagnoses each distinct pool once and accepts repeated identical expectations
- **AND** it emits global checks first, then all write probes in sorted pool-ID order, then all fragmentation checks in the same order

### Requirement: Doctor fragmentation statistics [CLI-R019]

Doctor SHALL report a `fragmentation` check per selected pool with utilization, free space, reference-length capacity, strategy, cooldown and a free-block histogram.

#### Scenario: Healthy pool [CLI-R019.S1]

- **GIVEN** a healthy pool with an automatically selected reference prefix length
- **WHEN** doctor reports fragmentation
- **THEN** the fragmentation check is `PASS`, and its single-line detail includes utilization, free and total addresses, largest free prefix length and reference allocation metrics
- **AND** its JSON statistics include counts, reference length, strategy, cooldown and a free-block histogram

#### Scenario: No reference prefix length [CLI-R019.S2]

- **GIVEN** a pool whose statistics have no reference prefix length
- **WHEN** doctor reports fragmentation
- **THEN** the check is `PASS`, its detail omits allocatable-capacity and index clauses, and JSON statistics report reference length `0` and an empty fragmentation-index string

#### Scenario: Active cooling reported separately [CLI-R019.S3]

- **GIVEN** a pool has an active cooling range
- **WHEN** doctor reports fragmentation
- **THEN** the detail includes the active cooling count separately from the geometric allocation metrics, which treat cooling ranges as defined in `POOLS-R028.S2`
- **AND** the cooling clause disappears after expiry

#### Scenario: No free blocks [CLI-R019.S4]

- **GIVEN** a pool has no free blocks
- **WHEN** doctor formats its available statistics
- **THEN** the detail uses `none` for largest free block and free-block histogram, while JSON uses an empty `largest_free` string and an empty `free_blocks` array

#### Scenario: Number formatting [CLI-R019.S5]

- **GIVEN** available fragmentation statistics
- **WHEN** doctor formats them
- **THEN** utilization is a percentage with `1` decimal place in human-readable detail and a fraction with `4` decimal places in JSON
- **AND** a present fragmentation index uses `2` decimal places in both formats

### Requirement: Doctor fragmentation warnings [CLI-R020]

Doctor SHALL warn, never fail, on a fragmented pool or on statistics it cannot compute.

#### Scenario: Fragmented pool warns [CLI-R020.S1]

- **GIVEN** otherwise non-failing checks and a pool at or beyond the fragmentation warning boundary
- **WHEN** doctor reports fragmentation
- **THEN** JSON shows the fragmentation row as `WARN`, the report result is `warn`, the command exits `0`, and the table ends with `RESULT: warn`

#### Scenario: Warning boundary [CLI-R020.S2]

- **GIVEN** fragmentation statistics are available
- **WHEN** doctor evaluates the warning boundary
- **THEN** an index of exactly `0.5` with capacity exactly `4` is sufficient for `WARN`
- **AND** capacity below `4`, an index below `0.5`, or an unavailable index leaves the fragmentation check `PASS`

#### Scenario: Unsupported schema [CLI-R020.S3]

- **GIVEN** a pool's statistics cannot be decoded because of an unsupported schema and no other check fails
- **WHEN** doctor reports fragmentation
- **THEN** that row is `WARN`, describes an unsupported schema without statistics, the report result is `warn` and the command exits `0`

#### Scenario: Not found or read error [CLI-R020.S4]

- **GIVEN** statistics fail because the pool is not found or because of another read error
- **WHEN** doctor reports fragmentation
- **THEN** it emits `WARN` without statistics and identifies the failure only as `not found` or `read error`, respectively, without the underlying error text
- **AND** a statistics failure never makes that row `FAIL`

### Requirement: Doctor report and exit status [CLI-R021]

Doctor SHALL render a table by default or JSON with `-o json`, aggregate check statuses into a `pass`, `warn` or `fail` result, and exit `6` when any check fails.

#### Scenario: Table report [CLI-R021.S1]

- **GIVEN** an operator has not selected JSON output
- **WHEN** doctor renders its report
- **THEN** stdout contains a table with `CHECK`, `POOL`, `STATUS` and `DETAIL` columns, including the pool write-probe row, shows `-` as a global check's pool, and ends with `RESULT: <result>`

#### Scenario: JSON report schema [CLI-R021.S2]

- **GIVEN** an operator selects `-o json`
- **WHEN** doctor renders a report
- **THEN** stdout is an object with lowercase `result` (`pass`, `warn` or `fail`) and a `checks` array whose items have `check`, uppercase `status` (`PASS`, `WARN` or `FAIL`), `detail`, a `pool` field absent for global checks, and `stats` present only for a successfully computed fragmentation check
- **AND** check names are `backend-classification`, `backend`, `data-protection`, `hierarchical-namespace`, `write-probe`, `fragmentation`, `root-overlap` and `root-registry`, with the classification check defined in `CLI-R023` and the root-pool checks in `CLI-R024`
- **AND** `stats` has `utilization`, `total`, `free`, `allocatable`, `capacity`, `fragmentation_index`, `largest_free`, `free_blocks`, `reference_length`, `strategy` and `cooldown`; counts are decimal strings, utilization is a fractional string, the index is a fixed-decimal string, `reference_length` is an integer, each `free_blocks` item has integer `prefix_length` and `count`, and `largest_free` is the full CIDR
- **AND** without a reference length, `allocatable`, `capacity` and `fragmentation_index` are empty strings, an unavailable index is an empty string, and `cooldown` is `none` or `<mode> <Go duration>`, for example `strict 1h0m0s`

#### Scenario: Result aggregation [CLI-R021.S3]

- **GIVEN** completed check results and successful report rendering
- **WHEN** doctor determines the report outcome
- **THEN** any `FAIL` takes precedence and yields result `fail` with exit `6`, and stderr shows `ipam: doctor: <N> check(s) failed`, where N is the number of `FAIL` checks
- **AND** otherwise any `WARN` yields result `warn` with exit `0`, and an all-`PASS` report yields result `pass` with exit `0`

#### Scenario: Output write failure [CLI-R021.S4]

- **GIVEN** report output cannot be written
- **WHEN** doctor renders JSON or flushes and completes its table
- **THEN** the command exits `1` with the output error on stderr, even when the report contains `FAIL` checks

#### Scenario: Operational error details [CLI-R021.S5]

- **GIVEN** a pool-listing, sampled pool-read, inspection, non-not-found allocation-state-read or unexpected probe error occurs
- **WHEN** doctor reports that check
- **THEN** the detail identifies the failed operation and includes the underlying error message

### Requirement: Unverified-backend consent [CLI-R022]

The CLI SHALL refuse an unverified backend before performing the requested store operation unless the operator consents through `--allow-unverified-backend` or `IPAM_ALLOW_UNVERIFIED_BACKEND=true`, with an explicit flag value taking precedence, and SHALL then emit exactly one support-risk warning line to stderr per invocation without echoing the configuration.

#### Scenario: Commands refuse without consent [CLI-R022.S1]

- **GIVEN** an unverified selection supplied through either `--backend` or `IPAM_BACKEND`, no consent flag, and `IPAM_ALLOW_UNVERIFIED_BACKEND` absent or `false`
- **WHEN** an operator runs an ordinary backend-using command
- **THEN** it exits unsuccessfully before performing the requested store operation and explains the opt-in and documentation location

#### Scenario: Flag or environment consent [CLI-R022.S2]

- **GIVEN** a reachable unverified backend and an otherwise successful command
- **WHEN** an operator supplies `--allow-unverified-backend` with the environment setting absent or `false`, or sets `IPAM_ALLOW_UNVERIFIED_BACKEND=true` without a consent flag
- **THEN** the command proceeds normally and emits exactly one support-risk warning line to stderr

#### Scenario: Explicit false flag overrides environment consent [CLI-R022.S3]

- **GIVEN** an unverified backend and `IPAM_ALLOW_UNVERIFIED_BACKEND=true`
- **WHEN** the operator explicitly supplies `--allow-unverified-backend=false`
- **THEN** ordinary access is refused and no requested store operation is performed

#### Scenario: Single warning with required content [CLI-R022.S4]

- **GIVEN** an allowed unverified invocation that opens the backend more than once or requests JSON output
- **WHEN** the command runs
- **THEN** it emits only one support-risk warning line to stderr, identifies that conditional creation, replacement and deletion must be enforced, names the opt-in, links to the support documentation and leaves stdout in its requested format

#### Scenario: Diagnostics disclose no configuration [CLI-R022.S5]

- **GIVEN** private-looking endpoint, bucket, prefix and credential markers in accepted or rejected configuration
- **WHEN** refusal, warning or classification-check text is produced
- **THEN** no marker or configured URL is echoed
- **AND** the support documentation link remains present in unverified-backend refusal and warning text

### Requirement: Doctor backend-classification check [CLI-R023]

Doctor SHALL report `backend-classification` as `PASS` for a verified backend, `WARN` for an unverified backend with consent and `FAIL` for an unverified backend without consent, in table and JSON output, and SHALL still run its read-only checks after that failure.

#### Scenario: Verified backend passes [CLI-R023.S1]

- **GIVEN** a verified backend
- **WHEN** doctor runs
- **THEN** its `backend-classification` check is `PASS` in table and JSON output, while other checks independently determine the report result

#### Scenario: Allowed unverified backend warns [CLI-R023.S2]

- **GIVEN** an unverified backend and explicit consent
- **WHEN** doctor runs
- **THEN** its `backend-classification` check is `WARN` in both output formats and the backend remains classified as unverified

#### Scenario: Unverified backend without consent fails [CLI-R023.S3]

- **GIVEN** an unverified backend without consent whose read-only checks can otherwise complete
- **WHEN** doctor runs
- **THEN** its `backend-classification` check is `FAIL` in both output formats
- **AND** the read-only checks still run and their results are included

### Requirement: Doctor root-pool checks [CLI-R024]

Doctor SHALL report same-store, same-family overlap among usable root pools in a `root-overlap` check and any inconsistency between stored overlap-protection state and the usable root pools in a `root-registry` check.

#### Scenario: Overlapping roots reported [CLI-R024.S1]

- **GIVEN** a store that contains two overlapping usable root pools in the same address family
- **WHEN** doctor checks the store
- **THEN** its `root-overlap` check reports the overlap with enough information to identify both affected pools

#### Scenario: Inconsistent protection state reported [CLI-R024.S2]

- **GIVEN** a store in which stored overlap-protection state is inconsistent with the usable root pools
- **WHEN** doctor checks the store
- **THEN** its `root-registry` check reports the inconsistency

### Requirement: Pool range update flags [CLI-R025]

The CLI SHALL let `pool update <id>` change a pool's named ranges through repeatable `--add-range NAME=CIDR`, `--remove-range NAME` and `--rename-range OLD=NEW` mutators or through an explicit whole-set replacement with `--replace-ranges` and repeatable `--range NAME=CIDR`, resolving them into one complete range set for a single library range update.

#### Scenario: Add, remove and rename ranges [CLI-R025.S1]

- **GIVEN** a migrated root pool
- **WHEN** the operator runs `pool update <id>` with `--add-range NAME=CIDR`, `--remove-range NAME` or `--rename-range OLD=NEW`
- **THEN** the CLI applies the mutators to the pool's current range set and submits the resulting complete set as one range update
- **AND** the command displays the updated pool, whose ranges follow `POOLS-R013.S1`, `POOLS-R013.S3`, `POOLS-R016.S2` and `POOLS-R016.S4`

#### Scenario: Replace the complete range set [CLI-R025.S2]

- **GIVEN** a migrated root pool
- **WHEN** the operator runs `pool update <id> --replace-ranges` with one or more `--range NAME=CIDR` flags
- **THEN** the supplied entries form the complete new range set, so a current name that is not supplied is removed
- **AND** the command displays the updated pool, whose ranges follow `POOLS-R016.S3` and `POOLS-R016.S5`

### Requirement: Range flag usage errors [CLI-R026]

The CLI SHALL reject with status `2` a `pool update` invocation that combines range flags with policy or metadata flags, misuses `--replace-ranges` or `--range`, or supplies range mutators or values that cannot resolve to one complete range set.

#### Scenario: Range flags with policy or metadata flags [CLI-R026.S1]

- **GIVEN** a `pool update` invocation
- **WHEN** it combines any range flag with `--description`, `--label`, `--strategy` or a cooldown flag
- **THEN** the CLI exits with status `2` and a diagnostic
- **AND** no range, policy or metadata change is applied

#### Scenario: Replacement flag misuse [CLI-R026.S2]

- **GIVEN** a `pool update` invocation
- **WHEN** `--replace-ranges` has no `--range`, `--range` appears without `--replace-ranges`, or `--replace-ranges` is combined with `--add-range`, `--remove-range` or `--rename-range`
- **THEN** the CLI exits with status `2` and a diagnostic, and the pool's ranges are unchanged

#### Scenario: Mutators that do not resolve [CLI-R026.S3]

- **GIVEN** a `pool update` invocation with range mutators
- **WHEN** a removal names a range the pool does not have, one range is both removed and renamed, or the resulting set would contain a duplicate name
- **THEN** the CLI exits with status `2` and a diagnostic, and the pool's ranges are unchanged

#### Scenario: Malformed range value [CLI-R026.S4]

- **GIVEN** a `pool update` invocation
- **WHEN** an `--add-range` or `--range` value is not of the form `NAME=CIDR` with a parsable CIDR
- **THEN** the CLI exits with status `2` and a diagnostic that does not echo the supplied value

### Requirement: Range update failure statuses [CLI-R027]

The CLI SHALL report a range update rejected by the library with the library's reason on stderr, exiting with status `2` for validation failures and status `4` for conflicts.

#### Scenario: Invalid range set [CLI-R027.S1]

- **GIVEN** a migrated root pool
- **WHEN** a range update is rejected for an invalid name, an invalid range request, an address-family mismatch, an overlap within the resulting set or an empty resulting set, as defined in `POOLS-R014`
- **THEN** the CLI exits with status `2` and stderr contains `invalid_range_name`, `invalid_range_request`, `address_family_mismatch` or `overlap`, matching the reason the library returns for the same set
- **AND** the pool is unchanged

#### Scenario: Conflicting range update [CLI-R027.S2]

- **GIVEN** a migrated pool
- **WHEN** a range update is rejected because it removes address space in use as defined in `POOLS-R017.S1`, targets a child pool as defined in `POOLS-R020.S2`, or adds a CIDR overlapping another root as defined in `POOLS-R015.S1`
- **THEN** the CLI exits with status `4` and stderr contains `range_in_use`, `unsupported_child_range_update` or `overlap`, respectively
- **AND** the pools and allocations are unchanged

### Requirement: Ranges migration command [CLI-R028]

The CLI SHALL run the named-range migration defined in `POOLS-R022` only through `migrate ranges --confirm-all-clients-upgraded` and SHALL display its report as JSON or a table.

#### Scenario: Confirmation required [CLI-R028.S1]

- **GIVEN** a backend with pools
- **WHEN** the operator runs `migrate ranges` without `--confirm-all-clients-upgraded`
- **THEN** the CLI exits with status `2` and a diagnostic naming `--confirm-all-clients-upgraded`

#### Scenario: Migration report [CLI-R028.S2]

- **GIVEN** a backend with pools that have not been migrated
- **WHEN** the operator runs `migrate ranges --confirm-all-clients-upgraded`
- **THEN** the command exits with status `0` and every pool has named ranges as defined in `POOLS-R022.S1` and `POOLS-R022.S2`
- **AND** JSON output is an object with the keys `migrated`, `unchanged`, `conflicted` and `unresolved`, each a sorted list of pool IDs
- **AND** table output has the columns `MIGRATED`, `UNCHANGED`, `CONFLICTED` and `UNRESOLVED`, each listing pool IDs separated by commas

#### Scenario: Migration rerun [CLI-R028.S3]

- **GIVEN** a backend whose pools are already migrated
- **WHEN** the operator runs `migrate ranges --confirm-all-clients-upgraded` again
- **THEN** the command exits with status `0` and reports every pool as `unchanged` and none as `migrated`, as defined in `POOLS-R022.S3`
