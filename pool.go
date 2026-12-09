// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/appvia/ipam/internal/document"
	"github.com/appvia/ipam/storage"
)

const (
	poolsPrefix        = "pools/"
	reservationsPrefix = "reservations/"
	allocationsPrefix  = "allocations/"
	documentSuffix     = ".json"
)

// PoolSpec describes a root pool or a child carved from ParentPool.
type PoolSpec struct {
	ID          string
	CIDRs       []netip.Prefix
	ParentPool  string
	Request     Request
	Description string
	Labels      map[string]string
	// Policy is the pool's own allocation policy; a child never inherits its
	// parent's. StrategyDefault creates a best-fit pool. On a re-run against
	// an existing pool, an unset strategy or cooldown matches any stored value.
	Policy PoolPolicy
}

func poolKey(poolID string) string         { return poolsPrefix + poolID + documentSuffix }
func reservationsKey(poolID string) string { return reservationsPrefix + poolID + documentSuffix }
func allocationsKey(poolID string) string  { return allocationsPrefix + poolID + documentSuffix }

// CreatePool creates a root pool or carves a child pool from its parent.
//
// Every call generates a fresh incarnation and writes it only with
// CreateIfAbsent: first the parent carve-out pool:<child>:<incarnation> (child
// pools only), then the empty allocation-state document, and last the pool
// document, which publishes the pool. A pool is usable only when both
// documents exist with the same incarnation. CreatePool never adopts or
// rewrites documents it did not create in this call, so a stale or losing
// creator can never revive a deleted pool or touch a winner's documents.
//
// An identical complete pool is returned without writes. A different pool
// with the same ID is ErrConflict (Reason pool_exists) without writes. Residue
// of an interrupted create or delete is retried with backoff and then reported
// as ErrConflict (Reason pool_incomplete), again without writes; DeletePool
// clears it. After a returned creation failure, compensation attempts to release
// this call's carve-out with a context detached from caller cancellation and a
// five-second timeout. It refuses release if either child document of this
// incarnation remains. The original failure stays identifiable with errors.Is;
// unexpected compensation errors are joined to it. This does not make creation
// crash-proof: process death before publication can leave a carve-out without a
// parent reference in child documents. That space remains reserved and requires
// manual recovery (see Release); a later create does not reclaim it.
func (client *Client) CreatePool(ctx context.Context, spec PoolSpec) (Pool, error) {
	if err := validateClient(client); err != nil {
		return Pool{}, err
	}

	if err := validatePoolSpec(spec); err != nil {
		return Pool{}, &OpError{Op: "create pool", Pool: spec.ID, Err: err}
	}

	if err := validateMetadata(spec.Description, spec.Labels); err != nil {
		return Pool{}, &OpError{Op: "create pool", Pool: spec.ID, Reason: "invalid_metadata", Err: err}
	}

	for attempt := 1; ; attempt++ {
		pool, outcome, err := client.createPoolAttempt(ctx, spec)
		if outcome == createFinished {
			return clonePool(pool), err
		}

		if client.attemptsExhausted(attempt) {
			return Pool{}, createRetryError(spec.ID, outcome, err)
		}

		if waitErr := client.waitRetryAfter(ctx, attempt-1, err); waitErr != nil {
			return Pool{}, waitErr
		}
	}
}

type createOutcome int

type poolStorageMode int

const (
	createFinished createOutcome = iota
	createIncomplete
	createRaced
	createContended
)

const (
	poolStorageLegacy poolStorageMode = iota
	poolStorageAllocationsV3
	poolStorageNamedRangesV4
)

func createRetryError(poolID string, outcome createOutcome, last error) error {
	switch outcome {
	case createIncomplete:
		return &OpError{
			Op: "create pool", Pool: poolID, Reason: "pool_incomplete",
			Err: fmt.Errorf(
				"%w: %v; run DeletePool to clear the residue of an interrupted create or delete, then retry",
				ErrConflict, last,
			),
		}
	case createRaced:
		return &OpError{
			Op: "create pool", Pool: poolID, Reason: "pool_create_raced",
			Err: errors.Join(ErrConflict, last),
		}
	default:
		return contentionError("create pool", poolID, "", last)
	}
}

var (
	errReservationsWithoutPool = errors.New("reservations document exists without its pool document")
	errPoolWithoutReservations = errors.New("pool document exists without reservations of its incarnation")
	errCreateRaced             = errors.New("reservations document changed while the pool was being published")
)

