# Concurrency and retry

## Purpose

The library lets independent clients and processes share one store of pools and allocations without a shared application lock. It coordinates every change through conditional storage writes, retries contended work within a configurable attempt budget and jittered backoff, and resolves lost write responses by re-reading state. Callers can inject clocks, entropy, sleepers and ID generators, and recover safely after interrupted writers.

| Setting | Default | Change with |
| --- | --- | --- |
| Attempt budget | 8 attempts | `WithMaxAttempts` |
| Retry wait | full jitter in an exponentially growing window between a base and a cap | `WithBackoff` |
| Clock | library default | `WithClock` |
| Entropy | library default | `WithRand` |
| Sleeper | library default | `WithSleeper` |
| Allocation ID generator | lowercase UUIDv7 | `WithIDGenerator` |

## Requirements

### Requirement: Safe sharing between independent writers [CONCURRENCY-R001]

The library SHALL keep ordinary allocations present, non-overlapping and owned by a usable pool incarnation, and each published child pool backed by its own carve-out, when independent clients change the same store concurrently without coordination shared between those clients.

#### Scenario: Cross-process allocations do not overlap [CONCURRENCY-R001.S1]

- **GIVEN** independent processes using clients over the same local storage and a pool with sufficient capacity
- **WHEN** they allocate different IDs concurrently
- **THEN** every successful allocation remains present and their CIDRs do not overlap
- **AND** the client does not require coordination shared between those processes

#### Scenario: Concurrent lifecycle changes keep ownership invariants [CONCURRENCY-R001.S2]

- **GIVEN** independent clients concurrently creating and deleting child pools, allocating and releasing ordinary (non-carve-out) allocations, and changing policy, with no operator carve-out recovery running while a `CreatePool` for that child may still run
- **WHEN** their operations finish
- **THEN** ordinary allocations remain non-overlapping across the parent and child pools, allocations are not left in an unusable pool incarnation, and each published child remains backed by its matching carve-out, without in-process coordination shared between the writers
- **AND** carve-outs (`pool:<child>:<incarnation>`), which intentionally contain child allocations, are excluded from the cross-pool non-overlap guarantee

#### Scenario: Stale requests after a child delete never overlap the parent [CONCURRENCY-R001.S3]

- **GIVEN** create and allocation requests that began against a child pool before another client deleted it
- **WHEN** the stale requests resume and the parent allocates available space
- **THEN** neither a successful stale allocation nor any successfully created child overlaps that parent allocation

#### Scenario: Racing child creators release only their own carve-out [CONCURRENCY-R001.S4]

- **GIVEN** two child creators racing for the same ID
- **WHEN** one loses creation and rolls back
- **THEN** it releases only its own carve-out, preserving the winner's carve-out and preventing a later parent allocation from overlapping the winning child

#### Scenario: Allocation after delete and recreate uses the replacement pool [CONCURRENCY-R001.S5]

- **GIVEN** a prefix-length allocation request that read pool state before its pool was deleted and recreated with sufficient capacity
- **WHEN** the request resumes with attempts remaining and a live context
- **THEN** it retries and succeeds with a CIDR inside the replacement pool rather than the deleted pool

### Requirement: Concurrent pool creation [CONCURRENCY-R002]

The library SHALL resolve concurrent `CreatePool` requests for one pool ID so that equal specifications converge, a single specification wins, and only the creator's own state is published or rolled back.

#### Scenario: Racing creates with equal or different specifications [CONCURRENCY-R002.S1]

- **GIVEN** independent clients racing to create one pool ID with unlimited attempts and a live context
- **WHEN** requests use equal specifications
- **THEN** they converge successfully on the same pool
- **AND** when requests use different specifications, only one specification wins, requests for the other specification fail with `pool_exists`, and the winning pool remains allocatable

#### Scenario: Waiting creator returns the completed pool [CONCURRENCY-R002.S2]

- **GIVEN** a same-specification create request observing another creator's incomplete pool
- **WHEN** the other creator finishes before the next retry
- **THEN** the waiting request returns the completed pool successfully without writing its own pool state

#### Scenario: Publication interrupted by a concurrent delete [CONCURRENCY-R002.S3]

