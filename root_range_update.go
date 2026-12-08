// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"context"
	"fmt"
	"net/netip"
	"slices"

	"github.com/appvia/ipam/internal/document"
)

type rootPoolRangeUpdate struct {
	PoolID           string
	Incarnation      string
	Family           int
	UpdateID         string
	SourceCIDRs      []netip.Prefix
	DestinationCIDRs []netip.Prefix
}

func (client *Client) reserveRootPoolRangeUpdate(
	ctx context.Context,
	pool poolDocument,
	destination []netip.Prefix,
) (rootPoolRangeUpdate, error) {
	updateID, err := client.newIncarnation()
	if err != nil {
		return rootPoolRangeUpdate{}, err
	}

	source, err := canonicalRootRegistryCIDRs(pool.ID, pool.Family, pool.CIDRs)
	if err != nil {
		return rootPoolRangeUpdate{}, err
	}

	destination, err = canonicalRootRegistryCIDRs(pool.ID, pool.Family, destination)
	if err != nil {
		return rootPoolRangeUpdate{}, err
	}

	update := rootPoolRangeUpdate{
		PoolID:           pool.ID,
		Incarnation:      pool.Incarnation,
		Family:           pool.Family,
		UpdateID:         updateID,
		SourceCIDRs:      source,
		DestinationCIDRs: destination,
	}

	_, err = client.transitionRootPoolRegistry(ctx, rootRegistryTransition{
		Apply: func(registry *rootPoolRegistry) (bool, error) {
			if registry.SchemaVersion != document.SchemaVersionV2 ||
				registry.RangeMigration != rootPoolRangeMigrationComplete {
				return false, &OpError{
					Op: "update pool ranges", Pool: pool.ID, Reason: "range_migration_required",
					Err: fmt.Errorf("range migration is not complete: %w", ErrConflict),
				}
			}

			var owned *rootPoolRegistryEntry

			for index := range registry.Roots {
				entry := &registry.Roots[index]
				if entry.PoolID != pool.ID {
					continue
				}

				if entry.Incarnation != pool.Incarnation || entry.Family != pool.Family ||
					entry.State != rootPoolStateActive || !slices.Equal(entry.CIDRs, source) {
					return false, &OpError{
						Op: "update pool ranges", Pool: pool.ID, Reason: "contention",
						Err: fmt.Errorf("root registry no longer matches source state: %w", ErrConflict),
					}
				}

				owned = entry

				break
			}

			if owned == nil {
				return false, fmt.Errorf("reserve root range update %q: registry entry not found: %w", pool.ID, ErrConflict)
			}

			proposed := rootPoolRegistryEntry{
				PoolID: pool.ID, Incarnation: pool.Incarnation, Family: pool.Family,
				CIDRs: destination, State: rootPoolStateActive,
			}
			for _, existing := range registry.Roots {
				if existing.PoolID == pool.ID {
					continue
				}

				if rootPoolEntriesOverlap(existing, proposed) {
					return false, rootRangeOverlapError(pool.ID, existing.PoolID)
				}
			}

			owned.State = rootPoolStateUpdating
			owned.UpdateID = updateID
			owned.SourceCIDRs = slices.Clone(source)
			owned.DestinationCIDRs = slices.Clone(destination)

			return true, nil
		},
	})
	if err != nil {
		return rootPoolRangeUpdate{}, err
	}

	return update, nil
}

func (client *Client) rollbackRootPoolRangeUpdate(
	ctx context.Context,
	update rootPoolRangeUpdate,
) error {
	return client.finishRootPoolRangeUpdate(ctx, update, false)
}

func (client *Client) activateRootPoolRangeUpdate(
	ctx context.Context,
	update rootPoolRangeUpdate,
) error {
	return client.finishRootPoolRangeUpdate(ctx, update, true)
}

func (client *Client) finishRootPoolRangeUpdate(
	ctx context.Context,
	update rootPoolRangeUpdate,
	activate bool,
) error {
	observed := false

	_, err := client.transitionRootPoolRegistry(ctx, rootRegistryTransition{
		Apply: func(registry *rootPoolRegistry) (bool, error) {
			observed = false

			for index := range registry.Roots {
				entry := &registry.Roots[index]
				if entry.PoolID != update.PoolID || entry.Incarnation != update.Incarnation {
					continue
				}

				if entry.State != rootPoolStateUpdating {
					if (!activate && (slices.Equal(entry.CIDRs, update.SourceCIDRs) ||
						slices.Equal(entry.CIDRs, update.DestinationCIDRs))) ||
						(activate && slices.Equal(entry.CIDRs, update.DestinationCIDRs)) {
						observed = true

						return false, nil
					}

					return false, rootRangeOwnershipConflict(update, entry.UpdateID)
				}

				if entry.UpdateID != update.UpdateID ||
					!slices.Equal(entry.SourceCIDRs, update.SourceCIDRs) ||
					!slices.Equal(entry.DestinationCIDRs, update.DestinationCIDRs) {
					return false, rootRangeOwnershipConflict(update, entry.UpdateID)
				}

				observed = true
				entry.State = rootPoolStateActive
				entry.UpdateID = ""
				entry.SourceCIDRs = nil

				entry.DestinationCIDRs = nil
				if activate {
					entry.CIDRs = slices.Clone(update.DestinationCIDRs)
				} else {
					entry.CIDRs = slices.Clone(update.SourceCIDRs)
				}

				return true, nil
			}

			return false, rootRangeOwnershipConflict(update, "")
		},
	})
	if err != nil {
		return err
	}

	if !observed {
		return rootRangeOwnershipConflict(update, "")
	}

	return nil
}

func rootRangeOwnershipConflict(update rootPoolRangeUpdate, owner string) error {
	return &OpError{
		Op: "update pool ranges", Pool: update.PoolID, ID: update.UpdateID, Reason: "contention",
		Err: fmt.Errorf("root range update is owned by %q: %w", owner, ErrConflict),
	}
}

func rootRangeOverlapError(poolID, existingID string) error {
	return &OpError{
		Op: "update pool ranges", Pool: poolID, Reason: "overlap",
		Err: fmt.Errorf("root range overlaps existing pool %q: %w", existingID, ErrConflict),
	}
}