func (client *Client) createPoolAttempt(
	ctx context.Context,
	spec PoolSpec,
) (result Pool, outcome createOutcome, err error) {
	lock := client.poolLock(spec.ID)

	locked, err := lock.LockContextOptimistically(ctx)
	if err != nil {
		return Pool{}, createFinished, err
	}

	documents, err := client.readPoolDocuments(ctx, spec.ID)

	if locked {
		lock.Unlock()
	}

	if err != nil {
		return Pool{}, createFinished, err
	}

	switch {
	case documents.pool != nil && !poolMatchesSpec(*documents.pool, documents.reservations, spec):
		return Pool{}, createFinished, poolExistsError(spec.ID)
	case documents.usable():
		if spec.ParentPool == "" {
			if err := client.completeRootPoolReservation(ctx, *documents.pool); err != nil {
				return Pool{}, createFinished, err
			}
		}

		return documents.publicPool(), createFinished, nil
	case documents.pool != nil:
		return Pool{}, createIncomplete, errPoolWithoutReservations
	case documents.reservations != nil:
		return Pool{}, createIncomplete, errReservationsWithoutPool
	}

	if _, modeErr := client.allocationStateMode(ctx, spec.ParentPool); modeErr != nil {
		return Pool{}, createFinished, modeErr
	}

	if spec.ParentPool == "" {
		waiting, reservationErr := client.rootPoolReservationInProgress(ctx, spec)
		if reservationErr != nil {
			return Pool{}, createFinished, reservationErr
		}

		if waiting {
			return Pool{}, createContended, errRootPoolReservationPending
		}
	}

	incarnation, err := client.newIncarnation()
	if err != nil {
		return Pool{}, createFinished, &OpError{Op: "create pool", Pool: spec.ID, Err: err}
	}

	var (
		fenceVersion  storage.Version
		fenceAcquired bool
	)

	defer func() {
		if !fenceAcquired {
			return
		}

		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()

		if cleanupErr := client.releasePoolCreateFence(cleanupCtx, spec.ID, incarnation, fenceVersion); cleanupErr != nil {
			err = errors.Join(err, cleanupErr)
		}
	}()

	acquireFence := func() error {
		fenceVersion, err = client.acquirePoolCreateFence(ctx, spec.ID, incarnation)
		if err == nil {
			fenceAcquired = true
		}

		return err
	}

	pool := Pool{
		ID:          spec.ID,
		CIDRs:       append([]netip.Prefix(nil), spec.CIDRs...),
		Description: spec.Description,
		Labels:      cloneLabels(spec.Labels),
		Policy:      spec.Policy,
	}
	if pool.Policy.Strategy == StrategyDefault {
		pool.Policy.Strategy = StrategyBestFit
	}

	var storageMode poolStorageMode

	if spec.ParentPool != "" {
		if err := acquireFence(); err != nil {
			return Pool{}, createFinished, err
		}

		storageMode, err = client.allocationStateMode(ctx, spec.ParentPool)
		if err != nil {
			return Pool{}, createFinished, err
		}

		carveID := reservedAllocationID(spec.ID, incarnation)

		allocation, _, allocateErr := client.allocateWithStatus(
			ctx,
			spec.ParentPool,
			AllocationSpec{
				ID:           carveID,
				PrefixLength: spec.Request.PrefixLength,
				CIDR:         spec.Request.CIDR,
				Description:  spec.Description,
				Labels:       spec.Labels,
			},
			true,
		)
		if allocateErr != nil {
			var opErr *OpError

			reason := ""
			if errors.As(allocateErr, &opErr) && opErr.Reason == "cooldown" {
				reason = "cooldown"
			}

			return Pool{}, createFinished, &OpError{
				Op: "create pool", Pool: spec.ID, Reason: reason, Err: allocateErr,
			}
		}

		pool.CIDRs = []netip.Prefix{allocation.CIDR}
		pool.Parent = &ParentRef{PoolID: spec.ParentPool, AllocationID: carveID}
	}

	publicationPossible := false
	reservedRoot := false

	canonical, err := canonicalPool(pool)
	if err == nil {
		if err == nil {
			releaseRootReservation := func(cause error) error {
				return client.releaseOwnRootPoolReservation(
					ctx,
					poolDocument{Pool: canonical, Incarnation: incarnation},
					cause,
				)
			}

			if spec.ParentPool == "" {
				if err = client.reserveRootPoolRange(
					ctx,
					poolDocument{Pool: canonical, Incarnation: incarnation},
				); err != nil {
					if errors.Is(err, errRootPoolReservationPending) {
						return Pool{}, createContended, err
					}

					return Pool{}, createFinished, err
				}

				reservedRoot = true

				if err = acquireFence(); err != nil {
					return Pool{}, createFinished, releaseRootReservation(err)
				}

				storageMode, err = client.allocationStateMode(ctx, spec.ParentPool)
				if err != nil {
					return Pool{}, createFinished, releaseRootReservation(err)
				}
			}

			locked, err = lock.LockContextOptimistically(ctx)
			if err == nil {
				var outcome createOutcome

				outcome, publicationPossible, err = client.publishPool(
					ctx, poolDocument{Pool: canonical, Incarnation: incarnation}, storageMode,
				)

				if locked {
					lock.Unlock()
				}

				if outcome == createFinished && err == nil {
					if spec.ParentPool == "" {
						if activationErr := client.activateRootPoolReservation(
							ctx,
							poolDocument{Pool: canonical, Incarnation: incarnation},
						); activationErr != nil {
							return Pool{}, createFinished, activationErr
						}
					}

					return canonical, createFinished, nil
				}

				if outcome != createFinished {
					cause := client.releaseOwnCarveOut(ctx, pool.Parent, publicationPossible, err)
					if spec.ParentPool == "" {
						cause = client.releaseOwnRootPoolReservation(
							ctx,
							poolDocument{Pool: canonical, Incarnation: incarnation},
							cause,
						)
					}

					return Pool{}, outcome, cause
				}
			}
		}
	}

	cause := client.releaseOwnCarveOut(ctx, pool.Parent, publicationPossible, err)
	if reservedRoot {
		cause = client.releaseOwnRootPoolReservation(
			ctx,
			poolDocument{Pool: canonical, Incarnation: incarnation},
			cause,
		)
	}

	return Pool{}, createFinished, cause
}

func (client *Client) completeRootPoolReservation(ctx context.Context, pool poolDocument) error {
	data, _, err := client.store.Get(ctx, rootPoolRegistryKey)
	if errors.Is(err, storage.ErrNotFound) {
		_, err = client.transitionRootPoolRegistry(ctx, rootRegistryTransition{
			Seed:  client.seedRootPoolRegistry,
			Apply: func(*rootPoolRegistry) (bool, error) { return false, nil },
		})

		return err
	}

	if err != nil {
		return err
	}

	registry, err := decodeRootPoolRegistry(data)
	if err != nil {
		return err
	}

	for _, entry := range registry.Roots {
		if entry.PoolID == pool.ID && entry.Incarnation == pool.Incarnation &&
			entry.State == rootPoolStatePending {
			return client.activateRootPoolReservation(ctx, pool)
		}
	}

	return nil
}

func (client *Client) releaseOwnRootPoolReservation(
	ctx context.Context,
	proposed poolDocument,
	cause error,
) error {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()

	documents, err := client.readPoolDocuments(cleanupCtx, proposed.ID)
	if err == nil && ((documents.pool != nil && documents.pool.Incarnation == proposed.Incarnation) ||
		(documents.reservations != nil && documents.reservations.Incarnation == proposed.Incarnation)) {
		return errors.Join(cause, fmt.Errorf("root pool %q still has owned publication documents", proposed.ID))
	}

	if err != nil {
		return errors.Join(cause, err)
	}

	if cleanupErr := client.removeOwnedPendingRootPoolReservation(cleanupCtx, proposed); cleanupErr != nil {
		return errors.Join(cause, cleanupErr)
	}

	return cause
}

