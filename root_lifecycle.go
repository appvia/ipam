// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"context"
	"errors"
	"net/netip"
	"slices"

	"github.com/appvia/ipam/storage"
)

func (client *Client) removeOwnedPendingRootPoolReservation(
	ctx context.Context,
	proposed poolDocument,
) error {
	_, err := client.transitionRootPoolRegistry(ctx, rootRegistryTransition{
		Apply: func(registry *rootPoolRegistry) (bool, error) {
			for index, entry := range registry.Roots {
				if entry.PoolID != proposed.ID || entry.Incarnation != proposed.Incarnation {
					continue
				}

				if entry.State != rootPoolStatePending {
					return false, nil
				}

				registry.Roots = slices.Delete(registry.Roots, index, index+1)

				return true, nil
			}

			return false, nil
		},
	})

	return err
}

func (client *Client) removeOwnedRootPoolReservation(
	ctx context.Context,
	proposed poolDocument,
) error {
	_, _, err := client.store.Get(ctx, rootPoolRegistryKey)
	if errors.Is(err, storage.ErrNotFound) {
		return nil
	}

	if err != nil {
		return err
	}

	_, err = client.transitionRootPoolRegistry(ctx, rootRegistryTransition{
		Apply: func(registry *rootPoolRegistry) (bool, error) {
			for index, entry := range registry.Roots {
				if entry.PoolID != proposed.ID || entry.Incarnation != proposed.Incarnation {
					continue
				}

				registry.Roots = slices.Delete(registry.Roots, index, index+1)

				return true, nil
			}

			return false, nil
		},
	})

	return err
}

func (client *Client) markOwnedRootPoolDeleting(
	ctx context.Context,
	proposed poolDocument,
) error {
	_, _, err := client.store.Get(ctx, rootPoolRegistryKey)
	if errors.Is(err, storage.ErrNotFound) {
		return nil
	}

	if err != nil {
		return err
	}

	_, err = client.transitionRootPoolRegistry(ctx, rootRegistryTransition{
		Apply: func(registry *rootPoolRegistry) (bool, error) {
			for index := range registry.Roots {
				entry := &registry.Roots[index]
				if entry.PoolID != proposed.ID || entry.Incarnation != proposed.Incarnation {
					continue
				}

				if entry.State == rootPoolStateDeleting {
					return false, nil
				}

				entry.State = rootPoolStateDeleting

				return true, nil
			}

			return false, nil
		},
	})

	return err
}

func (client *Client) markKnownRootPoolDeleting(
	ctx context.Context,
	proposed poolDocument,
) error {
	data, _, err := client.store.Get(ctx, rootPoolRegistryKey)
	if errors.Is(err, storage.ErrNotFound) {
		return nil
	}

	if err != nil {
		return err
	}

	registry, err := decodeRootPoolRegistry(data)
	if err != nil {
		return nil
	}

	for _, entry := range registry.Roots {
		if entry.PoolID == proposed.ID && entry.Incarnation == proposed.Incarnation {
			return client.markOwnedRootPoolDeleting(ctx, proposed)
		}
	}

	return nil
}

func (client *Client) removeDeletingRootPoolReservation(
	ctx context.Context,
	poolID string,
) (bool, error) {
	_, _, err := client.store.Get(ctx, rootPoolRegistryKey)
	if errors.Is(err, storage.ErrNotFound) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	removed := false
	_, err = client.transitionRootPoolRegistry(ctx, rootRegistryTransition{
		Apply: func(registry *rootPoolRegistry) (bool, error) {
			removed = false

			for index, entry := range registry.Roots {
				if entry.PoolID != poolID || entry.State != rootPoolStateDeleting {
					continue
				}

				registry.Roots = slices.Delete(registry.Roots, index, index+1)
				removed = true

				return true, nil
			}

			return false, nil
		},
	})

	return removed, err
}

func (client *Client) removeKnownRootPoolReservation(
	ctx context.Context,
	proposed poolDocument,
) error {
	data, _, err := client.store.Get(ctx, rootPoolRegistryKey)
	if errors.Is(err, storage.ErrNotFound) {
		return nil
	}

	if err != nil {
		return err
	}

	registry, err := decodeRootPoolRegistry(data)
	if err != nil {
		return nil
	}

	for _, entry := range registry.Roots {
		if entry.PoolID == proposed.ID && entry.Incarnation == proposed.Incarnation {
			return client.removeOwnedRootPoolReservation(ctx, proposed)
		}
	}

	return nil
}

func rootPoolEntriesOverlap(left, right rootPoolRegistryEntry) bool {
	if left.Family != right.Family {
		return false
	}

	for _, leftCIDR := range left.CIDRs {
		for _, rightCIDR := range right.CIDRs {
			if rootCIDRsOverlap(leftCIDR, rightCIDR) {
				return true
			}
		}
	}

	return false
}

func rootCIDRsOverlap(left, right netip.Prefix) bool {
	return left.Addr().Is4() == right.Addr().Is4() && left.Overlaps(right)
}
