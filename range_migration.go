// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/netip"
	"reflect"
	"slices"

	"github.com/appvia/ipam/internal/document"
	"github.com/appvia/ipam/storage"
)

// RangeMigrationReport accounts for every pool observed by MigrateRanges.
type RangeMigrationReport MigrationReport

// String returns a stable textual migration report.
func (report RangeMigrationReport) String() string {
	return MigrationReport(report).String()
}

type rangeMigrationState struct {
	pool               poolDocument
	poolData           []byte
	poolVersion        storage.Version
	legacy             *reservationsDocument
	legacyVersion      storage.Version
	allocations        *reservationsDocument
	allocationsData    []byte
	allocationsVersion storage.Version
}

// MigrateRanges explicitly migrates every existing pool to named ranges. The
// v3 pool marker is the per-pool cutover; v4 allocation state becomes
// authoritative only after the marker and target have been verified.
func (client *Client) MigrateRanges(ctx context.Context) (RangeMigrationReport, error) {
	if err := validateClient(client); err != nil {
		return RangeMigrationReport{}, err
	}

	if err := client.beginRangeMigration(ctx); err != nil {
		return RangeMigrationReport{}, err
	}

	keys, err := client.store.List(ctx, poolsPrefix)
	if err != nil {
		return RangeMigrationReport{}, err
	}

	report := RangeMigrationReport{
		Migrated: []string{}, Unchanged: []string{}, Conflicted: []string{}, Unresolved: []string{},
	}

	var failures []error

	seen := make(map[string]struct{})

	for _, key := range keys {
		poolID, ok := idFromKey(key, poolsPrefix)
		if !ok {
			continue
		}

		status, migrateErr := client.migrateRangePool(ctx, poolID)
		seen[poolID] = struct{}{}
		appendRangeMigrationResult(&report, status, poolID)

		if migrateErr != nil {
			failures = append(failures, fmt.Errorf("migrate ranges pool %s: %w", poolID, migrateErr))
		}
	}

	for _, ids := range [][]string{report.Migrated, report.Unchanged, report.Conflicted, report.Unresolved} {
		slices.Sort(ids)
	}

	if len(failures) != 0 {
		return report, errors.Join(failures...)
	}

	if err := client.rescanRangeMigrationPools(ctx, &report, seen); err != nil {
		return report, err
	}

	if err := client.finishRangeMigration(ctx); err != nil {
		return report, err
	}

	return report, nil
}

func (client *Client) rescanRangeMigrationPools(
	ctx context.Context,
	report *RangeMigrationReport,
	seen map[string]struct{},
) error {
	fences, err := client.store.List(ctx, poolCreateFencesPrefix)
	if err != nil {
		return err
	}

	if len(fences) != 0 {
		return &OpError{
			Op: "migrate ranges", Reason: "range_migration_busy",
			Err: fmt.Errorf(
				"pool creation is still in progress; after quiescing creators, call RecoverPoolCreate on the affected ID and retry: %w",
				ErrConflict,
			),
		}
	}

	keys, err := client.store.List(ctx, poolsPrefix)
	if err != nil {
		return err
	}

	var failures []error

	for _, key := range keys {
		poolID, ok := idFromKey(key, poolsPrefix)
		if !ok {
			continue
		}

		if _, exists := seen[poolID]; exists {
			continue
		}

		status, migrateErr := client.migrateRangePool(ctx, poolID)
		seen[poolID] = struct{}{}
		appendRangeMigrationResult(report, status, poolID)

		if migrateErr != nil {
			failures = append(failures, fmt.Errorf("migrate ranges pool %s: %w", poolID, migrateErr))
		}
	}

	for _, ids := range [][]string{report.Migrated, report.Unchanged, report.Conflicted, report.Unresolved} {
		slices.Sort(ids)
	}

	return errors.Join(failures...)
}

