// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"

	"github.com/appvia/ipam/internal/document"
)

const rootPoolRegistryKey = poolsPrefix + ".root-registry.json"

type rootPoolState string
type rootPoolRangeMigration string

const (
	rootPoolStatePending  rootPoolState = "pending"
	rootPoolStateActive   rootPoolState = "active"
	rootPoolStateDeleting rootPoolState = "deleting"
	rootPoolStateUpdating rootPoolState = "updating"

	rootPoolRangeMigrationInProgress rootPoolRangeMigration = "in_progress"
	rootPoolRangeMigrationComplete   rootPoolRangeMigration = "complete"
)

type rootPoolRegistry struct {
	SchemaVersion  int
	RangeMigration rootPoolRangeMigration
	Roots          []rootPoolRegistryEntry
}

type rootPoolRegistryEntry struct {
	PoolID           string
	Incarnation      string
	Family           int
	CIDRs            []netip.Prefix
	State            rootPoolState
	UpdateID         string
	SourceCIDRs      []netip.Prefix
	DestinationCIDRs []netip.Prefix
}

func encodeRootPoolRegistry(registry rootPoolRegistry) ([]byte, error) {
	canonical, err := canonicalRootPoolRegistry(registry)
	if err != nil {
		return nil, fmt.Errorf("encode root pool registry: %w", err)
	}

	roots := make([]document.RootPoolRegistryEntry, len(canonical.Roots))
	for index, entry := range canonical.Roots {
		roots[index] = document.RootPoolRegistryEntry{
			PoolID:           entry.PoolID,
			Incarnation:      entry.Incarnation,
			Family:           entry.Family,
			CIDRs:            rootRegistryCIDRStrings(entry.CIDRs),
			State:            string(entry.State),
			UpdateID:         entry.UpdateID,
			SourceCIDRs:      rootRegistryCIDRStrings(entry.SourceCIDRs),
			DestinationCIDRs: rootRegistryCIDRStrings(entry.DestinationCIDRs),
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
		cidrs, err := decodeRootRegistryCIDRs(stored.PoolID, "cidrs", stored.CIDRs)
		if err != nil {
			return rootPoolRegistry{}, err
		}

		sourceCIDRs, err := decodeRootRegistryCIDRs(stored.PoolID, "source_cidrs", stored.SourceCIDRs)
		if err != nil {
			return rootPoolRegistry{}, err
		}

		destinationCIDRs, err := decodeRootRegistryCIDRs(
			stored.PoolID,
			"destination_cidrs",
			stored.DestinationCIDRs,
		)
		if err != nil {
			return rootPoolRegistry{}, err
		}

		registry.Roots[index] = rootPoolRegistryEntry{
			PoolID:           stored.PoolID,
			Incarnation:      stored.Incarnation,
			Family:           stored.Family,
			CIDRs:            cidrs,
			State:            rootPoolState(stored.State),
			UpdateID:         stored.UpdateID,
			SourceCIDRs:      sourceCIDRs,
			DestinationCIDRs: destinationCIDRs,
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
			left.UpdateID == right.UpdateID &&
			slices.Equal(left.CIDRs, right.CIDRs) &&
			slices.Equal(left.SourceCIDRs, right.SourceCIDRs) &&
			slices.Equal(left.DestinationCIDRs, right.DestinationCIDRs)
	})
}
