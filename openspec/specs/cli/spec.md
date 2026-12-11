# Command-line interface

## Purpose

The `ipam` command-line interface exposes pool, named-range, allocation, policy, migration and version operations to operators and automation without writing a Go program. It selects a storage backend from a flag or environment variable, prints records as a table or JSON, and maps failures to stable exit statuses. It refuses an unverified backend unless the operator consents. The `doctor` command diagnoses a backend's support classification, reachability, data protection, namespace compatibility, root-pool overlap, per-pool write access and fragmentation without changing stored data.

## Requirements

### Requirement: CLI-R001 Backend selection

The CLI SHALL take the backend for every pool and allocation command from a nonempty `--backend` flag, falling back to `IPAM_BACKEND`, and SHALL reject a missing, unsupported or invalid selection with status `2` without echoing credentials.

#### Scenario: CLI-R001.S1 Flag takes precedence over the environment

- **GIVEN** a command that accesses pool or allocation data
- **WHEN** the operator selects a backend
- **THEN** a nonempty `--backend` value takes precedence over `IPAM_BACKEND`, and otherwise `IPAM_BACKEND` supplies the backend
- **AND** the selection is subject to the unverified-backend consent gate defined in `CLI-R022.S1`

#### Scenario: CLI-R001.S2 Missing or unsupported backend

- **GIVEN** a command that needs a backend
- **WHEN** neither a nonempty `--backend` nor `IPAM_BACKEND` is available, or the backend scheme is unsupported
- **THEN** the command exits with status `2`, and the missing-backend diagnostic mentions `IPAM_BACKEND`

#### Scenario: CLI-R001.S3 Credentials in an invalid backend URL are never echoed

- **GIVEN** an invalid backend URL containing credentials or credential-bearing query parameters
- **WHEN** the operator supplies it through either `--backend` or `IPAM_BACKEND` to a pool or allocation command
- **THEN** the command exits with status `2` and emits a diagnostic
- **AND** the embedded credentials do not appear on stdout or stderr

### Requirement: CLI-R002 Pool commands

The CLI SHALL provide `pool create`, `pool get`, `pool list`, `pool update` and `pool delete` commands that perform the corresponding library operation and display the resulting records.

#### Scenario: CLI-R002.S1 Create a root pool

- **GIVEN** a valid backend and an unused pool ID
- **WHEN** the operator runs `pool create <id>` with one or more repeatable `--cidr` flags and optional `--description` and `--label key=value` flags
- **THEN** the command creates a root pool and displays its CIDRs and metadata

#### Scenario: CLI-R002.S2 Create a child pool

- **GIVEN** an existing parent pool with suitable free space
- **WHEN** the operator runs `pool create <id> --parent <pool>` with either `--prefix-length N` or one explicit `--cidr`
- **THEN** the command displays the created child's CIDR
- **AND** JSON output contains a `parent` object with `pool_id` and `allocation_id`

#### Scenario: CLI-R002.S3 Get and list pools

- **GIVEN** existing pools
- **WHEN** the operator runs `pool get <id>` or `pool list`
- **THEN** the command displays the selected pool or the available pool collection, respectively

#### Scenario: CLI-R002.S4 Update a pool description

- **GIVEN** a pool with labels
- **WHEN** the operator runs `pool update <id> --description <text>` without a label flag
- **THEN** the command displays the updated description and preserves the existing labels

#### Scenario: CLI-R002.S5 Delete an empty pool

- **GIVEN** an empty pool that the library allows to be deleted
- **WHEN** the operator runs `pool delete <id>`
- **THEN** the command succeeds and the pool no longer appears in `pool list`
- **AND** JSON acknowledgement output has the keys `id` and `deleted`

#### Scenario: CLI-R002.S6 List skips pools with unsupported schemas

- **GIVEN** a backend containing readable pools and pools with unsupported schemas
- **WHEN** the operator runs `pool list` in JSON or table mode
- **THEN** the command displays the pools `ListPools` returns as defined in `POOLS-R009.S5` and exits with status `0`
- **AND** stderr carries a warning identifying the skipped pool IDs and advising an upgrade

### Requirement: CLI-R003 Pool and allocation create argument shapes

The CLI SHALL reject, with status `2`, any `pool create` or `alloc create` invocation whose combination of `--cidr`, `--parent` and `--prefix-length` does not select exactly one supported request shape or whose CIDR cannot be parsed.

#### Scenario: CLI-R003.S1 Invalid pool-create shapes

- **GIVEN** a `pool create` invocation
- **WHEN** a root pool has no CIDR or is given `--prefix-length`, or a child request combines a prefix length with a CIDR or supplies multiple CIDRs
- **THEN** the CLI rejects the invocation with status `2`

#### Scenario: CLI-R003.S2 Child pool without a size or CIDR

- **GIVEN** a child-pool creation request with `--parent`
- **WHEN** neither `--prefix-length` nor `--cidr` is supplied
- **THEN** the CLI rejects the invocation with status `2`

#### Scenario: CLI-R003.S3 Unparsable pool CIDR

- **GIVEN** a root-pool creation request, or a child-pool creation request with one `--cidr`
- **WHEN** the supplied CIDR cannot be parsed
- **THEN** the CLI exits with status `2` and an `invalid --cidr` diagnostic before accessing the backend

#### Scenario: CLI-R003.S4 Invalid allocation-create shapes

- **GIVEN** an `alloc create` invocation
- **WHEN** both or neither of `--prefix-length` and `--cidr` are supplied, or the CIDR cannot be parsed
- **THEN** the CLI rejects the invocation with status `2`
- **AND** when neither is supplied, the diagnostic identifies the missing allocation mode and no allocation is created

### Requirement: CLI-R004 Pool policy flags

The CLI SHALL let operators set a pool's strategy with `--strategy best-fit|lowest` and its cooldown with paired `--cooldown D --cooldown-mode strict|fit-aware` on create and update, and remove it with update-only `--no-cooldown`.

#### Scenario: CLI-R004.S1 Default policy