func appendRangeMigrationResult(report *RangeMigrationReport, status migrationStatus, poolID string) {
	switch status {
	case migrationMigrated:
		report.Migrated = append(report.Migrated, poolID)
	case migrationUnchanged:
		report.Unchanged = append(report.Unchanged, poolID)
	case migrationConflicted:
		report.Conflicted = append(report.Conflicted, poolID)
	default:
		report.Unresolved = append(report.Unresolved, poolID)
	}
}

func (client *Client) beginRangeMigration(ctx context.Context) error {
	_, err := client.transitionRootPoolRegistry(ctx, rootRegistryTransition{
		Seed: client.seedRootPoolRegistry,
		Apply: func(registry *rootPoolRegistry) (bool, error) {
			if registry.SchemaVersion == document.SchemaVersionV2 {
				return false, nil
			}

			registry.SchemaVersion = document.SchemaVersionV2
			registry.RangeMigration = rootPoolRangeMigrationInProgress

			return true, nil
		},
	})

	return err
}

func (client *Client) finishRangeMigration(ctx context.Context) error {
	_, err := client.transitionRootPoolRegistry(ctx, rootRegistryTransition{
		Apply: func(registry *rootPoolRegistry) (bool, error) {
			if registry.SchemaVersion == document.SchemaVersionV2 &&
				registry.RangeMigration == rootPoolRangeMigrationComplete {
				return false, nil
			}

			if registry.SchemaVersion != document.SchemaVersionV2 ||
				registry.RangeMigration != rootPoolRangeMigrationInProgress {
				return false, fmt.Errorf("root registry range migration is not in progress: %w", ErrConflict)
			}

			registry.RangeMigration = rootPoolRangeMigrationComplete

			return true, nil
		},
	})

	return err
}

func (client *Client) readRangeMigrationRegistry(ctx context.Context) (*rootPoolRegistry, error) {
	data, _, err := client.store.Get(ctx, rootPoolRegistryKey)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	registry, err := decodeRootPoolRegistry(data)
	if err != nil {
		return nil, err
	}

	return &registry, nil
}

func (client *Client) migrateRangePool(ctx context.Context, poolID string) (migrationStatus, error) {
	state, err := client.readRangeMigrationState(ctx, poolID)
	if err != nil {
		return rangeMigrationReadStatus(err), err
	}

	if state.pool.SchemaVersion != document.SchemaVersionV3 {
		status, markerChanged, markerErr := client.publishRangePoolMarker(ctx, state)
		if markerErr != nil {
			return status, markerErr
		}

		state, err = client.readRangeMigrationState(ctx, poolID)
		if err != nil {
			return migrationUnresolved, err
		}

		if state.pool.SchemaVersion != document.SchemaVersionV3 {
			return migrationConflicted, rangeMigrationConflict(poolID, "pool marker was not published")
		}

		status, stateChanged, migrateErr := client.finishRangePoolMigration(ctx, state)
		if migrateErr == nil && (markerChanged || stateChanged) {
			status = migrationMigrated
		}

		return status, migrateErr
	}

	status, _, migrateErr := client.finishRangePoolMigration(ctx, state)

	return status, migrateErr
}