// releaseOwnCarveOut withdraws the carve-out this CreatePool call created. The
// ID is keyed by this call's incarnation, so it can never release another
// incarnation's space. It records cooldown unless publication was impossible,
// and refuses while any document of that incarnation exists. Compensation is
// detached from caller cancellation, bounded to five seconds, and preserves
// cause, joining only unexpected cleanup errors.
func (client *Client) releaseOwnCarveOut(
	ctx context.Context, parent *ParentRef, publicationPossible bool, cause error,
) error {
	if parent == nil {
		return cause
	}

	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()

	releaseErr := client.release(cleanupCtx, parent.PoolID, parent.AllocationID, publicationPossible)
	if releaseErr == nil || errors.Is(releaseErr, ErrNotFound) || conflictReason(releaseErr, "pool_in_use") {
		return cause
	}

	return errors.Join(cause, releaseErr)
}

// publishPool writes this call's authoritative allocation-state document and
// then its pool document, both with CreateIfAbsent, and verifies afterwards that
// the selected state key still carries this incarnation. Pre-migration callers
// select the legacy compatibility key. Any document it created and cannot keep
// is removed again, conditionally on its own version.
func (client *Client) publishPool(
	ctx context.Context, proposed poolDocument, storageMode poolStorageMode,
) (createOutcome, bool, error) {
	state := reservationsDocument{
		PoolID: proposed.ID, Incarnation: proposed.Incarnation, Allocations: map[string]Allocation{},
		Cooldown: proposed.Policy.Cooldown,
	}

	if storageMode == poolStorageNamedRangesV4 {
		proposed.SchemaVersion = document.SchemaVersionV3
		proposed.MigrationCIDRs = append([]netip.Prefix(nil), proposed.CIDRs...)
		state.SchemaVersion = document.SchemaVersionV4

		state.Ranges = append([]NamedRange(nil), proposed.Ranges...)
		state.RangeRevision = proposed.Incarnation
	}

	migrated := storageMode != poolStorageLegacy

	reservationsData, err := encodeAllocationStateDocument(state, migrated)
	if err != nil {
		return createFinished, false, err
	}

	stateKey := reservationsKey(proposed.ID)
	if migrated {
		stateKey = allocationsKey(proposed.ID)
	}

	reservationsVersion, owned, _, err := client.createOwnDocument(
		ctx, stateKey, proposed.ID, reservationsData, proposed.Incarnation,
	)
	if err != nil {
		return createFinished, false, err
	}

	if !owned {
		return createIncomplete, false, errReservationsWithoutPool
	}

	publicationPossible := false

	poolData, err := encodePoolDocument(proposed)
	if err == nil {
		var poolVersion storage.Version

		poolVersion, owned, publicationPossible, err = client.createOwnDocument(
			ctx, poolKey(proposed.ID), proposed.ID, poolData, proposed.Incarnation,
		)
		if err == nil && owned {
			outcome, verifyErr := client.verifyPublishedPool(ctx, proposed, poolVersion, stateKey)

			return outcome, publicationPossible, verifyErr
		}
	}

	cleanupErr := client.deleteOwnDocument(
		ctx, stateKey, proposed.ID, reservationsVersion, proposed.Incarnation,
	)
	if err != nil || cleanupErr != nil {
		return createFinished, publicationPossible, errors.Join(err, cleanupErr)
	}

	return createRaced, publicationPossible, poolExistsError(proposed.ID)
}

func (client *Client) verifyPublishedPool(
	ctx context.Context,
	proposed poolDocument,
	poolVersion storage.Version,
	stateKey string,
) (createOutcome, error) {
	data, _, err := client.store.Get(ctx, stateKey)
	if err == nil {
		incarnation, decodeErr := documentIncarnation(stateKey, proposed.ID, data)
		if decodeErr != nil {
			return createFinished, decodeErr
		}

		if incarnation == proposed.Incarnation {
			return createFinished, nil
		}
	} else if !errors.Is(err, storage.ErrNotFound) {
		return createFinished, err
	}

	if cleanupErr := client.deleteOwnDocument(
		ctx, poolKey(proposed.ID), proposed.ID, poolVersion, proposed.Incarnation,
	); cleanupErr != nil {
		return createFinished, errors.Join(errCreateRaced, cleanupErr)
	}

	return createRaced, errCreateRaced
}

func (client *Client) allocationStateMode(ctx context.Context, parentPool string) (poolStorageMode, error) {
	registry, err := client.readRangeMigrationRegistry(ctx)
	if err != nil {
		return poolStorageLegacy, err
	}

	if registry != nil {
		switch registry.RangeMigration {
		case rootPoolRangeMigrationInProgress:
			return poolStorageLegacy, &OpError{
				Op: "create pool", Reason: "range_migration_in_progress",
				Err: fmt.Errorf("new pool creation is blocked during range migration: %w", ErrConflict),
			}
		case rootPoolRangeMigrationComplete:
			if parentPool == "" {
				return poolStorageNamedRangesV4, nil
			}
		}
	}

	if parentPool != "" {
		documents, err := client.readPoolDocuments(ctx, parentPool)
		if err != nil {
			return poolStorageLegacy, err
		}

		if !documents.usable() {
			return poolStorageLegacy, &OpError{Op: "create pool", Pool: parentPool, Err: ErrNotFound}
		}

		if documents.pool.SchemaVersion == document.SchemaVersionV3 &&
			documents.reservations.SchemaVersion == document.SchemaVersionV4 {
			return poolStorageNamedRangesV4, nil
		}

		if documents.migrated {
			return poolStorageAllocationsV3, nil
		}

		return poolStorageLegacy, nil
	}

	keys, err := client.store.List(ctx, allocationsPrefix)
	if err != nil {
		return poolStorageLegacy, err
	}

	if len(keys) != 0 {
		return poolStorageAllocationsV3, nil
	}

	return poolStorageLegacy, nil
}

// createOwnDocument reports whether the document at key now holds this call's
// incarnation because this call created it, and whether its write may have
// landed even if the document has since been deleted.
func (client *Client) createOwnDocument(
	ctx context.Context,
	key, poolID string,
	data []byte,
	incarnation string,
) (storage.Version, bool, bool, error) {
	version, err := client.store.CreateIfAbsent(ctx, key, data)

	switch {
	case err == nil:
		return version, true, true, nil
	case errors.Is(err, storage.ErrPreconditionFailed):
		return "", false, false, nil
	case !errors.Is(err, storage.ErrUnknownOutcome):
		return "", false, false, err
	}

	current, version, getErr := client.store.Get(ctx, key)
	if errors.Is(getErr, storage.ErrNotFound) {
		return "", false, true, nil
	}

	if getErr != nil {
		return "", false, true, getErr
	}

	observed, decodeErr := documentIncarnation(key, poolID, current)
	if decodeErr != nil {
		return "", false, true, decodeErr
	}

	return version, observed == incarnation, true, nil
}