- **GIVEN** valid pool creation arguments without policy flags
- **WHEN** the operator creates a pool with JSON output
- **THEN** its `strategy` is `best-fit` and its output omits `cooldown`

#### Scenario: CLI-R004.S2 Create with a policy

- **GIVEN** valid pool creation arguments
- **WHEN** the operator also supplies `--strategy lowest --cooldown 1h --cooldown-mode strict`
- **THEN** create and get JSON output show `strategy: lowest` and a cooldown with `mode: strict` and `duration: 1h0m0s`
- **AND** table output exposes the strategy and cooldown columns and the cooldown's mode and duration

#### Scenario: CLI-R004.S3 Update a policy

- **GIVEN** an existing pool with a cooldown
- **WHEN** the operator updates only its strategy, replaces its cooldown alongside a description, or passes `--no-cooldown`
- **THEN** a strategy-only update retains the cooldown mode, a cooldown update retains the strategy, and `--no-cooldown` removes the cooldown from JSON output

#### Scenario: CLI-R004.S4 Invalid policy flags

- **GIVEN** a pool creation or policy-update invocation
- **WHEN** the operator supplies an unknown or empty strategy, only one of `--cooldown` and `--cooldown-mode`, an invalid cooldown mode, an unparsable, zero, fractional-second, negative or excessive cooldown duration, or `--no-cooldown` together with cooldown-setting flags
- **THEN** the CLI rejects the request with status `2` and a diagnostic
- **AND** a rejected create does not create the pool, and a rejected update leaves the existing pool's strategy unchanged

#### Scenario: CLI-R004.S5 Metadata failure in a combined update

- **GIVEN** a `pool update` request containing both policy and metadata changes
- **WHEN** the metadata update fails
- **THEN** the command reports the failure

#### Scenario: CLI-R004.S6 Cooldown help text

- **GIVEN** the `--cooldown` flag
- **WHEN** the operator reads its help text
- **THEN** it states that durations are whole seconds within the range defined in `ALLOCATION-POLICY-R003.S1`

### Requirement: CLI-R005 Allocation commands

The CLI SHALL provide `alloc create`, `alloc get`, `alloc list`, `alloc update` and `alloc release` commands, also reachable through the `allocation` alias, that perform the corresponding library operation and display the result.

#### Scenario: CLI-R005.S1 Create an allocation

- **GIVEN** an existing pool
- **WHEN** the operator runs `alloc create <pool>` with either `--prefix-length N` or `--cidr CIDR`
- **THEN** the command displays the allocation, and its JSON `request.kind` is `next` or `explicit`, respectively
- **AND** when `--id` is omitted, the displayed allocation ID is a canonical UUIDv7

#### Scenario: CLI-R005.S2 Supplied ID is idempotent

- **GIVEN** an allocation created using `alloc create --id <UUID>`
- **WHEN** the operator repeats the same ID and request
- **THEN** the command returns the same ID and CIDR
- **AND** reusing that ID with a different request exits with status `4` and an `id_reused` diagnostic

#### Scenario: CLI-R005.S3 Get and list allocations

- **GIVEN** existing allocations in a pool
- **WHEN** the operator runs `alloc get <pool> <id>` or `alloc list <pool>`
- **THEN** the command displays the selected allocation or the pool's allocation collection, respectively

#### Scenario: CLI-R005.S4 Update allocation metadata

- **GIVEN** an existing allocation
- **WHEN** the operator runs `alloc update <pool> <id>` with description and label flags
- **THEN** the displayed allocation contains the updated metadata without changing its CIDR
- **AND** a subsequent labels-only update preserves its description

#### Scenario: CLI-R005.S5 Release an allocation

- **GIVEN** an existing ordinary allocation
- **WHEN** the operator runs `alloc release <pool> <id>`
- **THEN** the command succeeds and JSON acknowledgement output has the keys `pool_id`, `id` and `released`
- **AND** a subsequent `alloc get` exits with status `3`

#### Scenario: CLI-R005.S6 Allocation alias

- **GIVEN** an allocation command
- **WHEN** the operator uses `allocation` in place of `alloc`
- **THEN** the same allocation subcommands and flags are available

### Requirement: CLI-R006 Metadata flags

The CLI SHALL accept `--description` and repeatable `--label key=value` flags on create and update commands, preserve omitted metadata on update, and reject malformed labels or empty updates with status `2`.

#### Scenario: CLI-R006.S1 Update semantics

- **GIVEN** an existing pool or allocation with metadata
- **WHEN** the operator updates it
- **THEN** the CLI reads the current values, fills omitted metadata flags from them and passes the result to the library update defined in `POOLS-R010.S2` or `ALLOCATIONS-R007.S2`
- **AND** supplied `--label` flags form the complete new label set, and an explicitly empty `--description` clears the description

#### Scenario: CLI-R006.S2 Label parsing

- **GIVEN** a create or metadata-update command
- **WHEN** the operator supplies repeatable `--label key=value` flags with distinct nonempty keys
- **THEN** each label is split at the first `=`, and empty values and further `=` characters in a value are accepted

#### Scenario: CLI-R006.S3 Label without separator or with a repeated key

- **GIVEN** a command accepting labels
- **WHEN** a label lacks `=` or a key is repeated
- **THEN** the CLI exits with status `2` and a label diagnostic

#### Scenario: CLI-R006.S4 Empty label key

- **GIVEN** a command accepting labels
- **WHEN** a label has an empty key
- **THEN** the CLI rejects it with status `2`

#### Scenario: CLI-R006.S5 Update with no changes

- **GIVEN** a pool or allocation update invocation
- **WHEN** the operator supplies no change flags
- **THEN** the CLI rejects the invocation with status `2` and a diagnostic

### Requirement: CLI-R007 JSON output

The CLI SHALL, with `-o json`, write individual records as JSON objects and collections as JSON arrays on stdout using fixed key sets for pools, allocations and acknowledgements.

#### Scenario: CLI-R007.S1 Record schemas

