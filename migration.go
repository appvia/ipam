// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/appvia/ipam/internal/document"
	"github.com/appvia/ipam/storage"
)

var errMigrationConflict = errors.New("allocation migration conflict")

// MigrationReport accounts for every pool observed by MigrateAllocations.
type MigrationReport struct {
	Migrated   []string `json:"migrated"`
	Unchanged  []string `json:"unchanged"`
	Conflicted []string `json:"conflicted"`
	Unresolved []string `json:"unresolved"`
}

type migrationState struct {
	pool          poolDocument
	legacy        *reservationsDocument
	legacyVersion storage.Version
	allocations   *reservationsDocument
}

// MigrateAllocations explicitly moves each pool's legacy reservations document
// to a version 3 allocations document. Conditional creation and deletion are
// the cutover boundary; a failed pool never causes another pool to be guessed.
func (client *Client) MigrateAllocations(ctx context.Context) (MigrationReport, error) {
	if err := validateClient(client); err != nil {
		return MigrationReport{}, err
	}

	keys, err := client.store.List(ctx, poolsPrefix)
	if err != nil {
		return MigrationReport{}, err
	}

	report := MigrationReport{
		Migrated: []string{}, Unchanged: []string{}, Conflicted: []string{}, Unresolved: []string{},
	}

	var failures []error

	for _, key := range keys {
		poolID, ok := idFromKey(key, poolsPrefix)
		if !ok {
			continue
		}

		status, migrateErr := client.migrateAllocationsPool(ctx, poolID)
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

		if migrateErr != nil {
			failures = append(failures, fmt.Errorf("migrate allocations pool %s: %w", poolID, migrateErr))
		}
	}

	for _, ids := range [][]string{report.Migrated, report.Unchanged, report.Conflicted, report.Unresolved} {
		slices.Sort(ids)
	}

	return report, errors.Join(failures...)
}

type migrationStatus int

const (
	migrationUnresolved migrationStatus = iota
	migrationMigrated
	migrationUnchanged
	migrationConflicted
)

func (client *Client) migrateAllocationsPool(ctx context.Context, poolID string) (migrationStatus, error) {
	state, err := client.readMigrationState(ctx, poolID)
	if err != nil {
		if errors.Is(err, errMigrationConflict) {
			return migrationConflicted, err
		}

		return migrationUnresolved, err
	}

	switch {
	case state.legacy == nil && state.allocations == nil:
		return migrationUnresolved, &OpError{Op: "migrate allocations", Pool: poolID, Err: ErrNotFound}
	case state.legacy == nil:
		if state.pool.SchemaVersion == document.SchemaVersionV3 &&
			state.allocations.SchemaVersion == document.SchemaVersionV4 {
			_, err := assembleMigratedPool(state.pool, *state.allocations)
			if err != nil {
				return migrationConflicted, wrapMigrationConflict(err)
			}

			return migrationUnchanged, nil
		}

		if err := validate(state.pool, *state.allocations); err != nil {
			return migrationConflicted, wrapMigrationConflict(err)
		}

		return migrationUnchanged, nil
	case state.allocations != nil:
		if err := validateEquivalentMigration(state); err != nil {
			return migrationConflicted, wrapMigrationConflict(err)
		}

		return client.finishAllocationMigration(ctx, poolID, *state.legacy, state.legacyVersion, "", false)
	}

	if err := validate(state.pool, *state.legacy); err != nil {
		return migrationConflicted, wrapMigrationConflict(err)
	}

	encoded, err := encodeAllocationsDocument(*state.legacy)
	if err != nil {
		return migrationConflicted, wrapMigrationConflict(err)
	}

	createdVersion, createErr := client.store.CreateIfAbsent(ctx, allocationsKey(poolID), encoded)
	owned := createErr == nil

	if createErr != nil {
		if !errors.Is(createErr, storage.ErrPreconditionFailed) && !errors.Is(createErr, storage.ErrUnknownOutcome) {
			return migrationUnresolved, createErr
		}

		current, version, getErr := client.store.Get(ctx, allocationsKey(poolID))
		if getErr != nil {
			return migrationUnresolved, errors.Join(createErr, getErr)
		}

		observed, decodeErr := decodeAllocationsDocument(current, poolID)
		if decodeErr != nil || !allocationDocumentsEqual(*state.legacy, observed) {
			return migrationConflicted, errors.Join(createErr, decodeErr, migrationDifferentTargetError(poolID))
		}

		createdVersion = version
	}

	return client.finishAllocationMigration(
		ctx, poolID, *state.legacy, state.legacyVersion, createdVersion, owned,
	)
}

func (client *Client) readMigrationState(ctx context.Context, poolID string) (migrationState, error) {
	poolData, _, err := client.store.Get(ctx, poolKey(poolID))
	if err != nil {
		return migrationState{}, err
	}

	pool, err := decodePoolDocument(poolData, poolID)
	if err != nil {
		return migrationState{}, errors.Join(errMigrationConflict, err, ErrConflict)
	}

	state := migrationState{pool: pool}

	legacyData, legacyVersion, legacyErr := client.store.Get(ctx, reservationsKey(poolID))
	if legacyErr == nil {
		legacy, decodeErr := decodeReservationsDocument(legacyData, poolID)
		if decodeErr != nil {
			return migrationState{}, errors.Join(errMigrationConflict, decodeErr, ErrConflict)
		}

		state.legacy = &legacy
		state.legacyVersion = legacyVersion
	} else if !errors.Is(legacyErr, storage.ErrNotFound) {
		return migrationState{}, legacyErr
	}

	allocationData, _, allocationErr := client.store.Get(ctx, allocationsKey(poolID))
	if allocationErr == nil {
		allocations, decodeErr := decodeAllocationsDocument(allocationData, poolID)
		if decodeErr != nil {
			return migrationState{}, errors.Join(errMigrationConflict, decodeErr, ErrConflict)
		}

		state.allocations = &allocations
	} else if !errors.Is(allocationErr, storage.ErrNotFound) {
		return migrationState{}, allocationErr
	}

	return state, nil
}