// deleteOwnDocument removes a document of this incarnation. It never deletes a
// document that now carries another incarnation.
func (client *Client) deleteOwnDocument(
	ctx context.Context,
	key, poolID string,
	version storage.Version,
	incarnation string,
) error {
	for attempt := 1; ; attempt++ {
		err := client.store.DeleteIfMatch(ctx, key, version)
		if err == nil || errors.Is(err, storage.ErrNotFound) {
			return nil
		}

		if !errors.Is(err, storage.ErrPreconditionFailed) && !errors.Is(err, storage.ErrUnknownOutcome) {
			return err
		}

		data, current, getErr := client.store.Get(ctx, key)
		if errors.Is(getErr, storage.ErrNotFound) {
			return nil
		}

		if getErr != nil {
			return getErr
		}

		observed, decodeErr := documentIncarnation(key, poolID, data)
		if decodeErr != nil {
			return decodeErr
		}

		if observed != incarnation {
			return nil
		}

		version = current

		if client.attemptsExhausted(attempt) {
			return contentionError("create pool", poolID, "", err)
		}

		if waitErr := client.waitRetryAfter(ctx, attempt-1, err); waitErr != nil {
			return waitErr
		}
	}
}

func documentIncarnation(key, poolID string, data []byte) (string, error) {
	if strings.HasPrefix(key, poolsPrefix) {
		pool, err := decodePoolDocument(data, poolID)
		return pool.Incarnation, err
	}

	if strings.HasPrefix(key, allocationsPrefix) {
		allocations, err := decodeAllocationsDocument(data, poolID)

		return allocations.Incarnation, err
	}

	reservations, err := decodeReservationsDocument(data, poolID)

	return reservations.Incarnation, err
}

// poolDocuments is one read of both documents of a pool; nil means absent.
type poolDocuments struct {
	pool                *poolDocument
	poolVersion         storage.Version
	reservations        *reservationsDocument
	reservationsVersion storage.Version
	reservationsKey     string
	migrated            bool
}

func (documents poolDocuments) usable() bool {
	return documents.pool != nil && documents.reservations != nil &&
		documents.pool.Incarnation == documents.reservations.Incarnation
}

// publicPool returns a usable pool with its concrete policy: the strategy comes
// from the pool document and the cooldown from the authoritative allocation
// state, decoded from either the migrated or legacy compatibility form.
func (documents poolDocuments) publicPool() Pool {
	pool := clonePool(documents.pool.Pool)
	pool.Policy.Cooldown = documents.reservations.Cooldown

	return pool
}

func (client *Client) readPoolDocuments(ctx context.Context, poolID string) (poolDocuments, error) {
	var documents poolDocuments

	data, version, err := client.store.Get(ctx, poolKey(poolID))
	switch {
	case errors.Is(err, storage.ErrNotFound):
	case err != nil:
		return poolDocuments{}, err
	default:
		pool, decodeErr := decodePoolDocument(data, poolID)
		if decodeErr != nil {
			return poolDocuments{}, decodeErr
		}

		documents.pool, documents.poolVersion = &pool, version
	}

	legacyData, legacyVersion, legacyErr := client.store.Get(ctx, reservationsKey(poolID))
	newData, newVersion, newErr := client.store.Get(ctx, allocationsKey(poolID))

	if legacyErr != nil && !errors.Is(legacyErr, storage.ErrNotFound) {
		return poolDocuments{}, legacyErr
	}

	if newErr != nil && !errors.Is(newErr, storage.ErrNotFound) {
		return poolDocuments{}, newErr
	}

	if legacyErr == nil && newErr == nil {
		return poolDocuments{}, &OpError{
			Op: "read pool", Pool: poolID, Reason: "migration_incomplete",
			Err: fmt.Errorf("both reservations and allocations state exist: %w", ErrConflict),
		}
	}

	if newErr == nil {
		reservations, decodeErr := decodeAllocationsDocument(newData, poolID)
		if decodeErr != nil {
			return poolDocuments{}, decodeErr
		}

		documents.reservations = &reservations
		documents.reservationsVersion = newVersion
		documents.reservationsKey = allocationsKey(poolID)
		documents.migrated = true
	} else if legacyErr == nil {
		reservations, decodeErr := decodeReservationsDocument(legacyData, poolID)
		if decodeErr != nil {
			return poolDocuments{}, decodeErr
		}

		documents.reservations = &reservations
		documents.reservationsVersion = legacyVersion
		documents.reservationsKey = reservationsKey(poolID)
	}

	if documents.pool != nil && documents.pool.SchemaVersion == document.SchemaVersionV3 {
		if documents.reservations == nil {
			return poolDocuments{}, &OpError{
				Op: "read pool", Pool: poolID, Reason: "range_migration_unresolved",
				Err: fmt.Errorf("pool schema v3 has no authoritative range state: %w", ErrConflict),
			}
		}

		pool, assembleErr := assembleMigratedPool(*documents.pool, *documents.reservations)
		if assembleErr != nil {
			return poolDocuments{}, assembleErr
		}

		documents.pool = &pool
	} else if documents.reservations != nil &&
		documents.reservations.SchemaVersion == document.SchemaVersionV4 {
		return poolDocuments{}, fmt.Errorf(
			"allocation state schema v4 has no matching pool schema v3: %w", ErrInvalidArgument,
		)
	}

	return documents, nil
}