- **GIVEN** successful create, get, update or list commands with `-o json`
- **WHEN** the command displays records
- **THEN** individual records are JSON objects and lists are JSON arrays
- **AND** pool objects without a cooldown have the keys `id`, `family`, `ranges`, `cidrs`, `description`, `labels` and `strategy`, with `parent` added for child pools, and `family` is the JSON number `4` or `6`
- **AND** allocation objects have the keys `id`, `pool_id`, `cidr`, `request`, `description`, `labels` and `created_at`
- **AND** an unlabelled pool or allocation has `labels: {}`, and `created_at` is an RFC3339-compatible timestamp

#### Scenario: CLI-R007.S2 Empty collections

- **GIVEN** no pools, or an existing pool with no allocations
- **WHEN** the operator lists the corresponding collection with JSON output
- **THEN** stdout contains `[]`, not `null`

#### Scenario: CLI-R007.S3 Allocation request and timestamp

- **GIVEN** allocation JSON output
- **WHEN** the allocation is displayed
- **THEN** a `next` request contains `kind` and `prefix_length` without `cidr`, and an `explicit` request contains `kind` and `cidr` without `prefix_length`
- **AND** `created_at` is formatted in UTC using RFC3339Nano

#### Scenario: CLI-R007.S4 Delete and release acknowledgements

- **GIVEN** a successful pool deletion or allocation release
- **WHEN** acknowledgement output is emitted
- **THEN** JSON contains the supplied identifying arguments and `deleted: true` or `released: true`, respectively
- **AND** table mode prints `deleted pool <id>` or `released allocation <id> from pool <pool>`
- **AND** the release acknowledgement echoes the supplied arguments and is also emitted when the supplied ID was not in the pool

#### Scenario: CLI-R007.S5 Named ranges in pool JSON

- **GIVEN** a pool displayed with `-o json`
- **WHEN** the pool object is written
- **THEN** its `ranges` value is an object mapping each range name to its CIDR
- **AND** a pool that has not been migrated shows the default names defined in `POOLS-R022.S5`

### Requirement: CLI-R008 Table output

The CLI SHALL default to table output on stdout, with fixed pool and allocation columns.

#### Scenario: CLI-R008.S1 Default table output

- **GIVEN** successful pool or allocation commands without an output flag
- **WHEN** records are displayed
- **THEN** the output is a table: pool output includes comma-separated CIDRs and `key=value` labels, and allocation output exposes the ID, CIDR, creation time, description and labels columns

#### Scenario: CLI-R008.S2 Table columns and formatting

- **GIVEN** table output
- **WHEN** pools or allocations are displayed
- **THEN** pool columns are `ID`, `FAMILY`, `RANGES`, `CIDRS`, `PARENT`, `STRATEGY`, `COOLDOWN`, `DESCRIPTION` and `LABELS`, in that order, and allocation columns are `ID`, `CIDR`, `CREATED_AT`, `DESCRIPTION` and `LABELS`
- **AND** pool family is displayed as `IPv4` or `IPv6`; absent parents, cooldowns, descriptions and label sets display as `-`; labels are displayed in ascending key order, separated by commas

#### Scenario: CLI-R008.S3 Named ranges in pool tables

- **GIVEN** a pool displayed in table output
- **WHEN** its `RANGES` column is written
- **THEN** each range appears as `name=CIDR`, with entries separated by commas

### Requirement: CLI-R009 Command parsing, output selection and help

The CLI SHALL accept only `json` or `table` for the global `--output` / `-o` flag, reject malformed invocations with status `2`, and print help with status `0` for explicit help and bare root or group invocations without needing a backend.

#### Scenario: CLI-R009.S1 Invalid output format

- **GIVEN** an executable command
- **WHEN** the operator selects an output format other than `json` or `table` through `--output` or `-o`
- **THEN** the command exits with status `2` and an output-format diagnostic
- **AND** explicit help, bare root and bare command-group invocations ignore the output flag, print help and exit with status `0`

#### Scenario: CLI-R009.S2 Malformed invocation

- **GIVEN** an unknown command, unknown subcommand, unknown flag, missing required positional argument or extra positional argument
- **WHEN** the invocation is parsed
- **THEN** the CLI writes a diagnostic to stderr and exits with status `2`

#### Scenario: CLI-R009.S3 Explicit help without a backend

- **GIVEN** no backend configuration
- **WHEN** the user runs `--help`, the bare `pool` command or `alloc release --help`
- **THEN** the command prints help to stdout and exits with status `0`

#### Scenario: CLI-R009.S4 Bare root and alloc group

- **GIVEN** no backend configuration
- **WHEN** the user invokes the bare root command or the bare `alloc` group
- **THEN** the CLI prints help and exits with status `0`

### Requirement: CLI-R010 Version command

The CLI SHALL report its build version through `version` without needing a backend.

#### Scenario: CLI-R010.S1 Version without a backend

- **GIVEN** no backend configuration
- **WHEN** the user runs `version`
- **THEN** the command succeeds and prints the CLI version
- **AND** `version -o json` succeeds and emits an object whose sole key is `version`

#### Scenario: CLI-R010.S2 Build-time version

- **GIVEN** a build without an injected version
- **WHEN** the user runs `version`
- **THEN** it reports `dev`
- **AND** a version supplied at build time through `-ldflags "-X main.version=..."` is reported instead

### Requirement: CLI-R011 Validation failures and diagnostics

The CLI SHALL report library validation failures with status `2`, write diagnostics to stderr with a single `ipam: ` prefix, and append the usage hint to every status `2` failure.

#### Scenario: CLI-R011.S1 Library validation errors exit 2

- **GIVEN** input rejected by the library as `ErrInvalidArgument` or `ErrInvalidCIDR`, including malformed pool IDs, invalid allocation IDs, an explicit CIDR outside a pool and a prefix length beyond the address family
- **WHEN** the CLI executes the operation
- **THEN** it exits with status `2` and prints an error
- **AND** when the library returns one joined local-validation error for an `alloc create` request, the CLI prints the outer `invalid_request` line prefixed with `ipam: ` and every joined cause in deterministic newline-separated order on stderr, as one failure block with no allocation output
- **AND** when the joined causes match `ErrInvalidArgument`, `ErrInvalidCIDR` or both, the aggregate exits with status `2`