- **GIVEN** a child creator whose in-flight allocation-state document is removed by a concurrent delete before publication completes
- **WHEN** creation resumes with a one-attempt client
- **THEN** it fails with `OpError.Reason` `pool_create_raced` matching `ErrConflict` and removes its child state and carve-out
- **AND** with an eight-attempt budget and no further interference it retries successfully using a fresh incarnation and leaves a usable child backed by exactly its own carve-out

#### Scenario: Lost creation race retries to success [CONCURRENCY-R002.S4]

- **GIVEN** a child-pool creation request with attempts remaining and no further interference
- **WHEN** the request encounters a lost creation race
- **THEN** `CreatePool` retries and later succeeds, returning the created pool with a fresh incarnation, backed by only its own carve-out and usable for allocations

### Requirement: Attempt budget and precondition retries [CONCURRENCY-R003]

The library SHALL retry conditional work that fails its precondition by re-reading and re-evaluating current state, within an attempt budget of 8 attempts by default that `WithMaxAttempts` can change.

#### Scenario: Attempt limit semantics [CONCURRENCY-R003.S1]

- **GIVEN** a caller configuring `WithMaxAttempts(n)`
- **WHEN** a conditional operation requires retries
- **THEN** a positive `n` sets an attempt limit that includes the initial attempt rather than granting `n` additional retries
- **AND** zero removes the count limit, allowing retriable work to continue until success, a non-retriable error, or context completion

#### Scenario: Default attempt budget [CONCURRENCY-R003.S2]

- **GIVEN** a client constructed without `WithMaxAttempts`
- **WHEN** a retriable conditional operation needs retries
- **THEN** it makes at most 8 attempts including the initial attempt
- **AND** this limits attempts, not the total storage calls or elapsed time of a multi-phase public method

#### Scenario: Invalid client is rejected per call [CONCURRENCY-R003.S3]

- **GIVEN** a nil client, a client with no storage backend, or a client configured with a negative maximum-attempt count
- **WHEN** a caller invokes `CreatePool`, `GetPool`, `ListPools`, `UpdatePoolMetadata`, `UpdatePoolPolicy`, `DeletePool`, `Allocate`, `Release` or `UpdateAllocationMetadata`
- **THEN** it fails with `ErrInvalidArgument`
- **AND** `New` itself does not return a construction-time validation error

#### Scenario: Failed precondition re-evaluates current state [CONCURRENCY-R003.S4]

- **GIVEN** an allocation, release, metadata update, policy update or pool deletion whose conditional update or delete fails with `storage.ErrPreconditionFailed` without also matching `storage.ErrUnknownOutcome`
- **WHEN** another attempt is allowed and the context remains live
- **THEN** the client waits according to its backoff settings, reads the current state and re-evaluates the requested change against that state rather than replaying a write based on the rejected version
- **AND** if the retry budget is exhausted instead, it reports exhaustion as defined in `CONCURRENCY-R004.S1`

### Requirement: Exhaustion errors [CONCURRENCY-R004]

The library SHALL report an exhausted attempt budget as an `OpError` whose reason identifies the cause of the last failed attempt.

#### Scenario: Ordinary contention exhaustion [CONCURRENCY-R004.S1]

- **GIVEN** a retriable operation that exhausts its attempt budget with a last cause other than an `incarnation_mismatch` conflict or a pool-creation failure
- **WHEN** the client reports exhaustion
- **THEN** `OpError.Reason` is `contention`, `errors.Is` matches `ErrConflict`, and the last attempt's underlying error remains in the chain

#### Scenario: Incarnation mismatch exhaustion [CONCURRENCY-R004.S2]

- **GIVEN** a retry budget of an operation other than pool creation exhausted with an `incarnation_mismatch` conflict as its last failure
- **WHEN** the client reports that failure
- **THEN** `OpError.Reason` is `pool_incomplete` and `errors.Is` matches `ErrNotFound`, rather than reporting ordinary contention

#### Scenario: Incomplete pool blocks creation [CONCURRENCY-R004.S3]

- **GIVEN** a pool that remains incomplete because one of its paired documents is absent or their incarnations differ
- **WHEN** a caller requests the same pool specification with `WithMaxAttempts(3)`
- **THEN** creation performs two backoff waits, writes nothing, and fails as defined in `ERRORS-R009.S1`

### Requirement: Retry backoff [CONCURRENCY-R005]

The library SHALL wait between attempts for a full-jitter delay drawn from an exponentially growing window bounded by the configured base and cap.