func validatePoolSpec(spec PoolSpec) error {
	if err := validatePoolID(spec.ID); err != nil {
		return err
	}

	if err := validatePolicy(spec.Policy, true); err != nil {
		return err
	}

	if spec.ParentPool == "" {
		if spec.Request.Kind != "" || spec.Request.CIDR.IsValid() || spec.Request.PrefixLength != 0 {
			return fmt.Errorf("root pool cannot specify parent request: %w", ErrInvalidArgument)
		}

		_, err := canonicalPool(Pool{ID: spec.ID, CIDRs: spec.CIDRs})

		return err
	}

	if spec.ParentPool == spec.ID {
		return fmt.Errorf("pool cannot be its own parent: %w", ErrInvalidArgument)
	}

	if err := validatePoolID(spec.ParentPool); err != nil {
		return err
	}

	if len(spec.CIDRs) != 0 {
		return fmt.Errorf("child pool cannot specify CIDRs: %w", ErrInvalidArgument)
	}

	request, err := canonicalAllocationRequest(AllocationSpec{
		PrefixLength: spec.Request.PrefixLength,
		CIDR:         spec.Request.CIDR,
	})
	if err != nil || (spec.Request.Kind != "" && spec.Request.Kind != request.Kind) {
		return fmt.Errorf("invalid child pool request: %w", ErrInvalidArgument)
	}

	return nil
}

func reservedAllocationID(childID, incarnation string) string {
	return "pool:" + childID + ":" + incarnation
}

// poolMatchesSpec reports whether a create of spec is satisfied by the stored
// pool. reservations is the stored reservations document, if any; the
// cooldown is compared only when it belongs to the stored pool's incarnation,
// so residue still takes the pool_incomplete path.
func poolMatchesSpec(stored poolDocument, reservations *reservationsDocument, spec PoolSpec) bool {
	if stored.Description != spec.Description ||
		!maps.Equal(stored.Labels, cloneLabels(spec.Labels)) ||
		!policyMatchesSpec(stored, reservations, spec.Policy) {
		return false
	}

	if spec.ParentPool == "" {
		expected, err := canonicalPool(Pool{
			ID:          spec.ID,
			CIDRs:       append([]netip.Prefix(nil), spec.CIDRs...),
			Description: spec.Description,
			Labels:      cloneLabels(spec.Labels),
			// The policy was matched above, where unset fields match any value.
			Policy: stored.Policy,
		})

		return err == nil && poolsEqual(stored.Pool, expected)
	}

	if stored.Parent == nil || stored.Parent.PoolID != spec.ParentPool ||
		len(stored.CIDRs) != 1 {
		return false
	}

	childID, incarnation, ok := parseReservedAllocationID(stored.Parent.AllocationID)
	if !ok || childID != spec.ID || incarnation != stored.Incarnation {
		return false
	}

	request, err := canonicalAllocationRequest(AllocationSpec{
		PrefixLength: spec.Request.PrefixLength,
		CIDR:         spec.Request.CIDR,
	})
	if err != nil {
		return false
	}

	if request.Kind == RequestNext {
		return stored.CIDRs[0].Bits() == request.PrefixLength
	}

	return stored.CIDRs[0] == request.CIDR
}

// policyMatchesSpec reports whether every policy field set in the spec equals
// the stored value; unset fields match any stored value.
func policyMatchesSpec(stored poolDocument, reservations *reservationsDocument, policy PoolPolicy) bool {
	if policy.Strategy != StrategyDefault && policy.Strategy != stored.Policy.Strategy {
		return false
	}

	if policy.Cooldown.Mode == CooldownNone ||
		reservations == nil || reservations.Incarnation != stored.Incarnation {
		return true
	}

	return policy.Cooldown == reservations.Cooldown
}

func poolExistsError(poolID string) error {
	return &OpError{
		Op: "create pool", Pool: poolID, Reason: "pool_exists", Err: ErrConflict,
	}
}

// GetPool returns one usable pool definition. A pool document without an
// allocation-state document of the same incarnation is residue, not a pool,
// and is reported as ErrNotFound.
func (client *Client) GetPool(ctx context.Context, poolID string) (Pool, error) {
	if err := validateClient(client); err != nil {
		return Pool{}, err
	}

	if err := validatePoolID(poolID); err != nil {
		return Pool{}, &OpError{Op: "get pool", Pool: poolID, Err: err}
	}

	documents, err := client.readPoolDocuments(ctx, poolID)
	if err != nil {
		return Pool{}, err
	}

	if !documents.usable() {
		return Pool{}, &OpError{Op: "get pool", Pool: poolID, Err: ErrNotFound}
	}

	return documents.publicPool(), nil
}

// ListPools returns the readable pool definitions sorted by ID. A pool whose
// documents use an unsupported schema version is skipped and named in a
// non-nil *UnsupportedPoolsError, which comes with the valid partial result.
// Any other error aborts the listing.
func (client *Client) ListPools(ctx context.Context) ([]Pool, error) {
	if err := validateClient(client); err != nil {
		return nil, err
	}

	documents, unsupported, err := client.listUsablePoolDocuments(ctx)
	if err != nil {
		return nil, err
	}

	pools := make([]Pool, len(documents))
	for index, document := range documents {
		pools[index] = document.publicPool()
	}

	if len(unsupported) > 0 {
		return pools, &UnsupportedPoolsError{PoolIDs: unsupported}
	}

	return pools, nil
}

func (client *Client) listUsablePoolDocuments(
	ctx context.Context,
) ([]poolDocuments, []string, error) {
	keys, err := client.store.List(ctx, poolsPrefix)
	if err != nil {
		return nil, nil, err
	}

	documents := make([]poolDocuments, 0, len(keys))

	var unsupported []string

	for _, key := range keys {
		poolID, ok := idFromKey(key, poolsPrefix)
		if !ok {
			continue
		}

		poolDocuments, readErr := client.readPoolDocuments(ctx, poolID)
		if errors.Is(readErr, ErrNotFound) {
			continue
		}

		if errors.Is(readErr, ErrUnsupportedSchema) {
			unsupported = append(unsupported, poolID)

			continue
		}

		if readErr != nil {
			return nil, nil, readErr
		}

		if !poolDocuments.usable() {
			continue
		}

		documents = append(documents, poolDocuments)
	}

	slices.SortFunc(documents, func(left, right poolDocuments) int {
		return strings.Compare(left.pool.ID, right.pool.ID)
	})
	slices.Sort(unsupported)

	return documents, unsupported, nil
}