#### Scenario: CLI-R011.S2 Prefix is not doubled

- **GIVEN** a library error already prefixed with `ipam: `
- **WHEN** the CLI reports it to stderr
- **THEN** the prefix is not duplicated as `ipam: ipam: `

#### Scenario: CLI-R011.S3 Out-of-pool request diagnostic

- **GIVEN** an explicit allocation outside its pool or a prefix length shorter than its pool
- **WHEN** the CLI rejects the request
- **THEN** it exits with status `2` and prints the library diagnostic defined in `ERRORS-R005.S1` or `ERRORS-R005.S2`

#### Scenario: CLI-R011.S4 Usage hint

- **GIVEN** a failed command
- **WHEN** its exit status is `2`, including library validation failures
- **THEN** stderr also includes `Run 'ipam --help' for usage.`
- **AND** failures with other exit statuses do not receive that hint

#### Scenario: CLI-R011.S5 Host bits in an allocation CIDR

- **GIVEN** an otherwise valid `alloc create` command with one `--cidr` whose range contains host bits
- **WHEN** the operator runs the command
- **THEN** it exits with status `2` and writes a diagnostic naming the same masked-network correction as the library error defined in `VALIDATION-R008`
- **AND** the range is neither accepted nor normalized and no successful allocation result is emitted

### Requirement: CLI-R012 Exit statuses for operation failures

The CLI SHALL exit with `0` on success, `3` for not found, `4` for conflict, `5` for pool exhaustion and `1` for any other failure, reserving `6` for a failed doctor check.

#### Scenario: CLI-R012.S1 Not found

- **GIVEN** a pool or allocation that does not exist
- **WHEN** the operator requests it
- **THEN** the CLI exits with status `3` and a not-found diagnostic

#### Scenario: CLI-R012.S2 Conflicts

- **GIVEN** an operation refused because a pool is not empty, a different pool already occupies the requested ID, or an allocation overlaps an existing reservation
- **WHEN** the CLI executes the operation
- **THEN** it exits with status `4` and exposes the corresponding `pool_not_empty`, `pool_exists` or `overlap` reason

#### Scenario: CLI-R012.S3 Exhaustion and cooldown

- **GIVEN** a pool that cannot satisfy an allocation
- **WHEN** the operator attempts to allocate
- **THEN** the CLI exits with status `5`
- **AND** when strict cooldown prevents reuse, the diagnostic includes `(cooldown)` and indicates when reuse becomes possible

#### Scenario: CLI-R012.S4 Other failures

- **GIVEN** an operation failing for a reason outside the usage, not-found, conflict, exhaustion or doctor-failure categories
- **WHEN** the CLI reports the error
- **THEN** it exits with status `1`, and fetching a pool with an unsupported schema is one such failure

#### Scenario: CLI-R012.S5 Retry contention

- **GIVEN** an operation using the library's default retry budget, which the CLI has no flag to change
- **WHEN** the operation exhausts its retries under contention
- **THEN** the CLI exits with status `4` and a `contention` diagnostic

#### Scenario: CLI-R012.S6 Persistently incomplete pool outside create

- **GIVEN** a persistently incomplete pool
- **WHEN** an operation other than `pool create` exhausts its retries with the `pool_incomplete` / `ErrNotFound` variant defined in `CONCURRENCY-R004.S2`
- **THEN** the CLI exits with status `3` and a `pool_incomplete` diagnostic

#### Scenario: CLI-R012.S7 Persistently incomplete pool on create

- **GIVEN** a persistently incomplete pool
- **WHEN** `pool create` exhausts its retries with the `pool_incomplete` / `ErrConflict` variant defined in `ERRORS-R009.S1`
- **THEN** the CLI exits with status `4` and a `pool_incomplete` diagnostic

#### Scenario: CLI-R012.S8 Interrupted operation

- **GIVEN** an in-flight operation
- **WHEN** an interrupt (`SIGINT`) or `SIGTERM` cancels it
- **THEN** the CLI stops the operation and exits with status `1`

### Requirement: CLI-R013 Doctor invocation

The `doctor` command SHALL accept no positional arguments and repeatable `--expect-write POOL` and `--expect-no-write POOL` expectations, rejecting invalid invocations with status `2` before probing the backend.

#### Scenario: CLI-R013.S1 Positional argument

- **GIVEN** an operator supplies a positional argument to `doctor`
- **WHEN** the command validates its arguments
- **THEN** it exits with usage code `2` without performing a write probe

#### Scenario: CLI-R013.S2 Conflicting expectations

- **GIVEN** the same pool is named in both `--expect-write` and `--expect-no-write`
- **WHEN** doctor validates expectations
- **THEN** it rejects the conflicting expectations with usage code `2` and performs no writes

#### Scenario: CLI-R013.S3 Invalid expectation pool name

- **GIVEN** an expectation names an empty pool ID, `.`, `..`, or an ID containing a forward slash or backslash
- **WHEN** doctor validates expectations
- **THEN** it rejects the name with usage code `2` before opening or probing the backend

### Requirement: CLI-R014 Doctor backend check

Doctor SHALL check backend reachability by listing pools and reading one sampled pool document, and SHALL stop the diagnosis after a failed backend check.

#### Scenario: CLI-R014.S1 Empty backend

- **GIVEN** the backend's pool listing contains no recognized pool documents and no pools are named in expectations
- **WHEN** doctor checks the backend
- **THEN** the backend check is `PASS` without requiring a pool-document read, protection and namespace checks still run, and there are no write-probe or fragmentation rows

#### Scenario: CLI-R014.S2 Pool discovery and sampling

- **GIVEN** a pool listing containing direct `pools/<id>.json` documents alongside nested keys, empty IDs or non-JSON keys
- **WHEN** doctor checks backend reachability
- **THEN** only direct, non-empty pool document names count as discovered pools
- **AND** readability is sampled from the first discovered document rather than verified for every discovered pool

#### Scenario: CLI-R014.S3 Listing fails