func (client *Client) finishRangePoolMigration(
	ctx context.Context,
	state rangeMigrationState,
) (migrationStatus, bool, error) {
	poolID := state.pool.ID

	if state.allocations != nil && state.allocations.SchemaVersion == document.SchemaVersionV4 {
		if _, err := assembleMigratedPool(state.pool, *state.allocations); err != nil {
			return migrationConflicted, false, rangeMigrationConflict(poolID, err.Error())
		}

		if err := client.verifyRangeMigrationCarveOut(ctx, state.pool, *state.allocations); err != nil {
			return rangeMigrationWriteStatus(err), false, err
		}

		if state.legacy == nil {
			return migrationUnchanged, false, nil
		}

		expected, err := rangeMigrationTarget(state.pool, *state.legacy)
		if err != nil {
			return migrationConflicted, false, rangeMigrationConflict(poolID, err.Error())
		}

		if !rangeMigrationStatesEqual(expected, *state.allocations) {
			return migrationConflicted, false, rangeMigrationConflict(poolID, "existing v4 target differs")
		}

		if err := client.deleteRangeMigrationLegacy(ctx, state.pool, state.legacyVersion, expected); err != nil {
			return rangeMigrationWriteStatus(err), false, err
		}

		return migrationMigrated, true, nil
	}

	if state.legacy == nil && state.allocations == nil {
		return migrationUnresolved, false, &OpError{
			Op: "migrate ranges", Pool: poolID, Reason: "range_migration_unresolved",
			Err: fmt.Errorf("pool marker has no allocation state: %w", ErrConflict),
		}
	}

	source := state.legacy
	if state.allocations != nil {
		if source != nil && !allocationDocumentsEqual(*source, *state.allocations) {
			return migrationConflicted, false, rangeMigrationConflict(poolID, "allocation-state keys differ")
		}

		source = state.allocations
	}

	expected, err := rangeMigrationTarget(state.pool, *source)
	if err != nil {
		return migrationConflicted, false, rangeMigrationConflict(poolID, err.Error())
	}

	if err := client.verifyRangeMigrationCarveOut(ctx, state.pool, expected); err != nil {
		return rangeMigrationWriteStatus(err), false, err
	}

	changed, err := client.writeRangeMigrationTarget(ctx, state, expected)
	if err != nil {
		return rangeMigrationWriteStatus(err), changed, err
	}

	if state.legacy != nil {
		if err := client.deleteRangeMigrationLegacy(ctx, state.pool, state.legacyVersion, expected); err != nil {
			return rangeMigrationWriteStatus(err), changed, err
		}
	}

	return migrationMigrated, true, nil
}

func (client *Client) readRangeMigrationState(
	ctx context.Context,
	poolID string,
) (rangeMigrationState, error) {
	poolData, poolVersion, err := client.store.Get(ctx, poolKey(poolID))
	if err != nil {
		return rangeMigrationState{}, err
	}

	pool, err := decodePoolDocument(poolData, poolID)
	if err != nil {
		return rangeMigrationState{}, rangeMigrationConflict(poolID, err.Error())
	}

	state := rangeMigrationState{pool: pool, poolData: poolData, poolVersion: poolVersion}

	legacyData, legacyVersion, legacyErr := client.store.Get(ctx, reservationsKey(poolID))
	if legacyErr == nil {
		legacy, decodeErr := decodeReservationsDocument(legacyData, poolID)
		if decodeErr != nil {
			return rangeMigrationState{}, rangeMigrationConflict(poolID, decodeErr.Error())
		}

		state.legacy, state.legacyVersion = &legacy, legacyVersion
	} else if !errors.Is(legacyErr, storage.ErrNotFound) {
		return rangeMigrationState{}, legacyErr
	}

	allocationData, allocationVersion, allocationErr := client.store.Get(ctx, allocationsKey(poolID))
	if allocationErr == nil {
		allocations, decodeErr := decodeAllocationsDocument(allocationData, poolID)
		if decodeErr != nil {
			return rangeMigrationState{}, rangeMigrationConflict(poolID, decodeErr.Error())
		}

		state.allocations = &allocations
		state.allocationsData = allocationData
		state.allocationsVersion = allocationVersion
	} else if !errors.Is(allocationErr, storage.ErrNotFound) {
		return rangeMigrationState{}, allocationErr
	}

	return state, nil
}

