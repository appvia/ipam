// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/appvia/ipam/internal/document"
)

func canonicalRootPoolRegistry(registry rootPoolRegistry) (rootPoolRegistry, error) {
	schemaVersion := registry.SchemaVersion
	if schemaVersion == 0 {
		schemaVersion = document.SchemaVersionV1
	}

	switch schemaVersion {
	case document.SchemaVersionV1:
		if registry.RangeMigration != "" {
			return rootPoolRegistry{}, fmt.Errorf(
				"root registry schema v1 cannot declare range migration: %w", ErrInvalidArgument,
			)
		}
	case document.SchemaVersionV2:
		if registry.RangeMigration != rootPoolRangeMigrationInProgress &&
			registry.RangeMigration != rootPoolRangeMigrationComplete {
			return rootPoolRegistry{}, fmt.Errorf(
				"root registry schema v2 range migration %q: %w",
				registry.RangeMigration,
				ErrInvalidArgument,
			)
		}
	default:
		return rootPoolRegistry{}, fmt.Errorf(
			"root registry schema_version %d: %w", schemaVersion, ErrUnsupportedSchema,
		)
	}

	canonical := rootPoolRegistry{
		SchemaVersion:  schemaVersion,
		RangeMigration: registry.RangeMigration,
		Roots:          make([]rootPoolRegistryEntry, len(registry.Roots)),
	}
	seenPoolIDs := make(map[string]struct{}, len(registry.Roots))

	for index, entry := range registry.Roots {
		if _, exists := seenPoolIDs[entry.PoolID]; exists {
			return rootPoolRegistry{}, fmt.Errorf("duplicate root pool ID %q: %w", entry.PoolID, ErrInvalidArgument)
		}

		seenPoolIDs[entry.PoolID] = struct{}{}
		if entry.Family != 4 && entry.Family != 6 {
			return rootPoolRegistry{}, fmt.Errorf(
				"root pool %q family %d is invalid: %w",
				entry.PoolID,
				entry.Family,
				ErrInvalidCIDR,
			)
		}

		if !validIncarnation(entry.Incarnation) {
			return rootPoolRegistry{}, fmt.Errorf(
				"root pool %q incarnation is invalid: %w",
				entry.PoolID,
				ErrInvalidArgument,
			)
		}

		switch entry.State {
		case rootPoolStatePending, rootPoolStateActive, rootPoolStateDeleting:
			if entry.UpdateID != "" || len(entry.SourceCIDRs) != 0 || len(entry.DestinationCIDRs) != 0 {
				return rootPoolRegistry{}, fmt.Errorf(
					"root pool %q state %q cannot carry range update fields: %w",
					entry.PoolID,
					entry.State,
					ErrInvalidArgument,
				)
			}
		case rootPoolStateUpdating:
			if schemaVersion != document.SchemaVersionV2 {
				return rootPoolRegistry{}, fmt.Errorf(
					"root pool %q updating requires registry schema v2: %w",
					entry.PoolID,
					ErrInvalidArgument,
				)
			}

			if !validIncarnation(entry.UpdateID) {
				return rootPoolRegistry{}, fmt.Errorf(
					"root pool %q update ID is invalid: %w",
					entry.PoolID,
					ErrInvalidArgument,
				)
			}

			if len(entry.SourceCIDRs) == 0 || len(entry.DestinationCIDRs) == 0 {
				return rootPoolRegistry{}, fmt.Errorf(
					"root pool %q updating CIDR sets must not be empty: %w",
					entry.PoolID,
					ErrInvalidArgument,
				)
			}
		default:
			return rootPoolRegistry{}, fmt.Errorf(
				"root pool %q lifecycle state %q is invalid: %w",
				entry.PoolID,
				entry.State,
				ErrInvalidArgument,
			)
		}

		pool, err := canonicalPool(Pool{ID: entry.PoolID, Family: entry.Family, CIDRs: entry.CIDRs})
		if err != nil {
			return rootPoolRegistry{}, err
		}

		sourceCIDRs, err := canonicalRootRegistryCIDRs(entry.PoolID, entry.Family, entry.SourceCIDRs)
		if err != nil {
			return rootPoolRegistry{}, err
		}

		destinationCIDRs, err := canonicalRootRegistryCIDRs(
			entry.PoolID,
			entry.Family,
			entry.DestinationCIDRs,
		)
		if err != nil {
			return rootPoolRegistry{}, err
		}

		if entry.State == rootPoolStateUpdating && !slices.Equal(pool.CIDRs, sourceCIDRs) {
			return rootPoolRegistry{}, fmt.Errorf(
				"root pool %q updating CIDRs do not match source: %w",
				entry.PoolID,
				ErrInvalidArgument,
			)
		}

		canonical.Roots[index] = rootPoolRegistryEntry{
			PoolID:           pool.ID,
			Incarnation:      entry.Incarnation,
			Family:           pool.Family,
			CIDRs:            slices.Clone(pool.CIDRs),
			State:            entry.State,
			UpdateID:         entry.UpdateID,
			SourceCIDRs:      sourceCIDRs,
			DestinationCIDRs: destinationCIDRs,
		}
	}

	slices.SortFunc(canonical.Roots, func(left, right rootPoolRegistryEntry) int {
		return strings.Compare(left.PoolID, right.PoolID)
	})

	return canonical, nil
}

func rootRegistryCIDRStrings(cidrs []netip.Prefix) []string {
	if cidrs == nil {
		return nil
	}

	result := make([]string, len(cidrs))
	for index, cidr := range cidrs {
		result[index] = cidr.String()
	}

	return result
}

func decodeRootRegistryCIDRs(poolID, field string, rawCIDRs []string) ([]netip.Prefix, error) {
	if rawCIDRs == nil {
		return nil, nil
	}

	cidrs := make([]netip.Prefix, len(rawCIDRs))
	for index, raw := range rawCIDRs {
		cidr, err := canonicalPrefix(raw)
		if err != nil || cidr.String() != raw {
			return nil, fmt.Errorf(
				"decode root pool registry entry %q %s CIDR %q: %w",
				poolID,
				field,
				raw,
				ErrInvalidCIDR,
			)
		}

		cidrs[index] = cidr
	}

	return cidrs, nil
}

func canonicalRootRegistryCIDRs(poolID string, family int, cidrs []netip.Prefix) ([]netip.Prefix, error) {
	if cidrs == nil {
		return nil, nil
	}

	canonical, err := canonicalPool(Pool{ID: poolID, Family: family, CIDRs: cidrs})
	if err != nil {
		return nil, err
	}

	return slices.Clone(canonical.CIDRs), nil
}