- **GIVEN** listing pools fails through a connectivity error or access denial
- **WHEN** doctor runs
- **THEN** the backend check is `FAIL`, the command exits `6` and no writes are attempted

#### Scenario: CLI-R014.S4 Sampled pool unreadable

- **GIVEN** the pool listing succeeds but the sampled pool document cannot be read
- **WHEN** doctor checks the backend
- **THEN** the backend check is `FAIL` and the command exits `6`

#### Scenario: CLI-R014.S5 Failed backend check ends the diagnosis

- **GIVEN** the backend check fails while listing pools or reading the sampled pool document
- **WHEN** doctor finishes the diagnosis
- **THEN** the report contains only the `backend-classification` check and the `backend` check with status `FAIL`, and result `fail`
- **AND** no data-protection, hierarchical-namespace, write-probe or fragmentation rows are emitted, backend inspection is skipped and no writes are attempted

### Requirement: CLI-R015 Doctor data-protection check

Doctor SHALL report `data-protection` as `PASS` when versioning or soft delete is enabled, `FAIL` when both are disabled or inspection errors, and `WARN` when protection cannot be confirmed.

#### Scenario: CLI-R015.S1 Protection enabled

- **GIVEN** backend inspection reports either versioning or soft delete enabled
- **WHEN** doctor checks data protection
- **THEN** the data-protection check is `PASS`

#### Scenario: CLI-R015.S2 Protection disabled

- **GIVEN** backend inspection reports both versioning and soft delete disabled
- **WHEN** doctor checks data protection
- **THEN** the data-protection check is `FAIL` and the command exits `6`

#### Scenario: CLI-R015.S3 Protection unknown

- **GIVEN** no protection feature is confirmed enabled, at least one protection property is unknown, and no other check fails
- **WHEN** doctor checks data protection
- **THEN** the data-protection check is `WARN` and the command exits `0`

#### Scenario: CLI-R015.S4 File backend

- **GIVEN** a healthy `file://` backend with a readable pool
- **WHEN** an operator runs doctor expecting that pool to be writable
- **THEN** data protection is a `WARN` described as not applicable to file backends, the pool write probe is `PASS` and the command exits `0`

#### Scenario: CLI-R015.S5 Inspection error

- **GIVEN** backend inspection returns an error
- **WHEN** doctor checks protection
- **THEN** the data-protection check is `FAIL` and the command exits `6`

### Requirement: CLI-R016 Doctor hierarchical-namespace check

Doctor SHALL report `hierarchical-namespace` as `FAIL` when enabled, `PASS` when disabled and `WARN` when unknown or not inspectable, without letting missing inspection stop later checks.

#### Scenario: CLI-R016.S1 Namespace states

- **GIVEN** otherwise non-failing checks and a backend namespace property reported as enabled, disabled or unknown
- **WHEN** doctor checks hierarchical namespace
- **THEN** that check is respectively `FAIL`, `PASS` or `WARN`
- **AND** the enabled case exits `6` and the other cases exit `0`

#### Scenario: CLI-R016.S2 No inspection interface

- **GIVEN** an otherwise healthy backend that provides no inspection interface
- **WHEN** doctor runs
- **THEN** both data-protection and hierarchical-namespace checks are `WARN` and the command exits `0`

#### Scenario: CLI-R016.S3 Inspection fails after reachability

- **GIVEN** backend reachability succeeds but inspection fails
- **WHEN** doctor continues its diagnosis
- **THEN** hierarchical namespace is `WARN` because it could not be determined
- **AND** pool write probes and fragmentation checks still run despite the failed data-protection check

### Requirement: CLI-R017 Doctor write probes

Doctor SHALL probe each selected pool's write access with at most one deliberately non-matching conditional write to its authoritative allocation-state document, without changing stored data or creating or deleting objects, and SHALL skip every write probe for an unverified backend without consent.

#### Scenario: CLI-R017.S1 Healthy backend passes without changing data

- **GIVEN** an otherwise healthy backend, a readable and writable pool whose fragmentation statistics do not trigger a warning, and conditional writes that are honoured
- **WHEN** an operator runs `doctor --expect-write POOL -o json`
- **THEN** the report has result `pass`, the backend, data-protection, hierarchical-namespace and pool write-probe checks are `PASS`, and the exit code is `0`
- **AND** the authoritative allocation-state bytes and version remain unchanged

#### Scenario: CLI-R017.S2 Expectation matches

- **GIVEN** otherwise non-failing checks and a readable pool whose actual write permission matches `--expect-write POOL` or `--expect-no-write POOL`
- **WHEN** doctor probes that pool
- **THEN** its write-probe check is `PASS` with detail `write allowed; conditional writes honoured` for expected write access or `write denied` for expected write denial, and the command exits `0`

#### Scenario: CLI-R017.S3 Expectation contradicted

- **GIVEN** a readable pool whose actual write permission contradicts `--expect-write POOL` or `--expect-no-write POOL`
- **WHEN** doctor probes that pool
- **THEN** its write-probe check is `FAIL` with detail `write denied, but --expect-write was given` or `write allowed, but --expect-no-write was given`, respectively, and the command exits `6`

#### Scenario: CLI-R017.S4 Write denied without expectation

- **GIVEN** otherwise non-failing checks, a readable authoritative allocation-state document, and an identity denied write access to a pool with no explicit expectation
- **WHEN** doctor probes that pool
- **THEN** the write-probe check is `PASS` with detail `write denied` and the command exits `0`

#### Scenario: CLI-R017.S5 Allocation state absent or unreadable

- **GIVEN** a selected pool's authoritative allocation-state document is absent or unreadable, including a pool named by `--expect-write`
- **WHEN** doctor attempts its write probe
- **THEN** that probe is skipped with `WARN` and no write is made to that pool
- **AND** with no failed checks, the report result is `warn` and the exit code is `0`

#### Scenario: CLI-R017.S6 Conditional write ignored