#### Scenario: Configured full-jitter window [CONCURRENCY-R005.S1]

- **GIVEN** positive base and cap durations configured with `WithBackoff`
- **WHEN** a retry delay is requested
- **THEN** the sleeper receives a full-jitter delay between zero and the current delay limit, inclusive
- **AND** the first limit is the smaller of the base and cap, and successive limits double until reaching the cap

#### Scenario: Default backoff window [CONCURRENCY-R005.S2]

- **GIVEN** a client using the default backoff settings
- **WHEN** retry delays are requested
- **THEN** the first retry's requested delay window is 0 to 10 milliseconds inclusive, and successive windows double up to a maximum of 250 milliseconds
- **AND** the bound applies to the requested delay, not to wall-clock scheduling latency

#### Scenario: Non-positive backoff [CONCURRENCY-R005.S3]

- **GIVEN** a backoff base or cap that is zero or negative
- **WHEN** a retry wait is requested with a live context
- **THEN** the sleeper is called with a zero-duration delay without reading jitter entropy

### Requirement: Cancellation and deadlock freedom [CONCURRENCY-R006]

The library SHALL return promptly on context cancellation and SHALL NOT deadlock on self-referencing or mutually referencing pool creation.

#### Scenario: Cancelled context at retry wait [CONCURRENCY-R006.S1]

- **GIVEN** an already-cancelled context
- **WHEN** a retriable client operation reaches its retry wait
- **THEN** the operation returns an error matching `context.Canceled` without invoking the configured sleeper or reading jitter entropy

#### Scenario: Cancelled wait for in-process coordination [CONCURRENCY-R006.S2]

- **GIVEN** same-pool work holding a client's in-process coordination slot
- **WHEN** an allocation request waits with a cancelled context
- **THEN** the request returns an error matching `context.Canceled` without waiting for that slot to become available

#### Scenario: Self and mutual parents [CONCURRENCY-R006.S3]

- **GIVEN** a client asked to create a self-parented pool or concurrently create two pools that name one another as parents
- **WHEN** those requests run
- **THEN** they return without deadlocking the client
- **AND** the self-parented request is rejected as defined in `POOLS-R007.S6`

### Requirement: Client construction and injected dependencies [CONCURRENCY-R007]

The library SHALL construct a client with default clock, entropy, sleeper and allocation ID generator that `New` options can replace.

#### Scenario: Defaults and option order [CONCURRENCY-R007.S1]

- **GIVEN** a storage backend and options passed to `New`
- **WHEN** the client is constructed
- **THEN** its defaults are the system clock, cryptographic entropy, the cancellable default sleeper, and `NewAllocationID` for allocation IDs
- **AND** options apply in argument order, a nil option is ignored, and nil clock, entropy, sleeper or ID-generator callbacks leave the previously configured value unchanged

#### Scenario: Injected clock and ID generator [CONCURRENCY-R007.S2]

- **GIVEN** non-nil functions supplied through `WithClock` and `WithIDGenerator`
- **WHEN** the client needs an allocation creation time or a generated allocation ID
- **THEN** it uses the supplied functions instead of the corresponding defaults

#### Scenario: Injected entropy [CONCURRENCY-R007.S3]

- **GIVEN** a non-nil entropy reader supplied through `WithRand`
- **WHEN** the client needs a new pool incarnation or retry jitter
- **THEN** it obtains entropy from that reader rather than the default source

#### Scenario: Generated ID is stable across retries [CONCURRENCY-R007.S4]

- **GIVEN** an `Allocate` call with an empty allocation ID and a configured ID generator returning a valid ID
- **WHEN** conditional-write failures require retries
- **THEN** the generator is invoked once for that call and the same generated ID is used throughout its attempts

### Requirement: Sleeper and entropy failures [CONCURRENCY-R008]

The library SHALL pass retry waits to the configured sleeper and SHALL preserve sleeper and entropy errors as identifiable causes.

#### Scenario: Custom sleeper [CONCURRENCY-R008.S1]

- **GIVEN** a custom `WithSleeper` callback
- **WHEN** the client requests a retry wait
- **THEN** the callback receives the retry context and computed delay
- **AND** an error returned by the callback remains identifiable as the cause of the failed wait

#### Scenario: Failing entropy reader [CONCURRENCY-R008.S2]