// UpdatePoolMetadata changes only a pool's description and labels.
func (client *Client) UpdatePoolMetadata(
	ctx context.Context,
	poolID, description string,
	labels map[string]string,
) error {
	if err := validateClient(client); err != nil {
		return err
	}

	if err := validatePoolID(poolID); err != nil {
		return &OpError{Op: "update pool", Pool: poolID, Err: err}
	}

	if err := validateMetadata(description, labels); err != nil {
		return &OpError{Op: "update pool", Pool: poolID, Reason: "invalid_metadata", Err: err}
	}

	lock := client.poolLock(poolID)

	locked, err := lock.LockContextOptimistically(ctx)
	if err != nil {
		return err
	}

	if locked {
		defer lock.Unlock()
	}

	if _, err := client.readPoolDocuments(ctx, poolID); err != nil {
		return err
	}

	var last error

	for attempt := 1; ; attempt++ {
		data, version, err := client.store.Get(ctx, poolKey(poolID))
		if err != nil {
			return mapStorageError("update pool", poolID, "", err)
		}

		stored, err := decodePoolDocument(data, poolID)
		if err != nil {
			return err
		}

		stored.Description = description
		stored.Labels = cloneLabels(labels)

		next, err := encodePoolDocument(stored)
		if err != nil {
			return err
		}

		_, err = client.store.PutIfMatch(ctx, poolKey(poolID), next, version)
		if err == nil {
			return nil
		}

		if errors.Is(err, storage.ErrUnknownOutcome) {
			current, _, getErr := client.store.Get(ctx, poolKey(poolID))
			if getErr == nil {
				observed, decodeErr := decodePoolDocument(current, poolID)
				if decodeErr == nil && observed.Description == description &&
					maps.Equal(observed.Labels, labels) {
					return nil
				}
			}
		}

		if !errors.Is(err, storage.ErrPreconditionFailed) &&
			!errors.Is(err, storage.ErrUnknownOutcome) {
			return mapStorageError("update pool", poolID, "", err)
		}

		last = err
		if client.attemptsExhausted(attempt) {
			return contentionError("update pool", poolID, "", last)
		}

		if err := client.waitRetryAfter(ctx, attempt-1, last); err != nil {
			return err
		}
	}
}

// UpdatePoolPolicy replaces a pool's allocation policy; the strategy must be
// explicit. It makes up to two independent compare-and-swap writes and changes
// no other field: (1) if the strategy differs, pools/<id>.json is rewritten
// (v1 for lowest, v2 otherwise); (2) if the cooldown differs,
// authoritative allocation-state document is rewritten. Turning the cooldown off clears every
// release record, so the document becomes v1; changing only the duration keeps
// the existing records' expiry times. Expired records are pruned on write.
//
// The two writes are not atomic. If the second fails after the first succeeded,
// the returned error says so and the pool holds the new strategy with the old
// cooldown; calling UpdatePoolPolicy again with the same policy completes it.
// Documents of another incarnation are never rewritten: such a pool reports
// Reason pool_incomplete, and an absent pool is ErrNotFound. Both phases and
// their retries are pinned to the incarnation from the first read.
func (client *Client) UpdatePoolPolicy(ctx context.Context, poolID string, policy PoolPolicy) error {
	if err := validateClient(client); err != nil {
		return err
	}

	if err := validatePoolID(poolID); err != nil {
		return &OpError{Op: "update pool policy", Pool: poolID, Err: err}
	}

	if err := validatePolicy(policy, false); err != nil {
		return &OpError{Op: "update pool policy", Pool: poolID, Err: err}
	}

	data, _, err := client.store.Get(ctx, poolKey(poolID))
	if err != nil {
		return mapStorageError("update pool policy", poolID, "", err)
	}

	pool, err := decodePoolDocument(data, poolID)
	if err != nil {
		return err
	}

	strategyWritten, err := client.updatePoolStrategy(ctx, poolID, pool.Incarnation, policy.Strategy)
	if err != nil {
		return err
	}

	if err := client.updatePoolCooldown(ctx, poolID, pool.Incarnation, policy.Cooldown); err != nil {
		if strategyWritten {
			return fmt.Errorf("strategy applied but cooldown not applied, retry to complete: %w", err)
		}

		return err
	}

	return nil
}

// readUsableDocuments reads both documents of a pool. An absent pool document
// is ErrNotFound; authoritative allocation state that is absent or of another
// incarnation yields the retryable incarnation_mismatch conflict.
func (client *Client) readUsableDocuments(
	ctx context.Context, op, poolID, incarnation string,
) (poolDocuments, error) {
	documents, err := client.readPoolDocuments(ctx, poolID)
	if err != nil {
		return poolDocuments{}, err
	}

	if documents.pool == nil {
		return poolDocuments{}, &OpError{Op: op, Pool: poolID, Err: ErrNotFound}
	}

	if documents.pool.Incarnation != incarnation {
		return poolDocuments{}, &OpError{
			Op: op, Pool: poolID, Reason: "pool_incomplete",
			Err: fmt.Errorf("pool incarnation changed during policy update: %w", ErrNotFound),
		}
	}

	if !documents.usable() {
		return poolDocuments{}, &OpError{
			Op: op, Pool: poolID, Reason: "incarnation_mismatch",
			Err: fmt.Errorf("pool documents have different incarnations: %w", ErrConflict),
		}
	}

	return documents, nil
}

// retryPolicyWrite decides whether a failed attempt retries (nil) or ends the
// operation; wait applies the backoff between attempts.
func (client *Client) retryPolicyWrite(ctx context.Context, poolID string, attempt int, last error) error {
	if client.attemptsExhausted(attempt) {
		return contentionError("update pool policy", poolID, "", last)
	}

	return client.waitRetryAfter(ctx, attempt-1, last)
}