- **GIVEN** a backend accepts the probe's deliberately non-matching conditional write
- **WHEN** doctor probes a readable allocation-state document
- **THEN** the write-probe check is `FAIL`, its detail identifies ignored conditional writes, the command exits `6`, and stderr reports the failed-check count

#### Scenario: CLI-R017.S7 Unexpected probe error

- **GIVEN** a conditional-write probe returns an error other than a version-precondition failure or access denial
- **WHEN** doctor classifies that probe
- **THEN** the write-probe check is `FAIL` and the command exits `6`

#### Scenario: CLI-R017.S8 Probe bounds

- **GIVEN** a diagnosis of selected pools
- **WHEN** doctor runs its write probes
- **THEN** it issues at most `1` conditional-write probe per selected pool, sent only to the legacy `reservations/<pool>.json` document before the allocation-state migration or to `allocations/<pool>.json` after it, and never to the pool document or any other key
- **AND** it issues `0` probes for a pool whose authoritative allocation state cannot be read, `0` object-creation operations, `0` object-deletion operations and `0` access-propagation retry opt-ins

#### Scenario: CLI-R017.S9 Write probes skipped without consent

- **GIVEN** an unverified backend without consent and readable pools, including pools named in write-permission expectations
- **WHEN** doctor runs in table or JSON output mode
- **THEN** it performs zero write-probe operations, reports that those checks were skipped because the backend is unverified and no opt-in was supplied, and continues the available read-only checks
- **AND** the `backend-classification` check stays `FAIL` rather than a skipped probe counting as a successful test

### Requirement: CLI-R018 Doctor pool selection and ordering

Doctor SHALL diagnose the union of discovered pools and pools named in expectations once each, in a fixed check order.

#### Scenario: CLI-R018.S1 Selection, deduplication and order

- **GIVEN** a successful backend check, discovered pools and repeatable permission expectations
- **WHEN** doctor selects and reports pools
- **THEN** it includes the union of discovered and explicitly named pools, diagnoses each distinct pool once and accepts repeated identical expectations
- **AND** it emits global checks first, then all write probes in sorted pool-ID order, then all fragmentation checks in the same order

### Requirement: CLI-R019 Doctor fragmentation statistics

Doctor SHALL report a `fragmentation` check per selected pool with utilization, free space, reference-length capacity, strategy, cooldown and a free-block histogram.

#### Scenario: CLI-R019.S1 Healthy pool

- **GIVEN** a healthy pool with an automatically selected reference prefix length
- **WHEN** doctor reports fragmentation
- **THEN** the fragmentation check is `PASS`, and its single-line detail includes utilization, free and total addresses, largest free prefix length and reference allocation metrics
- **AND** its JSON statistics include counts, reference length, strategy, cooldown and a free-block histogram

#### Scenario: CLI-R019.S2 No reference prefix length

- **GIVEN** a pool whose statistics have no reference prefix length
- **WHEN** doctor reports fragmentation
- **THEN** the check is `PASS`, its detail omits allocatable-capacity and index clauses, and JSON statistics report reference length `0` and an empty fragmentation-index string

#### Scenario: CLI-R019.S3 Active cooling reported separately

- **GIVEN** a pool has an active cooling range
- **WHEN** doctor reports fragmentation
- **THEN** the detail includes the active cooling count separately from the geometric allocation metrics, which treat cooling ranges as defined in `POOLS-R028.S2`
- **AND** the cooling clause disappears after expiry

#### Scenario: CLI-R019.S4 No free blocks

- **GIVEN** a pool has no free blocks
- **WHEN** doctor formats its available statistics
- **THEN** the detail uses `none` for largest free block and free-block histogram, while JSON uses an empty `largest_free` string and an empty `free_blocks` array

#### Scenario: CLI-R019.S5 Number formatting

- **GIVEN** available fragmentation statistics
- **WHEN** doctor formats them
- **THEN** utilization is a percentage with `1` decimal place in human-readable detail and a fraction with `4` decimal places in JSON
- **AND** a present fragmentation index uses `2` decimal places in both formats

### Requirement: CLI-R020 Doctor fragmentation warnings

Doctor SHALL warn, never fail, on a fragmented pool or on statistics it cannot compute.

#### Scenario: CLI-R020.S1 Fragmented pool warns

- **GIVEN** otherwise non-failing checks and a pool at or beyond the fragmentation warning boundary
- **WHEN** doctor reports fragmentation
- **THEN** JSON shows the fragmentation row as `WARN`, the report result is `warn`, the command exits `0`, and the table ends with `RESULT: warn`

#### Scenario: CLI-R020.S2 Warning boundary

- **GIVEN** fragmentation statistics are available
- **WHEN** doctor evaluates the warning boundary
- **THEN** an index of exactly `0.5` with capacity exactly `4` is sufficient for `WARN`
- **AND** capacity below `4`, an index below `0.5`, or an unavailable index leaves the fragmentation check `PASS`

#### Scenario: CLI-R020.S3 Unsupported schema

- **GIVEN** a pool's statistics cannot be decoded because of an unsupported schema and no other check fails
- **WHEN** doctor reports fragmentation
- **THEN** that row is `WARN`, describes an unsupported schema without statistics, the report result is `warn` and the command exits `0`

#### Scenario: CLI-R020.S4 Not found or read error

- **GIVEN** statistics fail because the pool is not found or because of another read error
- **WHEN** doctor reports fragmentation
- **THEN** it emits `WARN` without statistics and identifies the failure only as `not found` or `read error`, respectively, without the underlying error text
- **AND** a statistics failure never makes that row `FAIL`

### Requirement: CLI-R021 Doctor report and exit status

Doctor SHALL render a table by default or JSON with `-o json`, aggregate check statuses into a `pass`, `warn` or `fail` result, and exit `6` when any check fails.

#### Scenario: CLI-R021.S1 Table report

- **GIVEN** an operator has not selected JSON output
- **WHEN** doctor renders its report
- **THEN** stdout contains a table with `CHECK`, `POOL`, `STATUS` and `DETAIL` columns, including the pool write-probe row, shows `-` as a global check's pool, and ends with `RESULT: <result>`

#### Scenario: CLI-R021.S2 JSON report schema