- **GIVEN** an injected entropy reader that fails while supplying a new incarnation or retry jitter
- **WHEN** that entropy is required
- **THEN** the failure preserves the reader error as a wrapped cause, with `generate incarnation` or `retry jitter` context respectively, rather than silently substituting another entropy source

### Requirement: Closing a client [CONCURRENCY-R009]

The library SHALL close the storage backend owned by a client when the caller invokes `Close`.

#### Scenario: Close delegates to the backend [CONCURRENCY-R009.S1]

- **GIVEN** a client whose backend may implement `io.Closer`
- **WHEN** the caller invokes `Close`
- **THEN** the client calls the backend's `Close` and returns its error if that interface is implemented, otherwise it returns nil
- **AND** the caller must not use the client afterwards

### Requirement: Terminal storage errors [CONCURRENCY-R010]

The library SHALL return storage errors that are not retriable without a retry wait and with their original cause intact.

#### Scenario: Storage not-found translation [CONCURRENCY-R010.S1]

- **GIVEN** a storage error being translated for a failed client operation
- **WHEN** it matches `storage.ErrNotFound`
- **THEN** the caller receives an `OpError` matching the library's `ErrNotFound` with the supplied operation and resource context
- **AND** an error not matching `storage.ErrNotFound` is returned unchanged

#### Scenario: Parent read errors stay unchanged [CONCURRENCY-R010.S2]

- **GIVEN** a child-pool creation request whose parent read fails with access denied or cancellation
- **WHEN** the failure is returned
- **THEN** it still matches the original storage or context error and is not converted into a `parent_carve_missing` conflict

#### Scenario: Ordinary backend write errors are terminal [CONCURRENCY-R010.S3]

- **GIVEN** a conditional storage write for a pool or allocation operation that returns an ordinary backend error, such as `storage.ErrAccessDenied`, without matching `storage.ErrPreconditionFailed`, `storage.ErrUnknownOutcome` or `storage.ErrNotFound`
- **WHEN** the client handles that failure
- **THEN** the operation fails with the backend cause preserved and does not schedule another attempt or a retry wait for that write

### Requirement: Unknown outcomes for allocation and release [CONCURRENCY-R011]

The library SHALL resolve a `storage.ErrUnknownOutcome` from an allocation or release write by reading the stored state, returning success only when that state confirms the requested change.

#### Scenario: Committed allocation is confirmed [CONCURRENCY-R011.S1]

- **GIVEN** an allocation write that reports `storage.ErrUnknownOutcome`
- **WHEN** the subsequent read finds an allocation under the requested ID with the same canonical allocation request
- **THEN** `Allocate` returns that observed allocation successfully

#### Scenario: Different request under the same ID [CONCURRENCY-R011.S2]

- **GIVEN** an allocation write reporting `storage.ErrUnknownOutcome` together with a failed precondition, while the stored allocation under the requested ID describes a different request
- **WHEN** the client resolves that result
- **THEN** it reports an `id_reused` conflict rather than treating the other allocation as confirmation of success

#### Scenario: Allocation not found after unknown outcome [CONCURRENCY-R011.S3]

- **GIVEN** an allocation write that reports `storage.ErrUnknownOutcome`
- **WHEN** confirmation returns `ErrNotFound` for the allocation or pool
- **THEN** the client waits and starts a fresh attempt with the same allocation ID if the budget permits, and on the final allowed attempt instead fails with `OpError.Reason` `contention` matching `ErrConflict`
- **AND** if confirmation returns another error, the client returns that error without a retry wait for the ambiguous write

#### Scenario: Committed release is confirmed [CONCURRENCY-R011.S4]

- **GIVEN** a release write that reports `storage.ErrUnknownOutcome`
- **WHEN** a subsequent read of a usable pool confirms that the allocation ID is absent
- **THEN** `Release` returns success

#### Scenario: Release not confirmed [CONCURRENCY-R011.S5]

- **GIVEN** a release write that reports `storage.ErrUnknownOutcome`
- **WHEN** confirmation still finds the allocation present or reports an `incarnation_mismatch` conflict
- **THEN** the client waits and starts a fresh attempt if the budget permits, and on the final allowed attempt instead fails with `OpError.Reason` `contention` matching `ErrConflict`
- **AND** other confirmation-read errors, including `ErrNotFound`, are returned without that retry wait

