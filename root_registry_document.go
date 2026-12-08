// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/appvia/ipam/internal/document"
)

const rootPoolRegistryKey = poolsPrefix + ".root-registry.json"

type rootPoolState string
type rootPoolRangeMigration string

const (
	rootPoolStatePending  rootPoolState = "pending"
	rootPoolStateActive   rootPoolState = "active"
	rootPoolStateDeleting rootPoolState = "deleting"

	rootPoolRangeMigrationInProgress rootPoolRangeMigration = "in_progress"
	rootPoolRangeMigrationComplete   rootPoolRangeMigration = "complete"
)

type rootPoolRegistry struct {
	SchemaVersion  int
	RangeMigration rootPoolRangeMigration
	Roots          []rootPoolRegistryEntry
}

type rootPoolRegistryEntry struct {
	PoolID      string
	Incarnation string
	Family      int
	CIDRs       []netip.Prefix
	State       rootPoolState
}

func encodeRootPoolRegistry(registry rootPoolRegistry) ([]byte, error) {
	canonical, err := canonicalRootPoolRegistry(registry)
	if err != nil {
		return nil, fmt.Errorf("encode root pool registry: %w", err)
	}

	roots := make([]document.RootPoolRegistryEntry, len(canonical.Roots))
	for index, entry := range canonical.Roots {
		cidrs := make([]string, len(entry.CIDRs))
		for cidrIndex, cidr := range entry.CIDRs {
			cidrs[cidrIndex] = cidr.String()
		}

		roots[index] = document.RootPoolRegistryEntry{
			PoolID:      entry.PoolID,
			Incarnation: entry.Incarnation,
			Family:      entry.Family,
			CIDRs:       cidrs,
			State:       string(entry.State),
		}
	}

	schemaVersion := canonical.SchemaVersion
	if schemaVersion == 0 {
		schemaVersion = document.SchemaVersionV1
	}

	data, err := document.EncodeRootPoolRegistry(document.RootPoolRegistry{
		SchemaVersion:  schemaVersion,
		Kind:           document.RootPoolRegistryKind,
		Roots:          roots,
		RangeMigration: string(canonical.RangeMigration),
	})
	if err != nil {
		return nil, mapRootRegistryDocumentError("encode root pool registry", err)
	}

	return data, nil
}

func decodeRootPoolRegistry(data []byte) (rootPoolRegistry, error) {
	wire, err := document.DecodeRootPoolRegistry(data)
	if err != nil {
		return rootPoolRegistry{}, mapRootRegistryDocumentError("decode root pool registry", err)
	}

	registry := rootPoolRegistry{
		SchemaVersion:  wire.SchemaVersion,
		RangeMigration: rootPoolRangeMigration(wire.RangeMigration),
		Roots:          make([]rootPoolRegistryEntry, len(wire.Roots)),
	}

	for index, stored := range wire.Roots {
		cidrs := make([]netip.Prefix, len(stored.CIDRs))
		for cidrIndex, raw := range stored.CIDRs {
			cidr, parseErr := canonicalPrefix(raw)
			if parseErr != nil || cidr.String() != raw {
				return rootPoolRegistry{}, fmt.Errorf(
					"decode root pool registry entry %q CIDR %q: %w",
					stored.PoolID,
					raw,
					ErrInvalidCIDR,
				)
			}

			cidrs[cidrIndex] = cidr
		}

		registry.Roots[index] = rootPoolRegistryEntry{
			PoolID:      stored.PoolID,
			Incarnation: stored.Incarnation,
			Family:      stored.Family,
			CIDRs:       cidrs,
			State:       rootPoolState(stored.State),
		}
	}

	canonical, err := canonicalRootPoolRegistry(registry)
	if err != nil {
		return rootPoolRegistry{}, fmt.Errorf("decode root pool registry: %w", err)
	}

	if !rootPoolRegistriesEqual(registry, canonical) {
		return rootPoolRegistry{}, fmt.Errorf("decode root pool registry ordering is not canonical: %w", ErrInvalidArgument)
	}

	return canonical, nil
}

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

		canonical.Roots[index] = rootPoolRegistryEntry{
			PoolID:      pool.ID,
			Incarnation: entry.Incarnation,
			Family:      pool.Family,
			CIDRs:       slices.Clone(pool.CIDRs),
			State:       entry.State,
		}
	}

	slices.SortFunc(canonical.Roots, func(left, right rootPoolRegistryEntry) int {
		return strings.Compare(left.PoolID, right.PoolID)
	})

	return canonical, nil
}

func mapRootRegistryDocumentError(operation string, err error) error {
	switch {
	case errors.Is(err, document.ErrUnsupportedSchema):
		return fmt.Errorf("%s: %w: %v", operation, ErrUnsupportedSchema, err)
	case errors.Is(err, document.ErrInvalidDocument):
		return fmt.Errorf("%s: %w: %v", operation, ErrInvalidArgument, err)
	default:
		return fmt.Errorf("%s: %w", operation, err)
	}
}

func rootPoolRegistriesEqual(left, right rootPoolRegistry) bool {
	if left.SchemaVersion != right.SchemaVersion || left.RangeMigration != right.RangeMigration {
		return false
	}

	if len(left.Roots) != len(right.Roots) {
		return false
	}

	return slices.EqualFunc(left.Roots, right.Roots, func(left, right rootPoolRegistryEntry) bool {
		return left.PoolID == right.PoolID &&
			left.Incarnation == right.Incarnation &&
			left.Family == right.Family &&
			left.State == right.State &&
			slices.Equal(left.CIDRs, right.CIDRs)
	})
}
