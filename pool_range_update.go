// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"

	"github.com/appvia/ipam/internal/document"
	"github.com/appvia/ipam/storage"
)

// UpdatePoolRanges replaces the complete named range set of a migrated root
// pool. The optional expected source prevents a delta resolved from an earlier
// read from replacing newer ranges. The successful authoritative-state CAS is
// the commit point.
func (client *Client) UpdatePoolRanges(
	ctx context.Context,
	poolID string,
	desired []NamedRange,
	expectedSource ...[]NamedRange,
) (Pool, error) {
	if err := validateClient(client); err != nil {
		return Pool{}, err
	}

	if err := validatePoolID(poolID); err != nil {
		return Pool{}, &OpError{Op: "update pool ranges", Pool: poolID, Err: err}
	}

	pool, state, _, _, migrated, err := client.readPoolStateWithKey(
		ctx, "update pool ranges", poolID,
	)
	if err != nil {
		return Pool{}, err
	}

	if pool.Parent != nil {
		return Pool{}, rangeError(RangeReasonUnsupportedChildUpdate, ErrConflict)
	}

	if !migrated || pool.SchemaVersion != document.SchemaVersionV3 ||
		state.SchemaVersion != document.SchemaVersionV4 {
		return Pool{}, &OpError{
			Op:     "update pool ranges",
			Pool:   poolID,
			Reason: "range_migration_required",
			Err:    fmt.Errorf("range migration must complete before ranges can change: %w", ErrConflict),
		}
	}

	if err := validateRangeUpdateSource(poolID, expectedSource, state.Ranges); err != nil {
		return Pool{}, err
	}

	desired, err = canonicalNamedRanges(desired, pool.Family)
	if err != nil {
		return Pool{}, err
	}

	destinationCIDRs := namedRangeCIDRs(desired)
	if err := validateRangeUse(destinationCIDRs, state.Allocations); err != nil {
		return Pool{}, err
	}

	if err := client.recoverRootPoolRangeUpdates(ctx); err != nil {
		return Pool{}, err
	}

	var (
		stateKey string
		version  storage.Version
	)

	pool, state, stateKey, version, migrated, err = client.readPoolStateWithKey(
		ctx, "update pool ranges", poolID,
	)
	if err != nil {
		return Pool{}, err
	}

	if !migrated || pool.SchemaVersion != document.SchemaVersionV3 ||
		state.SchemaVersion != document.SchemaVersionV4 {
		return Pool{}, &OpError{
			Op:     "update pool ranges",
			Pool:   poolID,
			Reason: "range_migration_required",
			Err:    fmt.Errorf("range migration must complete before ranges can change: %w", ErrConflict),
		}
	}

	if err := validateRangeUpdateSource(poolID, expectedSource, state.Ranges); err != nil {
		return Pool{}, err
	}

	if err := validateRangeUse(destinationCIDRs, state.Allocations); err != nil {
		return Pool{}, err
	}

	if slices.Equal(state.Ranges, desired) {
		return poolRangeUpdateResult(pool, state, desired), nil
	}

	sourceRanges := slices.Clone(state.Ranges)
	sourceRevision := state.RangeRevision

	update, err := client.reserveRootPoolRangeUpdate(ctx, pool, destinationCIDRs)
	if err != nil {
		return Pool{}, err
	}

	state.Ranges = slices.Clone(desired)
	state.RangeRevision = update.UpdateID

	data, err := encodeAllocationsV4Document(state)
	if err != nil {
		return Pool{}, errors.Join(err, client.rollbackRootPoolRangeUpdate(ctx, update))
	}

	_, err = client.store.PutIfMatch(ctx, stateKey, data, version)
	switch {
	case err == nil:
		return client.finishCommittedRangeUpdate(ctx, update, pool, state), nil
	case errors.Is(err, storage.ErrUnknownOutcome):
		var last error

		for attempt := 1; ; attempt++ {
			observedData, _, readErr := client.store.Get(ctx, stateKey)
			if readErr == nil {
				observed, decodeErr := decodeAllocationsDocument(observedData, poolID)
				switch {
				case decodeErr != nil:
					last = decodeErr
				case observed.RangeRevision == update.UpdateID && slices.Equal(observed.Ranges, desired):
					return client.finishCommittedRangeUpdate(ctx, update, pool, observed), nil
				case observed.RangeRevision == sourceRevision && slices.Equal(observed.Ranges, sourceRanges):
					rollbackErr := client.rollbackRootPoolRangeUpdate(ctx, update)

					return Pool{}, errors.Join(
						contentionError("update pool ranges", poolID, update.UpdateID, err),
						rollbackErr,
					)
				default:
					last = fmt.Errorf(
						"range update state is not proven source or operation-stamped destination: %w",
						ErrConflict,
					)
				}
			} else {
				last = readErr
			}

			if client.attemptsExhausted(attempt) {
				return Pool{}, contentionError(
					"update pool ranges", poolID, update.UpdateID, errors.Join(err, last),
				)
			}

			if waitErr := client.waitRetryAfter(ctx, attempt-1, last); waitErr != nil {
				return Pool{}, errors.Join(
					contentionError("update pool ranges", poolID, update.UpdateID, err),
					waitErr,
				)
			}
		}
	case errors.Is(err, storage.ErrPreconditionFailed):
		return Pool{}, errors.Join(
			contentionError("update pool ranges", poolID, update.UpdateID, err),
			client.rollbackRootPoolRangeUpdate(ctx, update),
		)
	default:
		return Pool{}, errors.Join(
			mapStorageError("update pool ranges", poolID, update.UpdateID, err),
			client.rollbackRootPoolRangeUpdate(ctx, update),
		)
	}
}

func (client *Client) finishCommittedRangeUpdate(
	ctx context.Context,
	update rootPoolRangeUpdate,
	pool poolDocument,
	state reservationsDocument,
) Pool {
	if err := client.activateRootPoolRangeUpdate(ctx, update); err != nil {
		// The state CAS committed the new ranges. A registry activation failure
		// leaves the conservative source/destination reservation for recovery.
		return poolRangeUpdateResult(pool, state, state.Ranges)
	}

	return poolRangeUpdateResult(pool, state, state.Ranges)
}

func validateRangeUse(destination []netip.Prefix, allocations map[string]Allocation) error {
	for id, allocation := range allocations {
		if !insidePool(destination, allocation.CIDR) {
			return rangeError(
				RangeReasonInUse,
				fmt.Errorf("allocation %q CIDR %s is outside the final range set: %w", id, allocation.CIDR, ErrConflict),
			)
		}
	}

	return nil
}

func validateRangeUpdateSource(poolID string, expected [][]NamedRange, current []NamedRange) error {
	if len(expected) == 0 {
		return nil
	}

	if len(expected) != 1 {
		return &OpError{
			Op: "update pool ranges", Pool: poolID, Reason: RangeReasonInvalidRequest,
			Err: fmt.Errorf("only one expected source range set is allowed: %w", ErrInvalidArgument),
		}
	}

	if !slices.Equal(current, expected[0]) {
		return &OpError{
			Op: "update pool ranges", Pool: poolID, Reason: "range_update_conflict",
			Err: fmt.Errorf("pool ranges changed after the caller read them: %w", ErrConflict),
		}
	}

	return nil
}

func poolRangeUpdateResult(
	pool poolDocument,
	state reservationsDocument,
	ranges []NamedRange,
) Pool {
	result := clonePool(pool.Pool)
	result.Ranges = slices.Clone(ranges)
	result.CIDRs = namedRangeCIDRs(ranges)
	result.Policy.Cooldown = state.Cooldown

	return result
}