- **GIVEN** an operator selects `-o json`
- **WHEN** doctor renders a report
- **THEN** stdout is an object with lowercase `result` (`pass`, `warn` or `fail`) and a `checks` array whose items have `check`, uppercase `status` (`PASS`, `WARN` or `FAIL`), `detail`, a `pool` field absent for global checks, and `stats` present only for a successfully computed fragmentation check
- **AND** check names are `backend-classification`, `backend`, `data-protection`, `hierarchical-namespace`, `write-probe`, `fragmentation`, `root-overlap` and `root-registry`, with the classification check defined in `CLI-R023` and the root-pool checks in `CLI-R024`
- **AND** `stats` has `utilization`, `total`, `free`, `allocatable`, `capacity`, `fragmentation_index`, `largest_free`, `free_blocks`, `reference_length`, `strategy` and `cooldown`; counts are decimal strings, utilization is a fractional string, the index is a fixed-decimal string, `reference_length` is an integer, each `free_blocks` item has integer `prefix_length` and `count`, and `largest_free` is the full CIDR
- **AND** without a reference length, `allocatable`, `capacity` and `fragmentation_index` are empty strings, an unavailable index is an empty string, and `cooldown` is `none` or `<mode> <Go duration>`, for example `strict 1h0m0s`

#### Scenario: CLI-R021.S3 Result aggregation

- **GIVEN** completed check results and successful report rendering
- **WHEN** doctor determines the report outcome
- **THEN** any `FAIL` takes precedence and yields result `fail` with exit `6`, and stderr shows `ipam: doctor: <N> check(s) failed`, where N is the number of `FAIL` checks
- **AND** otherwise any `WARN` yields result `warn` with exit `0`, and an all-`PASS` report yields result `pass` with exit `0`

#### Scenario: CLI-R021.S4 Output write failure

- **GIVEN** report output cannot be written
- **WHEN** doctor renders JSON or flushes and completes its table
- **THEN** the command exits `1` with the output error on stderr, even when the report contains `FAIL` checks

#### Scenario: CLI-R021.S5 Operational error details

- **GIVEN** a pool-listing, sampled pool-read, inspection, non-not-found allocation-state-read or unexpected probe error occurs
- **WHEN** doctor reports that check
- **THEN** the detail identifies the failed operation and includes the underlying error message

### Requirement: CLI-R022 Unverified-backend consent

The CLI SHALL refuse an unverified backend before performing the requested store operation unless the operator consents through `--allow-unverified-backend` or `IPAM_ALLOW_UNVERIFIED_BACKEND=true`, with an explicit flag value taking precedence, and SHALL then emit exactly one support-risk warning line to stderr per invocation without echoing the configuration.

#### Scenario: CLI-R022.S1 Commands refuse without consent

- **GIVEN** an unverified selection supplied through either `--backend` or `IPAM_BACKEND`, no consent flag, and `IPAM_ALLOW_UNVERIFIED_BACKEND` absent or `false`
- **WHEN** an operator runs an ordinary backend-using command
- **THEN** it exits unsuccessfully before performing the requested store operation and explains the opt-in and documentation location

#### Scenario: CLI-R022.S2 Flag or environment consent

- **GIVEN** a reachable unverified backend and an otherwise successful command
- **WHEN** an operator supplies `--allow-unverified-backend` with the environment setting absent or `false`, or sets `IPAM_ALLOW_UNVERIFIED_BACKEND=true` without a consent flag
- **THEN** the command proceeds normally and emits exactly one support-risk warning line to stderr

#### Scenario: CLI-R022.S3 Explicit false flag overrides environment consent

- **GIVEN** an unverified backend and `IPAM_ALLOW_UNVERIFIED_BACKEND=true`
- **WHEN** the operator explicitly supplies `--allow-unverified-backend=false`
- **THEN** ordinary access is refused and no requested store operation is performed

#### Scenario: CLI-R022.S4 Single warning with required content

- **GIVEN** an allowed unverified invocation that opens the backend more than once or requests JSON output
- **WHEN** the command runs
- **THEN** it emits only one support-risk warning line to stderr, identifies that conditional creation, replacement and deletion must be enforced, names the opt-in, links to the support documentation and leaves stdout in its requested format

#### Scenario: CLI-R022.S5 Diagnostics disclose no configuration

- **GIVEN** private-looking endpoint, bucket, prefix and credential markers in accepted or rejected configuration
- **WHEN** refusal, warning or classification-check text is produced
- **THEN** no marker or configured URL is echoed
- **AND** the support documentation link remains present in unverified-backend refusal and warning text

### Requirement: CLI-R023 Doctor backend-classification check

Doctor SHALL report `backend-classification` as `PASS` for a verified backend, `WARN` for an unverified backend with consent and `FAIL` for an unverified backend without consent, in table and JSON output, and SHALL still run its read-only checks after that failure.

#### Scenario: CLI-R023.S1 Verified backend passes

- **GIVEN** a verified backend
- **WHEN** doctor runs
- **THEN** its `backend-classification` check is `PASS` in table and JSON output, while other checks independently determine the report result

#### Scenario: CLI-R023.S2 Allowed unverified backend warns

- **GIVEN** an unverified backend and explicit consent
- **WHEN** doctor runs
- **THEN** its `backend-classification` check is `WARN` in both output formats and the backend remains classified as unverified

#### Scenario: CLI-R023.S3 Unverified backend without consent fails

- **GIVEN** an unverified backend without consent whose read-only checks can otherwise complete
- **WHEN** doctor runs
- **THEN** its `backend-classification` check is `FAIL` in both output formats
- **AND** the read-only checks still run and their results are included

### Requirement: CLI-R024 Doctor root-pool checks

Doctor SHALL report same-store, same-family overlap among usable root pools in a `root-overlap` check and any inconsistency between stored overlap-protection state and the usable root pools in a `root-registry` check.

#### Scenario: CLI-R024.S1 Overlapping roots reported

- **GIVEN** a store that contains two overlapping usable root pools in the same address family
- **WHEN** doctor checks the store
- **THEN** its `root-overlap` check reports the overlap with enough information to identify both affected pools