// updatePoolStrategy reports whether the pool now holds the strategy because of
// this call's write (or a write it observed landing), not because it already did.
func (client *Client) updatePoolStrategy(
	ctx context.Context,
	poolID, incarnation string,
	strategy AllocationStrategy,
) (bool, error) {
	const op = "update pool policy"

	for attempt := 1; ; attempt++ {
		documents, err := client.readUsableDocuments(ctx, op, poolID, incarnation)
		if err == nil {
			if documents.pool.Policy.Strategy == strategy {
				return false, nil
			}

			stored := *documents.pool
			stored.Policy.Strategy = strategy

			next, encodeErr := encodePoolDocument(stored)
			if encodeErr != nil {
				return false, encodeErr
			}

			_, err = client.store.PutIfMatch(ctx, poolKey(poolID), next, documents.poolVersion)
			if err == nil {
				return true, nil
			}

			if errors.Is(err, storage.ErrUnknownOutcome) {
				current, _, getErr := client.store.Get(ctx, poolKey(poolID))
				if getErr == nil {
					observed, decodeErr := decodePoolDocument(current, poolID)
					if decodeErr == nil && observed.Incarnation == stored.Incarnation &&
						observed.Policy.Strategy == strategy {
						return true, nil
					}
				}
			}

			if !errors.Is(err, storage.ErrPreconditionFailed) &&
				!errors.Is(err, storage.ErrUnknownOutcome) {
				return false, mapStorageError(op, poolID, "", err)
			}
		} else if !conflictReason(err, "incarnation_mismatch") {
			return false, err
		}

		if retryErr := client.retryPolicyWrite(ctx, poolID, attempt, err); retryErr != nil {
			return false, retryErr
		}
	}
}

func (client *Client) updatePoolCooldown(
	ctx context.Context, poolID, incarnation string, cooldown Cooldown,
) error {
	const op = "update pool policy"

	for attempt := 1; ; attempt++ {
		documents, err := client.readUsableDocuments(ctx, op, poolID, incarnation)
		if err == nil {
			if documents.reservations.Cooldown == cooldown {
				return nil
			}

			stored := *documents.reservations
			stored.Cooldown = cooldown

			pruneReleased(&stored, client.clock().UTC())

			if cooldown.Mode == CooldownNone {
				stored.Released = nil
			}

			next, encodeErr := encodeAllocationStateDocument(stored, documents.migrated)
			if encodeErr != nil {
				return encodeErr
			}

			_, err = client.store.PutIfMatch(ctx, documents.reservationsKey, next, documents.reservationsVersion)
			if err == nil {
				return nil
			}

			if errors.Is(err, storage.ErrUnknownOutcome) {
				current, _, getErr := client.store.Get(ctx, documents.reservationsKey)
				if getErr == nil {
					observed, decodeErr := decodeAllocationStateDocument(current, poolID, documents.migrated)
					if decodeErr == nil && observed.Incarnation == stored.Incarnation &&
						observed.Cooldown == cooldown {
						return nil
					}
				}
			}

			if !errors.Is(err, storage.ErrPreconditionFailed) &&
				!errors.Is(err, storage.ErrUnknownOutcome) {
				return mapStorageError(op, poolID, "", err)
			}
		} else if !conflictReason(err, "incarnation_mismatch") {
			return err
		}

		if retryErr := client.retryPolicyWrite(ctx, poolID, attempt, err); retryErr != nil {
			return retryErr
		}
	}
}

// DeletePool removes a pool and releases its incarnation-keyed carve-out. It
// is also the recovery path for document residue from interrupted creation or
// deletion: (a) a complete empty pool has its allocation state deleted first,
// then its carve-out, then the pool document; (b) a pool document without
// allocation state of its incarnation is retained until its carve-out is
// released; (c) empty allocation state without its pool document is deleted (a
// non-empty one is ErrConflict with Reason pool_not_empty). An in-flight
// creator whose allocation-state document is removed this way withdraws its own
// pool document after publishing it. If no document exists, DeletePool returns
// ErrNotFound.
//
// The child pool document is the durable parent reference until release is
// confirmed; a failed release or final delete can be retried by a fresh client.
// While only that document remains, GetPool returns ErrNotFound and CreatePool
// reports pool_incomplete. A private deletion proof validates the child ID,
// incarnation, parent association and CIDR, and rechecks the absence of matching
// allocation state on each parent CAS attempt. Only this path permits the
// retained definition: public Release still refuses while either child document
// of the carve-out's incarnation exists. Retries never delete a replacement
// incarnation or extend cooldown for an already released carve-out.
//
// Without a surviving parent reference, DeletePool cannot discover a carve-out.
// It never scans for old leaks or abandoned pre-publication allocation state;
// these require manual release once no creator can still be running (see Release).
func (client *Client) DeletePool(ctx context.Context, poolID string) error {
	if err := validateClient(client); err != nil {
		return err
	}

	if err := validatePoolID(poolID); err != nil {
		return &OpError{Op: "delete pool", Pool: poolID, Err: err}
	}

	foundAny := false
	target := poolDeletion{}

	for attempt := 1; ; attempt++ {
		found, retry, err := client.deletePoolAttempt(ctx, poolID, &target)
		foundAny = foundAny || found

		if err == nil {
			if foundAny {
				cleanup := poolDocument{Pool: Pool{ID: poolID}, Incarnation: target.incarnation}
				switch {
				case target.pool != nil && target.pool.Parent == nil:
					if cleanupErr := client.removeOwnedRootPoolReservation(ctx, *target.pool); cleanupErr != nil {
						return cleanupErr
					}
				case target.pool == nil:
					if cleanupErr := client.removeKnownRootPoolReservation(ctx, cleanup); cleanupErr != nil {
						return cleanupErr
					}
				}

				return nil
			}

			removed, removeErr := client.removeDeletingRootPoolReservation(
				ctx,
				poolID,
				target.incarnation,
			)
			if removeErr != nil {
				return removeErr
			}

			if removed {
				return nil
			}

			return &OpError{Op: "delete pool", Pool: poolID, Err: ErrNotFound}
		}

		if !retry {
			return err
		}

		if client.attemptsExhausted(attempt) {
			return contentionError("delete pool", poolID, "", err)
		}

		if waitErr := client.waitRetryAfter(ctx, attempt-1, err); waitErr != nil {
			return waitErr
		}
	}
}

// poolDeletion pins the initial residue shape for one DeletePool call. Retries
// may finish that lifetime but must never adopt a replacement's documents.
type poolDeletion struct {
	observed                bool
	incarnation             string
	reservationsIncarnation string
	pool                    *poolDocument
	rootRegistryEntry       *rootPoolRegistryEntry
}