### Requirement: Unknown outcomes for pool creation [CONCURRENCY-R012]

The library SHALL treat an ambiguous `CreatePool` document write as its own only when a confirmation read finds the document carrying this call's incarnation.

#### Scenario: Lost create response is confirmed [CONCURRENCY-R012.S1]

- **GIVEN** a pool creation whose storage create reports `storage.ErrUnknownOutcome` without also reporting `storage.ErrPreconditionFailed`
- **WHEN** the confirmation read finds the document carrying this call's incarnation
- **THEN** `CreatePool` accepts that document as its own completed write and continues publication
- **AND** if the remaining publication and verification succeed, it returns the created pool rather than failing merely because the write response was lost

#### Scenario: Allocation-state document not owned [CONCURRENCY-R012.S2]

- **GIVEN** `CreatePool` cannot establish ownership of its allocation-state document because the create reports `storage.ErrPreconditionFailed` (including an error also matching `storage.ErrUnknownOutcome`), or because an unknown-outcome confirmation finds the document absent or carrying another incarnation
- **WHEN** the attempt ends in that incomplete-create condition
- **THEN** the client waits and re-reads pool state if the budget permits, and if that condition remains through exhaustion it fails with `OpError.Reason` `pool_incomplete` matching `ErrConflict` rather than treating the ambiguous create as success
- **AND** a confirmation read or decode error instead ends creation with that error

#### Scenario: Pool document not owned [CONCURRENCY-R012.S3]

- **GIVEN** `CreatePool` owns its allocation-state document but cannot establish ownership of the pool document because its create reports `storage.ErrPreconditionFailed` (including an error also matching `storage.ErrUnknownOutcome`), or because an unknown-outcome confirmation finds the pool document absent or carrying another incarnation
- **WHEN** cleanup of this call's allocation-state document succeeds
- **THEN** it waits and re-reads pool state if the budget permits, and on the final allowed attempt instead fails with `OpError.Reason` `pool_create_raced` matching `ErrConflict`
- **AND** a confirmation read, decode or cleanup error instead ends creation with that error, preserving combined causes when both confirmation and cleanup fail

### Requirement: Unknown outcomes for deletion and metadata updates [CONCURRENCY-R013]

The library SHALL resolve a `storage.ErrUnknownOutcome` from a pool deletion or metadata write by confirming the requested state, retrying within the budget when it is not confirmed.

#### Scenario: Lost delete response is confirmed [CONCURRENCY-R013.S1]

- **GIVEN** deletion of an empty top-level pool whose conditional document deletion reports `storage.ErrUnknownOutcome` without also matching `storage.ErrPreconditionFailed`
- **WHEN** the confirmation read reports that document absent and all remaining deletion work succeeds
- **THEN** `DeletePool` returns success rather than treating the lost response as a failed deletion

#### Scenario: Delete not confirmed [CONCURRENCY-R013.S2]

- **GIVEN** a pool document deletion that reports `storage.ErrUnknownOutcome` without also matching `storage.ErrPreconditionFailed`
- **WHEN** confirmation still finds the target document present
- **THEN** `DeletePool` waits and re-reads current pool state if the budget permits, and on the final allowed attempt instead fails with `OpError.Reason` `contention` matching `ErrConflict`
- **AND** a confirmation-read error other than storage not-found ends the operation with that error rather than confirming success

#### Scenario: Pool metadata write is confirmed [CONCURRENCY-R013.S3]

- **GIVEN** an `UpdatePoolMetadata` write that reports `storage.ErrUnknownOutcome`
- **WHEN** a subsequent read decodes the pool with the requested description and equal labels
- **THEN** the metadata update returns success

#### Scenario: Allocation metadata write is confirmed [CONCURRENCY-R013.S4]

- **GIVEN** an `UpdateAllocationMetadata` write that reports `storage.ErrUnknownOutcome`
- **WHEN** a subsequent allocation lookup returns the requested description and equal labels
- **THEN** the metadata update returns success

#### Scenario: Metadata write not confirmed [CONCURRENCY-R013.S5]

- **GIVEN** a pool or allocation metadata write that reports `storage.ErrUnknownOutcome`
- **WHEN** confirmation does not establish the requested description and labels, whether because the values differ or the confirmation read or decode fails
- **THEN** the client waits and starts a fresh attempt if the budget permits, and on the final allowed attempt instead fails with `OpError.Reason` `contention` matching `ErrConflict`
- **AND** any terminal error encountered by a subsequent fresh attempt is returned normally rather than being ignored