func (client *Client) publishRangePoolMarker(
	ctx context.Context,
	state rangeMigrationState,
) (migrationStatus, bool, error) {
	poolID := state.pool.ID
	expected := state.pool
	expected.SchemaVersion = document.SchemaVersionV3

	expected.MigrationCIDRs = append([]netip.Prefix(nil), state.pool.CIDRs...)

	data, err := encodePoolDocument(expected)
	if err != nil {
		return migrationConflicted, false, rangeMigrationConflict(poolID, err.Error())
	}

	_, err = client.store.PutIfMatch(ctx, poolKey(poolID), data, state.poolVersion)
	if err == nil {
		return migrationMigrated, true, nil
	}

	if !errors.Is(err, storage.ErrUnknownOutcome) && !errors.Is(err, storage.ErrPreconditionFailed) {
		return migrationUnresolved, false, err
	}

	observed, _, getErr := client.store.Get(ctx, poolKey(poolID))
	if getErr != nil {
		return migrationUnresolved, false, errors.Join(err, getErr)
	}

	if !bytes.Equal(observed, data) {
		if bytes.Equal(observed, state.poolData) {
			return migrationUnresolved, false, err
		}

		return migrationConflicted, false, errors.Join(err,
			rangeMigrationConflict(poolID, "observed pool marker differs"))
	}

	return migrationMigrated, false, nil
}

func (client *Client) writeRangeMigrationTarget(
	ctx context.Context,
	state rangeMigrationState,
	expected reservationsDocument,
) (bool, error) {
	data, err := encodeAllocationsDocument(expected)
	if err != nil {
		return false, err
	}

	var writeErr error

	changed := false

	if state.allocations == nil {
		_, writeErr = client.store.CreateIfAbsent(ctx, allocationsKey(state.pool.ID), data)
		changed = writeErr == nil
	} else {
		_, writeErr = client.store.PutIfMatch(
			ctx, allocationsKey(state.pool.ID), data, state.allocationsVersion,
		)
		changed = writeErr == nil
	}

	if writeErr == nil {
		return changed, nil
	}

	if !errors.Is(writeErr, storage.ErrUnknownOutcome) &&
		!errors.Is(writeErr, storage.ErrPreconditionFailed) {
		return false, writeErr
	}

	observed, _, getErr := client.store.Get(ctx, allocationsKey(state.pool.ID))
	if getErr != nil {
		return changed, errors.Join(writeErr, getErr)
	}

	decoded, decodeErr := decodeAllocationsDocument(observed, state.pool.ID)
	if decodeErr != nil {
		return changed, rangeMigrationConflict(state.pool.ID, decodeErr.Error())
	}

	if !rangeMigrationStatesEqual(expected, decoded) {
		if state.allocations != nil && bytes.Equal(observed, state.allocationsData) {
			return changed, writeErr
		}

		return changed, rangeMigrationConflict(state.pool.ID, "observed v4 target differs")
	}

	return false, nil
}

func (client *Client) deleteRangeMigrationLegacy(
	ctx context.Context,
	pool poolDocument,
	legacyVersion storage.Version,
	expected reservationsDocument,
) error {
	err := client.store.DeleteIfMatch(ctx, reservationsKey(pool.ID), legacyVersion)
	if err == nil {
		return client.verifyRangeMigrationTarget(ctx, pool, expected)
	}

	if !errors.Is(err, storage.ErrUnknownOutcome) && !errors.Is(err, storage.ErrPreconditionFailed) {
		return err
	}

	_, currentVersion, legacyErr := client.store.Get(ctx, reservationsKey(pool.ID))
	if errors.Is(legacyErr, storage.ErrNotFound) {
		return client.verifyRangeMigrationTarget(ctx, pool, expected)
	}

	if legacyErr != nil {
		return errors.Join(err, legacyErr)
	}

	if currentVersion == legacyVersion {
		return fmt.Errorf("legacy range-migration state remains after conditional delete: %w", err)
	}

	return fmt.Errorf("legacy range-migration state changed: %w: %w", err, ErrConflict)
}