func (client *Client) deletePoolAttempt(
	ctx context.Context,
	poolID string,
	target *poolDeletion,
) (found, retry bool, result error) {
	lock := client.poolLock(poolID)

	locked, err := lock.LockContextOptimistically(ctx)
	if err != nil {
		return false, false, err
	}

	documents, err := client.readPoolDocuments(ctx, poolID)
	if err != nil {
		if locked {
			lock.Unlock()
		}

		return false, false, err
	}

	initialTarget := !target.observed
	if initialTarget {
		target.observed = true

		target.rootRegistryEntry, err = client.readRootPoolDeletionEntry(ctx, poolID, documents)
		if err != nil {
			if locked {
				lock.Unlock()
			}

			return false, false, err
		}

		if target.rootRegistryEntry != nil {
			entry := *target.rootRegistryEntry
			target.incarnation = entry.Incarnation
			target.reservationsIncarnation = entry.Incarnation

			if documents.pool != nil && documents.pool.Incarnation == entry.Incarnation {
				target.pool = documents.pool
			}
		} else {
			target.pool = documents.pool

			if documents.reservations != nil {
				target.incarnation = documents.reservations.Incarnation
				target.reservationsIncarnation = documents.reservations.Incarnation
			}

			if documents.pool != nil {
				target.incarnation = documents.pool.Incarnation
			}
		}
	}

	if documents.pool != nil && documents.pool.Incarnation == target.incarnation && target.pool == nil {
		// A reservations-only creator may have published after our first read.
		target.pool = documents.pool
	}

	reservations := documents.reservations
	if reservations != nil && reservations.Incarnation == target.reservationsIncarnation &&
		len(reservations.Allocations) != 0 {
		if locked {
			lock.Unlock()
		}

		if documents.usable() {
			if validateErr := validate(*documents.pool, *reservations); validateErr != nil {
				return true, false, validateErr
			}
		}

		return true, false, &OpError{
			Op: "delete pool", Pool: poolID, Reason: "pool_not_empty", Err: ErrConflict,
		}
	}

	if initialTarget && target.rootRegistryEntry != nil &&
		target.rootRegistryEntry.State != rootPoolStateDeleting &&
		!rootPoolDeletionMatchesDocuments(*target.rootRegistryEntry, documents) {
		if locked {
			lock.Unlock()
		}

		return true, false, &OpError{
			Op:     "delete pool",
			Pool:   poolID,
			Reason: "pool_incomplete",
			Err: fmt.Errorf(
				"root registry incarnation %s does not match usable documents: %w",
				target.rootRegistryEntry.Incarnation,
				ErrConflict,
			),
		}
	}

	deleting := poolDocument{Pool: Pool{ID: poolID}, Incarnation: target.incarnation}
	switch {
	case target.pool != nil && target.pool.Parent == nil:
		if err := client.markOwnedRootPoolDeleting(ctx, *target.pool); err != nil {
			if locked {
				lock.Unlock()
			}

			return true, false, err
		}
	case target.pool == nil:
		if err := client.markKnownRootPoolDeleting(ctx, deleting); err != nil {
			if locked {
				lock.Unlock()
			}

			return true, false, err
		}
	}

	if reservations != nil && reservations.Incarnation == target.reservationsIncarnation {
		if retry, err := client.deletePoolDocument(
			ctx, documents.reservationsKey, documents.reservationsVersion,
		); err != nil {
			if locked {
				lock.Unlock()
			}

			return true, retry, err
		}

		if target.pool == nil {
			// Shape (c): a creator of this incarnation may have published its pool
			// document meanwhile; finish the delete as shape (b) in that case.
			documents, err = client.readPoolDocuments(ctx, poolID)
			if err != nil || documents.pool == nil || documents.pool.Incarnation != target.incarnation {
				if locked {
					lock.Unlock()
				}

				return true, false, err
			}

			target.pool = documents.pool
		}
	}

	if locked {
		lock.Unlock()
	}

	if target.pool == nil {
		return reservations != nil, false, nil
	}

	// Do not hold the child lock while acquiring the parent's lock. The pool
	// definition is the durable retry reference until release is confirmed.
	if target.pool.Parent != nil {
		if err := client.releaseDeletedChild(ctx, *target.pool); err != nil {
			return true, false, err
		}
	}

	if documents.pool != nil && documents.pool.Incarnation == target.incarnation {
		if retry, err := client.deletePoolDocument(ctx, poolKey(poolID), documents.poolVersion); err != nil {
			return true, retry, err
		}
	}

	return true, false, nil
}

// deletePoolDocument deletes one document at the version read. A precondition
// failure or an unknown outcome that left the document in place asks the
// caller to re-read and retry.
func (client *Client) deletePoolDocument(
	ctx context.Context,
	key string,
	version storage.Version,
) (retry bool, result error) {
	err := client.store.DeleteIfMatch(ctx, key, version)

	switch {
	case err == nil, errors.Is(err, storage.ErrNotFound):
		return false, nil
	case errors.Is(err, storage.ErrPreconditionFailed):
		return true, err
	case errors.Is(err, storage.ErrUnknownOutcome):
		if _, _, getErr := client.store.Get(ctx, key); errors.Is(getErr, storage.ErrNotFound) {
			return false, nil
		} else if getErr != nil {
			return false, getErr
		}

		return true, err
	default:
		return false, err
	}
}

func idFromKey(key, prefix string) (string, bool) {
	if !strings.HasPrefix(key, prefix) || !strings.HasSuffix(key, documentSuffix) {
		return "", false
	}

	id := strings.TrimSuffix(strings.TrimPrefix(key, prefix), documentSuffix)

	return id, !strings.Contains(id, "/") && validatePoolID(id) == nil
}

func clonePool(pool Pool) Pool {
	pool.Ranges = append([]NamedRange(nil), pool.Ranges...)
	pool.CIDRs = append([]netip.Prefix(nil), pool.CIDRs...)

	pool.Labels = cloneLabels(pool.Labels)
	if pool.Parent != nil {
		parent := *pool.Parent
		pool.Parent = &parent
	}

	return pool
}

func poolsEqual(left, right Pool) bool {
	return left.ID == right.ID &&
		left.Family == right.Family &&
		slices.Equal(left.Ranges, right.Ranges) &&
		slices.Equal(left.CIDRs, right.CIDRs) &&
		parentEqual(left.Parent, right.Parent) &&
		left.Description == right.Description &&
		maps.Equal(left.Labels, right.Labels) &&
		left.Policy == right.Policy
}

func parentEqual(left, right *ParentRef) bool {
	if left == nil || right == nil {
		return left == right
	}

	return *left == *right
}
