// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/appvia/ipam/storage"
)

var errRootPoolReservationPending = errors.New("root pool reservation is pending")

func (client *Client) rootPoolReservationInProgress(ctx context.Context, spec PoolSpec) (bool, error) {
	data, _, err := client.store.Get(ctx, rootPoolRegistryKey)
	if errors.Is(err, storage.ErrNotFound) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	registry, err := decodeRootPoolRegistry(data)
	if err != nil {
		return false, err
	}

	proposed, err := canonicalPool(Pool{ID: spec.ID, CIDRs: spec.CIDRs})
	if err != nil {
		return false, err
	}

	for _, entry := range registry.Roots {
		if entry.PoolID == proposed.ID && entry.Family == proposed.Family &&
			slices.Equal(entry.CIDRs, proposed.CIDRs) &&
			(entry.State == rootPoolStatePending || entry.State == rootPoolStateActive) {
			return true, nil
		}
	}

	return false, nil
}

func (client *Client) reserveRootPoolRange(ctx context.Context, proposed poolDocument) error {
	if err := client.recoverRootPoolRangeUpdates(ctx); err != nil {
		return err
	}

	entry := rootPoolRegistryEntry{
		PoolID:      proposed.ID,
		Incarnation: proposed.Incarnation,
		Family:      proposed.Family,
		CIDRs:       slices.Clone(proposed.CIDRs),
		State:       rootPoolStatePending,
	}

	_, err := client.transitionRootPoolRegistry(ctx, rootRegistryTransition{
		Seed: client.seedRootPoolRegistry,
		Apply: func(registry *rootPoolRegistry) (bool, error) {
			for _, existing := range registry.Roots {
				if existing.PoolID == proposed.ID {
					if existing.Incarnation == proposed.Incarnation &&
						existing.Family == entry.Family &&
						slices.Equal(existing.CIDRs, entry.CIDRs) &&
						(existing.State == rootPoolStatePending || existing.State == rootPoolStateActive) {
						return false, nil
					}

					if existing.Family == entry.Family &&
						slices.Equal(existing.CIDRs, entry.CIDRs) &&
						existing.State != rootPoolStateDeleting {
						return false, errRootPoolReservationPending
					}

					return false, poolExistsError(proposed.ID)
				}

				if rootPoolEntriesOverlap(existing, entry) {
					return false, &OpError{
						Op:     "create pool",
						Pool:   proposed.ID,
						Reason: "overlap",
						Err: fmt.Errorf(
							"root range overlaps existing pool %q: %w",
							existing.PoolID,
							ErrConflict,
						),
					}
				}
			}

			registry.Roots = append(registry.Roots, entry)

			return true, nil
		},
	})

	return err
}

func (client *Client) activateRootPoolReservation(ctx context.Context, proposed poolDocument) error {
	_, err := client.transitionRootPoolRegistry(ctx, rootRegistryTransition{
		Apply: func(registry *rootPoolRegistry) (bool, error) {
			for index := range registry.Roots {
				entry := &registry.Roots[index]
				if entry.PoolID != proposed.ID || entry.Incarnation != proposed.Incarnation {
					continue
				}

				if entry.State == rootPoolStateActive {
					return false, nil
				}

				if entry.State != rootPoolStatePending {
					return false, fmt.Errorf(
						"activate root pool %q incarnation %s from state %q: %w",
						proposed.ID,
						proposed.Incarnation,
						entry.State,
						ErrConflict,
					)
				}

				entry.State = rootPoolStateActive

				return true, nil
			}

			return false, fmt.Errorf(
				"activate root pool %q incarnation %s: reservation not found: %w",
				proposed.ID,
				proposed.Incarnation,
				ErrConflict,
			)
		},
	})

	return err
}

func (client *Client) seedRootPoolRegistry(ctx context.Context) (rootPoolRegistry, error) {
	pools, err := client.ListPools(ctx)
	if err != nil {
		return rootPoolRegistry{}, err
	}

	registry := rootPoolRegistry{Roots: make([]rootPoolRegistryEntry, 0, len(pools))}
	for _, listed := range pools {
		if listed.Parent != nil {
			continue
		}

		documents, err := client.readPoolDocuments(ctx, listed.ID)
		if errors.Is(err, ErrNotFound) {
			continue
		}

		if err != nil {
			return rootPoolRegistry{}, err
		}

		if !documents.usable() || documents.pool.Parent != nil {
			continue
		}

		registry.Roots = append(registry.Roots, rootPoolRegistryEntry{
			PoolID:      documents.pool.ID,
			Incarnation: documents.pool.Incarnation,
			Family:      documents.pool.Family,
			CIDRs:       slices.Clone(documents.pool.CIDRs),
			State:       rootPoolStateActive,
		})
	}

	return registry, nil
}
