// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"fmt"

	"github.com/appvia/ipam/internal/document"
)

func encodeAllocationsV4Document(stored reservationsDocument) ([]byte, error) {
	ranges, err := canonicalNamedRanges(stored.Ranges, 0)
	if err != nil {
		return nil, fmt.Errorf("encode allocations v4 ranges: %w", err)
	}

	wireRanges := make(map[string]document.Range, len(ranges))
	for _, named := range ranges {
		wireRanges[named.Name] = document.Range{CIDR: named.Request.CIDR.String()}
	}

	legacy := stored
	legacy.SchemaVersion = document.SchemaVersionV3
	legacy.Ranges = nil
	legacy.RangeRevision = ""

	encoded, err := encodeAllocationsDocument(legacy)
	if err != nil {
		return nil, err
	}

	wire, err := document.DecodeAllocations(encoded, stored.PoolID)
	if err != nil {
		return nil, mapDocumentError("encode allocations v4", err)
	}

	if wire.Released == nil {
		wire.Released = map[string]string{}
	}

	data, err := document.EncodeAllocationsV4(document.Allocations{
		SchemaVersion: document.SchemaVersionV4,
		Kind:          "allocations",
		PoolID:        wire.PoolID,
		Incarnation:   wire.Incarnation,
		Ranges:        wireRanges,
		RangeRevision: stored.RangeRevision,
		Allocations:   wire.Allocations,
		Cooldown:      wire.Cooldown,
		Released:      wire.Released,
	})
	if err != nil {
		return nil, mapDocumentError("encode allocations v4", err)
	}

	return data, nil
}

func namedRangesFromDocument(stored map[string]document.Range) ([]NamedRange, error) {
	if stored == nil {
		return nil, nil
	}

	ranges := make([]NamedRange, 0, len(stored))
	for name, entry := range stored {
		cidr, err := canonicalPrefix(entry.CIDR)
		if err != nil || cidr.String() != entry.CIDR {
			return nil, fmt.Errorf("range %q CIDR: %w", name, ErrInvalidCIDR)
		}

		ranges = append(ranges, NamedRange{
			Name:    name,
			Request: RangeRequest{CIDR: cidr},
		})
	}

	return canonicalNamedRanges(ranges, 0)
}

func assembleMigratedPool(pool poolDocument, state reservationsDocument) (poolDocument, error) {
	if pool.SchemaVersion != document.SchemaVersionV3 {
		return poolDocument{}, fmt.Errorf("assemble migrated pool schema_version %d: %w",
			pool.SchemaVersion, ErrInvalidArgument)
	}

	if state.SchemaVersion != document.SchemaVersionV4 {
		return poolDocument{}, &OpError{
			Op: "read pool", Pool: pool.ID, Reason: "range_migration_unresolved",
			Err: fmt.Errorf("pool schema v3 requires allocation state schema v4: %w", ErrConflict),
		}
	}

	if pool.ID != state.PoolID || pool.Incarnation != state.Incarnation {
		return poolDocument{}, &OpError{
			Op: "read pool", Pool: pool.ID, Reason: "range_migration_unresolved",
			Err: fmt.Errorf("pool and allocation-state identity differ: %w", ErrConflict),
		}
	}

	if pool.Parent != nil && len(state.Ranges) != 1 {
		return poolDocument{}, fmt.Errorf(
			"assemble migrated child pool with %d ranges: %w",
			len(state.Ranges), ErrInvalidArgument,
		)
	}

	pool.Ranges = append([]NamedRange(nil), state.Ranges...)
	pool.CIDRs = namedRangeCIDRs(pool.Ranges)

	if err := validate(pool, state); err != nil {
		return poolDocument{}, fmt.Errorf("assemble migrated pool: %w", err)
	}

	canonical, err := canonicalPool(pool.Pool)
	if err != nil {
		return poolDocument{}, fmt.Errorf("assemble migrated pool: %w", err)
	}

	pool.Pool = canonical

	return pool, nil
}