#### Scenario: CLI-R024.S2 Inconsistent protection state reported

- **GIVEN** a store in which stored overlap-protection state is inconsistent with the usable root pools
- **WHEN** doctor checks the store
- **THEN** its `root-registry` check reports the inconsistency

### Requirement: CLI-R025 Pool range update flags

The CLI SHALL let `pool update <id>` change a pool's named ranges through repeatable `--add-range NAME=CIDR`, `--remove-range NAME` and `--rename-range OLD=NEW` mutators or through an explicit whole-set replacement with `--replace-ranges` and repeatable `--range NAME=CIDR`, resolving them into one complete range set for a single library range update.

#### Scenario: CLI-R025.S1 Add, remove and rename ranges

- **GIVEN** a migrated root pool
- **WHEN** the operator runs `pool update <id>` with `--add-range NAME=CIDR`, `--remove-range NAME` or `--rename-range OLD=NEW`
- **THEN** the CLI applies the mutators to the pool's current range set and submits the resulting complete set as one range update
- **AND** the command displays the updated pool, whose ranges follow `POOLS-R013.S1`, `POOLS-R013.S3`, `POOLS-R016.S2` and `POOLS-R016.S4`

#### Scenario: CLI-R025.S2 Replace the complete range set

- **GIVEN** a migrated root pool
- **WHEN** the operator runs `pool update <id> --replace-ranges` with one or more `--range NAME=CIDR` flags
- **THEN** the supplied entries form the complete new range set, so a current name that is not supplied is removed
- **AND** the command displays the updated pool, whose ranges follow `POOLS-R016.S3` and `POOLS-R016.S5`

### Requirement: CLI-R026 Range flag usage errors

The CLI SHALL reject with status `2` a `pool update` invocation that combines range flags with policy or metadata flags, misuses `--replace-ranges` or `--range`, or supplies range mutators or values that cannot resolve to one complete range set.

#### Scenario: CLI-R026.S1 Range flags with policy or metadata flags

- **GIVEN** a `pool update` invocation
- **WHEN** it combines any range flag with `--description`, `--label`, `--strategy` or a cooldown flag
- **THEN** the CLI exits with status `2` and a diagnostic
- **AND** no range, policy or metadata change is applied

#### Scenario: CLI-R026.S2 Replacement flag misuse

- **GIVEN** a `pool update` invocation
- **WHEN** `--replace-ranges` has no `--range`, `--range` appears without `--replace-ranges`, or `--replace-ranges` is combined with `--add-range`, `--remove-range` or `--rename-range`
- **THEN** the CLI exits with status `2` and a diagnostic, and the pool's ranges are unchanged

#### Scenario: CLI-R026.S3 Mutators that do not resolve

- **GIVEN** a `pool update` invocation with range mutators
- **WHEN** a removal names a range the pool does not have, one range is both removed and renamed, or the resulting set would contain a duplicate name
- **THEN** the CLI exits with status `2` and a diagnostic, and the pool's ranges are unchanged

#### Scenario: CLI-R026.S4 Malformed range value

- **GIVEN** a `pool update` invocation
- **WHEN** an `--add-range` or `--range` value is not of the form `NAME=CIDR` with a parsable CIDR
- **THEN** the CLI exits with status `2` and a diagnostic that does not echo the supplied value

### Requirement: CLI-R027 Range update failure statuses

The CLI SHALL report a range update rejected by the library with the library's reason on stderr, exiting with status `2` for validation failures and status `4` for conflicts.

#### Scenario: CLI-R027.S1 Invalid range set

- **GIVEN** a migrated root pool
- **WHEN** a range update is rejected for an invalid name, an invalid range request, an address-family mismatch, an overlap within the resulting set or an empty resulting set, as defined in `POOLS-R014`
- **THEN** the CLI exits with status `2` and stderr contains `invalid_range_name`, `invalid_range_request`, `address_family_mismatch` or `overlap`, matching the reason the library returns for the same set
- **AND** the pool is unchanged

#### Scenario: CLI-R027.S2 Conflicting range update

- **GIVEN** a migrated pool
- **WHEN** a range update is rejected because it removes address space in use as defined in `POOLS-R017.S1`, targets a child pool as defined in `POOLS-R020.S2`, or adds a CIDR overlapping another root as defined in `POOLS-R015.S1`
- **THEN** the CLI exits with status `4` and stderr contains `range_in_use`, `unsupported_child_range_update` or `overlap`, respectively
- **AND** the pools and allocations are unchanged

### Requirement: CLI-R028 Ranges migration command

The CLI SHALL run the named-range migration defined in `POOLS-R022` only through `migrate ranges --confirm-all-clients-upgraded` and SHALL display its report as JSON or a table.

#### Scenario: CLI-R028.S1 Confirmation required

- **GIVEN** a backend with pools
- **WHEN** the operator runs `migrate ranges` without `--confirm-all-clients-upgraded`
- **THEN** the CLI exits with status `2` and a diagnostic naming `--confirm-all-clients-upgraded`

#### Scenario: CLI-R028.S2 Migration report

- **GIVEN** a backend with pools that have not been migrated
- **WHEN** the operator runs `migrate ranges --confirm-all-clients-upgraded`
- **THEN** the command exits with status `0` and every pool has named ranges as defined in `POOLS-R022.S1` and `POOLS-R022.S2`
- **AND** JSON output is an object with the keys `migrated`, `unchanged`, `conflicted` and `unresolved`, each a sorted list of pool IDs
- **AND** table output has the columns `MIGRATED`, `UNCHANGED`, `CONFLICTED` and `UNRESOLVED`, each listing pool IDs separated by commas

#### Scenario: CLI-R028.S3 Migration rerun

- **GIVEN** a backend whose pools are already migrated
- **WHEN** the operator runs `migrate ranges --confirm-all-clients-upgraded` again
- **THEN** the command exits with status `0` and reports every pool as `unchanged` and none as `migrated`, as defined in `POOLS-R022.S3`