func validateEquivalentMigration(state migrationState) error {
	if err := validate(state.pool, *state.legacy); err != nil {
		return err
	}

	if err := validate(state.pool, *state.allocations); err != nil {
		return err
	}

	if !allocationDocumentsEqual(*state.legacy, *state.allocations) {
		return migrationDifferentTargetError(state.pool.ID)
	}

	return nil
}

func (client *Client) finishAllocationMigration(
	ctx context.Context,
	poolID string,
	legacy reservationsDocument,
	legacyVersion storage.Version,
	createdVersion storage.Version,
	owned bool,
) (migrationStatus, error) {
	current, _, err := client.store.Get(ctx, allocationsKey(poolID))
	if err != nil {
		return migrationUnresolved, err
	}

	observed, err := decodeAllocationsDocument(current, poolID)
	if err != nil {
		return migrationConflicted, wrapMigrationConflict(err)
	}

	if !allocationDocumentsEqual(legacy, observed) {
		return migrationConflicted, migrationDifferentTargetError(poolID)
	}

	err = client.store.DeleteIfMatch(ctx, reservationsKey(poolID), legacyVersion)
	if err == nil {
		return client.confirmAllocationMigration(ctx, poolID, legacy)
	}

	if !errors.Is(err, storage.ErrPreconditionFailed) && !errors.Is(err, storage.ErrUnknownOutcome) {
		return migrationUnresolved, err
	}

	confirmed, confirmErr := client.confirmAllocationMigration(ctx, poolID, legacy)
	if confirmErr == nil {
		return confirmed, nil
	}

	if confirmed == migrationConflicted {
		return confirmed, confirmErr
	}

	legacyData, _, getErr := client.store.Get(ctx, reservationsKey(poolID))
	if errors.Is(getErr, storage.ErrNotFound) {
		return migrationUnresolved, errors.Join(err, confirmErr, getErr)
	}

	if getErr != nil {
		return migrationUnresolved, errors.Join(err, confirmErr, getErr)
	}

	if _, decodeErr := decodeReservationsDocument(legacyData, poolID); decodeErr != nil {
		return migrationConflicted, wrapMigrationConflict(errors.Join(err, confirmErr, decodeErr))
	}

	if owned {
		cleanupErr := client.store.DeleteIfMatch(ctx, allocationsKey(poolID), createdVersion)
		if cleanupErr != nil && !errors.Is(cleanupErr, storage.ErrNotFound) {
			return migrationUnresolved, errors.Join(err, confirmErr, cleanupErr)
		}
	}

	return migrationConflicted, errors.Join(err, confirmErr,
		fmt.Errorf("legacy allocation state remains after cutover: %w", ErrConflict))
}

func (client *Client) confirmAllocationMigration(
	ctx context.Context,
	poolID string,
	expected reservationsDocument,
) (migrationStatus, error) {
	_, _, legacyErr := client.store.Get(ctx, reservationsKey(poolID))
	if !errors.Is(legacyErr, storage.ErrNotFound) {
		return migrationUnresolved, errors.Join(
			legacyErr,
			fmt.Errorf("legacy allocation state still exists: %w", ErrConflict),
		)
	}

	data, _, err := client.store.Get(ctx, allocationsKey(poolID))
	if err != nil {
		return migrationUnresolved, err
	}

	observed, err := decodeAllocationsDocument(data, poolID)
	if err != nil {
		return migrationConflicted, wrapMigrationConflict(err)
	}

	if !allocationDocumentsEqual(expected, observed) {
		return migrationConflicted, migrationDifferentTargetError(poolID)
	}

	return migrationMigrated, nil
}

func allocationDocumentsEqual(left, right reservationsDocument) bool {
	left.SchemaVersion, right.SchemaVersion = 0, 0
	left.Ranges, right.Ranges = nil, nil
	left.RangeRevision, right.RangeRevision = "", ""

	return reflect.DeepEqual(left, right)
}

func migrationDifferentTargetError(poolID string) error {
	return &OpError{
		Op: "migrate allocations", Pool: poolID, Reason: "migration_conflict",
		Err: fmt.Errorf("existing documents differ: %w", ErrConflict),
	}
}

func wrapMigrationConflict(err error) error {
	return errors.Join(errMigrationConflict, ErrConflict, err)
}

func (r MigrationReport) String() string {
	return strings.Join([]string{
		"migrated=" + strings.Join(r.Migrated, ","),
		"unchanged=" + strings.Join(r.Unchanged, ","),
		"conflicted=" + strings.Join(r.Conflicted, ","),
		"unresolved=" + strings.Join(r.Unresolved, ","),
	}, " ")
}