### Requirement: Policy updates under concurrency [CONCURRENCY-R014]

The library SHALL apply each `UpdatePoolPolicy` phase only to the pool incarnation the update began against, confirming ambiguous phase writes before continuing.

#### Scenario: Replacement pool is never modified [CONCURRENCY-R014.S1]

- **GIVEN** a policy update begun against a pool that is deleted and recreated at a policy-write boundary
- **WHEN** the original update continues
- **THEN** it does not overwrite either of the replacement pool's documents, including after a lost write response

#### Scenario: Strategy phase is confirmed [CONCURRENCY-R014.S2]

- **GIVEN** an `UpdatePoolPolicy` strategy write that reports `storage.ErrUnknownOutcome`
- **WHEN** a subsequent read finds the requested strategy in the pool's original incarnation
- **THEN** the client accepts the strategy phase as applied and completes the requested policy update if the cooldown phase succeeds

#### Scenario: Cooldown phase is confirmed [CONCURRENCY-R014.S3]

- **GIVEN** an `UpdatePoolPolicy` cooldown write that reports `storage.ErrUnknownOutcome`
- **WHEN** a subsequent read finds the requested cooldown in the pool's original incarnation
- **THEN** the policy update returns success

#### Scenario: Policy phase not confirmed [CONCURRENCY-R014.S4]

- **GIVEN** either policy-write phase reports `storage.ErrUnknownOutcome`
- **WHEN** confirmation does not establish both the requested phase value and the original incarnation, including a failed confirmation read or decode
- **THEN** the client waits and starts a fresh attempt of that phase if the budget permits, and on the final allowed attempt instead fails with `OpError.Reason` `contention` matching `ErrConflict`
- **AND** a later fresh attempt still refuses to modify a replacement incarnation

### Requirement: Confirmation on the final attempt [CONCURRENCY-R015]

The library SHALL return success when an unknown-outcome write on the final allowed attempt is confirmed, rather than reporting exhaustion.

#### Scenario: Confirmation precedes exhaustion [CONCURRENCY-R015.S1]

- **GIVEN** an allocation, release, pool create, pool delete, pool or allocation metadata, or policy strategy or cooldown write that reports an unknown outcome on its final allowed attempt, excluding a document deletion that also matches `storage.ErrPreconditionFailed`
- **WHEN** its operation-specific confirmation condition is satisfied and any remaining operation phases succeed
- **THEN** the operation returns success without requiring an additional attempt
- **AND** exhausting the count alone does not override successful confirmation

### Requirement: Progress after interrupted writers [CONCURRENCY-R016]

The library SHALL let a healthy client keep using unaffected pools and recover incomplete state after another writer fails mid-operation.

#### Scenario: Unrelated pools stay usable [CONCURRENCY-R016.S1]

- **GIVEN** an interrupted delete leaving residue for one pool
- **WHEN** a healthy client lists pools, gets an unrelated pool, or allocates from that unrelated pool
- **THEN** those operations can still succeed without first repairing the interrupted pool

#### Scenario: Safe progress after crashes and unknown outcomes [CONCURRENCY-R016.S2]

- **GIVEN** a writer failing before or after a storage call during create, delete or allocation, or conditional writes returning unknown outcomes during concurrent work
- **WHEN** a healthy client subsequently operates on the reachable state
- **THEN** it can use a usable pool or recover incomplete state through the explicit delete-and-recreate procedure, without violating allocation and carve-out ownership

### Requirement: Uncontended allocation cost [CONCURRENCY-R017]

The library SHALL complete one uncontended allocation from a memory-backend pool holding 5,000 allocations within 10 seconds using 2 `Get` calls and 1 `PutIfMatch` call.

#### Scenario: Allocation at 5,000 allocations [CONCURRENCY-R017.S1]

- **GIVEN** a memory-backend pool containing 5,000 allocations and no contention
- **WHEN** a caller allocates one range
- **THEN** the allocation completes in at most 10 seconds
- **AND** it uses 2 `Get` calls, 1 `PutIfMatch` call, and 0 `CreateIfAbsent`, `DeleteIfMatch` or `List` calls