func (client *Client) verifyRangeMigrationTarget(
	ctx context.Context,
	pool poolDocument,
	expected reservationsDocument,
) error {
	data, _, err := client.store.Get(ctx, allocationsKey(pool.ID))
	if err != nil {
		return err
	}

	observed, err := decodeAllocationsDocument(data, pool.ID)
	if err != nil {
		return err
	}

	if !rangeMigrationStatesEqual(expected, observed) {
		return rangeMigrationConflict(pool.ID, "v4 target changed before legacy cleanup confirmation")
	}

	return nil
}

func (client *Client) verifyRangeMigrationCarveOut(
	ctx context.Context,
	pool poolDocument,
	childState reservationsDocument,
) error {
	if pool.Parent == nil {
		return nil
	}

	parent, err := client.readRangeMigrationState(ctx, pool.Parent.PoolID)
	if err != nil {
		if errors.Is(err, ErrConflict) {
			return rangeMigrationConflict(pool.ID, fmt.Sprintf("read parent carve-out: %v", err))
		}

		return err
	}

	var parentState *reservationsDocument
	if parent.allocations != nil {
		parentState = parent.allocations
	}

	if parent.legacy != nil {
		if parentState != nil && !allocationDocumentsEqual(*parent.legacy, *parentState) {
			return rangeMigrationConflict(pool.ID, "parent allocation-state keys differ")
		}

		if parentState == nil {
			parentState = parent.legacy
		}
	}

	if parentState == nil || parentState.PoolID != pool.Parent.PoolID ||
		parentState.Incarnation != parent.pool.Incarnation {
		return rangeMigrationConflict(pool.ID, "parent state identity does not match")
	}

	carveOut, ok := parentState.Allocations[pool.Parent.AllocationID]
	if !ok || carveOut.ID != pool.Parent.AllocationID || carveOut.PoolID != pool.Parent.PoolID {
		return rangeMigrationConflict(pool.ID, "parent carve-out is missing")
	}

	if len(childState.Ranges) != 1 || carveOut.CIDR != childState.Ranges[0].Request.CIDR {
		return rangeMigrationConflict(pool.ID, "parent carve-out CIDR differs from child")
	}

	return nil
}

func rangeMigrationTarget(pool poolDocument, source reservationsDocument) (reservationsDocument, error) {
	if pool.SchemaVersion != document.SchemaVersionV3 {
		return reservationsDocument{}, fmt.Errorf("pool schema_version %d: %w", pool.SchemaVersion, ErrConflict)
	}

	ranges := make([]NamedRange, len(pool.MigrationCIDRs))
	for index, cidr := range pool.MigrationCIDRs {
		name, err := DefaultRangeName(cidr)
		if err != nil {
			return reservationsDocument{}, err
		}

		ranges[index] = NamedRange{Name: name, Request: RangeRequest{CIDR: cidr}}
	}

	ranges, err := canonicalNamedRanges(ranges, pool.Family)
	if err != nil {
		return reservationsDocument{}, err
	}

	target := source
	target.SchemaVersion = document.SchemaVersionV4
	target.Ranges = ranges
	target.RangeRevision = pool.Incarnation

	if _, err := assembleMigratedPool(pool, target); err != nil {
		return reservationsDocument{}, err
	}

	return target, nil
}

func rangeMigrationStatesEqual(left, right reservationsDocument) bool {
	return reflect.DeepEqual(left, right)
}

func rangeMigrationReadStatus(err error) migrationStatus {
	if errors.Is(err, ErrConflict) || errors.Is(err, errMigrationConflict) {
		return migrationConflicted
	}

	return migrationUnresolved
}

func rangeMigrationWriteStatus(err error) migrationStatus {
	if errors.Is(err, ErrConflict) {
		return migrationConflicted
	}

	return migrationUnresolved
}

func rangeMigrationConflict(poolID, reason string) error {
	return &OpError{
		Op: "migrate ranges", Pool: poolID, Reason: "range_migration_conflict",
		Err: fmt.Errorf("%s: %w", reason, ErrConflict),
	}
}
