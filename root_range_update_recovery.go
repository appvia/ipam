// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/appvia/ipam/internal/document"
	"github.com/appvia/ipam/storage"
)

func (client *Client) recoverRootPoolRangeUpdate(
	ctx context.Context,
	update rootPoolRangeUpdate,
) error {
	var last error

	for attempt := 1; ; attempt++ {
		registryData, _, err := client.store.Get(ctx, rootPoolRegistryKey)
		if err != nil {
			return fmt.Errorf("read root registry for range update recovery: %w", err)
		}

		registry, err := decodeRootPoolRegistry(registryData)
		if err != nil {
			return err
		}

		if !rootRegistryOwnsRangeUpdate(registry, update) {
			return nil
		}

		stateData, stateVersion, err := client.store.Get(ctx, allocationsKey(update.PoolID))
		if err != nil {
			return fmt.Errorf("read allocation state for range update recovery: %w", err)
		}

		state, err := decodeAllocationsDocument(stateData, update.PoolID)
		if err != nil {
			return err
		}

		if state.SchemaVersion != document.SchemaVersionV4 || state.Incarnation != update.Incarnation {
			return fmt.Errorf(
				"range update state identity does not match registry owner: %w",
				ErrConflict,
			)
		}

		stateCIDRs := namedRangeCIDRs(state.Ranges)
		committed := slices.Equal(stateCIDRs, update.DestinationCIDRs) &&
			state.RangeRevision == update.UpdateID

		uncommitted := slices.Equal(stateCIDRs, update.SourceCIDRs) &&
			state.RangeRevision != update.UpdateID
		if !committed && !uncommitted {
			return fmt.Errorf(
				"range update state does not prove exact source or operation-stamped destination: %w",
				ErrConflict,
			)
		}

		fenceRevision, err := client.newIncarnation()
		if err != nil {
			return err
		}

		state.RangeRevision = fenceRevision

		fencedData, err := encodeAllocationsV4Document(state)
		if err != nil {
			return err
		}

		_, err = client.store.PutIfMatch(ctx, allocationsKey(update.PoolID), fencedData, stateVersion)
		switch {
		case err == nil:
			return client.finishRootPoolRangeUpdate(ctx, update, committed)
		case errors.Is(err, storage.ErrUnknownOutcome):
			observed, _, getErr := client.store.Get(ctx, allocationsKey(update.PoolID))
			if getErr != nil {
				return errors.Join(err, fmt.Errorf("reread range update fence: %w", getErr))
			}

			observedState, decodeErr := decodeAllocationsDocument(observed, update.PoolID)
			if decodeErr != nil {
				return errors.Join(err, decodeErr)
			}

			if observedState.RangeRevision != fenceRevision {
				last = err

				break
			}

			return client.finishRootPoolRangeUpdate(ctx, update, committed)
		case errors.Is(err, storage.ErrPreconditionFailed):
			last = err
		default:
			return err
		}

		if client.attemptsExhausted(attempt) {
			return contentionError("recover root range update", update.PoolID, update.UpdateID, last)
		}

		if err := client.waitRetryAfter(ctx, attempt-1, last); err != nil {
			return err
		}
	}
}

func (client *Client) recoverRootPoolRangeUpdates(ctx context.Context) error {
	data, _, err := client.store.Get(ctx, rootPoolRegistryKey)
	if errors.Is(err, storage.ErrNotFound) {
		return nil
	}

	if err != nil {
		return err
	}

	registry, err := decodeRootPoolRegistry(data)
	if err != nil {
		return err
	}

	_, err = client.recoverRootPoolRangeUpdatesFromRegistry(ctx, registry)

	return err
}

func (client *Client) recoverRootPoolRangeUpdatesFromRegistry(
	ctx context.Context, registry rootPoolRegistry,
) (bool, error) {
	recovered := false

	for _, entry := range registry.Roots {
		if entry.State != rootPoolStateUpdating {
			continue
		}

		if err := client.recoverRootPoolRangeUpdate(ctx, rootRangeUpdateFromRegistryEntry(entry)); err != nil {
			return false, err
		}

		recovered = true
	}

	return recovered, nil
}

func rootRegistryOwnsRangeUpdate(registry rootPoolRegistry, update rootPoolRangeUpdate) bool {
	for _, entry := range registry.Roots {
		if entry.PoolID == update.PoolID && entry.Incarnation == update.Incarnation &&
			entry.Family == update.Family && entry.State == rootPoolStateUpdating &&
			entry.UpdateID == update.UpdateID &&
			slices.Equal(entry.SourceCIDRs, update.SourceCIDRs) &&
			slices.Equal(entry.DestinationCIDRs, update.DestinationCIDRs) {
			return true
		}
	}

	return false
}

func rootRangeUpdateFromRegistryEntry(entry rootPoolRegistryEntry) rootPoolRangeUpdate {
	return rootPoolRangeUpdate{
		PoolID:           entry.PoolID,
		Incarnation:      entry.Incarnation,
		Family:           entry.Family,
		UpdateID:         entry.UpdateID,
		SourceCIDRs:      slices.Clone(entry.SourceCIDRs),
		DestinationCIDRs: slices.Clone(entry.DestinationCIDRs),
	}
}
